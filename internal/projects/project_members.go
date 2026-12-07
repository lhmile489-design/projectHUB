package projects

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"

	"projecthub/internal/store"
)

// TrashedError means the project is in the trash; By is the user who moved it.
type TrashedError struct {
	By UserRef
}

func (e *TrashedError) Error() string { return "project is trashed" }

// AddMembers adds enabled users, ignores existing members and keeps project version.
func (s *Service) AddMembers(ctx context.Context, actor Actor, projectID int64, userIDs []int64) ([]MemberRef, error) {
	current, err := s.loadDetail(ctx, s.DB, actor, projectID)
	if err != nil {
		return nil, err
	}
	if !current.Permissions.ManageMembers {
		return nil, ErrForbidden
	}
	unique, err := normalizeUserIDs(userIDs)
	if err != nil {
		return nil, err
	}
	for _, userID := range unique {
		if err := s.ensureEnabledUserAt(ctx, s.DB, userID, "userIds"); err != nil {
			return nil, err
		}
	}
	now := s.now()
	projectRef := projectID
	err = store.Tx(ctx, s.DB, func(tx *sql.Tx) error {
		for _, userID := range unique {
			if containsMember(current.Members, userID) {
				continue
			}
			if err := insertMember(ctx, tx, projectID, userID, actor.ID, now.UnixMilli()); err != nil {
				return err
			}
			if _, err := store.RecordChangeAt(ctx, tx, store.Change{
				Entity: "project_member", EntityID: userID, ProjectID: &projectRef,
				Op: "create", ActorID: &actor.ID,
			}, now); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	updated, err := s.loadDetail(ctx, s.DB, actor, projectID)
	if err != nil {
		return nil, err
	}
	return updated.Members, nil
}

// RemoveMember removes one non-owner member. Tasks keep their assignee.
func (s *Service) RemoveMember(ctx context.Context, actor Actor, projectID, userID int64) error {
	current, err := s.loadDetail(ctx, s.DB, actor, projectID)
	if err != nil {
		return err
	}
	if !current.Permissions.ManageMembers {
		return ErrForbidden
	}
	if userID == current.Owner.ID {
		return &RuleViolationError{Rule: "remove_owner"}
	}
	now := s.now()
	projectRef := projectID
	return store.Tx(ctx, s.DB, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx,
			"DELETE FROM project_members WHERE project_id = ? AND user_id = ?", projectID, userID)
		if err != nil {
			return fmt.Errorf("remove project member: %w", err)
		}
		rows, err := result.RowsAffected()
		if err != nil {
			return fmt.Errorf("member rows: %w", err)
		}
		if rows == 0 {
			return nil
		}
		_, err = store.RecordChangeAt(ctx, tx, store.Change{
			Entity: "project_member", EntityID: userID, ProjectID: &projectRef,
			Op: "delete", ActorID: &actor.ID,
		}, now)
		return err
	})
}

// TransferOwner promotes an enabled project member and keeps the old owner as a member.
func (s *Service) TransferOwner(ctx context.Context, actor Actor, projectID, userID int64) (ProjectDetail, error) {
	current, err := s.loadDetail(ctx, s.DB, actor, projectID)
	if err != nil {
		return ProjectDetail{}, err
	}
	if !current.Permissions.ManageMembers {
		return ProjectDetail{}, ErrForbidden
	}
	if userID == current.Owner.ID {
		return current, nil
	}
	if err := s.ensureEnabledUserAt(ctx, s.DB, userID, "userId"); err != nil {
		return ProjectDetail{}, err
	}
	if !containsMember(current.Members, userID) {
		return ProjectDetail{}, &RuleViolationError{Rule: "owner_not_member"}
	}
	now := s.now()
	version := current.Version + 1
	err = store.Tx(ctx, s.DB, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE projects
			SET owner_id = ?, version = version + 1, updated_at = ?, updated_by = ?
			WHERE id = ?`, userID, now.UnixMilli(), actor.ID, projectID); err != nil {
			return fmt.Errorf("transfer owner: %w", err)
		}
		_, err := store.RecordChangeAt(ctx, tx, store.Change{
			Entity: "project", EntityID: projectID, Op: "update",
			Version: &version, ActorID: &actor.ID,
		}, now)
		return err
	})
	if err != nil {
		return ProjectDetail{}, err
	}
	return s.loadDetail(ctx, s.DB, actor, projectID)
}

// Trash soft-deletes a project; the project disappears from lists and detail returns TrashedError.
func (s *Service) Trash(ctx context.Context, actor Actor, projectID int64) error {
	current, err := s.loadDetail(ctx, s.DB, actor, projectID)
	if err != nil {
		return err
	}
	if !current.Permissions.TrashProject {
		return ErrForbidden
	}
	now := s.now()
	version := current.Version + 1
	return store.Tx(ctx, s.DB, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx, `UPDATE projects
			SET trashed_at = ?, trashed_by = ?, version = version + 1, updated_at = ?, updated_by = ?
			WHERE id = ? AND trashed_at IS NULL`,
			now.UnixMilli(), actor.ID, now.UnixMilli(), actor.ID, projectID)
		if err != nil {
			return fmt.Errorf("trash project: %w", err)
		}
		rows, err := result.RowsAffected()
		if err != nil {
			return fmt.Errorf("trash rows: %w", err)
		}
		if rows == 0 {
			return ErrNotFound
		}
		_, err = store.RecordChangeAt(ctx, tx, store.Change{
			Entity: "project", EntityID: projectID, Op: "trash",
			Version: &version, ActorID: &actor.ID,
		}, now)
		return err
	})
}

func normalizeUserIDs(userIDs []int64) ([]int64, error) {
	if len(userIDs) < 1 || len(userIDs) > 20 {
		return nil, validation("userIds", "count", "一次需添加 1–20 名成员")
	}
	seen := map[int64]bool{}
	result := make([]int64, 0, len(userIDs))
	for _, id := range userIDs {
		if id <= 0 {
			return nil, validation("userIds", "not_found", "成员不存在")
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		result = append(result, id)
	}
	sort.Slice(result, func(i, j int) bool { return result[i] < result[j] })
	return result, nil
}

func (s *Service) ensureEnabledUserAt(ctx context.Context, q queryer, userID int64, path string) error {
	var disabled sql.NullInt64
	err := q.QueryRowContext(ctx, "SELECT disabled_at FROM users WHERE id = ?", userID).Scan(&disabled)
	if errors.Is(err, sql.ErrNoRows) {
		return validation(path, "not_found", "成员不存在")
	}
	if err != nil {
		return fmt.Errorf("check user: %w", err)
	}
	if disabled.Valid {
		return validation(path, "user_disabled", "成员已停用")
	}
	return nil
}
