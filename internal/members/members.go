// Package members owns administrator member management and the member directory.
package members

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"projecthub/internal/auth"
	"projecthub/internal/domain"
	"projecthub/internal/store"
)

var usernamePattern = regexp.MustCompile(`^[A-Za-z0-9_.-]{3,32}$`)

// Member is the administrator-facing member object.
type Member struct {
	ID          int64   `json:"id"`
	Username    string  `json:"username"`
	DisplayName string  `json:"displayName"`
	Role        string  `json:"role"`
	Disabled    bool    `json:"disabled"`
	DisabledAt  *string `json:"disabledAt"`
	CreatedAt   string  `json:"createdAt"`
	Version     int64   `json:"version"`
}

// DirectoryEntry is the UserRef shape used by pickers.
type DirectoryEntry struct {
	ID          int64  `json:"id"`
	DisplayName string `json:"displayName"`
	Disabled    bool   `json:"disabled"`
}

// CreateInput is the USR-02 request.
type CreateInput struct {
	RequestID       string
	Username        string
	DisplayName     string
	Role            string
	InitialPassword string
}

// NameTakenError means the username already exists.
type NameTakenError struct {
	Field string
}

func (e *NameTakenError) Error() string { return "name is taken" }

// RuleViolationError carries a rule identifier such as last_admin.
type RuleViolationError struct {
	Rule string
}

func (e *RuleViolationError) Error() string { return "rule violation: " + e.Rule }

// VersionConflictError carries the latest member after a stale edit.
type VersionConflictError struct {
	Latest Member
}

func (e *VersionConflictError) Error() string { return "member version conflict" }

// ErrNotFound means the member does not exist.
var ErrNotFound = errors.New("member not found")

// Revoker closes SSE streams after a member is disabled or reset.
type Revoker interface {
	RevokeUser(userID int64, reason string)
}

// Service owns member management. Now is injectable for tests.
type Service struct {
	DB      *sql.DB
	Now     func() time.Time
	Revoker Revoker
}

// New returns a member service using the real clock.
func New(db *sql.DB) *Service {
	return &Service{DB: db, Now: time.Now}
}

type rowQuerier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// List returns members ordered by creation time, optionally filtered by q.
func (s *Service) List(ctx context.Context, q string) ([]Member, error) {
	query := `SELECT id, username, display_name, role, disabled_at, created_at, version
		FROM users`
	args := []any{}
	if term := strings.TrimSpace(q); term != "" {
		pattern := "%" + strings.ToLower(term) + "%"
		query += ` WHERE lower(display_name) LIKE ? OR lower(username) LIKE ?`
		args = append(args, pattern, pattern)
	}
	query += ` ORDER BY created_at ASC, id ASC`
	rows, err := s.DB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list members: %w", err)
	}
	defer func() { _ = rows.Close() }()
	items := []Member{}
	for rows.Next() {
		member, err := scanMember(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, member)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate members: %w", err)
	}
	return items, nil
}

// Directory returns all members, including disabled ones, for pickers.
func (s *Service) Directory(ctx context.Context) ([]DirectoryEntry, error) {
	rows, err := s.DB.QueryContext(ctx,
		"SELECT id, display_name, disabled_at FROM users ORDER BY created_at ASC, id ASC")
	if err != nil {
		return nil, fmt.Errorf("list directory: %w", err)
	}
	defer func() { _ = rows.Close() }()
	items := []DirectoryEntry{}
	for rows.Next() {
		var entry DirectoryEntry
		var disabledAt sql.NullInt64
		if err := rows.Scan(&entry.ID, &entry.DisplayName, &disabledAt); err != nil {
			return nil, fmt.Errorf("scan directory: %w", err)
		}
		entry.Disabled = disabledAt.Valid
		items = append(items, entry)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate directory: %w", err)
	}
	return items, nil
}

