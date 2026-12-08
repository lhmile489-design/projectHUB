package views

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"projecthub/internal/auth"
	"projecthub/internal/domain"
	"projecthub/internal/projectaccess"
	"projecthub/internal/projects"
	"projecthub/internal/store"
	"projecthub/internal/tasks"
)

var overviewNow = time.Date(2026, 12, 4, 9, 0, 0, 0, time.Local)

func stringPtr(value string) *string { return &value }

func newTestViews(t *testing.T) (*Service, *sql.DB, *tasks.Service) {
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
	authService.Now = func() time.Time { return overviewNow }
	if _, err := authService.Setup(context.Background(), auth.SetupInput{
		TeamName: "测试团队", Username: "admin", DisplayName: "管理员", Password: strings.Repeat("p", 12),
	}, "11111111-1111-4111-8111-111111111111", "test"); err != nil {
		t.Fatal(err)
	}
	nowMillis := overviewNow.UnixMilli()
	if _, err := db.Exec(`INSERT INTO users
		(id, username, username_key, display_name, role, password_hash, must_change_password,
		 created_at, created_by, updated_at, updated_by, version)
		VALUES (2, 'member', 'member', '成员', 'member', 'x', 0, ?, 1, ?, 1, 1)`,
		nowMillis, nowMillis); err != nil {
		t.Fatal(err)
	}
	projectService := projects.New(db)
	projectService.Now = func() time.Time { return overviewNow }
	taskService := tasks.New(db)
	taskService.Now = func() time.Time { return overviewNow }
	service := New(projectService, taskService)
	service.Now = func() time.Time { return overviewNow }
	return service, db, taskService
}

func insertOverviewProject(t *testing.T, db *sql.DB, id int64, ownerID int64, name, status string, progress int, startDate, dueDate *string, trashed bool) {
	t.Helper()
	now := overviewNow.UnixMilli()
	var trashedAt, trashedBy any
	if trashed {
		trashedAt = now
		trashedBy = 1
	}
	if _, err := db.Exec(`INSERT INTO projects
		(id, group_id, owner_id, name, name_key, status, progress, start_date, due_date, tags,
		 trashed_at, trashed_by, created_at, created_by, updated_at, updated_by, version)
		VALUES (?, 1, ?, ?, ?, ?, ?, ?, ?, '[]', ?, ?, ?, 1, ?, 1, 1)`,
		id, ownerID, name, strings.ToLower(name), status, progress,
		nullable(startDate), nullable(dueDate), trashedAt, trashedBy, now, now); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO project_members (project_id, user_id, added_at, added_by) VALUES (?, ?, ?, 1)",
		id, ownerID, now); err != nil {
		t.Fatal(err)
	}
}

func addOverviewMember(t *testing.T, db *sql.DB, projectID, userID int64) {
	t.Helper()
	if _, err := db.Exec("INSERT INTO project_members (project_id, user_id, added_at, added_by) VALUES (?, ?, ?, 1)",
		projectID, userID, overviewNow.UnixMilli()); err != nil {
		t.Fatal(err)
	}
}

func insertOverviewTask(t *testing.T, db *sql.DB, projectID, assigneeID int64, title, status string, dueDate *string, done bool) {
	t.Helper()
	now := overviewNow.UnixMilli()
	var completedAt, completedBy any
	if done {
		completedAt = now
		completedBy = assigneeID
	}
	if _, err := db.Exec(`INSERT INTO tasks
		(project_id, title, assignee_id, due_date, priority, status, completed_at, completed_by,
		 created_at, created_by, updated_at, updated_by, version)
		VALUES (?, ?, ?, ?, 'medium', ?, ?, ?, ?, 1, ?, 1, 1)`,
		projectID, title, assigneeID, nullable(dueDate), status, completedAt, completedBy, now, now); err != nil {
		t.Fatal(err)
	}
}

func nullable(value *string) any {
	if value == nil {
		return nil
	}
	return *value
}

