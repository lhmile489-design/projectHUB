// Package groups owns project group administration.
package groups

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"projecthub/internal/auth"
	"projecthub/internal/domain"
	"projecthub/internal/store"
)

// Group is the GRP-01 object.
type Group struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	SortOrder int    `json:"sortOrder"`
	Version   int64  `json:"version"`
}

// NameTakenError means the group name already exists (case-insensitive).
type NameTakenError struct {
	Field string
}

func (e *NameTakenError) Error() string { return "name is taken" }

// RuleViolationError carries a group rule identifier.
type RuleViolationError struct {
	Rule         string
	ProjectCount int
}

func (e *RuleViolationError) Error() string { return "rule violation: " + e.Rule }

// VersionConflictError carries the latest group after a stale rename.
type VersionConflictError struct {
	Latest Group
}

func (e *VersionConflictError) Error() string { return "group version conflict" }

// ErrNotFound means the group does not exist.
var ErrNotFound = errors.New("group not found")

// Service owns group operations. Now is injectable for tests.
type Service struct {
	DB  *sql.DB
	Now func() time.Time
}

// New returns a group service using the real clock.
func New(db *sql.DB) *Service {
	return &Service{DB: db, Now: time.Now}
}

type rowQuerier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// List returns groups ordered by sort_order.
func (s *Service) List(ctx context.Context) ([]Group, error) {
	rows, err := s.DB.QueryContext(ctx,
		"SELECT id, name, sort_order, version FROM groups ORDER BY sort_order ASC, id ASC")
	if err != nil {
		return nil, fmt.Errorf("list groups: %w", err)
	}
	defer func() { _ = rows.Close() }()
	items := []Group{}
	for rows.Next() {
		var group Group
		if err := rows.Scan(&group.ID, &group.Name, &group.SortOrder, &group.Version); err != nil {
			return nil, fmt.Errorf("scan group: %w", err)
		}
		items = append(items, group)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate groups: %w", err)
	}
	return items, nil
}

// Create adds a group at the end. requestId is idempotent per actor.
func (s *Service) Create(ctx context.Context, requestID, name string, actorID int64) (Group, error) {
	normalized, err := domain.Text(name, 1, 20)
	if err != nil {
		return Group{}, &auth.ValidationError{Fields: []auth.FieldError{{
			Path: "name", Rule: "length", Message: "分组名需为 1–20 个字符",
		}}}
	}
	if !auth.IsUUID(requestID) {
		return Group{}, &auth.ValidationError{Fields: []auth.FieldError{{
			Path: "requestId", Rule: "format", Message: "requestId 必须是 UUID",
		}}}
	}
	now := s.now()
	var groupID int64
	err = store.Tx(ctx, s.DB, func(tx *sql.Tx) error {
		id, _, err := store.WithIdempotencyAt(ctx, tx, store.IdemKey{
			RequestID: requestID, UserID: actorID, Entity: "group",
		}, now, func() (int64, error) {
			var existing int
			if err := tx.QueryRowContext(ctx,
				"SELECT count(*) FROM groups WHERE name_key = ?", strings.ToLower(normalized),
			).Scan(&existing); err != nil {
				return 0, fmt.Errorf("check group name: %w", err)
			}
			if existing > 0 {
				return 0, &NameTakenError{Field: "name"}
			}
			var sortOrder int
			if err := tx.QueryRowContext(ctx,
				"SELECT COALESCE(MAX(sort_order), 0) + 1 FROM groups",
			).Scan(&sortOrder); err != nil {
				return 0, fmt.Errorf("next group order: %w", err)
			}
			at := now.UnixMilli()
			result, err := tx.ExecContext(ctx, `INSERT INTO groups
				(name, name_key, sort_order, created_at, created_by, updated_at, updated_by, version)
				VALUES (?, ?, ?, ?, ?, ?, ?, 1)`,
				normalized, strings.ToLower(normalized), sortOrder, at, actorID, at, actorID,
			)
			if err != nil {
				if strings.Contains(err.Error(), "UNIQUE constraint failed: groups.name_key") {
					return 0, &NameTakenError{Field: "name"}
				}
				return 0, fmt.Errorf("insert group: %w", err)
			}
			id, err := result.LastInsertId()
			if err != nil {
				return 0, fmt.Errorf("group id: %w", err)
			}
			version := int64(1)
			if _, err := store.RecordChangeAt(ctx, tx, store.Change{
				Entity: "group", EntityID: id, Op: "create",
				Version: &version, ActorID: &actorID,
			}, now); err != nil {
				return 0, err
			}
			return id, nil
		})
		if err != nil {
			return err
		}
		groupID = id
		return nil
	})
	if err != nil {
		return Group{}, err
	}
	return loadGroup(ctx, s.DB, groupID)
}