// Create adds a member with must_change_password=1. requestId is idempotent.
func (s *Service) Create(ctx context.Context, input CreateInput, actorID int64) (Member, error) {
	username := strings.TrimSpace(input.Username)
	displayName := strings.TrimSpace(input.DisplayName)
	role := input.Role
	if role == "" {
		role = "member"
	}
	var fields []auth.FieldError
	if !usernamePattern.MatchString(username) {
		fields = append(fields, auth.FieldError{Path: "username", Rule: "format", Message: "用户名需为 3–32 位字母、数字、_ . -"})
	}
	if n := utf8.RuneCountInString(displayName); n < 1 || n > 20 {
		fields = append(fields, auth.FieldError{Path: "displayName", Rule: "length", Message: "显示名需为 1–20 个字符"})
	}
	if role != "admin" && role != "member" {
		fields = append(fields, auth.FieldError{Path: "role", Rule: "enum", Message: "角色不合法"})
	}
	if n := utf8.RuneCountInString(input.InitialPassword); n < 8 || n > 64 {
		fields = append(fields, auth.FieldError{Path: "initialPassword", Rule: "length", Message: "初始密码需为 8–64 个字符"})
	} else if strings.EqualFold(input.InitialPassword, username) {
		fields = append(fields, auth.FieldError{Path: "initialPassword", Rule: "same_as_username", Message: "初始密码不能与用户名相同"})
	}
	if !auth.IsUUID(input.RequestID) {
		fields = append(fields, auth.FieldError{Path: "requestId", Rule: "format", Message: "requestId 必须是 UUID"})
	}
	if len(fields) > 0 {
		return Member{}, &auth.ValidationError{Fields: fields}
	}

	hash, err := auth.HashPassword(input.InitialPassword)
	if err != nil {
		return Member{}, err
	}
	now := s.now()
	var memberID int64
	err = store.Tx(ctx, s.DB, func(tx *sql.Tx) error {
		id, _, err := store.WithIdempotencyAt(ctx, tx, store.IdemKey{
			RequestID: input.RequestID, UserID: actorID, Entity: "user",
		}, now, func() (int64, error) {
			var existing int
			if err := tx.QueryRowContext(ctx,
				"SELECT count(*) FROM users WHERE username_key = ?", strings.ToLower(username),
			).Scan(&existing); err != nil {
				return 0, fmt.Errorf("check username: %w", err)
			}
			if existing > 0 {
				return 0, &NameTakenError{Field: "username"}
			}
			at := now.UnixMilli()
			result, err := tx.ExecContext(ctx, `INSERT INTO users
				(username, username_key, display_name, role, password_hash,
				 must_change_password, created_at, created_by, updated_at, updated_by, version)
				VALUES (?, ?, ?, ?, ?, 1, ?, ?, ?, ?, 1)`,
				username, strings.ToLower(username), displayName, role, hash,
				at, actorID, at, actorID,
			)
			if err != nil {
				if strings.Contains(err.Error(), "UNIQUE constraint failed: users.username_key") {
					return 0, &NameTakenError{Field: "username"}
				}
				return 0, fmt.Errorf("insert member: %w", err)
			}
			id, err := result.LastInsertId()
			if err != nil {
				return 0, fmt.Errorf("member id: %w", err)
			}
			version := int64(1)
			if _, err := store.RecordChangeAt(ctx, tx, store.Change{
				Entity: "user", EntityID: id, Op: "create",
				Version: &version, ActorID: &actorID,
			}, now); err != nil {
				return 0, err
			}
			return id, nil
		})
		if err != nil {
			return err
		}
		memberID = id
		return nil
	})
	if err != nil {
		return Member{}, err
	}
	return loadMember(ctx, s.DB, memberID)
}

