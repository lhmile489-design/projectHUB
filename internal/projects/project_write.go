package projects

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"projecthub/internal/auth"
	"projecthub/internal/domain"
	"projecthub/internal/logs"
	"projecthub/internal/projectaccess"
	"projecthub/internal/store"
	"projecthub/internal/tasks"
)

// Actor is the shared project access actor.
type Actor = projectaccess.Actor

// MemberRef is one project member with owner marker.
type MemberRef struct {
	User    UserRef `json:"user"`
	IsOwner bool    `json:"isOwner"`
}

// ProjectDetail is PRJ-04; logs remain empty until M3-02.
type ProjectDetail struct {
	ProjectSummary
	Description *string                   `json:"description"`
	Link        *string                   `json:"link"`
	Members     []MemberRef               `json:"members"`
	Tasks       []tasks.Task              `json:"tasks"`
	Logs        logs.Page                 `json:"logs"`
	Role        string                    `json:"role"`
	Permissions domain.ProjectPermissions `json:"permissions"`
	CreatedAt   string                    `json:"createdAt"`
	CreatedBy   UserRef                   `json:"createdBy"`
	UpdatedBy   UserRef                   `json:"updatedBy"`
}

// CreateInput is the PRJ-03 request after defaults are applied by the caller.
type CreateInput struct {
	RequestID   string
	Name        string
	GroupID     int64
	Status      string
	OwnerID     int64
	StartDate   *string
	DueDate     *string
	Progress    int
	Description *string
	Link        *string
	Tags        []string
}

// OptionalString distinguishes an absent JSON field from an explicit null.
type OptionalString struct {
	Set   bool
	Value *string
}

// UnmarshalJSON implements the optional-field semantics.
func (o *OptionalString) UnmarshalJSON(data []byte) error {
	o.Set = true
	if string(data) == "null" {
		o.Value = nil
		return nil
	}
	var value string
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	o.Value = &value
	return nil
}

// PatchInput contains only fields supplied by the client.
type PatchInput struct {
	BaseVersion      int64
	Name             *string
	GroupID          *int64
	Status           *string
	OwnerID          *int64
	StartDate        OptionalString
	DueDate          OptionalString
	Progress         *int
	Description      *string
	Link             *string
	Tags             *[]string
	ConfirmOpenTasks bool
}

// NameTakenError means another active project has the same name.
type NameTakenError struct{ Field string }

func (e *NameTakenError) Error() string { return "name is taken" }

// NeedsConfirmError asks the client to confirm completing a project with open tasks.
type NeedsConfirmError struct{ OpenTaskCount int }

func (e *NeedsConfirmError) Error() string { return "project has open tasks" }

// RuleViolationError carries a project rule identifier.
type RuleViolationError struct{ Rule string }

func (e *RuleViolationError) Error() string { return "rule violation: " + e.Rule }

// VersionConflictError carries the latest project.
type VersionConflictError struct{ Latest ProjectDetail }

func (e *VersionConflictError) Error() string { return "project version conflict" }

// ErrForbidden means the actor may not perform the write.
var ErrForbidden = errors.New("forbidden")

// ErrNotFound means the project does not exist or is trashed.
var ErrNotFound = errors.New("project not found")

// GetDetail loads one project with role and permissions.
func (s *Service) GetDetail(ctx context.Context, actor Actor, id int64) (ProjectDetail, error) {
	return s.loadDetail(ctx, s.DB, actor, id)
}

