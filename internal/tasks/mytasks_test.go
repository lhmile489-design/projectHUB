package tasks

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"projecthub/internal/auth"
	"projecthub/internal/projectaccess"
)

func insertMyTask(t *testing.T, db *sql.DB, projectID, assigneeID int64, title, status, priority string, dueDate *string, createdAtMillis int64, completedAtMillis *int64) int64 {
	t.Helper()
	var completedBy any
	if completedAtMillis != nil {
		completedBy = assigneeID
	}
	result, err := db.Exec(`INSERT INTO tasks
		(project_id, title, assignee_id, due_date, priority, status, completed_at, completed_by,
		 created_at, created_by, updated_at, updated_by, version)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?, 1, 1)`,
		projectID, title, assigneeID, nullableString(dueDate), priority, status,
		completedAtMillis, completedBy, createdAtMillis, createdAtMillis)
	if err != nil {
		t.Fatalf("insert task %q: %v", title, err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestMineBucketsAC19(t *testing.T) {
	service, db := newTestService(t)
	service.Now = func() time.Time { return time.Date(2026, 12, 4, 9, 0, 0, 0, time.Local) }
	base := time.Date(2026, 12, 1, 9, 0, 0, 0, time.Local).UnixMilli()

	insertMyTask(t, db, 1, 2, "Overdue Early", "todo", "low", stringPtr("2026-12-01"), base, nil)
	insertMyTask(t, db, 1, 2, "Overdue High", "todo", "high", stringPtr("2026-12-02"), base+1, nil)
	insertMyTask(t, db, 1, 2, "Overdue Medium", "todo", "medium", stringPtr("2026-12-02"), base+2, nil)
	insertMyTask(t, db, 1, 2, "Overdue Low", "todo", "low", stringPtr("2026-12-02"), base+3, nil)
	insertMyTask(t, db, 1, 2, "Today Task", "doing", "medium", stringPtr("2026-12-04"), base+4, nil)
	insertMyTask(t, db, 1, 2, "Week Task", "todo", "high", stringPtr("2026-12-06"), base+5, nil)
	insertMyTask(t, db, 1, 2, "Later Task", "todo", "low", stringPtr("2026-12-15"), base+6, nil)
	insertMyTask(t, db, 1, 2, "No Due Task", "todo", "low", nil, base+7, nil)

	result, err := service.Mine(context.Background(), projectaccess.Actor{ID: 2}, "open")
	if err != nil {
		t.Fatal(err)
	}
	if result.Today != "2026-12-04" || result.WeekEnd != "2026-12-06" {
		t.Fatalf("today/weekEnd = %q/%q", result.Today, result.WeekEnd)
	}
	if result.Buckets == nil {
		t.Fatal("buckets = nil")
	}
	if got := len(result.Buckets.Overdue); got != 4 {
		t.Fatalf("overdue = %d, want 4", got)
	}
	if got := len(result.Buckets.Today); got != 1 {
		t.Fatalf("today = %d, want 1", got)
	}
	if got := len(result.Buckets.ThisWeek); got != 1 {
		t.Fatalf("thisWeek = %d, want 1", got)
	}
	if got := len(result.Buckets.Later); got != 1 {
		t.Fatalf("later = %d, want 1", got)
	}
	if got := len(result.Buckets.Unscheduled); got != 1 {
		t.Fatalf("unscheduled = %d, want 1", got)
	}
	order := []string{}
	for _, task := range result.Buckets.Overdue {
		order = append(order, task.Title)
	}
	want := []string{"Overdue Early", "Overdue High", "Overdue Medium", "Overdue Low"}
	for i := range want {
		if order[i] != want[i] {
			t.Fatalf("overdue order = %v, want %v", order, want)
		}
	}
	first := result.Buckets.Overdue[0]
	if first.Project.ID != 1 || first.Project.Name != "Alpha" || first.Project.GroupID != 1 {
		t.Fatalf("project ref = %#v", first.Project)
	}
	if !first.AssigneeInProject {
		t.Fatal("assignee should be in project")
	}
}

func TestMineSundayHasNoThisWeek(t *testing.T) {
	service, db := newTestService(t)
	base := time.Date(2026, 12, 1, 9, 0, 0, 0, time.Local).UnixMilli()
	insertMyTask(t, db, 1, 2, "Yesterday", "todo", "medium", stringPtr("2026-12-05"), base, nil)
	insertMyTask(t, db, 1, 2, "Sunday", "todo", "medium", stringPtr("2026-12-06"), base+1, nil)
	insertMyTask(t, db, 1, 2, "Monday", "todo", "medium", stringPtr("2026-12-07"), base+2, nil)

	result, err := service.Mine(context.Background(), projectaccess.Actor{ID: 2}, "open")
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Buckets.ThisWeek) != 0 {
		t.Fatalf("thisWeek = %d, want 0", len(result.Buckets.ThisWeek))
	}
	if len(result.Buckets.Today) != 1 || result.Buckets.Today[0].Title != "Sunday" {
		t.Fatalf("today = %#v", result.Buckets.Today)
	}
	if len(result.Buckets.Later) != 1 || result.Buckets.Later[0].Title != "Monday" {
		t.Fatalf("later = %#v", result.Buckets.Later)
	}
}

func TestMineExcludesOtherDoneAndTrashed(t *testing.T) {
	service, db := newTestService(t)
	base := time.Date(2026, 12, 1, 9, 0, 0, 0, time.Local).UnixMilli()
	insertMyTask(t, db, 1, 2, "Visible", "todo", "medium", stringPtr("2026-12-05"), base, nil)
	insertMyTask(t, db, 1, 3, "Other User", "todo", "medium", stringPtr("2026-12-05"), base+1, nil)
	completed := base + 2
	insertMyTask(t, db, 1, 2, "Already Done", "done", "medium", stringPtr("2026-12-05"), base+2, &completed)
	if _, err := db.Exec(`INSERT INTO projects
		(id, group_id, owner_id, name, name_key, status, progress, tags,
		 trashed_at, trashed_by, created_at, created_by, updated_at, updated_by, version)
		VALUES (2, 1, 1, 'Trashed', 'trashed', 'active', 0, '[]', ?, 1, ?, 1, ?, 1, 1)`,
		base, base, base); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO project_members (project_id, user_id, added_at, added_by) VALUES (2, 2, ?, 1)", base); err != nil {
		t.Fatal(err)
	}
	insertMyTask(t, db, 2, 2, "Trashed Project Task", "todo", "medium", stringPtr("2026-12-05"), base+3, nil)

	result, err := service.Mine(context.Background(), projectaccess.Actor{ID: 2}, "open")
	if err != nil {
		t.Fatal(err)
	}
	total := len(result.Buckets.Overdue) + len(result.Buckets.Today) + len(result.Buckets.ThisWeek) + len(result.Buckets.Later) + len(result.Buckets.Unscheduled)
	if total != 1 {
		t.Fatalf("open total = %d, want 1", total)
	}
	if result.Buckets.Overdue[0].Title != "Visible" {
		t.Fatalf("visible = %#v", result.Buckets.Overdue[0])
	}
}

func TestMineDone30BoundaryAndOrder(t *testing.T) {
	service, db := newTestService(t)
	base := time.Date(2026, 11, 1, 9, 0, 0, 0, time.Local).UnixMilli()
	day := func(month time.Month, day int) int64 {
		return time.Date(2026, month, day, 9, 0, 0, 0, time.Local).UnixMilli()
	}
	completed29 := day(11, 7)
	completed30 := day(11, 6)
	completed31 := day(11, 5)
	insertMyTask(t, db, 1, 2, "Done 29", "done", "medium", stringPtr("2026-11-20"), base, &completed29)
	insertMyTask(t, db, 1, 2, "Done 30", "done", "medium", stringPtr("2026-11-20"), base+1, &completed30)
	insertMyTask(t, db, 1, 2, "Done 31", "done", "medium", stringPtr("2026-11-20"), base+2, &completed31)
	insertMyTask(t, db, 1, 2, "Still Open", "todo", "medium", stringPtr("2026-12-20"), base+3, nil)
	insertMyTask(t, db, 1, 3, "Other Done", "done", "medium", stringPtr("2026-11-20"), base+4, &completed29)

	result, err := service.Mine(context.Background(), projectaccess.Actor{ID: 2}, "done30")
	if err != nil {
		t.Fatal(err)
	}
	if result.Items == nil {
		t.Fatal("items = nil, want []")
	}
	got := []string{}
	for _, task := range *result.Items {
		got = append(got, task.Title)
	}
	want := []string{"Done 29", "Done 30"}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("done30 = %v, want %v", got, want)
	}

	_, err = service.Mine(context.Background(), projectaccess.Actor{ID: 2}, "weekly")
	var validation *auth.ValidationError
	if !errors.As(err, &validation) {
		t.Fatalf("invalid view error = %v, want ValidationError", err)
	}
	if len(validation.Fields) != 1 || validation.Fields[0].Path != "view" {
		t.Fatalf("validation fields = %#v", validation.Fields)
	}
}

