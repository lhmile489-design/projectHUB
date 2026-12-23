package auth

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// User is the current-user shape returned by bootstrap and setup.
type User struct {
	ID                 int64  `json:"id"`
	Username           string `json:"username"`
	DisplayName        string `json:"displayName"`
	Role               string `json:"role"`
	MustChangePassword bool   `json:"mustChangePassword"`
	Version            int64  `json:"version"`
}

// SetupInput is the validated input of the first-run setup.
type SetupInput struct {
	TeamName    string
	Username    string
	DisplayName string
	Password    string
}

// SetupResult is the outcome of setup. Token is empty on an idempotent replay.
type SetupResult struct {
	User     User
	Token    string
	Replayed bool
}

// Bootstrap is the public startup payload.
type Bootstrap struct {
	Initialized bool    `json:"initialized"`
	TeamName    *string `json:"teamName"`
	Today       string  `json:"today"`
	WeekStart   string  `json:"weekStart"`
	WeekEnd     string  `json:"weekEnd"`
	User        *User   `json:"user"`
}

// FieldError is one validation failure in the API's fields array.
type FieldError struct {
	Path    string `json:"path"`
	Rule    string `json:"rule"`
	Message string `json:"message"`
}

// ErrAlreadyInitialized is returned when setup runs after the workspace exists.
var ErrAlreadyInitialized = errors.New("workspace is already initialized")

// ErrLoginFailed is returned for both an unknown username and a wrong password.
var ErrLoginFailed = errors.New("login failed")

// ErrAccountDisabled is returned only after the correct password is supplied.
var ErrAccountDisabled = errors.New("account is disabled")

// AccountLockedError carries the remaining lock duration in seconds.
type AccountLockedError struct {
	RetryAfterSeconds int
}

func (e *AccountLockedError) Error() string { return "account is locked" }

// LoginResult is a successful login with a new session token.
type LoginResult struct {
	User  User
	Token string
}

// ErrSessionInvalid is returned for a missing, expired or revoked session.
var ErrSessionInvalid = errors.New("session is invalid")

// Revoker closes SSE streams after a password change.
type Revoker interface {
	RevokeOtherSessions(userID, keepSessionID int64, reason string)
}

// Service owns auth operations. Now is injectable for time-based tests.
type Service struct {
	DB      *sql.DB
	Now     func() time.Time
	Revoker Revoker
	// SecureCookies marks session cookies Secure; set when users arrive over https.
	SecureCookies bool
	// verify replaces password verification in tests.
	verify func(ctx context.Context, encoded, password string) (bool, error)
}

func (s *Service) checkPassword(ctx context.Context, encoded, password string) (bool, error) {
	if s.verify != nil {
		return s.verify(ctx, encoded, password)
	}
	return verifyPassword(ctx, encoded, password)
}