// Create inserts a project and its owner/creator memberships.
func (s *Service) Create(ctx context.Context, actor Actor, input CreateInput) (ProjectDetail, error) {
	now := s.now()
	today := domain.TodayIn(now, time.Local)
	if input.Status == "" {
		input.Status = domain.ProjectStatusActive
	}
	if input.OwnerID == 0 {
		input.OwnerID = actor.ID
	}
	if input.StartDate == nil {
		value := today
		input.StartDate = &value
	}
	if input.DueDate == nil {
		value, err := domain.AddDays(today, 14)
		if err != nil {
			return ProjectDetail{}, err
		}
		input.DueDate = &value
	}
	if input.Tags == nil {
		input.Tags = []string{}
	}
	if err := validateCreate(input); err != nil {
		return ProjectDetail{}, err
	}
	input.Name = strings.TrimSpace(input.Name)
	if input.Description != nil {
		input.Description, _ = optionalText(*input.Description, 4000)
	}
	if input.Link != nil {
		input.Link, _ = optionalLink(*input.Link)
	}
	input.Tags, _ = normalizeTags(input.Tags)
	if !auth.IsUUID(input.RequestID) {
		return ProjectDetail{}, validation("requestId", "format", "requestId 必须是 UUID")
	}
	if err := s.ensureGroup(ctx, s.DB, input.GroupID); err != nil {
		return ProjectDetail{}, err
	}
	if err := s.ensureEnabledUser(ctx, s.DB, input.OwnerID); err != nil {
		return ProjectDetail{}, err
	}
	if input.Status == domain.ProjectStatusDone {
		input.Progress = 100
	}
	nameKey := strings.ToLower(input.Name)
	var projectID int64
	err := store.Tx(ctx, s.DB, func(tx *sql.Tx) error {
		id, _, err := store.WithIdempotencyAt(ctx, tx, store.IdemKey{
			RequestID: input.RequestID, UserID: actor.ID, Entity: "project",
		}, now, func() (int64, error) {
			var existing int
			if err := tx.QueryRowContext(ctx,
				"SELECT count(*) FROM projects WHERE name_key = ? AND trashed_at IS NULL", nameKey,
			).Scan(&existing); err != nil {
				return 0, fmt.Errorf("check project name: %w", err)
			}
			if existing > 0 {
				return 0, &NameTakenError{Field: "name"}
			}
			at := now.UnixMilli()
			result, err := tx.ExecContext(ctx, `INSERT INTO projects
				(group_id, owner_id, name, name_key, status, progress, start_date, due_date,
				 description, link, tags, created_at, created_by, updated_at, updated_by, version)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1)`,
				input.GroupID, input.OwnerID, input.Name, nameKey, input.Status, input.Progress,
				nullableString(input.StartDate), nullableString(input.DueDate),
				nullableString(input.Description), nullableString(input.Link), tagsJSON(input.Tags),
				at, actor.ID, at, actor.ID,
			)
			if err != nil {
				if strings.Contains(err.Error(), "UNIQUE constraint failed: projects.name_key") {
					return 0, &NameTakenError{Field: "name"}
				}
				return 0, fmt.Errorf("insert project: %w", err)
			}
			id, err := result.LastInsertId()
			if err != nil {
				return 0, fmt.Errorf("project id: %w", err)
			}
			if err := insertMember(ctx, tx, id, input.OwnerID, actor.ID, at); err != nil {
				return 0, err
			}
			if input.OwnerID != actor.ID {
				if err := insertMember(ctx, tx, id, actor.ID, actor.ID, at); err != nil {
					return 0, err
				}
			}
			version := int64(1)
			if _, err := store.RecordChangeAt(ctx, tx, store.Change{
				Entity: "project", EntityID: id, Op: "create",
				Version: &version, ActorID: &actor.ID,
			}, now); err != nil {
				return 0, err
			}
			return id, nil
		})
		if err != nil {
			return err
		}
		projectID = id
		return nil
	})
	if err != nil {
		return ProjectDetail{}, err
	}
	return s.loadDetail(ctx, s.DB, actor, projectID)
}