func TestMineDone30EmptyIsArray(t *testing.T) {
	service, _ := newTestService(t)
	result, err := service.Mine(context.Background(), projectaccess.Actor{ID: 2}, "done30")
	if err != nil {
		t.Fatal(err)
	}
	if result.Items == nil || len(*result.Items) != 0 {
		t.Fatalf("items = %#v, want empty slice", result.Items)
	}
}

func TestCountOverdue(t *testing.T) {
	service, db := newTestService(t)
	base := time.Date(2026, 12, 1, 9, 0, 0, 0, time.Local).UnixMilli()
	insertMyTask(t, db, 1, 2, "Overdue One", "todo", "medium", stringPtr("2026-12-05"), base, nil)
	insertMyTask(t, db, 1, 2, "Due Today", "todo", "medium", stringPtr("2026-12-06"), base+1, nil)
	insertMyTask(t, db, 1, 2, "Future", "todo", "medium", stringPtr("2026-12-10"), base+2, nil)
	completed := base + 3
	insertMyTask(t, db, 1, 2, "Done Overdue", "done", "medium", stringPtr("2026-12-01"), base+3, &completed)
	if _, err := db.Exec(`INSERT INTO projects
		(id, group_id, owner_id, name, name_key, status, progress, tags, created_at, created_by, updated_at, updated_by, version)
		VALUES (2, 1, 1, 'Second', 'second', 'active', 0, '[]', ?, 1, ?, 1, 1)`, base, base); err != nil {
		t.Fatal(err)
	}
	insertMyTask(t, db, 2, 2, "Second Overdue", "todo", "medium", stringPtr("2026-12-04"), base+4, nil)
	if _, err := db.Exec(`INSERT INTO projects
		(id, group_id, owner_id, name, name_key, status, progress, tags,
		 trashed_at, trashed_by, created_at, created_by, updated_at, updated_by, version)
		VALUES (3, 1, 1, 'Trashed', 'trashed', 'active', 0, '[]', ?, 1, ?, 1, ?, 1, 1)`,
		base, base, base); err != nil {
		t.Fatal(err)
	}
	insertMyTask(t, db, 3, 2, "Trashed Overdue", "todo", "medium", stringPtr("2026-12-03"), base+5, nil)

	count, projects, err := service.CountOverdue(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if count != 2 || projects != 2 {
		t.Fatalf("CountOverdue = %d/%d, want 2/2", count, projects)
	}
}
