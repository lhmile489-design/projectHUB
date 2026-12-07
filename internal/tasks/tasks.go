// Package tasks owns task creation, editing, quick actions, deletion and lists.
package tasks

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
	"projecthub/internal/projectaccess"
	"projecthub/internal/store"
)

// Actor is the shared access actor.
type Actor = projectaccess.Actor

// UserRef is the API UserRef shape.
type UserRef struct {
	ID          int64  `json:"id"`
	DisplayName string `json:"displayName"`
	Disabled    bool   `json:"disabled"`
}

// Task is the API Task shape.
type Task struct {
	ID                int64    `json:"id"`
	ProjectID         int64    `json:"projectId"`
	Title             string   `json:"title"`
	Description       *string  `json:"description"`
	Assignee          *UserRef `json:"assignee"`
	AssigneeInProject bool     `json:"assigneeInProject"`
	DueDate           *string  `json:"dueDate"`
	Priority          string   `json:"priority"`
	Status            string   `json:"status"`
	CompletedAt       *string  `json:"completedAt"`
	CompletedBy       *UserRef `json:"completedBy"`
	CreatedBy         UserRef  `json:"createdBy"`
	UpdatedBy         UserRef  `json:"updatedBy"`
	CreatedAt         string   `json:"createdAt"`
	UpdatedAt         string   `json:"updatedAt"`
	Version           int64    `json:"version"`

	createdAtMillis int64
	projectName     string
	projectGroupID  int64
}

// OptionalInt64 distinguishes an absent JSON field from an explicit null.
type OptionalInt64 struct {
	Set   bool
	Value *int64
}