// Update applies only the supplied fields with optimistic version checking.
func (s *Service) Update(ctx context.Context, actor Actor, id int64, input PatchInput) (ProjectDetail, error) {
	current, err := s.loadDetail(ctx, s.DB, actor, id)
	if err != nil {
		return ProjectDetail{}, err
	}
	if !current.Permissions.EditProject {
		return ProjectDetail{}, ErrForbidden
	}
	if input.BaseVersion <= 0 {
		return ProjectDetail{}, validation("baseVersion", "required", "baseVersion 必须大于 0")
	}
	next := current
	next.Description = current.Description
	next.Link = current.Link
	if input.Name != nil {
		value, err := domain.Text(*input.Name, 1, 100)
		if err != nil {
			return ProjectDetail{}, validation("name", "length", "项目名需为 1–100 个字符")
		}
		next.Name = value
	}
	if input.GroupID != nil {
		if err := s.ensureGroup(ctx, s.DB, *input.GroupID); err != nil {
			return ProjectDetail{}, err
		}
		next.GroupID = *input.GroupID
	}
	if input.Status != nil {
		if !isProjectStatus(*input.Status) {
			return ProjectDetail{}, validation("status", "enum", "项目状态不合法")
		}
		next.Status = *input.Status
	}
	if input.OwnerID != nil {
		if err := s.ensureEnabledUser(ctx, s.DB, *input.OwnerID); err != nil {
			return ProjectDetail{}, err
		}
		if !containsMember(current.Members, *input.OwnerID) {
			return ProjectDetail{}, &RuleViolationError{Rule: "owner_not_member"}
		}
		next.Owner.ID = *input.OwnerID
		for _, member := range current.Members {
			if member.User.ID == *input.OwnerID {
				next.Owner.DisplayName = member.User.DisplayName
				next.Owner.Disabled = member.User.Disabled
			}
		}
	}
	if input.StartDate.Set {
		next.StartDate = input.StartDate.Value
	}
	if input.DueDate.Set {
		next.DueDate = input.DueDate.Value
	}
	if err := validateDates(next.StartDate, next.DueDate); err != nil {
		return ProjectDetail{}, err
	}
	if input.Progress != nil {
		if *input.Progress < 0 || *input.Progress > 100 {
			return ProjectDetail{}, validation("progress", "range", "进度需为 0–100")
		}
		next.Progress = *input.Progress
	}
	if input.Description != nil {
		value, err := optionalText(*input.Description, 4000)
		if err != nil {
			return ProjectDetail{}, validation("description", "length", "说明不能超过 4000 个字符")
		}
		next.Description = value
	}
	if input.Link != nil {
		value, err := optionalLink(*input.Link)
		if err != nil {
			return ProjectDetail{}, validation("link", "format", "链接只允许 http:// 或 https://")
		}
		next.Link = value
	}
	if input.Tags != nil {
		tags, fieldErr := normalizeTags(*input.Tags)
		if fieldErr != nil {
			return ProjectDetail{}, &auth.ValidationError{Fields: []auth.FieldError{*fieldErr}}
		}
		next.Tags = tags
	}
	if next.Status == domain.ProjectStatusDone && current.Status != domain.ProjectStatusDone {
		var open int
		if err := s.DB.QueryRowContext(ctx,
			"SELECT count(*) FROM tasks WHERE project_id = ? AND status <> 'done'", id,
		).Scan(&open); err != nil {
			return ProjectDetail{}, fmt.Errorf("count open tasks: %w", err)
		}
		if open > 0 && !input.ConfirmOpenTasks {
			return ProjectDetail{}, &NeedsConfirmError{OpenTaskCount: open}
		}
		next.Progress = 100
	}
	if current.Status == domain.ProjectStatusDone && next.Status != domain.ProjectStatusDone && input.Progress == nil {
		next.Progress = 100
	}
	nameKey := strings.ToLower(next.Name)
	now := s.now()
	err = store.Tx(ctx, s.DB, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx, `UPDATE projects SET
			group_id = ?, owner_id = ?, name = ?, name_key = ?, status = ?, progress = ?,
			start_date = ?, due_date = ?, description = ?, link = ?, tags = ?,
			version = version + 1, updated_at = ?, updated_by = ?
			WHERE id = ? AND version = ?`,
			next.GroupID, next.Owner.ID, next.Name, nameKey, next.Status, next.Progress,
			nullableString(next.StartDate), nullableString(next.DueDate),
			nullableString(next.Description), nullableString(next.Link), tagsJSON(next.Tags),
			now.UnixMilli(), actor.ID, id, input.BaseVersion,
		)
		if err != nil {
			if strings.Contains(err.Error(), "UNIQUE constraint failed: projects.name_key") {
				return &NameTakenError{Field: "name"}
			}
			return fmt.Errorf("update project: %w", err)
		}
		rows, err := result.RowsAffected()
		if err != nil {
			return fmt.Errorf("project rows: %w", err)
		}
		if rows == 0 {
			latest, err := s.loadDetail(ctx, tx, actor, id)
			if err != nil {
				return err
			}
			return &VersionConflictError{Latest: latest}
		}
		version := input.BaseVersion + 1
		if _, err := store.RecordChangeAt(ctx, tx, store.Change{
			Entity: "project", EntityID: id, Op: "update",
			Version: &version, ActorID: &actor.ID,
		}, now); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return ProjectDetail{}, err
	}
	return s.loadDetail(ctx, s.DB, actor, id)
}

