// Package projectaccess centralizes project existence, membership and role checks
// so projects, tasks and logs share one permission implementation.
package projectaccess

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// Actor identifies the current user for access checks.
type Actor struct {
	ID    int64
	Admin bool
}

// Access is the current actor's relationship to one project.
type Access struct {
	ProjectID int64
	OwnerID   int64
	Trashed   bool
	MemberIDs []int64
	Role      string
}

// ErrNotFound means the project does not exist.
var ErrNotFound = errors.New("project not found")

// ErrTrashed means the project is in the trash.
var ErrTrashed = errors.New("project is trashed")

type queryer interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// Load returns the project relationship for actor.
func Load(ctx context.Context, q queryer, actor Actor, projectID int64) (Access, error) {
	var (
		ownerID   int64
		trashedAt sql.NullInt64
	)
	err := q.QueryRowContext(ctx,
		"SELECT owner_id, trashed_at FROM projects WHERE id = ?", projectID,
	).Scan(&ownerID, &trashedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Access{}, ErrNotFound
	}
	if err != nil {
		return Access{}, fmt.Errorf("load project access: %w", err)
	}
	access := Access{ProjectID: projectID, OwnerID: ownerID, Trashed: trashedAt.Valid}
	if access.Trashed {
		return access, ErrTrashed
	}
	rows, err := q.QueryContext(ctx,
		"SELECT user_id FROM project_members WHERE project_id = ? ORDER BY added_at ASC, user_id ASC", projectID)
	if err != nil {
		return Access{}, fmt.Errorf("load project members: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return Access{}, fmt.Errorf("scan project member: %w", err)
		}
		access.MemberIDs = append(access.MemberIDs, id)
	}
	if err := rows.Err(); err != nil {
		return Access{}, fmt.Errorf("iterate project members: %w", err)
	}
	access.Role = Role(actor, ownerID, access.MemberIDs)
	return access, nil
}

// Role computes the project role without touching the database.
func Role(actor Actor, ownerID int64, memberIDs []int64) string {
	if actor.Admin {
		return "admin"
	}
	if actor.ID == ownerID {
		return "owner"
	}
	for _, id := range memberIDs {
		if id == actor.ID {
			return "member"
		}
	}
	return "viewer"
}

// IsMember reports whether userID belongs to the project.
func (a Access) IsMember(userID int64) bool {
	for _, id := range a.MemberIDs {
		if id == userID {
			return true
		}
	}
	return false
}

// UserEnabled reports whether a user exists and is enabled.
func UserEnabled(ctx context.Context, q queryer, userID int64) (bool, error) {
	var disabledAt sql.NullInt64
	err := q.QueryRowContext(ctx, "SELECT disabled_at FROM users WHERE id = ?", userID).Scan(&disabledAt)
	if errors.Is(err, sql.ErrNoRows) {
		return false, ErrNotFound
	}
	if err != nil {
		return false, fmt.Errorf("check user: %w", err)
	}
	return !disabledAt.Valid, nil
}
