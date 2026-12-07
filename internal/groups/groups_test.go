package groups

import (
	"context"
	"database/sql"
	"errors"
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
	authService.Now = func() time.Time { return time.Date(2026, 12, 5, 9, 30, 0, 0, time.Local) }
	if _, err := authService.Setup(context.Background(), auth.SetupInput{
		TeamName: "测试团队", Username: "admin", DisplayName: "管理员", Password: strings.Repeat("p", 12),
	}, "11111111-1111-4111-8111-111111111111", "test"); err != nil {
		t.Fatal(err)
	}
	service := New(db)
	service.Now = func() time.Time { return time.Date(2026, 12, 5, 9, 30, 0, 0, time.Local) }
	return service, db
}

func TestListDefaultGroups(t *testing.T) {
	service, _ := newTestService(t)
	items, err := service.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 3 {
		t.Fatalf("groups = %d, want 3", len(items))
	}
	want := []string{"公司项目", "日常工作", "其他项目"}
	for i, group := range items {
		if group.Name != want[i] || group.SortOrder != i+1 {
			t.Fatalf("group %d = %#v", i, group)
		}
	}
}

func TestCreateAndRenameGroup(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	created, err := service.Create(ctx, "22222222-2222-4222-8222-222222222222", "基础设施", 1)
	if err != nil {
		t.Fatal(err)
	}
	if created.SortOrder != 4 || created.Version != 1 {
		t.Fatalf("created = %#v", created)
	}
	replay, err := service.Create(ctx, "22222222-2222-4222-8222-222222222222", "基础设施", 1)
	if err != nil {
		t.Fatal(err)
	}
	if replay.ID != created.ID {
		t.Fatalf("replay id = %d, want %d", replay.ID, created.ID)
	}
	_, err = service.Create(ctx, "33333333-3333-4333-8333-333333333333", "基础", 1)
	if err != nil {
		t.Fatal(err)
	}
	_, err = service.Create(ctx, "44444444-4444-4444-8444-444444444444", "基础设施", 1)
	var taken *NameTakenError
	if !errors.As(err, &taken) || taken.Field != "name" {
		t.Fatalf("duplicate = %#v", err)
	}

	renamed, err := service.Rename(ctx, created.ID, 1, "基础设施组", 1)
	if err != nil {
		t.Fatal(err)
	}
	if renamed.Name != "基础设施组" || renamed.Version != 2 {
		t.Fatalf("renamed = %#v", renamed)
	}
	_, err = service.Rename(ctx, created.ID, 1, "过期版本", 1)
	var conflict *VersionConflictError
	if !errors.As(err, &conflict) || conflict.Latest.Name != "基础设施组" {
		t.Fatalf("conflict = %#v", err)
	}
	var logs int
	if err := db.QueryRow("SELECT count(*) FROM change_log WHERE entity = 'group' AND entity_id = ?", created.ID).Scan(&logs); err != nil {
		t.Fatal(err)
	}
	if logs != 2 {
		t.Fatalf("group change logs = %d, want 2", logs)
	}
}

func TestReorderGroups(t *testing.T) {
	service, _ := newTestService(t)
	ctx := context.Background()
	items, err := service.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	ids := []int64{items[2].ID, items[0].ID, items[1].ID}
	reordered, err := service.Reorder(ctx, ids, 1)
	if err != nil {
		t.Fatal(err)
	}
	if reordered[0].ID != ids[0] || reordered[0].SortOrder != 1 || reordered[2].ID != ids[2] || reordered[2].SortOrder != 3 {
		t.Fatalf("reordered = %#v", reordered)
	}
	_, err = service.Reorder(ctx, []int64{ids[0], ids[1]}, 1)
	var validation *auth.ValidationError
	if !errors.As(err, &validation) || validation.Fields[0].Rule != "ids_mismatch" {
		t.Fatalf("bad order = %#v", err)
	}
}

func TestDeleteGroupRulesAndMoveProjects(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	items, err := service.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	first, second, third := items[0], items[1], items[2]
	now := time.Now().UnixMilli()
	if _, err := db.Exec(`INSERT INTO projects
		(group_id, owner_id, name, name_key, status, progress, tags, created_at, created_by, updated_at, updated_by)
		VALUES (?, 1, '项目一', '项目一', 'active', 0, '[]', ?, 1, ?, 1)`,
		first.ID, now, now,
	); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("UPDATE projects SET trashed_at = ?, trashed_by = 1 WHERE id = 1", now); err != nil {
		t.Fatal(err)
	}

	err = service.Delete(ctx, first.ID, nil, 1)
	var rule *RuleViolationError
	if !errors.As(err, &rule) || rule.Rule != "group_has_projects" || rule.ProjectCount != 1 {
		t.Fatalf("delete with projects = %#v", err)
	}
	if err := service.Delete(ctx, first.ID, &second.ID, 1); err != nil {
		t.Fatal(err)
	}
	var groupID int64
	if err := db.QueryRow("SELECT group_id FROM projects WHERE id = 1").Scan(&groupID); err != nil {
		t.Fatal(err)
	}
	if groupID != second.ID {
		t.Fatalf("project group = %d, want %d", groupID, second.ID)
	}
	if err := service.Delete(ctx, third.ID, nil, 1); err != nil {
		t.Fatal(err)
	}
	err = service.Delete(ctx, second.ID, nil, 1)
	if !errors.As(err, &rule) || rule.Rule != "last_group" {
		t.Fatalf("last group = %#v", err)
	}
}