// QuickStatus updates only status, without comparing versions.
func (s *Service) QuickStatus(ctx context.Context, actor Actor, id int64, status string, confirm bool) (ProjectSummary, error) {
	current, err := s.loadDetail(ctx, s.DB, actor, id)
	if err != nil {
		return ProjectSummary{}, err
	}
	if !current.Permissions.EditProject {
		return ProjectSummary{}, ErrForbidden
	}
	if !isProjectStatus(status) {
		return ProjectSummary{}, validation("status", "enum", "项目状态不合法")
	}
	if status == domain.ProjectStatusDone && current.Status != domain.ProjectStatusDone {
		var open int
		if err := s.DB.QueryRowContext(ctx,
			"SELECT count(*) FROM tasks WHERE project_id = ? AND status <> 'done'", id,
		).Scan(&open); err != nil {
			return ProjectSummary{}, fmt.Errorf("count open tasks: %w", err)
		}
		if open > 0 && !confirm {
			return ProjectSummary{}, &NeedsConfirmError{OpenTaskCount: open}
		}
	}
	now := s.now()
	err = store.Tx(ctx, s.DB, func(tx *sql.Tx) error {
		progress := current.Progress
		if status == domain.ProjectStatusDone {
			progress = 100
		}
		if _, err := tx.ExecContext(ctx, `UPDATE projects
			SET status = ?, progress = ?, version = version + 1, updated_at = ?, updated_by = ?
			WHERE id = ?`, status, progress, now.UnixMilli(), actor.ID, id); err != nil {
			return fmt.Errorf("quick status: %w", err)
		}
		version := current.Version + 1
		if _, err := store.RecordChangeAt(ctx, tx, store.Change{
			Entity: "project", EntityID: id, Op: "update",
			Version: &version, ActorID: &actor.ID,
		}, now); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return ProjectSummary{}, err
	}
	updated, err := s.loadDetail(ctx, s.DB, actor, id)
	if err != nil {
		return ProjectSummary{}, err
	}
	return updated.ProjectSummary, nil
}

func (s *Service) loadDetail(ctx context.Context, q queryer, actor Actor, id int64) (ProjectDetail, error) {
	var (
		detail      ProjectDetail
		start       sql.NullString
		due         sql.NullString
		description sql.NullString
		link        sql.NullString
		tagsJSON    string
		updatedAt   int64
		createdAt   int64
		ownerOff    sql.NullInt64
		createdOff  sql.NullInt64
		updatedOff  sql.NullInt64
	)
	err := q.QueryRowContext(ctx, `SELECT p.id, p.name, p.group_id, p.status, p.progress,
			p.start_date, p.due_date, p.description, p.link, p.tags, p.updated_at, p.version,
			p.created_at, u.id, u.display_name, u.disabled_at,
			cu.id, cu.display_name, cu.disabled_at,
			uu.id, uu.display_name, uu.disabled_at
		FROM projects p
		JOIN users u ON u.id = p.owner_id
		JOIN users cu ON cu.id = p.created_by
		JOIN users uu ON uu.id = p.updated_by
		WHERE p.id = ? AND p.trashed_at IS NULL`, id,
	).Scan(
		&detail.ID, &detail.Name, &detail.GroupID, &detail.Status, &detail.Progress,
		&start, &due, &description, &link, &tagsJSON, &updatedAt, &detail.Version,
		&createdAt, &detail.Owner.ID, &detail.Owner.DisplayName, &ownerOff,
		&detail.CreatedBy.ID, &detail.CreatedBy.DisplayName, &createdOff,
		&detail.UpdatedBy.ID, &detail.UpdatedBy.DisplayName, &updatedOff,
	)
	if errors.Is(err, sql.ErrNoRows) {
		var (
			by         UserRef
			trashedAt  sql.NullInt64
			disabledAt sql.NullInt64
		)
		err := q.QueryRowContext(ctx, `SELECT u.id, u.display_name, u.disabled_at, p.trashed_at
			FROM projects p JOIN users u ON u.id = p.trashed_by
			WHERE p.id = ? AND p.trashed_at IS NOT NULL`, id,
		).Scan(&by.ID, &by.DisplayName, &disabledAt, &trashedAt)
		if err == nil && trashedAt.Valid {
			by.Disabled = disabledAt.Valid
			return ProjectDetail{}, &TrashedError{By: by}
		}
		return ProjectDetail{}, ErrNotFound
	}
	if err != nil {
		return ProjectDetail{}, fmt.Errorf("load project: %w", err)
	}
	detail.Owner.Disabled = ownerOff.Valid
	detail.CreatedBy.Disabled = createdOff.Valid
	detail.UpdatedBy.Disabled = updatedOff.Valid
	if start.Valid {
		value := start.String
		detail.StartDate = &value
	}
	if due.Valid {
		value := due.String
		detail.DueDate = &value
	}
	if description.Valid {
		value := description.String
		detail.Description = &value
	}
	if link.Valid {
		value := link.String
		detail.Link = &value
	}
	if err := json.Unmarshal([]byte(tagsJSON), &detail.Tags); err != nil {
		return ProjectDetail{}, fmt.Errorf("decode project tags: %w", err)
	}
	if detail.Tags == nil {
		detail.Tags = []string{}
	}
	detail.UpdatedAt = time.UnixMilli(updatedAt).In(time.Local).Format(time.RFC3339)
	detail.CreatedAt = time.UnixMilli(createdAt).In(time.Local).Format(time.RFC3339)
	today := domain.TodayIn(s.now(), time.Local)
	detail.Risk = domain.CalculateRisk(detail.Status, detail.StartDate, detail.DueDate, detail.Progress, today)
	detail.MemberIDs = []int64{}
	detail.Members = []MemberRef{}
	rows, err := q.QueryContext(ctx, `SELECT u.id, u.display_name, u.disabled_at
		FROM project_members pm JOIN users u ON u.id = pm.user_id
		WHERE pm.project_id = ? ORDER BY pm.added_at ASC, u.id ASC`, id)
	if err != nil {
		return ProjectDetail{}, fmt.Errorf("load project members: %w", err)
	}
	for rows.Next() {
		var (
			member     MemberRef
			disabledAt sql.NullInt64
		)
		if err := rows.Scan(&member.User.ID, &member.User.DisplayName, &disabledAt); err != nil {
			_ = rows.Close()
			return ProjectDetail{}, fmt.Errorf("scan project member: %w", err)
		}
		member.User.Disabled = disabledAt.Valid
		member.IsOwner = member.User.ID == detail.Owner.ID
		detail.MemberIDs = append(detail.MemberIDs, member.User.ID)
		detail.Members = append(detail.Members, member)
	}
	if err := rows.Close(); err != nil {
		return ProjectDetail{}, fmt.Errorf("close project members: %w", err)
	}
	sort.SliceStable(detail.Members, func(i, j int) bool {
		if detail.Members[i].IsOwner != detail.Members[j].IsOwner {
			return detail.Members[i].IsOwner
		}
		return detail.Members[i].User.ID < detail.Members[j].User.ID
	})
	detail.MemberIDs = detail.MemberIDs[:0]
	for _, member := range detail.Members {
		detail.MemberIDs = append(detail.MemberIDs, member.User.ID)
	}
	if err := q.QueryRowContext(ctx,
		"SELECT count(*) FROM tasks WHERE project_id = ? AND status <> 'done'", id,
	).Scan(&detail.OpenTaskCount); err != nil {
		return ProjectDetail{}, fmt.Errorf("count project tasks: %w", err)
	}
	taskList, err := tasks.New(s.DB).ListForProject(ctx, id)
	if err != nil {
		return ProjectDetail{}, fmt.Errorf("load project tasks: %w", err)
	}
	detail.Tasks = taskList
	logPage, err := logs.New(s.DB).List(ctx, actor, id, "", 50)
	if err != nil {
		return ProjectDetail{}, fmt.Errorf("load project logs: %w", err)
	}
	detail.Logs = logPage
	detail.Role = projectaccess.Role(actor, detail.Owner.ID, detail.MemberIDs)
	detail.Permissions = domain.ProjectPermissionsFor(detail.Role)
	return detail, nil
}

type queryer interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

func validateCreate(input CreateInput) error {
	name, err := domain.Text(input.Name, 1, 100)
	if err != nil {
		return validation("name", "length", "项目名需为 1–100 个字符")
	}
	input.Name = name
	if !isProjectStatus(input.Status) {
		return validation("status", "enum", "项目状态不合法")
	}
	if input.Progress < 0 || input.Progress > 100 {
		return validation("progress", "range", "进度需为 0–100")
	}
	if err := validateDates(input.StartDate, input.DueDate); err != nil {
		return err
	}
	if input.Description != nil {
		if _, err := optionalText(*input.Description, 4000); err != nil {
			return validation("description", "length", "说明不能超过 4000 个字符")
		}
	}
	if input.Link != nil {
		if _, err := optionalLink(*input.Link); err != nil {
			return validation("link", "format", "链接只允许 http:// 或 https://")
		}
	}
	if _, fieldErr := normalizeTags(input.Tags); fieldErr != nil {
		return &auth.ValidationError{Fields: []auth.FieldError{*fieldErr}}
	}
	return nil
}

func validateDates(start, due *string) error {
	if start != nil && !domain.IsCalendarDate(*start) {
		return validation("startDate", "format", "开始日期不合法")
	}
	if due != nil && !domain.IsCalendarDate(*due) {
		return validation("dueDate", "format", "截止日期不合法")
	}
	if start != nil && due != nil && *due < *start {
		return validation("dueDate", "before_start", "截止日期不能早于开始日期")
	}
	return nil
}

func normalizeTags(values []string) ([]string, *auth.FieldError) {
	seen := map[string]bool{}
	result := []string{}
	for _, raw := range values {
		value := strings.TrimSpace(raw)
		if value == "" {
			continue
		}
		if n := len([]rune(value)); n < 1 || n > 20 {
			return nil, &auth.FieldError{Path: "tags", Rule: "length", Message: "每个标签需为 1–20 个字符"}
		}
		key := strings.ToLower(value)
		if seen[key] {
			continue
		}
		seen[key] = true
		result = append(result, value)
	}
	if len(result) > 20 {
		return nil, &auth.FieldError{Path: "tags", Rule: "count", Message: "标签最多 20 个"}
	}
	return result, nil
}

func optionalText(value string, max int) (*string, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return nil, nil
	}
	if n := len([]rune(trimmed)); n > max {
		return nil, fmt.Errorf("too long")
	}
	return &trimmed, nil
}