// Update edits displayName and/or role with an optimistic version check.
func (s *Service) Update(ctx context.Context, actorID, targetID, baseVersion int64, displayName, role *string) (Member, error) {
	var normalizedDisplay *string
	if displayName != nil {
		value, err := domain.Text(*displayName, 1, 20)
		if err != nil {
			return Member{}, &auth.ValidationError{Fields: []auth.FieldError{{
				Path: "displayName", Rule: "length", Message: "显示名需为 1–20 个字符",
			}}}
		}
		normalizedDisplay = &value
	}
	if role != nil && *role != "admin" && *role != "member" {
		return Member{}, &auth.ValidationError{Fields: []auth.FieldError{{
			Path: "role", Rule: "enum", Message: "角色不合法",
		}}}
	}
	if normalizedDisplay == nil && role == nil {
		return loadMember(ctx, s.DB, targetID)
	}
	if baseVersion <= 0 {
		return Member{}, &auth.ValidationError{Fields: []auth.FieldError{{
			Path: "baseVersion", Rule: "required", Message: "baseVersion 必须大于 0",
		}}}
	}

	now := s.now()
	var updated Member
	err := store.Tx(ctx, s.DB, func(tx *sql.Tx) error {
		current, err := loadMember(ctx, tx, targetID)
		if err != nil {
			return err
		}
		nextRole := current.Role
		if role != nil {
			nextRole = *role
		}
		if current.Role == "admin" && nextRole == "member" && !current.Disabled {
			var admins int
			if err := tx.QueryRowContext(ctx,
				"SELECT count(*) FROM users WHERE role = 'admin' AND disabled_at IS NULL",
			).Scan(&admins); err != nil {
				return fmt.Errorf("count admins: %w", err)
			}
			if admins <= 1 {
				return &RuleViolationError{Rule: "last_admin"}
			}
		}
		nextDisplay := current.DisplayName
		if normalizedDisplay != nil {
			nextDisplay = *normalizedDisplay
		}
		result, err := tx.ExecContext(ctx, `UPDATE users
			SET display_name = ?, role = ?, version = version + 1, updated_at = ?, updated_by = ?
			WHERE id = ? AND version = ?`,
			nextDisplay, nextRole, now.UnixMilli(), actorID, targetID, baseVersion,
		)
		if err != nil {
			return fmt.Errorf("update member: %w", err)
		}
		rows, err := result.RowsAffected()
		if err != nil {
			return fmt.Errorf("member rows: %w", err)
		}
		if rows == 0 {
			latest, err := loadMember(ctx, tx, targetID)
			if err != nil {
				return err
			}
			return &VersionConflictError{Latest: latest}
		}
		version := baseVersion + 1
		if _, err := store.RecordChangeAt(ctx, tx, store.Change{
			Entity: "user", EntityID: targetID, Op: "update",
			Version: &version, ActorID: &actorID,
		}, now); err != nil {
			return err
		}
		updated, err = loadMember(ctx, tx, targetID)
		return err
	})
	if err != nil {
		return Member{}, err
	}
	return updated, nil
}

// SetDisabled disables or enables a member. Disabling deletes all their sessions.
func (s *Service) SetDisabled(ctx context.Context, actorID, targetID int64, disabled bool) (Member, error) {
	now := s.now()
	var updated Member
	revoke := false
	err := store.Tx(ctx, s.DB, func(tx *sql.Tx) error {
		current, err := loadMember(ctx, tx, targetID)
		if err != nil {
			return err
		}
		if disabled {
			if targetID == actorID {
				return &RuleViolationError{Rule: "self_disable"}
			}
			if current.Disabled {
				updated = current
				return nil
			}
			if current.Role == "admin" {
				var admins int
				if err := tx.QueryRowContext(ctx,
					"SELECT count(*) FROM users WHERE role = 'admin' AND disabled_at IS NULL",
				).Scan(&admins); err != nil {
					return fmt.Errorf("count admins: %w", err)
				}
				if admins <= 1 {
					return &RuleViolationError{Rule: "last_admin"}
				}
			}
			result, err := tx.ExecContext(ctx, `UPDATE users
				SET disabled_at = ?, version = version + 1, updated_at = ?, updated_by = ?
				WHERE id = ? AND version = ?`,
				now.UnixMilli(), now.UnixMilli(), actorID, targetID, current.Version,
			)
			if err != nil {
				return fmt.Errorf("disable member: %w", err)
			}
			rows, err := result.RowsAffected()
			if err != nil {
				return fmt.Errorf("disable rows: %w", err)
			}
			if rows == 0 {
				latest, err := loadMember(ctx, tx, targetID)
				if err != nil {
					return err
				}
				return &VersionConflictError{Latest: latest}
			}
			if _, err := tx.ExecContext(ctx, "DELETE FROM sessions WHERE user_id = ?", targetID); err != nil {
				return fmt.Errorf("delete member sessions: %w", err)
			}
			revoke = true
			version := current.Version + 1
			if _, err := store.RecordChangeAt(ctx, tx, store.Change{
				Entity: "user", EntityID: targetID, Op: "update",
				Version: &version, ActorID: &actorID,
			}, now); err != nil {
				return err
			}
			updated, err = loadMember(ctx, tx, targetID)
			return err
		}

		if !current.Disabled {
			updated = current
			return nil
		}
		result, err := tx.ExecContext(ctx, `UPDATE users
			SET disabled_at = NULL, version = version + 1, updated_at = ?, updated_by = ?
			WHERE id = ? AND version = ?`,
			now.UnixMilli(), actorID, targetID, current.Version,
		)
		if err != nil {
			return fmt.Errorf("enable member: %w", err)
		}
		rows, err := result.RowsAffected()
		if err != nil {
			return fmt.Errorf("enable rows: %w", err)
		}
		if rows == 0 {
			latest, err := loadMember(ctx, tx, targetID)
			if err != nil {
				return err
			}
			return &VersionConflictError{Latest: latest}
		}
		version := current.Version + 1
		if _, err := store.RecordChangeAt(ctx, tx, store.Change{
			Entity: "user", EntityID: targetID, Op: "update",
			Version: &version, ActorID: &actorID,
		}, now); err != nil {
			return err
		}
		updated, err = loadMember(ctx, tx, targetID)
		return err
	})
	if err != nil {
		return Member{}, err
	}
	if revoke && s.Revoker != nil {
		s.Revoker.RevokeUser(targetID, "disabled")
	}
	return updated, nil
}

