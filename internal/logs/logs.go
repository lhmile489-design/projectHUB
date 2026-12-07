// Package logs owns project progress log append, pagination and deletion.
package logs

import (
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"projecthub/internal/auth"
	"projecthub/internal/domain"
	"projecthub/internal/projectaccess"
	"projecthub/internal/store"
)

// Actor is the shared access actor.
type Actor = projectaccess.Actor

// UserRef is the API UserRef shape.
type UserRef struct {
	ID          int64  `json:"id"`
	DisplayName string `json:"displayName"`
	Disabled    bool   `json:"disabled"`
}

// Log is the API Log shape.
type Log struct {
	ID        int64   `json:"id"`
	ProjectID int64   `json:"projectId"`
	Kind      string  `json:"kind"`
	Body      string  `json:"body"`
	Author    UserRef `json:"author"`
	CreatedAt string  `json:"createdAt"`

	createdAtMillis int64
}

// Page is the LOG-01 response.
type Page struct {
	Items      []Log   `json:"items"`
	NextCursor *string `json:"nextCursor"`
}

// Service owns progress log operations. Now is injectable for tests.
type Service struct {
	DB  *sql.DB
	Now func() time.Time
}

// New returns a log service using the real clock.
func New(db *sql.DB) *Service {
	return &Service{DB: db, Now: time.Now}
}

// Append inserts a progress log idempotently.
func (s *Service) Append(ctx context.Context, actor Actor, projectID int64, kind, body, requestID string) (Log, error) {
	access, err := s.access(ctx, actor, projectID)
	if err != nil {
		return Log{}, err
	}
	if !domain.ProjectPermissionsFor(access.Role).AddLogs {
		return Log{}, ErrForbidden
	}
	if kind == "" {
		kind = domain.LogKindNote
	}
	if !isKind(kind) {
		return Log{}, validation("kind", "enum", "进展类型不合法")
	}
	body = strings.TrimSpace(body)
	if len([]rune(body)) < 1 || len([]rune(body)) > 4000 {
		return Log{}, validation("body", "length", "进展内容需为 1–4000 个字符")
	}
	if !auth.IsUUID(requestID) {
		return Log{}, validation("requestId", "format", "requestId 必须是 UUID")
	}
	now := s.now()
	var logID int64
	err = store.Tx(ctx, s.DB, func(tx *sql.Tx) error {
		id, _, err := store.WithIdempotencyAt(ctx, tx, store.IdemKey{
			RequestID: requestID, UserID: actor.ID, Entity: "log",
		}, now, func() (int64, error) {
			result, err := tx.ExecContext(ctx, `INSERT INTO progress_logs
				(project_id, author_id, kind, body, created_at) VALUES (?, ?, ?, ?, ?)`,
				projectID, actor.ID, kind, body, now.UnixMilli())
			if err != nil {
				return 0, fmt.Errorf("insert log: %w", err)
			}
			id, err := result.LastInsertId()
			if err != nil {
				return 0, fmt.Errorf("log id: %w", err)
			}
			projectRef := projectID
			if _, err := store.RecordChangeAt(ctx, tx, store.Change{
				Entity: "log", EntityID: id, ProjectID: &projectRef, Op: "create",
				ActorID: &actor.ID,
			}, now); err != nil {
				return 0, err
			}
			return id, nil
		})
		if err != nil {
			return err
		}
		logID = id
		return nil
	})
	if err != nil {
		return Log{}, err
	}
	return s.loadLog(ctx, logID)
}