// UnmarshalJSON implements the optional-field semantics.
func (o *OptionalInt64) UnmarshalJSON(data []byte) error {
	o.Set = true
	if string(data) == "null" {
		o.Value = nil
		return nil
	}
	var value int64
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	o.Value = &value
	return nil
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

// CreateInput is the TSK-01 request after defaults.
type CreateInput struct {
	Title       string
	Description *string
	AssigneeID  *int64
	DueDate     *string
	Priority    string
	Status      string
}

// PatchInput contains only fields supplied by the client.
type PatchInput struct {
	BaseVersion int64
	Title       *string
	Description OptionalString
	AssigneeID  OptionalInt64
	DueDate     OptionalString
	Priority    *string
	Status      *string
}

// VersionConflictError carries the latest task.
type VersionConflictError struct{ Latest Task }

func (e *VersionConflictError) Error() string { return "task version conflict" }

// ErrForbidden means the actor may not write this task.
var ErrForbidden = errors.New("forbidden")

// ErrNotFound means the task or its project is not available.
var ErrNotFound = errors.New("task not found")

// Service owns task operations. Now is injectable for tests.
type Service struct {
	DB  *sql.DB
	Now func() time.Time
}

// New returns a task service using the real clock.
func New(db *sql.DB) *Service {
	return &Service{DB: db, Now: time.Now}
}

// Create inserts a task idempotently.
func (s *Service) Create(ctx context.Context, actor Actor, projectID int64, input CreateInput, requestID string) (Task, error) {
	access, err := s.access(ctx, actor, projectID)
	if err != nil {
		return Task{}, err
	}
	if !domain.ProjectPermissionsFor(access.Role).WriteTasks {
		return Task{}, ErrForbidden
	}
	if !auth.IsUUID(requestID) {
		return Task{}, validation("requestId", "format", "requestId 必须是 UUID")
	}
	if err := validateCreate(&input); err != nil {
		return Task{}, err
	}
	if err := s.validateAssignee(ctx, access, input.AssigneeID); err != nil {
		return Task{}, err
	}
	if input.Priority == "" {
		input.Priority = domain.PriorityMedium
	}
	if input.Status == "" {
		input.Status = domain.TaskStatusTodo
	}
	now := s.now()
	var taskID int64
	err = store.Tx(ctx, s.DB, func(tx *sql.Tx) error {
		id, _, err := store.WithIdempotencyAt(ctx, tx, store.IdemKey{
			RequestID: requestID, UserID: actor.ID, Entity: "task",
		}, now, func() (int64, error) {
			var completedAt, completedBy any
			if input.Status == domain.TaskStatusDone {
				completedAt = now.UnixMilli()
				completedBy = actor.ID
			}
			result, err := tx.ExecContext(ctx, `INSERT INTO tasks
				(project_id, title, description, assignee_id, due_date, priority, status,
				 completed_at, completed_by, created_at, created_by, updated_at, updated_by, version)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1)`,
				projectID, input.Title, nullableString(input.Description), input.AssigneeID,
				nullableString(input.DueDate), input.Priority, input.Status,
				completedAt, completedBy, now.UnixMilli(), actor.ID, now.UnixMilli(), actor.ID,
			)
			if err != nil {
				return 0, fmt.Errorf("insert task: %w", err)
			}
			id, err := result.LastInsertId()
			if err != nil {
				return 0, fmt.Errorf("task id: %w", err)
			}
			version := int64(1)
			projectRef := projectID
			if _, err := store.RecordChangeAt(ctx, tx, store.Change{
				Entity: "task", EntityID: id, ProjectID: &projectRef, Op: "create",
				Version: &version, ActorID: &actor.ID,
			}, now); err != nil {
				return 0, err
			}
			return id, nil
		})
		if err != nil {
			return err
		}
		taskID = id
		return nil
	})
	if err != nil {
		return Task{}, err
	}
	return s.loadTask(ctx, s.DB, taskID)
}

// Update applies only supplied fields with optimistic version checking.
func (s *Service) Update(ctx context.Context, actor Actor, taskID int64, patch PatchInput) (Task, error) {
	current, err := s.loadTask(ctx, s.DB, taskID)
	if err != nil {
		return Task{}, err
	}
	access, err := s.access(ctx, actor, current.ProjectID)
	if err != nil {
		return Task{}, err
	}
	if !domain.ProjectPermissionsFor(access.Role).WriteTasks {
		return Task{}, ErrForbidden
	}
	if patch.BaseVersion <= 0 {
		return Task{}, validation("baseVersion", "required", "baseVersion 必须大于 0")
	}
	next := current
	if patch.Title != nil {
		title, err := domain.Text(*patch.Title, 1, 200)
		if err != nil {
			return Task{}, validation("title", "length", "任务标题需为 1–200 个字符")
		}
		next.Title = title
	}
	if patch.Description.Set {
		value, err := optionalTextValue(patch.Description.Value, 4000)
		if err != nil {
			return Task{}, validation("description", "length", "描述不能超过 4000 个字符")
		}
		next.Description = value
	}
	if patch.AssigneeID.Set {
		if err := s.validateAssignee(ctx, access, patch.AssigneeID.Value); err != nil {
			return Task{}, err
		}
		next.Assignee = s.userRef(ctx, patch.AssigneeID.Value)
		next.AssigneeInProject = patch.AssigneeID.Value == nil || access.IsMember(*patch.AssigneeID.Value)
	}
	if patch.DueDate.Set {
		value, err := optionalDate(patch.DueDate.Value)
		if err != nil {
			return Task{}, validation("dueDate", "format", "截止日期不合法")
		}
		next.DueDate = value
	}
	if patch.Priority != nil {
		if !isPriority(*patch.Priority) {
			return Task{}, validation("priority", "enum", "优先级不合法")
		}
		next.Priority = *patch.Priority
	}
	if patch.Status != nil {
		if !isStatus(*patch.Status) {
			return Task{}, validation("status", "enum", "任务状态不合法")
		}
		if *patch.Status == domain.TaskStatusDone && current.Status != domain.TaskStatusDone {
			now := s.now().UnixMilli()
			value := time.UnixMilli(now).In(time.Local).Format(time.RFC3339)
			next.CompletedAt = &value
			next.CompletedBy = &UserRef{ID: actor.ID}
			next.CompletedBy = s.userRef(ctx, &actor.ID)
		}
		if *patch.Status != domain.TaskStatusDone {
			next.CompletedAt = nil
			next.CompletedBy = nil
		}
		next.Status = *patch.Status
	}
	return s.writeUpdate(ctx, actor, current, next, patch.BaseVersion, true)
}

// Quick applies a single TSK-03 field without version comparison.
func (s *Service) Quick(ctx context.Context, actor Actor, taskID int64, field string, value any) (Task, error) {
	current, err := s.loadTask(ctx, s.DB, taskID)
	if err != nil {
		return Task{}, err
	}
	access, err := s.access(ctx, actor, current.ProjectID)
	if err != nil {
		return Task{}, err
	}
	if !domain.ProjectPermissionsFor(access.Role).WriteTasks {
		return Task{}, ErrForbidden
	}
	next := current
	switch field {
	case "status":
		status, ok := value.(string)
		if !ok || !isStatus(status) {
			return Task{}, validation("value", "enum", "任务状态不合法")
		}
		if status == domain.TaskStatusDone && current.Status != domain.TaskStatusDone {
			now := s.now().UnixMilli()
			formatted := time.UnixMilli(now).In(time.Local).Format(time.RFC3339)
			next.CompletedAt = &formatted
			next.CompletedBy = s.userRef(ctx, &actor.ID)
		}
		if status != domain.TaskStatusDone {
			next.CompletedAt = nil
			next.CompletedBy = nil
		}
		next.Status = status
	case "assigneeId":
		var id *int64
		switch typed := value.(type) {
		case nil:
			id = nil
		case *int64:
			id = typed
		case int64:
			id = &typed
		case float64:
			converted := int64(typed)
			id = &converted
		default:
			return Task{}, validation("value", "format", "负责人格式不正确")
		}
		if err := s.validateAssignee(ctx, access, id); err != nil {
			return Task{}, err
		}
		next.Assignee = s.userRef(ctx, id)
		next.AssigneeInProject = id == nil || access.IsMember(*id)
	case "dueDate":
		var date *string
		switch typed := value.(type) {
		case nil:
			date = nil
		case string:
			date = &typed
		case *string:
			date = typed
		default:
			return Task{}, validation("value", "format", "截止日期格式不正确")
		}
		parsed, err := optionalDate(date)
		if err != nil {
			return Task{}, validation("value", "format", "截止日期不合法")
		}
		next.DueDate = parsed
	default:
		return Task{}, validation("field", "enum", "快捷字段不合法")
	}
	return s.writeUpdate(ctx, actor, current, next, 0, false)
}

// Delete removes a task according to TSK-04.
func (s *Service) Delete(ctx context.Context, actor Actor, taskID int64) error {
	current, err := s.loadTask(ctx, s.DB, taskID)
	if err != nil {
		return err
	}
	access, err := s.access(ctx, actor, current.ProjectID)
	if err != nil {
		return err
	}
	if !domain.CanDeleteTask(access.Role, current.CreatedBy.ID == actor.ID) {
		return ErrForbidden
	}
	now := s.now()
	projectRef := current.ProjectID
	return store.Tx(ctx, s.DB, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, "DELETE FROM tasks WHERE id = ?", taskID); err != nil {
			return fmt.Errorf("delete task: %w", err)
		}
		_, err := store.RecordChangeAt(ctx, tx, store.Change{
			Entity: "task", EntityID: taskID, ProjectID: &projectRef,
			Op: "delete", ActorID: &actor.ID,
		}, now)
		return err
	})
}