// Rename updates a group with an optimistic version check.
func (s *Service) Rename(ctx context.Context, id, baseVersion int64, name string, actorID int64) (Group, error) {
	normalized, err := domain.Text(name, 1, 20)
	if err != nil {
		return Group{}, &auth.ValidationError{Fields: []auth.FieldError{{
			Path: "name", Rule: "length", Message: "分组名需为 1–20 个字符",
		}}}
	}
	if baseVersion <= 0 {
		return Group{}, &auth.ValidationError{Fields: []auth.FieldError{{
			Path: "baseVersion", Rule: "required", Message: "baseVersion 必须大于 0",
		}}}
	}
	now := s.now()
	var updated Group
	err = store.Tx(ctx, s.DB, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx, `UPDATE groups
			SET name = ?, name_key = ?, version = version + 1, updated_at = ?, updated_by = ?
			WHERE id = ? AND version = ?`,
			normalized, strings.ToLower(normalized), now.UnixMilli(), actorID, id, baseVersion,
		)
		if err != nil {
			if strings.Contains(err.Error(), "UNIQUE constraint failed: groups.name_key") {
				return &NameTakenError{Field: "name"}
			}
			return fmt.Errorf("rename group: %w", err)
		}
		rows, err := result.RowsAffected()
		if err != nil {
			return fmt.Errorf("rename rows: %w", err)
		}
		if rows == 0 {
			latest, err := loadGroup(ctx, tx, id)
			if err != nil {
				return err
			}
			return &VersionConflictError{Latest: latest}
		}
		version := baseVersion + 1
		if _, err := store.RecordChangeAt(ctx, tx, store.Change{
			Entity: "group", EntityID: id, Op: "update",
			Version: &version, ActorID: &actorID,
		}, now); err != nil {
			return err
		}
		updated, err = loadGroup(ctx, tx, id)
		return err
	})
	if err != nil {
		return Group{}, err
	}
	return updated, nil
}

// Reorder replaces the complete group order. It does not compare versions.
func (s *Service) Reorder(ctx context.Context, ids []int64, actorID int64) ([]Group, error) {
	if len(ids) == 0 {
		return nil, &auth.ValidationError{Fields: []auth.FieldError{{
			Path: "ids", Rule: "ids_mismatch", Message: "ids 必须包含全部分组",
		}}}
	}
	now := s.now()
	err := store.Tx(ctx, s.DB, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, "SELECT id FROM groups")
		if err != nil {
			return fmt.Errorf("load group ids: %w", err)
		}
		existing := map[int64]bool{}
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				_ = rows.Close()
				return fmt.Errorf("scan group id: %w", err)
			}
			existing[id] = true
		}
		if err := rows.Close(); err != nil {
			return fmt.Errorf("close group ids: %w", err)
		}
		if len(ids) != len(existing) {
			return &auth.ValidationError{Fields: []auth.FieldError{{
				Path: "ids", Rule: "ids_mismatch", Message: "ids 必须包含全部分组",
			}}}
		}
		seen := map[int64]bool{}
		for _, id := range ids {
			if !existing[id] || seen[id] {
				return &auth.ValidationError{Fields: []auth.FieldError{{
					Path: "ids", Rule: "ids_mismatch", Message: "ids 必须包含全部分组",
				}}}
			}
			seen[id] = true
		}
		for index, id := range ids {
			var version int64
			if err := tx.QueryRowContext(ctx, "SELECT version FROM groups WHERE id = ?", id).Scan(&version); err != nil {
				return fmt.Errorf("load group version: %w", err)
			}
			if _, err := tx.ExecContext(ctx, `UPDATE groups
				SET sort_order = ?, version = version + 1, updated_at = ?, updated_by = ?
				WHERE id = ?`, index+1, now.UnixMilli(), actorID, id); err != nil {
				return fmt.Errorf("reorder group: %w", err)
			}
			version++
			if _, err := store.RecordChangeAt(ctx, tx, store.Change{
				Entity: "group", EntityID: id, Op: "update",
				Version: &version, ActorID: &actorID,
			}, now); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.List(ctx)
}