func optionalLink(value string) (*string, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return nil, nil
	}
	if err := domain.HTTPURL(trimmed, 500); err != nil {
		return nil, err
	}
	return &trimmed, nil
}

func nullableString(value *string) any {
	if value == nil {
		return nil
	}
	return *value
}

func tagsJSON(tags []string) string {
	if tags == nil {
		tags = []string{}
	}
	encoded, _ := json.Marshal(tags)
	return string(encoded)
}

func insertMember(ctx context.Context, tx *sql.Tx, projectID, userID, actorID, at int64) error {
	if _, err := tx.ExecContext(ctx,
		"INSERT OR IGNORE INTO project_members (project_id, user_id, added_at, added_by) VALUES (?, ?, ?, ?)",
		projectID, userID, at, actorID,
	); err != nil {
		return fmt.Errorf("insert project member: %w", err)
	}
	return nil
}

func (s *Service) ensureGroup(ctx context.Context, q queryer, groupID int64) error {
	var count int
	if err := q.QueryRowContext(ctx, "SELECT count(*) FROM groups WHERE id = ?", groupID).Scan(&count); err != nil {
		return fmt.Errorf("check group: %w", err)
	}
	if count == 0 {
		return validation("groupId", "not_found", "分组不存在")
	}
	return nil
}

func (s *Service) ensureEnabledUser(ctx context.Context, q queryer, userID int64) error {
	var disabled sql.NullInt64
	err := q.QueryRowContext(ctx, "SELECT disabled_at FROM users WHERE id = ?", userID).Scan(&disabled)
	if errors.Is(err, sql.ErrNoRows) {
		return validation("ownerId", "not_found", "负责人不存在")
	}
	if err != nil {
		return fmt.Errorf("check owner: %w", err)
	}
	if disabled.Valid {
		return validation("ownerId", "user_disabled", "负责人已停用")
	}
	return nil
}

func validation(path, rule, message string) error {
	return &auth.ValidationError{Fields: []auth.FieldError{{Path: path, Rule: rule, Message: message}}}
}

func isProjectStatus(value string) bool {
	switch value {
	case domain.ProjectStatusActive, domain.ProjectStatusPending, domain.ProjectStatusBlocked,
		domain.ProjectStatusPaused, domain.ProjectStatusDone:
		return true
	default:
		return false
	}
}

func containsMember(members []MemberRef, userID int64) bool {
	for _, member := range members {
		if member.User.ID == userID {
			return true
		}
	}
	return false
}