func seedOverviewSample(t *testing.T, db *sql.DB) {
	t.Helper()
	insertOverviewProject(t, db, 1, 1, "Overdue A", "active", 30, stringPtr("2026-11-20"), stringPtr("2026-12-02"), false)
	insertOverviewProject(t, db, 2, 1, "Blocked B", "blocked", 20, stringPtr("2026-11-20"), stringPtr("2026-12-20"), false)
	addOverviewMember(t, db, 2, 2)
	insertOverviewProject(t, db, 3, 1, "Urgent C", "active", 70, stringPtr("2026-11-30"), stringPtr("2026-12-04"), false)
	insertOverviewProject(t, db, 4, 1, "Slipping D", "active", 10, stringPtr("2026-11-14"), stringPtr("2026-12-14"), false)
	insertOverviewProject(t, db, 5, 1, "Soon E", "active", 60, stringPtr("2026-11-20"), stringPtr("2026-12-10"), false)
	insertOverviewProject(t, db, 6, 1, "Unscheduled F", "active", 0, stringPtr("2026-11-20"), nil, false)
	insertOverviewProject(t, db, 7, 1, "Normal G", "active", 50, stringPtr("2026-12-01"), stringPtr("2026-12-24"), false)
	insertOverviewProject(t, db, 8, 1, "Done H", "done", 100, stringPtr("2026-11-01"), stringPtr("2026-12-03"), false)
	insertOverviewProject(t, db, 10, 1, "Normal I", "active", 40, stringPtr("2026-11-30"), stringPtr("2026-12-30"), false)
	insertOverviewProject(t, db, 11, 1, "Done J", "done", 100, stringPtr("2026-11-01"), stringPtr("2026-12-01"), false)
	insertOverviewProject(t, db, 12, 1, "Done K", "done", 100, stringPtr("2026-11-05"), stringPtr("2026-12-05"), false)
	insertOverviewProject(t, db, 13, 1, "Normal L", "active", 20, stringPtr("2026-12-02"), stringPtr("2026-12-31"), false)
	insertOverviewProject(t, db, 9, 1, "Trashed I", "active", 0, stringPtr("2026-11-20"), stringPtr("2026-12-02"), true)

	insertOverviewTask(t, db, 1, 1, "Mine Overdue", "todo", stringPtr("2026-12-02"), false)
	insertOverviewTask(t, db, 3, 1, "Mine Today", "doing", stringPtr("2026-12-04"), false)
	insertOverviewTask(t, db, 7, 1, "Mine Later", "todo", stringPtr("2026-12-20"), false)
	insertOverviewTask(t, db, 6, 1, "Mine Unscheduled", "todo", nil, false)
	insertOverviewTask(t, db, 2, 2, "Member Overdue", "todo", stringPtr("2026-12-01"), false)
	insertOverviewTask(t, db, 9, 1, "Trashed Overdue", "todo", stringPtr("2026-12-02"), false)
	insertOverviewTask(t, db, 1, 1, "Done Overdue", "done", stringPtr("2026-12-01"), true)
}