// ListForProject returns all tasks in F07 order.
func (s *Service) ListForProject(ctx context.Context, projectID int64) ([]Task, error) {
	rows, err := s.DB.QueryContext(ctx, taskSelect+`
		WHERE t.project_id = ? AND p.trashed_at IS NULL`, projectID)
	if err != nil {
		return nil, fmt.Errorf("list tasks: %w", err)
	}
	defer func() { _ = rows.Close() }()
	memberIDs, err := s.memberIDs(ctx, projectID)
	if err != nil {
		return nil, err
	}
	tasks := []Task{}
	for rows.Next() {
		task, err := scanTask(rows, memberIDs)
		if err != nil {
			return nil, err
		}
		tasks = append(tasks, task)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate tasks: %w", err)
	}
	sortTasks(tasks)
	return tasks, nil
}

func (s *Service) writeUpdate(ctx context.Context, actor Actor, current, next Task, baseVersion int64, compareVersion bool) (Task, error) {
	now := s.now()
	projectRef := current.ProjectID
	nextVersion := current.Version + 1
	err := store.Tx(ctx, s.DB, func(tx *sql.Tx) error {
		query := `UPDATE tasks SET
			title = ?, description = ?, assignee_id = ?, due_date = ?, priority = ?, status = ?,
			completed_at = ?, completed_by = ?, version = version + 1, updated_at = ?, updated_by = ?
			WHERE id = ?`
		args := []any{
			next.Title, nullableString(next.Description), nullableAssignee(next.Assignee),
			nullableString(next.DueDate), next.Priority, next.Status,
			nullableTime(next.CompletedAt), nullableUserID(next.CompletedBy),
			now.UnixMilli(), actor.ID, current.ID,
		}
		if compareVersion {
			query += " AND version = ?"
			args = append(args, baseVersion)
		}
		result, err := tx.ExecContext(ctx, query, args...)
		if err != nil {
			return fmt.Errorf("update task: %w", err)
		}
		rows, err := result.RowsAffected()
		if err != nil {
			return fmt.Errorf("task rows: %w", err)
		}
		if rows == 0 {
			latest, err := s.loadTask(ctx, tx, current.ID)
			if err != nil {
				return err
			}
			return &VersionConflictError{Latest: latest}
		}
		version := nextVersion
		if _, err := store.RecordChangeAt(ctx, tx, store.Change{
			Entity: "task", EntityID: current.ID, ProjectID: &projectRef, Op: "update",
			Version: &version, ActorID: &actor.ID,
		}, now); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return Task{}, err
	}
	return s.loadTask(ctx, s.DB, current.ID)
}

const taskSelect = `SELECT t.id, t.project_id, t.title, t.description,
	t.assignee_id, au.id, au.display_name, au.disabled_at,
	t.due_date, t.priority, t.status, t.completed_at,
	cb.id, cb.display_name, cb.disabled_at,
	cu.id, cu.display_name, cu.disabled_at,
	uu.id, uu.display_name, uu.disabled_at,
	t.created_at, t.updated_at, t.version,
	p.name, p.group_id
	FROM tasks t
	JOIN projects p ON p.id = t.project_id
	LEFT JOIN users au ON au.id = t.assignee_id
	LEFT JOIN users cb ON cb.id = t.completed_by
	JOIN users cu ON cu.id = t.created_by
	JOIN users uu ON uu.id = t.updated_by`

type rowScanner interface {
	Scan(dest ...any) error
}

func (s *Service) loadTask(ctx context.Context, q queryer, taskID int64) (Task, error) {
	memberIDs, err := s.memberIDsForTask(ctx, q, taskID)
	if err != nil {
		return Task{}, err
	}
	row := q.QueryRowContext(ctx, taskSelect+`
		WHERE t.id = ? AND p.trashed_at IS NULL`, taskID)
	task, err := scanTask(row, memberIDs)
	if errors.Is(err, sql.ErrNoRows) {
		return Task{}, ErrNotFound
	}
	if err != nil {
		return Task{}, err
	}
	return task, nil
}

func (s *Service) memberIDsForTask(ctx context.Context, q queryer, taskID int64) ([]int64, error) {
	var projectID int64
	err := q.QueryRowContext(ctx, "SELECT project_id FROM tasks WHERE id = ?", taskID).Scan(&projectID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("task project: %w", err)
	}
	return s.memberIDs(ctx, projectID)
}

func (s *Service) memberIDs(ctx context.Context, projectID int64) ([]int64, error) {
	rows, err := s.DB.QueryContext(ctx,
		"SELECT user_id FROM project_members WHERE project_id = ?", projectID)
	if err != nil {
		return nil, fmt.Errorf("task project members: %w", err)
	}
	defer func() { _ = rows.Close() }()
	ids := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan task project member: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func scanTask(row rowScanner, memberIDs []int64) (Task, error) {
	var (
		task           Task
		description    sql.NullString
		assigneeID     sql.NullInt64
		assigneeUserID sql.NullInt64
		assignee       UserRef
		assigneeName   sql.NullString
		assigneeOff    sql.NullInt64
		due            sql.NullString
		completedAt    sql.NullInt64
		completedID    sql.NullInt64
		completedBy    UserRef
		completedName  sql.NullString
		completedOff   sql.NullInt64
		createdBy      UserRef
		createdOff     sql.NullInt64
		updatedBy      UserRef
		updatedOff     sql.NullInt64
		createdAt      int64
		updatedAt      int64
	)
	err := row.Scan(
		&task.ID, &task.ProjectID, &task.Title, &description,
		&assigneeID, &assigneeUserID, &assigneeName, &assigneeOff,
		&due, &task.Priority, &task.Status, &completedAt,
		&completedID, &completedName, &completedOff,
		&createdBy.ID, &createdBy.DisplayName, &createdOff,
		&updatedBy.ID, &updatedBy.DisplayName, &updatedOff,
		&createdAt, &updatedAt, &task.Version,
		&task.projectName, &task.projectGroupID,
	)
	if err != nil {
		return Task{}, err
	}
	if description.Valid {
		value := description.String
		task.Description = &value
	}
	if assigneeID.Valid {
		assignee.ID = assigneeUserID.Int64
		assignee.DisplayName = assigneeName.String
		assignee.Disabled = assigneeOff.Valid
		task.Assignee = &assignee
		task.AssigneeInProject = containsID(memberIDs, assigneeID.Int64)
	} else {
		task.AssigneeInProject = true
	}
	if due.Valid {
		value := due.String
		task.DueDate = &value
	}
	if completedAt.Valid {
		value := time.UnixMilli(completedAt.Int64).In(time.Local).Format(time.RFC3339)
		task.CompletedAt = &value
	}
	if completedID.Valid {
		completedBy.ID = completedID.Int64
		completedBy.DisplayName = completedName.String
		completedBy.Disabled = completedOff.Valid
		task.CompletedBy = &completedBy
	}
	createdBy.Disabled = createdOff.Valid
	updatedBy.Disabled = updatedOff.Valid
	task.CreatedBy = createdBy
	task.UpdatedBy = updatedBy
	task.CreatedAt = time.UnixMilli(createdAt).In(time.Local).Format(time.RFC3339)
	task.UpdatedAt = time.UnixMilli(updatedAt).In(time.Local).Format(time.RFC3339)
	task.createdAtMillis = createdAt
	return task, nil
}

func sortTasks(tasks []Task) {
	sort.SliceStable(tasks, func(i, j int) bool {
		return domain.TaskLess(TaskSortKey(tasks[i]), TaskSortKey(tasks[j]))
	})
}

// TaskSortKey converts a task for domain ordering.
func TaskSortKey(task Task) domain.TaskSortKey {
	return domain.TaskSortKey{
		ID: task.ID, Status: task.Status, DueDate: task.DueDate,
		Priority: task.Priority, CreatedAt: task.createdAtMillis,
	}
}

func (s *Service) access(ctx context.Context, actor Actor, projectID int64) (projectaccess.Access, error) {
	access, err := projectaccess.Load(ctx, s.DB, actor, projectID)
	if errors.Is(err, projectaccess.ErrNotFound) || errors.Is(err, projectaccess.ErrTrashed) {
		return projectaccess.Access{}, ErrNotFound
	}
	return access, err
}

func (s *Service) validateAssignee(ctx context.Context, access projectaccess.Access, assigneeID *int64) error {
	if assigneeID == nil {
		return nil
	}
	if !access.IsMember(*assigneeID) {
		return validation("assigneeId", "not_project_member", "负责人必须是项目成员")
	}
	enabled, err := projectaccess.UserEnabled(ctx, s.DB, *assigneeID)
	if err != nil {
		return validation("assigneeId", "not_project_member", "负责人不存在")
	}
	if !enabled {
		return validation("assigneeId", "user_disabled", "负责人已停用")
	}
	return nil
}

func (s *Service) userRef(ctx context.Context, userID *int64) *UserRef {
	if userID == nil {
		return nil
	}
	var ref UserRef
	var disabled sql.NullInt64
	if err := s.DB.QueryRowContext(ctx,
		"SELECT id, display_name, disabled_at FROM users WHERE id = ?", *userID,
	).Scan(&ref.ID, &ref.DisplayName, &disabled); err != nil {
		return nil
	}
	ref.Disabled = disabled.Valid
	return &ref
}

func validateCreate(input *CreateInput) error {
	title, err := domain.Text(input.Title, 1, 200)
	if err != nil {
		return validation("title", "length", "任务标题需为 1–200 个字符")
	}
	input.Title = title
	if input.Description != nil {
		value, err := optionalTextValue(input.Description, 4000)
		if err != nil {
			return validation("description", "length", "描述不能超过 4000 个字符")
		}
		input.Description = value
	}
	if input.DueDate != nil {
		value, err := optionalDate(input.DueDate)
		if err != nil {
			return validation("dueDate", "format", "截止日期不合法")
		}
		input.DueDate = value
	}
	if input.Priority != "" && !isPriority(input.Priority) {
		return validation("priority", "enum", "优先级不合法")
	}
	if input.Status != "" && !isStatus(input.Status) {
		return validation("status", "enum", "任务状态不合法")
	}
	return nil
}

func optionalTextValue(value *string, max int) (*string, error) {
	if value == nil {
		return nil, nil
	}
	trimmed := strings.TrimSpace(*value)
	if trimmed == "" {
		return nil, nil
	}
	if len([]rune(trimmed)) > max {
		return nil, fmt.Errorf("too long")
	}
	return &trimmed, nil
}

func optionalDate(value *string) (*string, error) {
	if value == nil {
		return nil, nil
	}
	trimmed := strings.TrimSpace(*value)
	if trimmed == "" {
		return nil, nil
	}
	if !domain.IsCalendarDate(trimmed) {
		return nil, fmt.Errorf("invalid date")
	}
	return &trimmed, nil
}

func isPriority(value string) bool {
	switch value {
	case domain.PriorityHigh, domain.PriorityMedium, domain.PriorityLow:
		return true
	default:
		return false
	}
}

func isStatus(value string) bool {
	switch value {
	case domain.TaskStatusTodo, domain.TaskStatusDoing, domain.TaskStatusDone:
		return true
	default:
		return false
	}
}

func nullableString(value *string) any {
	if value == nil {
		return nil
	}
	return *value
}

func nullableAssignee(value *UserRef) any {
	if value == nil {
		return nil
	}
	return value.ID
}

func nullableTime(value *string) any {
	if value == nil {
		return nil
	}
	parsed, err := time.Parse(time.RFC3339, *value)
	if err != nil {
		return nil
	}
	return parsed.UnixMilli()
}

func nullableUserID(value *UserRef) any {
	if value == nil {
		return nil
	}
	return value.ID
}

func containsID(ids []int64, id int64) bool {
	for _, value := range ids {
		if value == id {
			return true
		}
	}
	return false
}

type queryer interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func validation(path, rule, message string) error {
	return &auth.ValidationError{Fields: []auth.FieldError{{Path: path, Rule: rule, Message: message}}}
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}
