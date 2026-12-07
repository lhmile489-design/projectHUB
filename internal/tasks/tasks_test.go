package tasks

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"projecthub/internal/auth"
	"projecthub/internal/domain"
	"projecthub/internal/projectaccess"
	"projecthub/internal/store"
)

func newTestService(t *testing.T) (*Service, *sql.DB) {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "app.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := store.Migrate(context.Background(), db, nil); err != nil {
		t.Fatal(err)
	}
	authService := auth.New(db)
	authService.Now = func() time.Time { return time.Date(2026, 12, 6, 9, 0, 0, 0, time.Local) }
	if _, err := authService.Setup(context.Background(), auth.SetupInput{
		TeamName: "测试团队", Username: "admin", DisplayName: "管理员", Password: strings.Repeat("p", 12),
	}, "11111111-1111-4111-8111-111111111111", "test"); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 6, 9, 0, 0, 0, time.Local).UnixMilli()
	if _, err := db.Exec(`INSERT INTO users
		(id, username, username_key, display_name, role, password_hash, must_change_password,
		 created_at, created_by, updated_at, updated_by, version)
		VALUES (2, 'member', 'member', '成员', 'member', 'x', 0, ?, 1, ?, 1, 1),
		       (3, 'viewer', 'viewer', '旁观者', 'member', 'x', 0, ?, 1, ?, 1, 1),
		       (4, 'disabled', 'disabled', '停用成员', 'member', 'x', 0, ?, 1, ?, 1, 1)`,
		now, now, now, now, now, now); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("UPDATE users SET disabled_at = ? WHERE id = 4", now); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO projects
		(id, group_id, owner_id, name, name_key, status, progress, tags, created_at, created_by, updated_at, updated_by, version)
		VALUES (1, 1, 1, 'Alpha', 'alpha', 'active', 0, '[]', ?, 1, ?, 1, 1)`, now, now); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO project_members (project_id, user_id, added_at, added_by) VALUES (1, 1, ?, 1), (1, 2, ?, 1), (1, 4, ?, 1)", now, now, now); err != nil {
		t.Fatal(err)
	}
	service := New(db)
	service.Now = func() time.Time { return time.Date(2026, 12, 6, 9, 0, 0, 0, time.Local) }
	return service, db
}

func createTask(t *testing.T, service *Service, actor projectaccess.Actor, requestID, title string) Task {
	t.Helper()
	due := "2026-12-10"
	assignee := int64(2)
	task, err := service.Create(context.Background(), actor, 1, CreateInput{
		Title: title, DueDate: &due, AssigneeID: &assignee,
	}, requestID)
	if err != nil {
		t.Fatal(err)
	}
	return task
}

func TestCreateTaskDefaultsIdempotencyAndAssigneeRules(t *testing.T) {
	service, db := newTestService(t)
	member := projectaccess.Actor{ID: 2}
	task := createTask(t, service, member, "22222222-2222-4222-8222-222222222222", "First task")
	if task.Priority != domain.PriorityMedium || task.Status != domain.TaskStatusTodo {
		t.Fatalf("defaults = %#v", task)
	}
	if task.Assignee == nil || task.Assignee.ID != 2 || !task.AssigneeInProject {
		t.Fatalf("assignee = %#v", task)
	}
	replay, err := service.Create(context.Background(), member, 1, CreateInput{
		Title: "First task", DueDate: stringPtr("2026-12-10"), AssigneeID: int64Ptr(2),
	}, "22222222-2222-4222-8222-222222222222")
	if err != nil {
		t.Fatal(err)
	}
	if replay.ID != task.ID {
		t.Fatalf("replay id = %d, want %d", replay.ID, task.ID)
	}
	var rows int
	if err := db.QueryRow("SELECT count(*) FROM tasks").Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if rows != 1 {
		t.Fatalf("tasks = %d, want 1", rows)
	}
	if _, err := service.Create(context.Background(), projectaccess.Actor{ID: 3}, 1, CreateInput{
		Title: "Forbidden", DueDate: stringPtr("2026-12-10"),
	}, "33333333-3333-4333-8333-333333333333"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("viewer create = %v, want ErrForbidden", err)
	}
	_, err = service.Create(context.Background(), member, 1, CreateInput{
		Title: "Bad assignee", AssigneeID: int64Ptr(3),
	}, "44444444-4444-4444-8444-444444444444")
	if !validationPath(err, "assigneeId", "not_project_member") {
		t.Fatalf("non-member assignee = %#v", err)
	}
	_, err = service.Create(context.Background(), member, 1, CreateInput{
		Title: "Disabled assignee", AssigneeID: int64Ptr(4),
	}, "55555555-5555-4555-8555-555555555555")
	if !validationPath(err, "assigneeId", "user_disabled") {
		t.Fatalf("disabled assignee = %#v", err)
	}
}

func TestUpdateTaskCompletionConflictAndRemovedAssignee(t *testing.T) {
	service, db := newTestService(t)
	admin := projectaccess.Actor{ID: 1, Admin: true}
	task := createTask(t, service, admin, "22222222-2222-4222-8222-222222222222", "First task")
	title := "Renamed"
	updated, err := service.Update(context.Background(), admin, task.ID, PatchInput{
		BaseVersion: 1, Title: &title,
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Version != 2 || updated.Title != title {
		t.Fatalf("updated = %#v", updated)
	}
	_, err = service.Update(context.Background(), admin, task.ID, PatchInput{BaseVersion: 1, Title: &title})
	var conflict *VersionConflictError
	if !errors.As(err, &conflict) || conflict.Latest.Version != 2 {
		t.Fatalf("conflict = %#v", err)
	}
	done := domain.TaskStatusDone
	completed, err := service.Update(context.Background(), admin, task.ID, PatchInput{BaseVersion: 2, Status: &done})
	if err != nil {
		t.Fatal(err)
	}
	if completed.CompletedAt == nil || completed.CompletedBy == nil || completed.CompletedBy.ID != 1 {
		t.Fatalf("completed = %#v", completed)
	}
	todo := domain.TaskStatusTodo
	reopened, err := service.Quick(context.Background(), admin, task.ID, "status", todo)
	if err != nil {
		t.Fatal(err)
	}
	if reopened.CompletedAt != nil || reopened.CompletedBy != nil {
		t.Fatalf("reopened = %#v", reopened)
	}
	if _, err := db.Exec("DELETE FROM project_members WHERE project_id = 1 AND user_id = 2"); err != nil {
		t.Fatal(err)
	}
	preserved, err := service.Update(context.Background(), admin, task.ID, PatchInput{BaseVersion: reopened.Version, Title: &title})
	if err != nil {
		t.Fatal(err)
	}
	if preserved.Assignee == nil || preserved.Assignee.ID != 2 || preserved.AssigneeInProject {
		t.Fatalf("preserved assignee = %#v", preserved)
	}
	_, err = service.Update(context.Background(), admin, task.ID, PatchInput{
		BaseVersion: preserved.Version, AssigneeID: OptionalInt64{Set: true, Value: int64Ptr(2)},
	})
	if !validationPath(err, "assigneeId", "not_project_member") {
		t.Fatalf("reassign removed member = %#v", err)
	}
}

func TestTaskDeletePermissionsAndTrashedProject(t *testing.T) {
	service, db := newTestService(t)
	member := projectaccess.Actor{ID: 2}
	task := createTask(t, service, member, "22222222-2222-4222-8222-222222222222", "Member task")
	adminTask := createTask(t, service, projectaccess.Actor{ID: 1, Admin: true}, "33333333-3333-4333-8333-333333333333", "Admin task")
	if err := service.Delete(context.Background(), member, adminTask.ID); !errors.Is(err, ErrForbidden) {
		t.Fatalf("member delete admin task = %v, want ErrForbidden", err)
	}
	if err := service.Delete(context.Background(), member, task.ID); err != nil {
		t.Fatal(err)
	}
	if err := service.Delete(context.Background(), projectaccess.Actor{ID: 1, Admin: true}, adminTask.ID); err != nil {
		t.Fatal(err)
	}
	trashed := createTask(t, service, member, "44444444-4444-4444-8444-444444444444", "Trashed task")
	now := time.Now().UnixMilli()
	if _, err := db.Exec("UPDATE projects SET trashed_at = ?, trashed_by = 1 WHERE id = 1", now); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Create(context.Background(), member, 1, CreateInput{Title: "Nope"}, "55555555-5555-4555-8555-555555555555"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("create trashed = %v, want ErrNotFound", err)
	}
	if err := service.Delete(context.Background(), member, trashed.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("delete trashed = %v, want ErrNotFound", err)
	}
}

func TestListForProjectOrder(t *testing.T) {
	service, db := newTestService(t)
	now := time.Date(2026, 12, 6, 9, 0, 0, 0, time.Local).UnixMilli()
	rows := []struct {
		id       int64
		status   string
		due      any
		priority string
		created  int64
	}{
		{1, "todo", "2026-12-20", "high", now + 1},
		{2, "todo", "2026-12-01", "low", now + 2},
		{3, "todo", nil, "high", now + 3},
		{4, "done", "2026-11-01", "high", now + 4},
	}
	for _, row := range rows {
		var completedAt, completedBy any
		if row.status == "done" {
			completedAt = now
			completedBy = 1
		}
		if _, err := db.Exec(`INSERT INTO tasks
			(id, project_id, title, status, priority, due_date, completed_at, completed_by,
			 created_at, created_by, updated_at, updated_by, version)
			VALUES (?, 1, ?, ?, ?, ?, ?, ?, ?, 1, ?, 1, 1)`,
			row.id, "task", row.status, row.priority, row.due, completedAt, completedBy,
			row.created, row.created); err != nil {
			t.Fatal(err)
		}
	}
	list, err := service.ListForProject(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	got := []int64{list[0].ID, list[1].ID, list[2].ID, list[3].ID}
	want := []int64{2, 1, 3, 4}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("order = %v, want %v", got, want)
		}
	}
}

func validationPath(err error, path, rule string) bool {
	var validation *auth.ValidationError
	if !errors.As(err, &validation) {
		return false
	}
	for _, field := range validation.Fields {
		if field.Path == path && field.Rule == rule {
			return true
		}
	}
	return false
}

func stringPtr(value string) *string { return &value }
func int64Ptr(value int64) *int64    { return &value }

func TestTaskValidationAndQuickFields(t *testing.T) {
	service, _ := newTestService(t)
	member := projectaccess.Actor{ID: 2}
	_, err := service.Create(context.Background(), member, 1, CreateInput{
		Title: strings.Repeat("x", 201),
	}, "22222222-2222-4222-8222-222222222222")
	if !validationPath(err, "title", "length") {
		t.Fatalf("long title = %#v", err)
	}
	_, err = service.Create(context.Background(), member, 1, CreateInput{
		Title: "Task", Description: stringPtr(strings.Repeat("x", 4001)),
	}, "33333333-3333-4333-8333-333333333333")
	if !validationPath(err, "description", "length") {
		t.Fatalf("long description = %#v", err)
	}
	_, err = service.Create(context.Background(), member, 1, CreateInput{
		Title: "Task", DueDate: stringPtr("2026-13-01"),
	}, "44444444-4444-4444-8444-444444444444")
	if !validationPath(err, "dueDate", "format") {
		t.Fatalf("bad date = %#v", err)
	}
	_, err = service.Create(context.Background(), member, 1, CreateInput{
		Title: "Task", Priority: "urgent",
	}, "55555555-5555-4555-8555-555555555555")
	if !validationPath(err, "priority", "enum") {
		t.Fatalf("bad priority = %#v", err)
	}
	task := createTask(t, service, member, "66666666-6666-4666-8666-666666666666", "Quick task")
	cleared, err := service.Quick(context.Background(), member, task.ID, "assigneeId", nil)
	if err != nil {
		t.Fatal(err)
	}
	if cleared.Assignee != nil || !cleared.AssigneeInProject {
		t.Fatalf("cleared assignee = %#v", cleared)
	}
	_, err = service.Quick(context.Background(), member, task.ID, "assigneeId", int64(3))
	if !validationPath(err, "assigneeId", "not_project_member") {
		t.Fatalf("quick bad assignee = %#v", err)
	}
	due, err := service.Quick(context.Background(), member, task.ID, "dueDate", "2026-12-20")
	if err != nil || due.DueDate == nil || *due.DueDate != "2026-12-20" {
		t.Fatalf("quick due = %#v, %v", due, err)
	}
	if _, err := service.Quick(context.Background(), member, task.ID, "status", "unknown"); !validationPath(err, "value", "enum") {
		t.Fatalf("quick status = %#v", err)
	}
}

func TestUpdateTaskClearsNullableFields(t *testing.T) {
	service, _ := newTestService(t)
	member := projectaccess.Actor{ID: 2}
	task := createTask(t, service, member, "99999999-9999-4999-8999-999999999999", "Clear task")
	updated, err := service.Update(context.Background(), member, task.ID, PatchInput{
		BaseVersion: task.Version,
		Description: OptionalString{Set: true},
		DueDate:     OptionalString{Set: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Description != nil || updated.DueDate != nil {
		t.Fatalf("cleared = %#v", updated)
	}
}
