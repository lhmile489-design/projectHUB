package projects

import (
	"context"
	"errors"
	"testing"
	"time"

	"projecthub/internal/domain"
)

func TestTrashListPermissionsAndDays(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	first := createTestProject(t, service, "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", "Alpha", 1)
	if _, err := db.Exec("INSERT INTO project_members (project_id, user_id, added_at, added_by) VALUES (?, 2, 1, 1)", first.ID); err != nil {
		t.Fatal(err)
	}
	service.Now = func() time.Time { return time.Date(2026, 12, 1, 10, 0, 0, 0, time.Local) }
	if err := service.Trash(ctx, Actor{ID: 1, Admin: true}, first.ID); err != nil {
		t.Fatal(err)
	}
	second := createTestProject(t, service, "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", "Beta", 2)
	service.Now = func() time.Time { return time.Date(2026, 12, 2, 10, 0, 0, 0, time.Local) }
	if err := service.Trash(ctx, Actor{ID: 1, Admin: true}, second.ID); err != nil {
		t.Fatal(err)
	}

	adminList, err := service.ListTrash(ctx, Actor{ID: 1, Admin: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(adminList.Items) != 2 || adminList.Items[0].ID != second.ID || adminList.Items[1].ID != first.ID {
		t.Fatalf("trash order = %#v", adminList.Items)
	}
	if !adminList.Items[0].CanRestore || !adminList.Items[0].CanPurge {
		t.Fatalf("admin permissions = %#v", adminList.Items[0])
	}
	if adminList.Items[0].PurgeOn != "2027-01-01" || adminList.Items[0].DaysLeft != 30 {
		t.Fatalf("purge window = %#v", adminList.Items[0])
	}
	if adminList.Items[1].PurgeOn != "2026-12-31" || adminList.Items[1].DaysLeft != 29 {
		t.Fatalf("purge window = %#v", adminList.Items[1])
	}

	memberList, err := service.ListTrash(ctx, Actor{ID: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(memberList.Items) != 2 {
		t.Fatalf("member list = %#v", memberList.Items)
	}
	if !memberList.Items[0].CanRestore || memberList.Items[0].CanPurge {
		t.Fatalf("owner restore only = %#v", memberList.Items[0])
	}
	if memberList.Items[1].CanRestore || memberList.Items[1].CanPurge {
		t.Fatalf("member must not operate others = %#v", memberList.Items[1])
	}
}

func TestRestoreTrashWithNameConflictAndCascade(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	project := createTestProject(t, service, "cccccccc-cccc-4ccc-8ccc-cccccccccccc", "Restore Me", 1)
	if _, err := db.Exec("INSERT INTO project_members (project_id, user_id, added_at, added_by) VALUES (?, 2, 1, 1)", project.ID); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UnixMilli()
	if _, err := db.Exec(`INSERT INTO tasks
		(project_id, title, status, priority, created_at, created_by, updated_at, updated_by, version)
		VALUES (?, 'Task', 'todo', 'medium', ?, 1, ?, 1, 1)`, project.ID, now, now); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO progress_logs
		(project_id, author_id, kind, body, created_at) VALUES (?, 1, 'note', 'Log', ?)`, project.ID, now); err != nil {
		t.Fatal(err)
	}
	if err := service.Trash(ctx, Actor{ID: 1, Admin: true}, project.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Create(ctx, Actor{ID: 1, Admin: true}, CreateInput{
		RequestID: "dddddddd-dddd-4ddd-8ddd-dddddddddddd", Name: "restore me",
		GroupID: 1, OwnerID: 1, Status: domain.ProjectStatusActive,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Restore(ctx, Actor{ID: 1, Admin: true}, project.ID, nil); err == nil {
		t.Fatal("restore conflict was accepted")
	} else {
		var taken *NameTakenError
		if !errors.As(err, &taken) {
			t.Fatalf("restore conflict = %#v", err)
		}
	}
	newName := "Restored Project"
	restored, err := service.Restore(ctx, Actor{ID: 1, Admin: true}, project.ID, &newName)
	if err != nil {
		t.Fatal(err)
	}
	if restored.Name != newName || restored.Version != project.Version+2 {
		t.Fatalf("restored = %#v", restored)
	}
	if len(restored.Tasks) != 1 || len(restored.Logs.Items) != 1 || len(restored.Members) != 2 {
		t.Fatalf("restored contents = %#v", restored)
	}
	var changes int
	if err := db.QueryRow("SELECT count(*) FROM change_log WHERE entity = 'project' AND entity_id = ? AND op = 'restore'", project.ID).Scan(&changes); err != nil {
		t.Fatal(err)
	}
	if changes != 1 {
		t.Fatalf("restore changes = %d", changes)
	}
	if _, err := service.GetDetail(ctx, Actor{ID: 1, Admin: true}, project.ID); err != nil {
		t.Fatalf("detail after restore: %v", err)
	}
}

func TestRestorePermissionsAndPurge(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	project := createTestProject(t, service, "eeeeeeee-eeee-4eee-8eee-eeeeeeeeeeee", "Purge Me", 1)
	now := time.Now().UnixMilli()
	if _, err := db.Exec(`INSERT INTO tasks
		(project_id, title, status, priority, created_at, created_by, updated_at, updated_by, version)
		VALUES (?, 'Task', 'todo', 'medium', ?, 1, ?, 1, 1)`, project.ID, now, now); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO progress_logs
		(project_id, author_id, kind, body, created_at) VALUES (?, 1, 'note', 'Log', ?)`, project.ID, now); err != nil {
		t.Fatal(err)
	}
	if err := service.Trash(ctx, Actor{ID: 1, Admin: true}, project.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Restore(ctx, Actor{ID: 2}, project.ID, nil); !errors.Is(err, ErrForbidden) {
		t.Fatalf("member restore = %v", err)
	}
	if err := service.Purge(ctx, Actor{ID: 2}, project.ID); !errors.Is(err, ErrForbidden) {
		t.Fatalf("member purge = %v", err)
	}
	if err := service.Purge(ctx, Actor{ID: 1, Admin: true}, project.ID); err != nil {
		t.Fatal(err)
	}
	var projectRows int
	if err := db.QueryRow("SELECT count(*) FROM projects WHERE id = ?", project.ID).Scan(&projectRows); err != nil {
		t.Fatal(err)
	}
	if projectRows != 0 {
		t.Fatalf("projects rows = %d", projectRows)
	}
	for _, table := range []string{"tasks", "progress_logs", "project_members"} {
		var count int
		if err := db.QueryRow("SELECT count(*) FROM "+table+" WHERE project_id = ?", project.ID).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count != 0 {
			t.Fatalf("%s rows = %d", table, count)
		}
	}
	if err := service.Purge(ctx, Actor{ID: 1, Admin: true}, project.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("purge missing = %v", err)
	}
}

func TestPurgeExpiredTrash(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	oldProject := createTestProject(t, service, "ffffffff-ffff-4fff-8fff-ffffffffffff", "Old", 1)
	newProject := createTestProject(t, service, "abababab-abab-4bab-8bab-abababababab", "New", 1)
	oldAt := time.Date(2026, 12, 1, 9, 0, 0, 0, time.Local).UnixMilli()
	newAt := time.Date(2026, 12, 2, 9, 0, 0, 0, time.Local).UnixMilli()
	if _, err := db.Exec("UPDATE projects SET trashed_at = ?, trashed_by = 1 WHERE id = ?", oldAt, oldProject.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("UPDATE projects SET trashed_at = ?, trashed_by = 1 WHERE id = ?", newAt, newProject.ID); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 31, 3, 0, 0, 0, time.Local)
	purged, err := service.PurgeExpired(ctx, now)
	if err != nil {
		t.Fatal(err)
	}
	if purged != 1 {
		t.Fatalf("purged = %d, want 1", purged)
	}
	var oldCount, newCount int
	if err := db.QueryRow("SELECT count(*) FROM projects WHERE id = ?", oldProject.ID).Scan(&oldCount); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT count(*) FROM projects WHERE id = ?", newProject.ID).Scan(&newCount); err != nil {
		t.Fatal(err)
	}
	if oldCount != 0 || newCount != 1 {
		t.Fatalf("old=%d new=%d", oldCount, newCount)
	}
	var actor any
	if err := db.QueryRow("SELECT actor_id FROM change_log WHERE entity = 'project' AND entity_id = ? AND op = 'purge'", oldProject.ID).Scan(&actor); err != nil {
		t.Fatal(err)
	}
	if actor != nil {
		t.Fatalf("cleanup actor = %#v, want nil", actor)
	}
}
