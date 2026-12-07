package logs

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
		       (3, 'viewer', 'viewer', '旁观者', 'member', 'x', 0, ?, 1, ?, 1, 1)`,
		now, now, now, now); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO projects
		(id, group_id, owner_id, name, name_key, status, progress, tags, created_at, created_by, updated_at, updated_by, version)
		VALUES (1, 1, 1, 'Alpha', 'alpha', 'active', 0, '[]', ?, 1, ?, 1, 1)`, now, now); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO project_members (project_id, user_id, added_at, added_by) VALUES (1, 1, ?, 1), (1, 2, ?, 1)", now, now); err != nil {
		t.Fatal(err)
	}
	service := New(db)
	service.Now = func() time.Time { return time.Date(2026, 12, 6, 9, 0, 0, 0, time.Local) }
	return service, db
}

func TestAppendLogDefaultsIdempotencyAndBlocker(t *testing.T) {
	service, db := newTestService(t)
	member := projectaccess.Actor{ID: 2}
	log, err := service.Append(context.Background(), member, 1, "", "  第一条进展  ", "22222222-2222-4222-8222-222222222222")
	if err != nil {
		t.Fatal(err)
	}
	if log.Kind != domain.LogKindNote || log.Body != "第一条进展" || log.Author.ID != 2 {
		t.Fatalf("log = %#v", log)
	}
	replay, err := service.Append(context.Background(), member, 1, "", "第一条进展", "22222222-2222-4222-8222-222222222222")
	if err != nil {
		t.Fatal(err)
	}
	if replay.ID != log.ID {
		t.Fatalf("replay id = %d, want %d", replay.ID, log.ID)
	}
	var count int
	if err := db.QueryRow("SELECT count(*) FROM progress_logs").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("logs = %d, want 1", count)
	}
	if _, err := service.Append(context.Background(), projectaccess.Actor{ID: 3}, 1, "", "nope", "33333333-3333-4333-8333-333333333333"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("viewer append = %v, want ErrForbidden", err)
	}
	if _, err := service.Append(context.Background(), member, 1, "blocker", "卡住了", "44444444-4444-4444-8444-444444444444"); err != nil {
		t.Fatal(err)
	}
	var status string
	var version int64
	if err := db.QueryRow("SELECT status, version FROM projects WHERE id = 1").Scan(&status, &version); err != nil {
		t.Fatal(err)
	}
	if status != "active" || version != 1 {
		t.Fatalf("blocker changed project: %s v%d", status, version)
	}
}

func TestAppendValidation(t *testing.T) {
	service, _ := newTestService(t)
	member := projectaccess.Actor{ID: 2}
	for _, test := range []struct {
		kind, body, path string
	}{
		{"", "", "body"},
		{"", strings.Repeat("x", 4001), "body"},
		{"bad", "body", "kind"},
	} {
		_, err := service.Append(context.Background(), member, 1, test.kind, test.body, "22222222-2222-4222-8222-222222222222")
		if !validationPath(err, test.path) {
			t.Fatalf("kind=%q bodylen=%d err=%#v", test.kind, len(test.body), err)
		}
	}
}

func TestListPaginationAndCursor(t *testing.T) {
	service, db := newTestService(t)
	base := time.Date(2026, 12, 6, 8, 0, 0, 0, time.Local).UnixMilli()
	for i := range 120 {
		created := base + int64(i/3)*1000
		if _, err := db.Exec(`INSERT INTO progress_logs
			(project_id, author_id, kind, body, created_at) VALUES (1, 1, 'note', ?, ?)`,
			"log", created); err != nil {
			t.Fatal(err)
		}
	}
	var all []Log
	before := ""
	for page := range 3 {
		result, err := service.List(context.Background(), projectaccess.Actor{ID: 3}, 1, before, 50)
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, result.Items...)
		if result.NextCursor == nil {
			if page != 2 {
				t.Fatalf("cursor ended on page %d", page)
			}
			break
		}
		before = *result.NextCursor
	}
	if len(all) != 120 {
		t.Fatalf("logs = %d, want 120", len(all))
	}
	seen := map[int64]bool{}
	for i, item := range all {
		if seen[item.ID] {
			t.Fatalf("duplicate log %d", item.ID)
		}
		seen[item.ID] = true
		if i > 0 && all[i-1].createdAtMillis < item.createdAtMillis {
			t.Fatalf("not descending at %d", i)
		}
	}
	if _, err := service.List(context.Background(), projectaccess.Actor{ID: 3}, 1, "bad-cursor", 50); !validationPath(err, "before") {
		t.Fatalf("bad cursor = %#v", err)
	}
	if _, err := service.List(context.Background(), projectaccess.Actor{ID: 3}, 1, "", 0); !validationPath(err, "limit") {
		t.Fatalf("limit 0 = %#v", err)
	}
}

func TestDeletePermissions(t *testing.T) {
	service, db := newTestService(t)
	member := projectaccess.Actor{ID: 2}
	admin := projectaccess.Actor{ID: 1, Admin: true}
	own, err := service.Append(context.Background(), member, 1, "", "own", "22222222-2222-4222-8222-222222222222")
	if err != nil {
		t.Fatal(err)
	}
	other, err := service.Append(context.Background(), admin, 1, "", "other", "33333333-3333-4333-8333-333333333333")
	if err != nil {
		t.Fatal(err)
	}
	if err := service.Delete(context.Background(), member, other.ID); !errors.Is(err, ErrForbidden) {
		t.Fatalf("member delete other = %v", err)
	}
	if err := service.Delete(context.Background(), projectaccess.Actor{ID: 1}, own.ID); !errors.Is(err, ErrForbidden) {
		t.Fatalf("owner delete other = %v", err)
	}
	ownerOwn, err := service.Append(context.Background(), projectaccess.Actor{ID: 1}, 1, "", "owner own", "44444444-4444-4444-8444-444444444444")
	if err != nil {
		t.Fatal(err)
	}
	if err := service.Delete(context.Background(), projectaccess.Actor{ID: 1}, ownerOwn.ID); err != nil {
		t.Fatalf("owner delete own = %v", err)
	}
	if err := service.Delete(context.Background(), member, own.ID); err != nil {
		t.Fatal(err)
	}
	if err := service.Delete(context.Background(), admin, other.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("DELETE FROM project_members WHERE project_id = 1 AND user_id = 2"); err != nil {
		t.Fatal(err)
	}
	remaining, err := service.Append(context.Background(), admin, 1, "", "remaining", "55555555-5555-4555-8555-555555555555")
	if err != nil {
		t.Fatal(err)
	}
	if err := service.Delete(context.Background(), projectaccess.Actor{ID: 2}, remaining.ID); !errors.Is(err, ErrForbidden) {
		t.Fatalf("removed author delete = %v", err)
	}
}

func TestTrashedProjectLogs(t *testing.T) {
	service, db := newTestService(t)
	now := time.Now().UnixMilli()
	if _, err := db.Exec("UPDATE projects SET trashed_at = ?, trashed_by = 1 WHERE id = 1", now); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Append(context.Background(), projectaccess.Actor{ID: 2}, 1, "", "nope", "22222222-2222-4222-8222-222222222222"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("append trashed = %v", err)
	}
	if _, err := service.List(context.Background(), projectaccess.Actor{ID: 2}, 1, "", 50); !errors.Is(err, ErrNotFound) {
		t.Fatalf("list trashed = %v", err)
	}
}

func validationPath(err error, path string) bool {
	var validation *auth.ValidationError
	if !errors.As(err, &validation) {
		return false
	}
	for _, field := range validation.Fields {
		if field.Path == path {
			return true
		}
	}
	return false
}
