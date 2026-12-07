// Package projects owns project summaries and project operations.
package projects

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"sort"
	"time"

	"projecthub/internal/domain"
)

// UserRef is the shared member reference shape.
type UserRef struct {
	ID          int64  `json:"id"`
	DisplayName string `json:"displayName"`
	Disabled    bool   `json:"disabled"`
}

// ProjectSummary is the PRJ-01 list item.
type ProjectSummary struct {
	ID            int64       `json:"id"`
	Name          string      `json:"name"`
	GroupID       int64       `json:"groupId"`
	Status        string      `json:"status"`
	Progress      int         `json:"progress"`
	StartDate     *string     `json:"startDate"`
	DueDate       *string     `json:"dueDate"`
	Owner         UserRef     `json:"owner"`
	MemberIDs     []int64     `json:"memberIds"`
	Tags          []string    `json:"tags"`
	OpenTaskCount int         `json:"openTaskCount"`
	Risk          domain.Risk `json:"risk"`
	UpdatedAt     string      `json:"updatedAt"`
	Version       int64       `json:"version"`
}

// ListResult is the PRJ-01 response.
type ListResult struct {
	Today     string           `json:"today"`
	WeekStart string           `json:"weekStart"`
	WeekEnd   string           `json:"weekEnd"`
	Items     []ProjectSummary `json:"items"`
}

// Service owns project reads and writes. Now is injectable for tests.
type Service struct {
	DB  *sql.DB
	Now func() time.Time
}

// New returns a project service using the real clock.
func New(db *sql.DB) *Service {
	return &Service{DB: db, Now: time.Now}
}

// List returns all non-trashed projects with derived risk, sorted by CR01.
func (s *Service) List(ctx context.Context) (ListResult, error) {
	today := domain.TodayIn(s.now(), time.Local)
	weekStart, weekEnd, err := domain.WeekRange(today)
	if err != nil {
		return ListResult{}, fmt.Errorf("week range: %w", err)
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT p.id, p.name, p.group_id, p.status, p.progress,
			p.start_date, p.due_date, p.tags, p.updated_at, p.version,
			u.id, u.display_name, u.disabled_at
		FROM projects p
		JOIN users u ON u.id = p.owner_id
		WHERE p.trashed_at IS NULL`)
	if err != nil {
		return ListResult{}, fmt.Errorf("list projects: %w", err)
	}
	defer func() { _ = rows.Close() }()

	items := []ProjectSummary{}
	for rows.Next() {
		var (
			item      ProjectSummary
			startDate sql.NullString
			dueDate   sql.NullString
			tagsJSON  string
			updatedAt int64
			ownerOff  sql.NullInt64
		)
		if err := rows.Scan(
			&item.ID, &item.Name, &item.GroupID, &item.Status, &item.Progress,
			&startDate, &dueDate, &tagsJSON, &updatedAt, &item.Version,
			&item.Owner.ID, &item.Owner.DisplayName, &ownerOff,
		); err != nil {
			return ListResult{}, fmt.Errorf("scan project: %w", err)
		}
		if startDate.Valid {
			value := startDate.String
			item.StartDate = &value
		}
		if dueDate.Valid {
			value := dueDate.String
			item.DueDate = &value
		}
		item.Owner.Disabled = ownerOff.Valid
		if err := json.Unmarshal([]byte(tagsJSON), &item.Tags); err != nil {
			return ListResult{}, fmt.Errorf("decode project tags: %w", err)
		}
		if item.Tags == nil {
			item.Tags = []string{}
		}
		item.UpdatedAt = time.UnixMilli(updatedAt).In(time.Local).Format(time.RFC3339)
		item.Risk = domain.CalculateRisk(item.Status, item.StartDate, item.DueDate, item.Progress, today)
		item.MemberIDs, err = s.memberIDs(ctx, item.ID)
		if err != nil {
			return ListResult{}, err
		}
		if err := s.DB.QueryRowContext(ctx,
			"SELECT count(*) FROM tasks WHERE project_id = ? AND status <> 'done'", item.ID,
		).Scan(&item.OpenTaskCount); err != nil {
			return ListResult{}, fmt.Errorf("count open tasks: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return ListResult{}, fmt.Errorf("iterate projects: %w", err)
	}
	sort.SliceStable(items, func(i, j int) bool {
		return domain.RiskLess(items[i].Risk, items[i].Name, items[j].Risk, items[j].Name)
	})
	return ListResult{Today: today, WeekStart: weekStart, WeekEnd: weekEnd, Items: items}, nil
}

func (s *Service) memberIDs(ctx context.Context, projectID int64) ([]int64, error) {
	rows, err := s.DB.QueryContext(ctx,
		"SELECT user_id FROM project_members WHERE project_id = ? ORDER BY added_at ASC, user_id ASC", projectID)
	if err != nil {
		return nil, fmt.Errorf("list project members: %w", err)
	}
	defer func() { _ = rows.Close() }()
	ids := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan project member: %w", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate project members: %w", err)
	}
	return ids, nil
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}
