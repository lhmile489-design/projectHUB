// Package backup creates, lists and serves SQLite backups.
package backup

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"projecthub/internal/store"
)

const retention = 7

// Item is one successful backup in BAK-01.
type Item struct {
	ID        int64  `json:"id"`
	Kind      string `json:"kind"`
	FileName  string `json:"fileName"`
	SizeBytes int64  `json:"sizeBytes"`
	CreatedAt string `json:"createdAt"`
}

// Failure is the most recent failed backup.
type Failure struct {
	At     string `json:"at"`
	Reason string `json:"reason"`
}

// ListResult is the BAK-01 response.
type ListResult struct {
	Items       []Item   `json:"items"`
	LastFailure *Failure `json:"lastFailure"`
}

// RunError is a failed backup that maps to BACKUP_FAILED.
type RunError struct {
	Reason  string
	Message string
}

func (e *RunError) Error() string { return e.Message }

// Service owns backup files and backup_runs rows.
type Service struct {
	DB      *sql.DB
	DataDir string
	Now     func() time.Time
	Log     *slog.Logger
	Backup  func(context.Context, *sql.DB, string) error

	mu sync.Mutex
}

// New returns a backup service.
func New(db *sql.DB, dataDir string, now func() time.Time, log *slog.Logger) *Service {
	if now == nil {
		now = time.Now
	}
	if log == nil {
		log = slog.Default()
	}
	return &Service{
		DB: db, DataDir: dataDir, Now: now, Log: log,
		Backup: store.BackupTo,
	}
}

func (s *Service) dir() string { return filepath.Join(s.DataDir, "backups") }

// Create makes one backup, records success/failure and applies retention.
func (s *Service) Create(ctx context.Context, kind string, actorID int64) (Item, error) {
	if kind != "auto" && kind != "manual" {
		return Item{}, fmt.Errorf("invalid backup kind %q", kind)
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.Now()
	started := now.UnixMilli()
	fileName := fmt.Sprintf("projecthub-%s-%s.sqlite", kind, now.Format("20060102-150405"))
	fileName = s.uniqueName(fileName)
	path := filepath.Join(s.dir(), fileName)
	if err := s.Backup(ctx, s.DB, path); err != nil {
		reason := classify(err)
		message := "备份失败，请检查数据目录"
		if reason == "disk_full" {
			message = "磁盘空间不足"
		}
		_, recordErr := s.DB.ExecContext(ctx, `INSERT INTO backup_runs
			(kind, status, error, started_at, finished_at, actor_id)
			VALUES (?, 'failed', ?, ?, ?, ?)`,
			kind, message, started, s.Now().UnixMilli(), nullableID(actorID))
		if recordErr != nil {
			s.Log.Error("record failed backup", "error", recordErr)
		}
		return Item{}, &RunError{Reason: reason, Message: message}
	}
	info, err := os.Stat(path)
	if err != nil {
		return Item{}, fmt.Errorf("stat backup: %w", err)
	}
	var id int64
	err = store.Tx(ctx, s.DB, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx, `INSERT INTO backup_runs
			(kind, status, file_name, size_bytes, started_at, finished_at, actor_id)
			VALUES (?, 'ok', ?, ?, ?, ?, ?)`,
			kind, fileName, info.Size(), started, s.Now().UnixMilli(), nullableID(actorID))
		if err != nil {
			return fmt.Errorf("record backup: %w", err)
		}
		id, err = result.LastInsertId()
		if err != nil {
			return fmt.Errorf("backup id: %w", err)
		}
		_, err = store.RecordChangeAt(ctx, tx, store.Change{
			Entity: "backup", EntityID: id, Op: "create", ActorID: nullablePointer(actorID),
		}, s.Now())
		return err
	})
	if err != nil {
		_ = os.Remove(path)
		return Item{}, err
	}
	s.enforceRetention(ctx)
	return Item{
		ID: id, Kind: kind, FileName: fileName, SizeBytes: info.Size(),
		CreatedAt: time.UnixMilli(started).In(time.Local).Format(time.RFC3339),
	}, nil
}

func (s *Service) uniqueName(base string) string {
	path := filepath.Join(s.dir(), base)
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return base
	}
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	for index := 2; ; index++ {
		candidate := fmt.Sprintf("%s-%d%s", stem, index, ext)
		if _, err := os.Stat(filepath.Join(s.dir(), candidate)); errors.Is(err, os.ErrNotExist) {
			return candidate
		}
	}
}

