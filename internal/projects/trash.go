package projects

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"projecthub/internal/domain"
	"projecthub/internal/store"
)

// TrashGroup is the group reference in a trash item.
type TrashGroup struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// TrashItem is one TRS-01 row.
type TrashItem struct {
	ID         int64      `json:"id"`
	Name       string     `json:"name"`
	Group      TrashGroup `json:"group"`
	Owner      UserRef    `json:"owner"`
	TrashedBy  UserRef    `json:"trashedBy"`
	TrashedAt  string     `json:"trashedAt"`
	PurgeOn    string     `json:"purgeOn"`
	DaysLeft   int        `json:"daysLeft"`
	CanRestore bool       `json:"canRestore"`
	CanPurge   bool       `json:"canPurge"`
}

// TrashListResult is the TRS-01 response.
type TrashListResult struct {
	Items []TrashItem `json:"items"`
}

// ListTrash returns all trashed projects visible to any signed-in user.
func (s *Service) ListTrash(ctx context.Context, actor Actor) (TrashListResult, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT p.id, p.name, g.id, g.name,
			u.id, u.display_name, u.disabled_at,
			tu.id, tu.display_name, tu.disabled_at, p.trashed_at
		FROM projects p
		JOIN groups g ON g.id = p.group_id
		JOIN users u ON u.id = p.owner_id
		JOIN users tu ON tu.id = p.trashed_by
		WHERE p.trashed_at IS NOT NULL
		ORDER BY p.trashed_at DESC, p.id DESC`)
	if err != nil {
		return TrashListResult{}, fmt.Errorf("list trash: %w", err)
	}
	defer func() { _ = rows.Close() }()
	today := domain.TodayIn(s.now(), time.Local)
	items := []TrashItem{}
	for rows.Next() {
		var (
			item       TrashItem
			ownerOff   sql.NullInt64
			trashedOff sql.NullInt64
			trashedAt  int64
		)
		if err := rows.Scan(
			&item.ID, &item.Name, &item.Group.ID, &item.Group.Name,
			&item.Owner.ID, &item.Owner.DisplayName, &ownerOff,
			&item.TrashedBy.ID, &item.TrashedBy.DisplayName, &trashedOff, &trashedAt,
		); err != nil {
			return TrashListResult{}, fmt.Errorf("scan trash: %w", err)
		}
		item.Owner.Disabled = ownerOff.Valid
		item.TrashedBy.Disabled = trashedOff.Valid
		item.TrashedAt = time.UnixMilli(trashedAt).In(time.Local).Format(time.RFC3339)
		trashedDay := domain.TodayIn(time.UnixMilli(trashedAt), time.Local)
		purgeOn, err := domain.AddDays(trashedDay, 30)
		if err != nil {
			return TrashListResult{}, fmt.Errorf("trash purge date: %w", err)
		}
		item.PurgeOn = purgeOn
		daysLeft, err := domain.DiffDays(today, purgeOn)
		if err != nil {
			return TrashListResult{}, fmt.Errorf("trash days left: %w", err)
		}
		if daysLeft < 0 {
			daysLeft = 0
		}
		item.DaysLeft = daysLeft
		item.CanRestore = actor.Admin || actor.ID == item.Owner.ID
		item.CanPurge = actor.Admin
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return TrashListResult{}, fmt.Errorf("iterate trash: %w", err)
	}
	return TrashListResult{Items: items}, nil
}

// Restore brings one trashed project back, optionally renaming it.
func (s *Service) Restore(ctx context.Context, actor Actor, projectID int64, newName *string) (ProjectDetail, error) {
	var (
		name      string
		ownerID   int64
		trashedAt sql.NullInt64
	)
	err := s.DB.QueryRowContext(ctx,
		"SELECT name, owner_id, trashed_at FROM projects WHERE id = ?", projectID,
	).Scan(&name, &ownerID, &trashedAt)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !trashedAt.Valid) {
		return ProjectDetail{}, ErrNotFound
	}
	if err != nil {
		return ProjectDetail{}, fmt.Errorf("load trashed project: %w", err)
	}
	if !actor.Admin && actor.ID != ownerID {
		return ProjectDetail{}, ErrForbidden
	}
	if newName != nil {
		name, err = domain.Text(*newName, 1, 100)
		if err != nil {
			return ProjectDetail{}, validation("newName", "length", "项目名需为 1–100 个字符")
		}
	}
	name = strings.TrimSpace(name)
	nameKey := strings.ToLower(name)
	now := s.now()
	err = store.Tx(ctx, s.DB, func(tx *sql.Tx) error {
		var existing int
		if err := tx.QueryRowContext(ctx,
			"SELECT count(*) FROM projects WHERE name_key = ? AND trashed_at IS NULL", nameKey,
		).Scan(&existing); err != nil {
			return fmt.Errorf("check restore name: %w", err)
		}
		if existing > 0 {
			return &NameTakenError{Field: "name"}
		}
		result, err := tx.ExecContext(ctx, `UPDATE projects
			SET name = ?, name_key = ?, trashed_at = NULL, trashed_by = NULL,
				version = version + 1, updated_at = ?, updated_by = ?
			WHERE id = ? AND trashed_at IS NOT NULL`,
			name, nameKey, now.UnixMilli(), actor.ID, projectID)
		if err != nil {
			if strings.Contains(err.Error(), "UNIQUE constraint failed: projects.name_key") {
				return &NameTakenError{Field: "name"}
			}
			return fmt.Errorf("restore project: %w", err)
		}
		rows, err := result.RowsAffected()
		if err != nil {
			return fmt.Errorf("restore rows: %w", err)
		}
		if rows == 0 {
			return ErrNotFound
		}
		version := s.projectVersion(ctx, tx, projectID)
		_, err = store.RecordChangeAt(ctx, tx, store.Change{
			Entity: "project", EntityID: projectID, Op: "restore",
			Version: &version, ActorID: &actor.ID,
		}, now)
		return err
	})
	if err != nil {
		return ProjectDetail{}, err
	}
	return s.loadDetail(ctx, s.DB, actor, projectID)
}

func (s *Service) projectVersion(ctx context.Context, tx *sql.Tx, projectID int64) int64 {
	var version int64
	_ = tx.QueryRowContext(ctx, "SELECT version FROM projects WHERE id = ?", projectID).Scan(&version)
	return version
}

// Purge permanently deletes one trashed project.
func (s *Service) Purge(ctx context.Context, actor Actor, projectID int64) error {
	if !actor.Admin {
		return ErrForbidden
	}
	var trashedAt sql.NullInt64
	err := s.DB.QueryRowContext(ctx, "SELECT trashed_at FROM projects WHERE id = ?", projectID).Scan(&trashedAt)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !trashedAt.Valid) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("load purge project: %w", err)
	}
	return s.purgeProject(ctx, actor.ID, projectID, s.now())
}

func (s *Service) purgeProject(ctx context.Context, actorID int64, projectID int64, now time.Time) error {
	return store.Tx(ctx, s.DB, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx, "DELETE FROM projects WHERE id = ? AND trashed_at IS NOT NULL", projectID)
		if err != nil {
			return fmt.Errorf("purge project: %w", err)
		}
		rows, err := result.RowsAffected()
		if err != nil {
			return fmt.Errorf("purge rows: %w", err)
		}
		if rows == 0 {
			return ErrNotFound
		}
		var actor *int64
		if actorID > 0 {
			actor = &actorID
		}
		_, err = store.RecordChangeAt(ctx, tx, store.Change{
			Entity: "project", EntityID: projectID, Op: "purge", ActorID: actor,
		}, now)
		return err
	})
}

// PurgeExpired permanently deletes projects whose 30-day calendar window has ended.
func (s *Service) PurgeExpired(ctx context.Context, now time.Time) (int, error) {
	today := domain.TodayIn(now, time.Local)
	rows, err := s.DB.QueryContext(ctx,
		"SELECT id, trashed_at FROM projects WHERE trashed_at IS NOT NULL ORDER BY trashed_at ASC, id ASC")
	if err != nil {
		return 0, fmt.Errorf("load expired trash: %w", err)
	}
	type expired struct{ id int64 }
	var targets []expired
	for rows.Next() {
		var (
			id        int64
			trashedAt int64
		)
		if err := rows.Scan(&id, &trashedAt); err != nil {
			_ = rows.Close()
			return 0, fmt.Errorf("scan expired trash: %w", err)
		}
		trashedDay := domain.TodayIn(time.UnixMilli(trashedAt), time.Local)
		purgeOn, err := domain.AddDays(trashedDay, 30)
		if err != nil {
			_ = rows.Close()
			return 0, fmt.Errorf("expired purge date: %w", err)
		}
		if today >= purgeOn {
			targets = append(targets, expired{id: id})
		}
	}
	if err := rows.Close(); err != nil {
		return 0, fmt.Errorf("close expired trash: %w", err)
	}
	if err := rows.Err(); err != nil {
		return 0, fmt.Errorf("iterate expired trash: %w", err)
	}
	purged := 0
	for _, target := range targets {
		if err := s.purgeProject(ctx, 0, target.id, now); err != nil {
			return purged, err
		}
		purged++
	}
	return purged, nil
}
