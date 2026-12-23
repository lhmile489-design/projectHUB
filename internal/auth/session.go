package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"net/http"
	"time"
)

const (
	SessionCookieName = "ph_sid"
	SessionMaxAge     = 7 * 24 * time.Hour
	sessionTokenBytes = 32
)

var timeNow = time.Now

// Session is an authenticated session with its current user.
type Session struct {
	ID       int64
	User     User
	LastSeen time.Time
}

// SessionInvalidError reports why a session cannot be used.
type SessionInvalidError struct {
	Reason string
}

func (e *SessionInvalidError) Error() string { return "session is invalid: " + e.Reason }

func (e *SessionInvalidError) Unwrap() error { return ErrSessionInvalid }

// NewSessionToken returns a 64-character hex token and its SHA-256 hash.
func NewSessionToken() (token, hash string, err error) {
	raw := make([]byte, sessionTokenBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", "", fmt.Errorf("generate session token: %w", err)
	}
	token = hex.EncodeToString(raw)
	return token, HashToken(token), nil
}

// HashToken returns the hex SHA-256 of a session token.
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// CreateSession inserts a session and returns the raw token for the cookie.
func CreateSession(ctx context.Context, tx *sql.Tx, userID int64, userAgent string, now time.Time) (string, error) {
	token, hash, err := NewSessionToken()
	if err != nil {
		return "", err
	}
	at := now.UnixMilli()
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO sessions (token_hash, user_id, created_at, last_seen_at, user_agent)
		 VALUES (?, ?, ?, ?, ?)`,
		hash, userID, at, at, nullString(userAgent),
	); err != nil {
		return "", fmt.Errorf("insert session: %w", err)
	}
	return token, nil
}

// SessionCookie builds the exact ph_sid cookie defined by the API contract.
func (s *Service) SessionCookie(token string) *http.Cookie {
	return &http.Cookie{
		Name:     SessionCookieName,
		Value:    token,
		Path:     "/",
		MaxAge:   int(SessionMaxAge / time.Second),
		HttpOnly: true,
		Secure:   s.SecureCookies,
		SameSite: http.SameSiteLaxMode,
	}
}

// ClearSessionCookie expires the session cookie.
func (s *Service) ClearSessionCookie() *http.Cookie {
	return &http.Cookie{
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   s.SecureCookies,
		SameSite: http.SameSiteLaxMode,
	}
}

// LookupSession loads a session and applies expiry, disabled-user and
// revocation rules.
func (s *Service) LookupSession(ctx context.Context, token string) (Session, error) {
	if token == "" {
		return Session{}, &SessionInvalidError{Reason: "missing"}
	}
	var (
		session    Session
		lastSeen   int64
		disabledAt sql.NullInt64
	)
	err := s.DB.QueryRowContext(ctx,
		`SELECT s.id, s.last_seen_at, u.id, u.username, u.display_name, u.role,
		        u.must_change_password, u.version, u.disabled_at
		   FROM sessions s
		   JOIN users u ON u.id = s.user_id
		  WHERE s.token_hash = ?`,
		HashToken(token),
	).Scan(
		&session.ID, &lastSeen,
		&session.User.ID, &session.User.Username, &session.User.DisplayName, &session.User.Role,
		&session.User.MustChangePassword, &session.User.Version, &disabledAt,
	)
	if err == sql.ErrNoRows {
		return Session{}, &SessionInvalidError{Reason: "revoked"}
	}
	if err != nil {
		return Session{}, fmt.Errorf("load session: %w", err)
	}
	if disabledAt.Valid {
		return Session{}, &SessionInvalidError{Reason: "revoked"}
	}
	session.LastSeen = time.UnixMilli(lastSeen)
	if s.now().Sub(session.LastSeen) > SessionMaxAge {
		return Session{}, &SessionInvalidError{Reason: "expired"}
	}
	return session, nil
}

// UserForToken loads the user for a valid, unexpired session token.
func (s *Service) UserForToken(ctx context.Context, token string) (User, error) {
	session, err := s.LookupSession(ctx, token)
	if err != nil {
		return User{}, err
	}
	return session.User, nil
}

// TouchSession records activity. Callers apply the once-per-minute policy.
func (s *Service) TouchSession(ctx context.Context, sessionID int64, at time.Time) error {
	if _, err := s.DB.ExecContext(ctx,
		"UPDATE sessions SET last_seen_at = ? WHERE id = ?", at.UnixMilli(), sessionID,
	); err != nil {
		return fmt.Errorf("touch session: %w", err)
	}
	return nil
}

// Logout deletes a session by raw token. Missing or invalid tokens are a no-op.
func (s *Service) Logout(ctx context.Context, token string) error {
	if token == "" {
		return nil
	}
	if _, err := s.DB.ExecContext(ctx,
		"DELETE FROM sessions WHERE token_hash = ?", HashToken(token),
	); err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	return nil
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func nullString(v string) any {
	if v == "" {
		return nil
	}
	return v
}