// ResetPassword sets a temporary password, forces a change and deletes all sessions.
func (s *Service) ResetPassword(ctx context.Context, actorID, targetID int64, newPassword string) error {
	var username string
	if err := s.DB.QueryRowContext(ctx, "SELECT username FROM users WHERE id = ?", targetID).Scan(&username); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return fmt.Errorf("load reset target: %w", err)
	}
	if n := utf8.RuneCountInString(newPassword); n < 8 || n > 64 {
		return &auth.ValidationError{Fields: []auth.FieldError{{
			Path: "newPassword", Rule: "length", Message: "新密码需为 8–64 个字符",
		}}}
	}
	if strings.EqualFold(newPassword, username) {
		return &auth.ValidationError{Fields: []auth.FieldError{{
			Path: "newPassword", Rule: "same_as_username", Message: "新密码不能与用户名相同",
		}}}
	}
	hash, err := auth.HashPassword(newPassword)
	if err != nil {
		return err
	}
	now := s.now()
	err = store.Tx(ctx, s.DB, func(tx *sql.Tx) error {
		var version int64
		if err := tx.QueryRowContext(ctx, "SELECT version FROM users WHERE id = ?", targetID).Scan(&version); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrNotFound
			}
			return fmt.Errorf("load reset version: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `UPDATE users
			SET password_hash = ?, must_change_password = 1, updated_at = ?, updated_by = ?
			WHERE id = ?`, hash, now.UnixMilli(), actorID, targetID); err != nil {
			return fmt.Errorf("reset password: %w", err)
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM sessions WHERE user_id = ?", targetID); err != nil {
			return fmt.Errorf("delete reset sessions: %w", err)
		}
		if _, err := store.RecordChangeAt(ctx, tx, store.Change{
			Entity: "user", EntityID: targetID, Op: "update",
			Version: &version, ActorID: &actorID,
		}, now); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return err
	}
	if s.Revoker != nil {
		s.Revoker.RevokeUser(targetID, "password_reset")
	}
	return nil
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func loadMember(ctx context.Context, q rowQuerier, id int64) (Member, error) {
	row := q.QueryRowContext(ctx, `SELECT id, username, display_name, role, disabled_at, created_at, version
		FROM users WHERE id = ?`, id)
	member, err := scanMember(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Member{}, ErrNotFound
	}
	return member, err
}

type scanner interface {
	Scan(dest ...any) error
}

func scanMember(row scanner) (Member, error) {
	var (
		member     Member
		disabledAt sql.NullInt64
		createdAt  int64
	)
	if err := row.Scan(
		&member.ID, &member.Username, &member.DisplayName, &member.Role,
		&disabledAt, &createdAt, &member.Version,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Member{}, err
		}
		return Member{}, fmt.Errorf("scan member: %w", err)
	}
	member.Disabled = disabledAt.Valid
	if disabledAt.Valid {
		value := formatMillis(disabledAt.Int64)
		member.DisabledAt = &value
	}
	member.CreatedAt = formatMillis(createdAt)
	return member, nil
}

func formatMillis(value int64) string {
	return time.UnixMilli(value).In(time.Local).Format(time.RFC3339)
}
