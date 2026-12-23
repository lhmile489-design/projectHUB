package auth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"projecthub/internal/domain"
	"projecthub/internal/store"
)

// VersionConflictError carries the latest user after a stale display-name edit.
type VersionConflictError struct {
	Latest User
}

func (e *VersionConflictError) Error() string { return "user version conflict" }

// ChangePassword verifies the current password, stores a new hash, clears the
// forced-change flag and deletes all other sessions. The current session stays.
func (s *Service) ChangePassword(ctx context.Context, sessionID, userID int64, currentPassword, newPassword string) error {
	if currentPassword == "" {
		return &ValidationError{Fields: []FieldError{{
			Path: "currentPassword", Rule: "required", Message: "请输入当前密码",
		}}}
	}
	if n := utf8.RuneCountInString(newPassword); n < 8 || n > 64 {
		return &ValidationError{Fields: []FieldError{{
			Path: "newPassword", Rule: "length", Message: "新密码需为 8–64 个字符",
		}}}
	}

	// Hashing happens before the transaction so that it never holds the write lock.
	var username, hash string
	if err := s.DB.QueryRowContext(ctx,
		"SELECT username, password_hash FROM users WHERE id = ?", userID,
	).Scan(&username, &hash); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrSessionInvalid
		}
		return fmt.Errorf("load password user: %w", err)
	}

	incorrect := &ValidationError{Fields: []FieldError{{
		Path: "currentPassword", Rule: "incorrect", Message: "当前密码错误",
	}}}
	ok, err := s.checkPassword(ctx, hash, currentPassword)
	if err != nil {
		return fmt.Errorf("verify current password: %w", err)
	}
	if !ok {
		return incorrect
	}
	if strings.EqualFold(newPassword, username) {
		return &ValidationError{Fields: []FieldError{{
			Path: "newPassword", Rule: "same_as_username", Message: "新密码不能与用户名相同",
		}}}
	}
	same, err := s.checkPassword(ctx, hash, newPassword)
	if err != nil {
		return fmt.Errorf("compare new password: %w", err)
	}
	if same {
		return &ValidationError{Fields: []FieldError{{
			Path: "newPassword", Rule: "same_as_current", Message: "新密码不能与当前密码相同",
		}}}
	}
	newHash, err := hashPassword(ctx, newPassword)
	if err != nil {
		return err
	}

	now := s.now()
	err = store.Tx(ctx, s.DB, func(tx *sql.Tx) error {
		// The account and session may have been revoked while we were hashing.
		var disabled, live int
		if err := tx.QueryRowContext(ctx, `SELECT disabled_at IS NOT NULL,
			EXISTS (SELECT 1 FROM sessions WHERE id = ? AND user_id = users.id)
			FROM users WHERE id = ?`, sessionID, userID).Scan(&disabled, &live); err != nil {
			return fmt.Errorf("reload password user: %w", err)
		}
		if disabled != 0 || live == 0 {
			return ErrSessionInvalid
		}
		updated, err := tx.ExecContext(ctx, `UPDATE users
			SET password_hash = ?, must_change_password = 0, updated_at = ?, updated_by = ?
			WHERE id = ? AND password_hash = ?`, newHash, now.UnixMilli(), userID, userID, hash)
		if err != nil {
			return fmt.Errorf("update password: %w", err)
		}
		// Someone else replaced the password while we were hashing.
		if rows, err := updated.RowsAffected(); err != nil {
			return fmt.Errorf("update password: %w", err)
		} else if rows == 0 {
			return incorrect
		}
		if _, err := tx.ExecContext(ctx,
			"DELETE FROM sessions WHERE user_id = ? AND id <> ?", userID, sessionID,
		); err != nil {
			return fmt.Errorf("delete other sessions: %w", err)
		}
		return nil
	})
	if err != nil {
		return err
	}
	if s.Revoker != nil {
		s.Revoker.RevokeOtherSessions(userID, sessionID, "password_changed")
	}
	return nil
}

// UpdateDisplayName applies a versioned display-name edit and records a
// user/update change log entry.
func (s *Service) UpdateDisplayName(ctx context.Context, userID, baseVersion int64, displayName string) (User, error) {
	normalized, err := domain.Text(displayName, 1, 20)
	if err != nil {
		return User{}, &ValidationError{Fields: []FieldError{{
			Path: "displayName", Rule: "length", Message: "显示名需为 1–20 个字符",
		}}}
	}
	if baseVersion <= 0 {
		return User{}, &ValidationError{Fields: []FieldError{{
			Path: "baseVersion", Rule: "required", Message: "baseVersion 必须大于 0",
		}}}
	}

	now := s.now()
	var updated User
	err = store.Tx(ctx, s.DB, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx, `UPDATE users
			SET display_name = ?, version = version + 1, updated_at = ?, updated_by = ?
			WHERE id = ? AND version = ?`,
			normalized, now.UnixMilli(), userID, userID, baseVersion,
		)
		if err != nil {
			return fmt.Errorf("update display name: %w", err)
		}
		rows, err := result.RowsAffected()
		if err != nil {
			return fmt.Errorf("display name rows: %w", err)
		}
		if rows == 0 {
			latest, err := loadUser(ctx, tx, userID)
			if err != nil {
				return err
			}
			return &VersionConflictError{Latest: latest}
		}

		newVersion := baseVersion + 1
		actor := userID
		if _, err := store.RecordChangeAt(ctx, tx, store.Change{
			Entity: "user", EntityID: userID, Op: "update",
			Version: &newVersion, ActorID: &actor,
		}, now); err != nil {
			return err
		}
		updated, err = loadUser(ctx, tx, userID)
		if err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return User{}, err
	}
	return updated, nil
}
