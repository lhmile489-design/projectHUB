package auth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"projecthub/internal/store"
)

const maxLoginFailures = 5

// No account can have a longer username or password than these, so longer
// input is refused before it costs a database read or a hash.
const (
	maxUsernameRunes = 32
	maxPasswordRunes = 64
)

var dummyHash string

func init() {
	dummyHash, _ = HashPassword("projecthub-login-timing-dummy")
}

func dummyPasswordHash() string { return dummyHash }

// loginRecord is the part of a user row that decides a login.
type loginRecord struct {
	user     User
	hash     string
	disabled bool
	failed   int
	lockedAt sql.NullInt64
}

func (r loginRecord) lockedError(now time.Time) error {
	if !r.lockedAt.Valid || r.lockedAt.Int64 <= now.UnixMilli() {
		return nil
	}
	seconds := int(math.Ceil(time.UnixMilli(r.lockedAt.Int64).Sub(now).Seconds()))
	return &AccountLockedError{RetryAfterSeconds: max(seconds, 1)}
}

const loginColumns = `SELECT id, username, display_name, role, password_hash,
	must_change_password, version, disabled_at, failed_logins, locked_until
	FROM users`

func scanLoginRecord(row *sql.Row) (loginRecord, error) {
	var record loginRecord
	var disabledAt sql.NullInt64
	err := row.Scan(
		&record.user.ID, &record.user.Username, &record.user.DisplayName, &record.user.Role, &record.hash,
		&record.user.MustChangePassword, &record.user.Version, &disabledAt, &record.failed, &record.lockedAt,
	)
	record.disabled = disabledAt.Valid
	return record, err
}

// Login verifies credentials, applies the lockout rules and creates a session.
// Unknown usernames still run one scrypt verification to reduce timing leaks.
//
// The password is checked outside any write transaction: scrypt is slow and
// SQLite has a single writer, so verifying inside one would let anonymous login
// attempts stall every save.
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

	if utf8.RuneCountInString(username) > maxUsernameRunes ||
		utf8.RuneCountInString(password) > maxPasswordRunes {
		return LoginResult{}, ErrLoginFailed
	}

	record, err := scanLoginRecord(s.DB.QueryRowContext(ctx,
		loginColumns+" WHERE username_key = ?", strings.ToLower(username)))
	if errors.Is(err, sql.ErrNoRows) {
		if _, err := s.checkPassword(ctx, dummyPasswordHash(), password); err != nil {
			return LoginResult{}, fmt.Errorf("verify password: %w", err)
		}
		return LoginResult{}, ErrLoginFailed
	}
	if err != nil {
		return LoginResult{}, fmt.Errorf("load login user: %w", err)
	}
	if locked := record.lockedError(s.now()); locked != nil {
		return LoginResult{}, locked
	}

	// One retry covers a password reset that lands while we are verifying.
	for range 2 {
		ok, err := s.checkPassword(ctx, record.hash, password)
		if err != nil {
			return LoginResult{}, fmt.Errorf("verify password: %w", err)
		}
		result, changed, err := s.finishLogin(ctx, record, ok, userAgent)
		if err != nil {
			return LoginResult{}, err
		}
		if changed == nil {
			return result, nil
		}
		record = *changed
	}
	return LoginResult{}, ErrLoginFailed
}

// finishLogin records the outcome of a verification in one short transaction.
// Lockout and account state are read again because they may have changed while
// the password was being hashed. A non-nil second result means the password
// hash changed and verification must be repeated.
func (s *Service) finishLogin(
	ctx context.Context, verified loginRecord, ok bool, userAgent string,
) (LoginResult, *loginRecord, error) {
	now := s.now()
	var result LoginResult
	var changed *loginRecord
	var outcome error
	err := store.Tx(ctx, s.DB, func(tx *sql.Tx) error {
		current, err := scanLoginRecord(tx.QueryRowContext(ctx, loginColumns+" WHERE id = ?", verified.user.ID))
		if errors.Is(err, sql.ErrNoRows) {
			outcome = ErrLoginFailed
			return nil
		}
		if err != nil {
			return fmt.Errorf("reload login user: %w", err)
		}
		if locked := current.lockedError(now); locked != nil {
			outcome = locked
			return nil
		}
		if current.hash != verified.hash {
			changed = &current
			return nil
		}

		if !ok {
			next := current.failed + 1
			if next >= maxLoginFailures {
				if _, err := tx.ExecContext(ctx,
					"UPDATE users SET failed_logins = 0, locked_until = ? WHERE id = ?",
					now.Add(10*time.Minute).UnixMilli(), current.user.ID,
				); err != nil {
					return fmt.Errorf("lock account: %w", err)
				}
				outcome = &AccountLockedError{RetryAfterSeconds: 600}
				return nil
			}
			if _, err := tx.ExecContext(ctx,
				"UPDATE users SET failed_logins = ?, locked_until = NULL WHERE id = ?",
				next, current.user.ID,
			); err != nil {
				return fmt.Errorf("record login failure: %w", err)
			}
			outcome = ErrLoginFailed
			return nil
		}

		if current.disabled {
			outcome = ErrAccountDisabled
			return nil
		}
		if _, err := tx.ExecContext(ctx,
			"UPDATE users SET failed_logins = 0, locked_until = NULL WHERE id = ?", current.user.ID,
		); err != nil {
			return fmt.Errorf("clear login failures: %w", err)
		}
		token, err := CreateSession(ctx, tx, current.user.ID, userAgent, now)
		if err != nil {
			return err
		}
		result = LoginResult{User: current.user, Token: token}
		return nil
	})
	if err != nil {
		return LoginResult{}, nil, err
	}
	if outcome != nil {
		return LoginResult{}, nil, outcome
	}
	return result, changed, nil
}