func TestOverviewNumbersAndLists(t *testing.T) {
	service, db, taskService := newTestViews(t)
	seedOverviewSample(t, db)

	result, err := service.Overview(context.Background(), projectaccess.Actor{ID: 1, Admin: true})
	if err != nil {
		t.Fatal(err)
	}
	if result.Today != "2026-12-04" || result.WeekStart != "2026-11-30" || result.WeekEnd != "2026-12-06" {
		t.Fatalf("dates = %q/%q/%q", result.Today, result.WeekStart, result.WeekEnd)
	}
	kpis := result.KPIs
	if kpis.TotalProjects != 12 || kpis.ActiveProjects != 8 || kpis.BlockedProjects != 1 {
		t.Fatalf("project kpis = %#v", kpis)
	}
	if kpis.AttentionProjects != 5 || kpis.DangerProjects != 3 || kpis.WatchProjects != 2 {
		t.Fatalf("attention kpis = %#v", kpis)
	}
	if kpis.DueThisWeekProjects != 1 || kpis.OverdueTasks != 2 || kpis.OverdueTaskProjects != 2 {
		t.Fatalf("due/overdue kpis = %#v", kpis)
	}
	if kpis.MyOpenTasks != 4 || kpis.MyOverdueTasks != 1 || kpis.MyDueTodayTasks != 1 {
		t.Fatalf("my task kpis = %#v", kpis)
	}
	if kpis.AvgProgress == nil || *kpis.AvgProgress != 33 {
		t.Fatalf("avgProgress = %#v", kpis.AvgProgress)
	}
	if result.Conclusion.Kind != "overdue" || result.Conclusion.Overdue != 1 ||
		result.Conclusion.Danger != 3 || result.Conclusion.Attention != 5 ||
		result.Conclusion.DueThisWeek != 1 {
		t.Fatalf("conclusion = %#v", result.Conclusion)
	}

	if result.Attention.Total != 5 || len(result.Attention.Items) != 5 {
		t.Fatalf("attention = %#v", result.Attention)
	}
	wantAttention := []string{"Overdue A", "Blocked B", "Urgent C", "Slipping D", "Soon E"}
	for i, want := range wantAttention {
		if result.Attention.Items[i].Name != want {
			t.Fatalf("attention[%d] = %q, want %q", i, result.Attention.Items[i].Name, want)
		}
	}
	if len(result.DueThisWeek) != 1 || result.DueThisWeek[0].Name != "Urgent C" {
		t.Fatalf("dueThisWeek = %#v", result.DueThisWeek)
	}
	wantMyTasks := []string{"Mine Overdue", "Mine Today", "Mine Later", "Mine Unscheduled"}
	if len(result.MyTasks) != len(wantMyTasks) {
		t.Fatalf("myTasks = %#v", result.MyTasks)
	}
	for i, want := range wantMyTasks {
		if result.MyTasks[i].Title != want {
			t.Fatalf("myTasks[%d] = %q, want %q", i, result.MyTasks[i].Title, want)
		}
	}
	mine, err := taskService.Mine(context.Background(), projectaccess.Actor{ID: 1}, "open")
	if err != nil {
		t.Fatal(err)
	}
	wantLen := len(mine.Buckets.Overdue) + len(mine.Buckets.Today) + len(mine.Buckets.ThisWeek) +
		len(mine.Buckets.Later) + len(mine.Buckets.Unscheduled)
	if len(result.MyTasks) != wantLen {
		t.Fatalf("myTasks length = %d, want %d", len(result.MyTasks), wantLen)
	}
	if result.MyTasks[0].Project.ID != 1 || result.MyTasks[0].Project.Name != "Overdue A" {
		t.Fatalf("my task project = %#v", result.MyTasks[0].Project)
	}
}

func TestOverviewAttentionCap(t *testing.T) {
	service, db, _ := newTestViews(t)
	for index := 0; index < 13; index++ {
		id := int64(index + 1)
		insertOverviewProject(t, db, id, 1, "Overdue "+string(rune('A'+index)), "active", 0,
			stringPtr("2026-11-20"), stringPtr("2026-12-01"), false)
	}
	result, err := service.Overview(context.Background(), projectaccess.Actor{ID: 1, Admin: true})
	if err != nil {
		t.Fatal(err)
	}
	if result.Attention.Total != 13 || len(result.Attention.Items) != 10 {
		t.Fatalf("attention = total %d, items %d", result.Attention.Total, len(result.Attention.Items))
	}
	if result.Conclusion.Kind != "overdue" || result.KPIs.DangerProjects != 13 {
		t.Fatalf("conclusion = %#v", result.Conclusion)
	}
}

func TestOverviewEmpty(t *testing.T) {
	service, _, _ := newTestViews(t)
	result, err := service.Overview(context.Background(), projectaccess.Actor{ID: 1, Admin: true})
	if err != nil {
		t.Fatal(err)
	}
	if result.Conclusion.Kind != "empty" || result.KPIs.TotalProjects != 0 {
		t.Fatalf("overview = %#v", result)
	}
	if result.Attention.Items == nil || result.DueThisWeek == nil || result.MyTasks == nil {
		t.Fatalf("empty lists must be arrays: %#v", result)
	}
}

func TestOverviewRiskLevelsMatchDomain(t *testing.T) {
	service, db, _ := newTestViews(t)
	seedOverviewSample(t, db)
	result, err := service.Overview(context.Background(), projectaccess.Actor{ID: 1, Admin: true})
	if err != nil {
		t.Fatal(err)
	}
	levels := map[string]string{}
	for _, item := range result.Attention.Items {
		levels[item.Name] = item.Risk.Level
	}
	for name, want := range map[string]string{
		"Overdue A":  domain.RiskOverdue,
		"Blocked B":  domain.RiskBlocked,
		"Urgent C":   domain.RiskUrgent,
		"Slipping D": domain.RiskSlipping,
		"Soon E":     domain.RiskSoon,
	} {
		if levels[name] != want {
			t.Fatalf("%s level = %q, want %q", name, levels[name], want)
		}
	}
}
