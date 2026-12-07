package jobs

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"projecthub/internal/auth"
	"projecthub/internal/backup"
	"projecthub/internal/store"
)

func newTestDB(t *testing.T) (*sql.DB, time.Time) {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "app.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := store.Migrate(context.Background(), db, nil); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 31, 3, 0, 0, 0, time.Local)
	authService := auth.New(db)
	authService.Now = func() time.Time { return now }
	if _, err := authService.Setup(context.Background(), auth.SetupInput{
		TeamName: "测试团队", Username: "admin", DisplayName: "管理员", Password: strings.Repeat("p", 12),
	}, "11111111-1111-4111-8111-111111111111", "test"); err != nil {
		t.Fatal(err)
	}
	return db, now
}

func TestCleanerPurgesTrashAndSevenDayRows(t *testing.T) {
	db, now := newTestDB(t)
	oldAt := time.Date(2026, 12, 1, 9, 0, 0, 0, time.Local).UnixMilli()
	newAt := time.Date(2026, 12, 2, 9, 0, 0, 0, time.Local).UnixMilli()
	if _, err := db.Exec(`INSERT INTO projects
		(id, group_id, owner_id, name, name_key, status, progress, tags, trashed_at, trashed_by,
		 created_at, created_by, updated_at, updated_by, version)
		VALUES (1, 1, 1, 'Old', 'old', 'active', 0, '[]', ?, 1, ?, 1, ?, 1, 1),
		       (2, 1, 1, 'New', 'new', 'active', 0, '[]', ?, 1, ?, 1, ?, 1, 1)`,
		oldAt, oldAt, oldAt, newAt, newAt, newAt); err != nil {
		t.Fatal(err)
	}
	cutoffOld := now.Add(-8 * 24 * time.Hour).UnixMilli()
	cutoffNew := now.Add(-6 * 24 * time.Hour).UnixMilli()
	if _, err := db.Exec(`INSERT INTO change_log (entity, entity_id, op, at)
		VALUES ('project', 1, 'trash', ?), ('project', 2, 'trash', ?)`, cutoffOld, cutoffNew); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO client_requests (request_id, user_id, entity, entity_id, created_at)
		VALUES ('old-request', 1, 'project', 1, ?), ('new-request', 1, 'project', 2, ?)`,
		cutoffOld, cutoffNew); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO sessions (token_hash, user_id, created_at, last_seen_at)
		VALUES ('old-session', 1, ?, ?), ('new-session', 1, ?, ?)`,
		cutoffOld, cutoffOld, cutoffNew, cutoffNew); err != nil {
		t.Fatal(err)
	}

	cleaner := NewCleaner(db, func() time.Time { return now })
	result, err := cleaner.Run(context.Background(), now)
	if err != nil {
		t.Fatal(err)
	}
	if result.Purged != 1 {
		t.Fatalf("purged = %d, want 1", result.Purged)
	}
	var oldProjects, newProjects int
	if err := db.QueryRow("SELECT count(*) FROM projects WHERE id = 1").Scan(&oldProjects); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT count(*) FROM projects WHERE id = 2").Scan(&newProjects); err != nil {
		t.Fatal(err)
	}
	if oldProjects != 0 || newProjects != 1 {
		t.Fatalf("projects old=%d new=%d", oldProjects, newProjects)
	}
	for _, query := range []string{
		"SELECT count(*) FROM change_log WHERE at = ?",
		"SELECT count(*) FROM client_requests WHERE created_at = ?",
		"SELECT count(*) FROM sessions WHERE last_seen_at = ?",
	} {
		var count int
		if err := db.QueryRow(query, cutoffOld).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count != 0 {
			t.Fatalf("old row remains: %s = %d", query, count)
		}
	}
	var newChange int
	if err := db.QueryRow("SELECT count(*) FROM change_log WHERE at = ?", cutoffNew).Scan(&newChange); err != nil {
		t.Fatal(err)
	}
	if newChange != 1 {
		t.Fatalf("recent change rows = %d, want 1", newChange)
	}
	if result.ChangeLog < 1 || result.ClientRequests != 1 || result.Sessions != 1 {
		t.Fatalf("cleanup result = %#v", result)
	}
}

func TestSchedulerRunsAtThreeOncePerDayAndNotConcurrently(t *testing.T) {
	now := time.Date(2026, 12, 31, 2, 59, 0, 0, time.Local)
	runs := 0
	scheduler := &Scheduler{
		Now: func() time.Time { return now },
		Log: nil,
		Task: func(context.Context, time.Time) (Result, error) {
			runs++
			return Result{}, nil
		},
	}
	if _, err := scheduler.Tick(context.Background(), now); err != nil {
		t.Fatal(err)
	}
	if runs != 0 {
		t.Fatalf("ran before 03:00: %d", runs)
	}
	now = now.Add(time.Minute)
	if _, err := scheduler.Tick(context.Background(), now); err != nil {
		t.Fatal(err)
	}
	if runs != 1 {
		t.Fatalf("runs at 03:00 = %d", runs)
	}
	if _, err := scheduler.Tick(context.Background(), now); err != nil {
		t.Fatal(err)
	}
	if runs != 1 {
		t.Fatalf("same day rerun = %d", runs)
	}
	now = now.AddDate(0, 0, 1)
	if _, err := scheduler.Tick(context.Background(), now); err != nil {
		t.Fatal(err)
	}
	if runs != 2 {
		t.Fatalf("next day runs = %d", runs)
	}

	started := make(chan struct{})
	release := make(chan struct{})
	blocking := &Scheduler{
		Now: func() time.Time { return now },
		Task: func(context.Context, time.Time) (Result, error) {
			close(started)
			<-release
			return Result{}, nil
		},
	}
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		_, _ = blocking.RunOnce(context.Background(), now)
	}()
	<-started
	result, err := blocking.RunOnce(context.Background(), now)
	if err != nil || result != (Result{}) {
		t.Fatalf("concurrent run = %#v, %v", result, err)
	}
	close(release)
	wg.Wait()
}

func TestBackupCatchUpAndDailyAutomatic(t *testing.T) {
	db, initial := newTestDB(t)
	now := initial
	backupService := backup.New(db, t.TempDir(), func() time.Time { return now }, nil)
	scheduler := &Scheduler{
		Now:    func() time.Time { return now },
		Log:    nil,
		Task:   func(context.Context, time.Time) (Result, error) { return Result{}, nil },
		Backup: backupService,
	}
	scheduler.catchUpBackup(context.Background(), now)
	list, err := backupService.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Items) != 1 {
		t.Fatalf("catch-up backups = %d, want 1", len(list.Items))
	}
	now = now.Add(23 * time.Hour)
	scheduler.catchUpBackup(context.Background(), now)
	list, err = backupService.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Items) != 1 {
		t.Fatalf("23h catch-up added a backup: %d", len(list.Items))
	}
	now = now.Add(2 * time.Hour)
	scheduler.catchUpBackup(context.Background(), now)
	list, err = backupService.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Items) != 2 {
		t.Fatalf("overdue catch-up backups = %d, want 2", len(list.Items))
	}

	now = time.Date(2026, 12, 31, 3, 0, 0, 0, time.Local)
	if _, err := scheduler.Tick(context.Background(), now); err != nil {
		t.Fatal(err)
	}
	list, err = backupService.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Items) != 3 {
		t.Fatalf("daily automatic backups = %d, want 3", len(list.Items))
	}
}