func (s *Service) enforceRetention(ctx context.Context) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, file_name FROM backup_runs
		WHERE status = 'ok' AND removed_at IS NULL
		ORDER BY started_at DESC, id DESC`)
	if err != nil {
		s.Log.Error("list backups for retention", "error", err)
		return
	}
	type row struct {
		id   int64
		name string
	}
	var all []row
	for rows.Next() {
		var item row
		if err := rows.Scan(&item.id, &item.name); err != nil {
			s.Log.Error("scan backup for retention", "error", err)
			break
		}
		all = append(all, item)
	}
	_ = rows.Close()
	if len(all) <= retention {
		return
	}
	for _, item := range all[retention:] {
		if err := os.Remove(filepath.Join(s.dir(), item.name)); err != nil && !errors.Is(err, os.ErrNotExist) {
			s.Log.Error("remove old backup file", "fileName", item.name, "error", err)
			continue
		}
		if _, err := s.DB.ExecContext(ctx, "UPDATE backup_runs SET removed_at = ? WHERE id = ?", s.Now().UnixMilli(), item.id); err != nil {
			s.Log.Error("mark backup removed", "id", item.id, "error", err)
		}
	}
}

// List returns successful backups and the most recent failure.
func (s *Service) List(ctx context.Context) (ListResult, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, kind, file_name, size_bytes, started_at
		FROM backup_runs WHERE status = 'ok' AND removed_at IS NULL
		ORDER BY started_at DESC, id DESC`)
	if err != nil {
		return ListResult{}, fmt.Errorf("list backups: %w", err)
	}
	defer func() { _ = rows.Close() }()
	result := ListResult{Items: []Item{}}
	for rows.Next() {
		var (
			item      Item
			startedAt int64
		)
		if err := rows.Scan(&item.ID, &item.Kind, &item.FileName, &item.SizeBytes, &startedAt); err != nil {
			return ListResult{}, fmt.Errorf("scan backup: %w", err)
		}
		item.CreatedAt = time.UnixMilli(startedAt).In(time.Local).Format(time.RFC3339)
		result.Items = append(result.Items, item)
	}
	if err := rows.Err(); err != nil {
		return ListResult{}, fmt.Errorf("iterate backups: %w", err)
	}
	var (
		status     string
		reason     sql.NullString
		finishedAt int64
	)
	err = s.DB.QueryRowContext(ctx, `SELECT status, error, finished_at FROM backup_runs
		ORDER BY started_at DESC, id DESC LIMIT 1`).Scan(&status, &reason, &finishedAt)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return ListResult{}, fmt.Errorf("load last backup: %w", err)
	}
	if err == nil && status == "failed" {
		result.LastFailure = &Failure{
			At:     time.UnixMilli(finishedAt).In(time.Local).Format(time.RFC3339),
			Reason: reason.String,
		}
	}
	return result, nil
}

// LastSuccessAt returns the most recent successful backup time.
func (s *Service) LastSuccessAt(ctx context.Context) *time.Time {
	var at sql.NullInt64
	if err := s.DB.QueryRowContext(ctx,
		"SELECT MAX(finished_at) FROM backup_runs WHERE status = 'ok'").Scan(&at); err != nil || !at.Valid {
		return nil
	}
	value := time.UnixMilli(at.Int64)
	return &value
}

// Open returns one backup file for streaming by id.
func (s *Service) Open(ctx context.Context, id int64) (*os.File, Item, error) {
	var (
		item      Item
		startedAt int64
	)
	err := s.DB.QueryRowContext(ctx, `SELECT id, kind, file_name, size_bytes, started_at
		FROM backup_runs WHERE id = ? AND status = 'ok' AND removed_at IS NULL`, id).
		Scan(&item.ID, &item.Kind, &item.FileName, &item.SizeBytes, &startedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, Item{}, ErrNotFound
	}
	if err != nil {
		return nil, Item{}, fmt.Errorf("load backup: %w", err)
	}
	item.CreatedAt = time.UnixMilli(startedAt).In(time.Local).Format(time.RFC3339)
	file, err := os.Open(filepath.Join(s.dir(), item.FileName))
	if errors.Is(err, os.ErrNotExist) {
		return nil, Item{}, ErrNotFound
	}
	if err != nil {
		return nil, Item{}, fmt.Errorf("open backup: %w", err)
	}
	return file, item, nil
}

// ErrNotFound means a backup row or file is absent.
var ErrNotFound = errors.New("backup not found")

func classify(err error) string {
	if errors.Is(err, os.ErrNotExist) {
		return "io_error"
	}
	text := strings.ToLower(err.Error())
	if strings.Contains(text, "no space") || strings.Contains(text, "enospc") || strings.Contains(text, "disk full") {
		return "disk_full"
	}
	return "io_error"
}

func nullableID(id int64) any {
	if id <= 0 {
		return nil
	}
	return id
}

func nullablePointer(id int64) *int64 {
	if id <= 0 {
		return nil
	}
	return &id
}
