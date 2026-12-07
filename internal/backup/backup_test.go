package backup

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"projecthub/internal/store"
)

func newTestService(t *testing.T) (*Service, *sql.DB) {
	t.Helper()
	dir := t.TempDir()
	db, err := store.Open(filepath.Join(dir, "app.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := store.Migrate(context.Background(), db, nil); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 6, 10, 0, 0, 0, time.Local)
	service := New(db, dir, func() time.Time { return now }, nil)
	return service, db
}

func TestCreateListAndOpenBackup(t *testing.T) {
	service, db := newTestService(t)
	item, err := service.Create(context.Background(), "manual", 1)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(item.FileName, "projecthub-manual-") || item.SizeBytes <= 0 {
		t.Fatalf("item = %#v", item)
	}
	if _, err := os.Stat(filepath.Join(service.dir(), item.FileName)); err != nil {
		t.Fatal(err)
	}
	list, err := service.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Items) != 1 || list.Items[0].ID != item.ID || list.LastFailure != nil {
		t.Fatalf("list = %#v", list)
	}
	file, opened, err := service.Open(context.Background(), item.ID)
	if err != nil {
		t.Fatal(err)
	}
	_ = file.Close()
	if opened.FileName != item.FileName {
		t.Fatalf("opened = %#v", opened)
	}
	var changes int
	if err := db.QueryRow("SELECT count(*) FROM change_log WHERE entity = 'backup' AND entity_id = ? AND op = 'create'", item.ID).Scan(&changes); err != nil {
		t.Fatal(err)
	}
	if changes != 1 {
		t.Fatalf("backup changes = %d", changes)
	}
	if service.LastSuccessAt(context.Background()) == nil {
		t.Fatal("LastSuccessAt is nil")
	}
}

func TestRetentionKeepsSevenAndMarksRemoved(t *testing.T) {
	service, db := newTestService(t)
	var items []Item
	for index := 0; index < 8; index++ {
		now := time.Date(2026, 12, 6, 10, 0, index, 0, time.Local)
		service.Now = func() time.Time { return now }
		item, err := service.Create(context.Background(), "auto", 0)
		if err != nil {
			t.Fatal(err)
		}
		items = append(items, item)
	}
	list, err := service.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Items) != 7 {
		t.Fatalf("listed backups = %d, want 7", len(list.Items))
	}
	if _, err := os.Stat(filepath.Join(service.dir(), items[0].FileName)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("oldest file still exists: %v", err)
	}
	var removed sql.NullInt64
	if err := db.QueryRow("SELECT removed_at FROM backup_runs WHERE id = ?", items[0].ID).Scan(&removed); err != nil {
		t.Fatal(err)
	}
	if !removed.Valid {
		t.Fatal("oldest row has no removed_at")
	}
}

func TestFailureRecordAndRecovery(t *testing.T) {
	service, _ := newTestService(t)
	service.Backup = func(context.Context, *sql.DB, string) error {
		return errors.New("no space left on device")
	}
	_, err := service.Create(context.Background(), "auto", 0)
	var run *RunError
	if !errors.As(err, &run) || run.Reason != "disk_full" {
		t.Fatalf("failure = %#v", err)
	}
	list, err := service.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if list.LastFailure == nil || !strings.Contains(list.LastFailure.Reason, "磁盘空间不足") {
		t.Fatalf("last failure = %#v", list.LastFailure)
	}
	service.Backup = store.BackupTo
	if _, err := service.Create(context.Background(), "manual", 1); err != nil {
		t.Fatal(err)
	}
	list, err = service.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if list.LastFailure != nil {
		t.Fatalf("last failure after success = %#v", list.LastFailure)
	}
}

func TestBackupsAreSerialized(t *testing.T) {
	service, _ := newTestService(t)
	var wg sync.WaitGroup
	errorsCh := make(chan error, 2)
	for index := 0; index < 2; index++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := service.Create(context.Background(), "manual", 1)
			errorsCh <- err
		}()
	}
	wg.Wait()
	close(errorsCh)
	for err := range errorsCh {
		if err != nil {
			t.Fatal(err)
		}
	}
	list, err := service.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Items) != 2 {
		t.Fatalf("concurrent backups = %d", len(list.Items))
	}
}
