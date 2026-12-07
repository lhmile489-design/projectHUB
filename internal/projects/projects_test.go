package projects

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"projecthub/internal/auth"
	"projecthub/internal/store"
)

func newTestService(t *testing.T) (*Service, *sql.DB) {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "app.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("close db: %v", err)
		}
	})
	if _, err := store.Migrate(context.Background(), db, nil); err != nil {
		t.Fatal(err)
	}
	authService := auth.New(db)
	authService.Now = func() time.Time { return time.Date(2026, 10, 8, 9, 0, 0, 0, time.Local) }
	if _, err := authService.Setup(context.Background(), auth.SetupInput{
		TeamName: "测试团队", Username: "admin", DisplayName: "管理员", Password: strings.Repeat("p", 12),
	}, "11111111-1111-4111-8111-111111111111", "test"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO users
		(id, username, username_key, display_name, role, password_hash, must_change_password,
		 created_at, created_by, updated_at, updated_by, version)
		VALUES (2, 'member', 'member', '成员', 'member', 'x', 0, 1, 1, 1, 1, 1)`); err != nil {
		t.Fatal(err)
	}
	service := New(db)
	service.Now = func() time.Time { return time.Date(2026, 10, 8, 9, 0, 0, 0, time.Local) }
	return service, db
}

func insertProject(t *testing.T, db *sql.DB, id, groupID, ownerID int64, name, status string, progress int, start, due any, tags string) {
	t.Helper()
	now := time.Date(2026, 10, 1, 9, 0, 0, 0, time.Local).UnixMilli()
	if _, err := db.Exec(`INSERT INTO projects
		(id, group_id, owner_id, name, name_key, status, progress, start_date, due_date, tags,
		 created_at, created_by, updated_at, updated_by, version)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?, 1, 1)`,
		id, groupID, ownerID, name, strings.ToLower(name), status, progress, start, due, tags, now, now,
	); err != nil {
		t.Fatal(err)
	}
}

func TestListProjectSummariesAndRiskOrder(t *testing.T) {
	service, db := newTestService(t)
	insertProject(t, db, 1, 1, 1, "逾期项目", "active", 20, "2026-09-01", "2026-10-06", `["平台","CI"]`)
	insertProject(t, db, 2, 1, 1, "正常项目", "active", 50, "2026-09-01", "2026-11-01", `[]`)
	insertProject(t, db, 3, 2, 1, "完成项目", "done", 100, "2026-09-01", "2026-10-01", `[]`)
	insertProject(t, db, 4, 2, 1, "未排期项目", "active", 0, nil, nil, `[]`)
	insertProject(t, db, 5, 3, 1, "紧急项目", "active", 0, nil, "2026-10-09", `[]`)
	if _, err := db.Exec("INSERT INTO project_members (project_id, user_id, added_at, added_by) VALUES (1, 1, 1, 1), (1, 2, 1, 1)"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO tasks
		(project_id, title, status, priority, created_at, created_by, updated_at, updated_by, version)
		VALUES (1, '开放任务一', 'todo', 'medium', 1, 1, 1, 1, 1),
		       (1, '开放任务二', 'doing', 'medium', 1, 1, 1, 1, 1),
		       (2, '正常任务', 'todo', 'medium', 1, 1, 1, 1, 1)`); err != nil {
		t.Fatal(err)
	}

	result, err := service.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if result.Today != "2026-10-08" || result.WeekStart != "2026-10-05" || result.WeekEnd != "2026-10-11" {
		t.Fatalf("dates = %#v", result)
	}
	if len(result.Items) != 5 {
		t.Fatalf("items = %d, want 5", len(result.Items))
	}
	if result.Items[0].Name != "逾期项目" || result.Items[0].Risk.Level != "overdue" {
		t.Fatalf("first = %#v", result.Items[0])
	}
	if result.Items[len(result.Items)-1].Name != "完成项目" {
		t.Fatalf("last = %#v", result.Items[len(result.Items)-1])
	}
	overdue := result.Items[0]
	if overdue.OpenTaskCount != 2 {
		t.Fatalf("openTaskCount = %d, want 2", overdue.OpenTaskCount)
	}
	if len(overdue.MemberIDs) != 2 || overdue.Owner.DisplayName != "管理员" {
		t.Fatalf("owner/members = %#v", overdue)
	}
	if len(overdue.Tags) != 2 || overdue.Tags[0] != "平台" {
		t.Fatalf("tags = %#v", overdue.Tags)
	}
	if overdue.StartDate == nil || *overdue.StartDate != "2026-09-01" || overdue.DueDate == nil || *overdue.DueDate != "2026-10-06" {
		t.Fatalf("dates = %#v", overdue)
	}
}