// Delete removes a group. Projects (including trashed) must be moved first.
func (s *Service) Delete(ctx context.Context, id int64, moveTo *int64, actorID int64) error {
	now := s.now()
	return store.Tx(ctx, s.DB, func(tx *sql.Tx) error {
		current, err := loadGroup(ctx, tx, id)
		if err != nil {
			return err
		}
		var groups int
		if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM groups").Scan(&groups); err != nil {
			return fmt.Errorf("count groups: %w", err)
		}
		if groups <= 1 {
			return &RuleViolationError{Rule: "last_group"}
		}
		var projects int
		if err := tx.QueryRowContext(ctx,
			"SELECT count(*) FROM projects WHERE group_id = ?", id,
		).Scan(&projects); err != nil {
			return fmt.Errorf("count group projects: %w", err)
		}
		if projects > 0 {
			if moveTo == nil || *moveTo == 0 {
				return &RuleViolationError{Rule: "group_has_projects", ProjectCount: projects}
			}
			if *moveTo == id {
				return &auth.ValidationError{Fields: []auth.FieldError{{
					Path: "moveTo", Rule: "invalid", Message: "moveTo 不能是当前分组",
				}}}
			}
			if _, err := loadGroup(ctx, tx, *moveTo); err != nil {
				return err
			}
			rows, err := tx.QueryContext(ctx, "SELECT id, version FROM projects WHERE group_id = ?", id)
			if err != nil {
				return fmt.Errorf("load moved projects: %w", err)
			}
			type projectRow struct {
				id      int64
				version int64
			}
			var moved []projectRow
			for rows.Next() {
				var project projectRow
				if err := rows.Scan(&project.id, &project.version); err != nil {
					_ = rows.Close()
					return fmt.Errorf("scan moved project: %w", err)
				}
				moved = append(moved, project)
			}
			if err := rows.Close(); err != nil {
				return fmt.Errorf("close moved projects: %w", err)
			}
			if _, err := tx.ExecContext(ctx, `UPDATE projects
				SET group_id = ?, version = version + 1, updated_at = ?, updated_by = ?
				WHERE group_id = ?`, *moveTo, now.UnixMilli(), actorID, id); err != nil {
				return fmt.Errorf("move projects: %w", err)
			}
			for _, project := range moved {
				version := project.version + 1
				if _, err := store.RecordChangeAt(ctx, tx, store.Change{
					Entity: "project", EntityID: project.id, Op: "update",
					Version: &version, ActorID: &actorID,
				}, now); err != nil {
					return err
				}
			}
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM groups WHERE id = ?", id); err != nil {
			return fmt.Errorf("delete group: %w", err)
		}
		version := current.Version
		if _, err := store.RecordChangeAt(ctx, tx, store.Change{
			Entity: "group", EntityID: id, Op: "delete",
			Version: &version, ActorID: &actorID,
		}, now); err != nil {
			return err
		}
		return nil
	})
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func loadGroup(ctx context.Context, q rowQuerier, id int64) (Group, error) {
	var group Group
	err := q.QueryRowContext(ctx,
		"SELECT id, name, sort_order, version FROM groups WHERE id = ?", id,
	).Scan(&group.ID, &group.Name, &group.SortOrder, &group.Version)
	if errors.Is(err, sql.ErrNoRows) {
		return Group{}, ErrNotFound
	}
	if err != nil {
		return Group{}, fmt.Errorf("load group: %w", err)
	}
	return group, nil
}