// List returns one page of logs in descending order.
func (s *Service) List(ctx context.Context, actor Actor, projectID int64, before string, limit int) (Page, error) {
	if _, err := s.access(ctx, actor, projectID); err != nil {
		return Page{}, err
	}
	if limit < 1 || limit > 100 {
		return Page{}, validation("limit", "range", "limit 需为 1–100")
	}
	query := logSelect + ` WHERE l.project_id = ? AND p.trashed_at IS NULL`
	args := []any{projectID}
	if before != "" {
		createdAt, id, err := decodeCursor(before)
		if err != nil {
			return Page{}, validation("before", "format", "游标无法解析")
		}
		query += " AND (l.created_at < ? OR (l.created_at = ? AND l.id < ?))"
		args = append(args, createdAt, createdAt, id)
	}
	query += " ORDER BY l.created_at DESC, l.id DESC LIMIT ?"
	args = append(args, limit+1)
	rows, err := s.DB.QueryContext(ctx, query, args...)
	if err != nil {
		return Page{}, fmt.Errorf("list logs: %w", err)
	}
	defer func() { _ = rows.Close() }()
	items := []Log{}
	for rows.Next() {
		item, err := scanLog(rows)
		if err != nil {
			return Page{}, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return Page{}, fmt.Errorf("iterate logs: %w", err)
	}
	var next *string
	if len(items) > limit {
		items = items[:limit]
		cursor := encodeCursor(items[len(items)-1].createdAtMillis, items[len(items)-1].ID)
		next = &cursor
	}
	return Page{Items: items, NextCursor: next}, nil
}

// Delete removes one log according to LOG-03.
func (s *Service) Delete(ctx context.Context, actor Actor, logID int64) error {
	item, err := s.loadLog(ctx, logID)
	if err != nil {
		return err
	}
	access, err := s.access(ctx, actor, item.ProjectID)
	if err != nil {
		return err
	}
	if !domain.CanDeleteLog(access.Role, item.Author.ID == actor.ID) {
		return ErrForbidden
	}
	now := s.now()
	projectRef := item.ProjectID
	return store.Tx(ctx, s.DB, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, "DELETE FROM progress_logs WHERE id = ?", logID); err != nil {
			return fmt.Errorf("delete log: %w", err)
		}
		_, err := store.RecordChangeAt(ctx, tx, store.Change{
			Entity: "log", EntityID: logID, ProjectID: &projectRef,
			Op: "delete", ActorID: &actor.ID,
		}, now)
		return err
	})
}

const logSelect = `SELECT l.id, l.project_id, l.kind, l.body, l.created_at,
	u.id, u.display_name, u.disabled_at
	FROM progress_logs l
	JOIN projects p ON p.id = l.project_id
	JOIN users u ON u.id = l.author_id`

type rowScanner interface {
	Scan(dest ...any) error
}

func (s *Service) loadLog(ctx context.Context, logID int64) (Log, error) {
	row := s.DB.QueryRowContext(ctx, logSelect+`
		WHERE l.id = ? AND p.trashed_at IS NULL`, logID)
	item, err := scanLog(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Log{}, ErrNotFound
	}
	if err != nil {
		return Log{}, err
	}
	return item, nil
}

func scanLog(row rowScanner) (Log, error) {
	var (
		item       Log
		createdAt  int64
		author     UserRef
		disabledAt sql.NullInt64
	)
	if err := row.Scan(&item.ID, &item.ProjectID, &item.Kind, &item.Body, &createdAt,
		&author.ID, &author.DisplayName, &disabledAt); err != nil {
		return Log{}, err
	}
	author.Disabled = disabledAt.Valid
	item.Author = author
	item.CreatedAt = time.UnixMilli(createdAt).In(time.Local).Format(time.RFC3339)
	item.createdAtMillis = createdAt
	return item, nil
}

func (s *Service) access(ctx context.Context, actor Actor, projectID int64) (projectaccess.Access, error) {
	access, err := projectaccess.Load(ctx, s.DB, actor, projectID)
	if errors.Is(err, projectaccess.ErrNotFound) || errors.Is(err, projectaccess.ErrTrashed) {
		return projectaccess.Access{}, ErrNotFound
	}
	return access, err
}

func isKind(kind string) bool {
	switch kind {
	case domain.LogKindNote, domain.LogKindProgress, domain.LogKindBlocker, domain.LogKindDecision:
		return true
	default:
		return false
	}
}

func encodeCursor(createdAt, id int64) string {
	raw := strconv.FormatInt(createdAt, 10) + ":" + strconv.FormatInt(id, 10)
	return base64.RawURLEncoding.EncodeToString([]byte(raw))
}

func decodeCursor(cursor string) (int64, int64, error) {
	decoded, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return 0, 0, err
	}
	parts := strings.SplitN(string(decoded), ":", 2)
	if len(parts) != 2 {
		return 0, 0, errors.New("invalid cursor")
	}
	createdAt, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return 0, 0, err
	}
	id, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		return 0, 0, err
	}
	return createdAt, id, nil
}

func validation(path, rule, message string) error {
	return &auth.ValidationError{Fields: []auth.FieldError{{Path: path, Rule: rule, Message: message}}}
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// ErrForbidden means the actor may not write this log.
var ErrForbidden = errors.New("forbidden")

// ErrNotFound means the log or its project is not available.
var ErrNotFound = errors.New("log not found")
