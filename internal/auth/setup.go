package auth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"projecthub/internal/store"
)

var usernamePattern = regexp.MustCompile(`^[A-Za-z0-9_.-]{3,32}$`)

var defaultGroups = []string{"公司项目", "日常工作", "其他项目"}

// New returns a Service using the real clock.
func New(db *sql.DB) *Service {
	return &Service{DB: db, Now: timeNow}
}

// ValidateSetupInput normalises text fields and returns all field failures.
func ValidateSetupInput(input SetupInput) (SetupInput, []FieldError) {
	input.TeamName = strings.TrimSpace(input.TeamName)
	input.Username = strings.TrimSpace(input.Username)
	input.DisplayName = strings.TrimSpace(input.DisplayName)

	var fields []FieldError
	if n := utf8.RuneCountInString(input.TeamName); n < 1 || n > 30 {
		fields = append(fields, FieldError{Path: "teamName", Rule: "length", Message: "团队名需为 1–30 个字符"})
	}
	if !usernamePattern.MatchString(input.Username) {
		fields = append(fields, FieldError{Path: "username", Rule: "format", Message: "用户名需为 3–32 位字母、数字、_ . -"})
	}
	if n := utf8.RuneCountInString(input.DisplayName); n < 1 || n > 20 {
		fields = append(fields, FieldError{Path: "displayName", Rule: "length", Message: "显示名需为 1–20 个字符"})
	}
	if n := utf8.RuneCountInString(input.Password); n < 8 || n > 64 {
		fields = append(fields, FieldError{Path: "password", Rule: "length", Message: "密码需为 8–64 个字符"})
	} else if strings.EqualFold(input.Password, input.Username) {
		fields = append(fields, FieldError{Path: "password", Rule: "same_as_username", Message: "密码不能与用户名相同"})
	}
	return input, fields
}

// Setup creates the workspace, first admin, default groups and a session in
// one transaction. A repeated requestId returns the existing admin without
// issuing a new session.
func (s *Service) Setup(ctx context.Context, input SetupInput, requestID, userAgent string) (SetupResult, error) {
	input, fields := ValidateSetupInput(input)
	if len(fields) > 0 {
		return SetupResult{}, &ValidationError{Fields: fields}
	}
	if !IsUUID(requestID) {
		return SetupResult{}, &ValidationError{Fields: []FieldError{{
			Path: "requestId", Rule: "format", Message: "requestId 必须是 UUID",
		}}}
	}

	now := s.now()
	var result SetupResult
	err := store.Tx(ctx, s.DB, func(tx *sql.Tx) error {
		var token string
		_, replayed, err := store.WithIdempotencyAt(ctx, tx, store.IdemKey{
			RequestID: requestID,
			UserID:    0,
			Entity:    "workspace",
		}, now, func() (int64, error) {
			var count int
			if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM workspace").Scan(&count); err != nil {
				return 0, fmt.Errorf("check workspace: %w", err)
			}
			if count > 0 {
				return 0, ErrAlreadyInitialized
			}

			hash, err := HashPassword(input.Password)
			if err != nil {
				return 0, err
			}
			at := now.UnixMilli()
			if _, err := tx.ExecContext(ctx, `INSERT INTO users
				(id, username, username_key, display_name, role, password_hash,
				 must_change_password, created_at, created_by, updated_at, updated_by, version)
				VALUES (1, ?, ?, ?, 'admin', ?, 0, ?, NULL, ?, 1, 1)`,
				input.Username, strings.ToLower(input.Username), input.DisplayName, hash, at, at,
			); err != nil {
				return 0, fmt.Errorf("insert admin: %w", err)
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO workspace
				(id, team_name, initialized_at, version, updated_at, updated_by)
				VALUES (1, ?, ?, 1, ?, 1)`,
				input.TeamName, at, at,
			); err != nil {
				return 0, fmt.Errorf("insert workspace: %w", err)
			}

			actor := int64(1)
			version := int64(1)
			for i, name := range defaultGroups {
				res, err := tx.ExecContext(ctx, `INSERT INTO groups
					(name, name_key, sort_order, created_at, created_by, updated_at, updated_by, version)
					VALUES (?, ?, ?, ?, 1, ?, 1, 1)`,
					name, strings.ToLower(name), i+1, at, at,
				)
				if err != nil {
					return 0, fmt.Errorf("insert default group %q: %w", name, err)
				}
				groupID, err := res.LastInsertId()
				if err != nil {
					return 0, fmt.Errorf("default group id: %w", err)
				}
				if _, err := store.RecordChangeAt(ctx, tx, store.Change{
					Entity: "group", EntityID: groupID, Op: "create",
					Version: &version, ActorID: &actor,
				}, now); err != nil {
					return 0, err
				}
			}

			if _, err := store.RecordChangeAt(ctx, tx, store.Change{
				Entity: "workspace", EntityID: 1, Op: "create",
				Version: &version, ActorID: &actor,
			}, now); err != nil {
				return 0, err
			}
			if _, err := store.RecordChangeAt(ctx, tx, store.Change{
				Entity: "user", EntityID: 1, Op: "create",
				Version: &version, ActorID: &actor,
			}, now); err != nil {
				return 0, err
			}

			token, err = CreateSession(ctx, tx, 1, userAgent, now)
			if err != nil {
				return 0, err
			}
			return 1, nil
		})
		if err != nil {
			return err
		}
		result.Replayed = replayed
		user, err := loadUser(ctx, tx, 1)
		if err != nil {
			return err
		}
		result.User = user
		if !replayed {
			result.Token = token
		}
		return nil
	})
	if err != nil {
		return SetupResult{}, err
	}
	return result, nil
}

// ValidationError carries field-level setup failures.
type ValidationError struct {
	Fields []FieldError
}

func (e *ValidationError) Error() string { return "validation failed" }

// IsUUID reports whether value has the canonical 8-4-4-4-12 UUID shape.
func IsUUID(value string) bool {
	if len(value) != 36 {
		return false
	}
	for i, r := range value {
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if r != '-' {
				return false
			}
			continue
		}
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') && (r < 'A' || r > 'F') {
			return false
		}
	}
	return true
}

func loadUser(ctx context.Context, tx *sql.Tx, id int64) (User, error) {
	var user User
	err := tx.QueryRowContext(ctx,
		`SELECT id, username, display_name, role, must_change_password, version
		   FROM users WHERE id = ?`, id,
	).Scan(&user.ID, &user.Username, &user.DisplayName, &user.Role, &user.MustChangePassword, &user.Version)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrSessionInvalid
	}
	if err != nil {
		return User{}, fmt.Errorf("load user: %w", err)
	}
	return user, nil
}
