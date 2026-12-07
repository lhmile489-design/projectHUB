package auth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"projecthub/internal/store"
)

const maxLoginFailures = 5

var dummyHash string

func init() {
	dummyHash, _ = HashPassword("projecthub-login-timing-dummy")
}

func dummyPasswordHash() string { return dummyHash }

// Login verifies credentials, applies the lockout rules and creates a session.
// Unknown usernames still run one scrypt verification to reduce timing leaks.
func (s *Service) Login(ctx context.Context, username, password, userAgent string) (LoginResult, error) {
	username = strings.TrimSpace(username)
	if username == "" {
		return LoginResult{}, &ValidationError{Fields: []FieldError{{
			Path: "username", Rule: "required", Message: "请输入用户名",
		}}}
	}
	if password == "" {
		return LoginResult{}, &ValidationError{Fields: []FieldError{{
			Path: "password", Rule: "required", Message: "请输入密码",
		}}}
	}

	now := s.now()
	var result LoginResult
	var outcome error
	err := store.Tx(ctx, s.DB, func(tx *sql.Tx) error {
		var (
			user       User
			hash       string
			disabledAt sql.NullInt64
			failed     int
			lockedAt   sql.NullInt64
		)
		err := tx.QueryRowContext(ctx, `SELECT id, username, display_name, role, password_hash,
			must_change_password, version, disabled_at, failed_logins, locked_until
			FROM users WHERE username_key = ?`, strings.ToLower(username),
		).Scan(
			&user.ID, &user.Username, &user.DisplayName, &user.Role, &hash,
			&user.MustChangePassword, &user.Version, &disabledAt, &failed, &lockedAt,
		)
		if errors.Is(err, sql.ErrNoRows) {
			_, _ = VerifyPassword(dummyPasswordHash(), password)
			outcome = ErrLoginFailed
			return nil
		}
		if err != nil {
			return fmt.Errorf("load login user: %w", err)
		}

		if lockedAt.Valid && lockedAt.Int64 > now.UnixMilli() {
			remaining := time.UnixMilli(lockedAt.Int64).Sub(now)
			seconds := int(math.Ceil(remaining.Seconds()))
			if seconds < 1 {
				seconds = 1
			}
			outcome = &AccountLockedError{RetryAfterSeconds: seconds}
			return nil
		}

		ok, err := VerifyPassword(hash, password)
		if err != nil {
			return fmt.Errorf("verify password: %w", err)
		}
		if !ok {
			next := failed + 1
			if next >= maxLoginFailures {
				if _, err := tx.ExecContext(ctx,
					"UPDATE users SET failed_logins = 0, locked_until = ? WHERE id = ?",
					now.Add(10*time.Minute).UnixMilli(), user.ID,
				); err != nil {
					return fmt.Errorf("lock account: %w", err)
				}
				outcome = &AccountLockedError{RetryAfterSeconds: 600}
				return nil
			}
			if _, err := tx.ExecContext(ctx,
				"UPDATE users SET failed_logins = ?, locked_until = NULL WHERE id = ?",
				next, user.ID,
			); err != nil {
				return fmt.Errorf("record login failure: %w", err)
			}
			outcome = ErrLoginFailed
			return nil
		}

		if disabledAt.Valid {
			outcome = ErrAccountDisabled
			return nil
		}
		if _, err := tx.ExecContext(ctx,
			"UPDATE users SET failed_logins = 0, locked_until = NULL WHERE id = ?", user.ID,
		); err != nil {
			return fmt.Errorf("clear login failures: %w", err)
		}
		token, err := CreateSession(ctx, tx, user.ID, userAgent, now)
		if err != nil {
			return err
		}
		result = LoginResult{User: user, Token: token}
		return nil
	})
	if err != nil {
		return LoginResult{}, err
	}
	if outcome != nil {
		return LoginResult{}, outcome
	}
	return result, nil
}
