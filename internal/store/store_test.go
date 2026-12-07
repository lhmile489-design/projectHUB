package store

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
)

const userInsert = `INSERT INTO users
	(id, username, username_key, display_name, role, password_hash, must_change_password,
	 created_at, created_by, updated_at, updated_by, version)
	VALUES (1, 'alice', 'alice', 'Alice', 'admin', 'hash', 0, 1, NULL, 1, 1, 1)`

func openTestDB(t *testing.T) (*sql.DB, string) {
	t.Helper()
	dir := t.TempDir()
	db, err := Open(filepath.Join(dir, "app.sqlite"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("close db: %v", err)
		}
	})
	return db, dir
}

func mustExec(t *testing.T, db *sql.DB, query string, args ...any) {
	t.Helper()
	if _, err := db.Exec(query, args...); err != nil {
		t.Fatalf("exec %q: %v", query, err)
	}
}

func execExpectError(t *testing.T, db *sql.DB, query string, args ...any) {
	t.Helper()
	if _, err := db.Exec(query, args...); err == nil {
		t.Fatalf("exec %q succeeded, want constraint error", query)
	}
}

func countRows(t *testing.T, db *sql.DB, table string) int {
	t.Helper()
	var count int
	if err := db.QueryRow("SELECT count(*) FROM " + table).Scan(&count); err != nil {
		t.Fatalf("count %s: %v", table, err)
	}
	return count
}

func seedBase(t *testing.T, db *sql.DB) {
	t.Helper()
	mustExec(t, db, userInsert)
	mustExec(t, db, `INSERT INTO groups
		(id, name, name_key, sort_order, created_at, created_by, updated_at, updated_by, version)
		VALUES (1, 'Group', 'group', 1, 1, 1, 1, 1, 1)`)
	mustExec(t, db, `INSERT INTO projects
		(id, group_id, owner_id, name, name_key, status, progress, start_date, due_date, tags,
		 created_at, created_by, updated_at, updated_by, version)
		VALUES (1, 1, 1, 'Project', 'project', 'active', 0, '2026-12-01', '2026-12-10', '[]',
		        1, 1, 1, 1, 1)`)
}

func tableNames(t *testing.T, db *sql.DB) map[string]bool {
	t.Helper()
	rows, err := db.Query(`SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%'`)
	if err != nil {
		t.Fatalf("query tables: %v", err)
	}
	defer func() {
		if err := rows.Close(); err != nil {
			t.Errorf("close table rows: %v", err)
		}
	}()
	names := make(map[string]bool)
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		names[name] = true
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return names
}

func indexNames(t *testing.T, db *sql.DB) map[string]bool {
	t.Helper()
	rows, err := db.Query(`SELECT name FROM sqlite_master WHERE type = 'index' AND name NOT LIKE 'sqlite_%'`)
	if err != nil {
		t.Fatalf("query indexes: %v", err)
	}
	defer func() {
		if err := rows.Close(); err != nil {
			t.Errorf("close index rows: %v", err)
		}
	}()
	names := make(map[string]bool)
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		names[name] = true
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return names
}

func TestMigrateCreatesAllTablesAndIndexes(t *testing.T) {
	db, _ := openTestDB(t)
	applied, err := Migrate(context.Background(), db, nil)
	if err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	if len(applied) != 1 || applied[0] != "0001_init.sql" {
		t.Fatalf("applied = %v", applied)
	}

	tables := tableNames(t, db)
	for _, name := range []string{
		"workspace", "users", "sessions", "groups", "projects", "project_members",
		"tasks", "progress_logs", "change_log", "client_requests", "backup_runs", "schema_migrations",
	} {
		if !tables[name] {
			t.Errorf("table %s is missing", name)
		}
	}
	if len(tables) != 12 {
		t.Errorf("table count = %d, want 12: %v", len(tables), tables)
	}

	indexes := indexNames(t, db)
	for _, name := range []string{
		"ix_sessions_user",
		"ux_projects_name_active", "ix_projects_group", "ix_projects_owner", "ix_projects_trashed",
		"ix_project_members_user",
		"ix_tasks_project", "ix_tasks_assignee", "ix_tasks_due_open",
		"ix_progress_logs_project", "ix_change_log_at", "ix_client_requests_created_at",
	} {
		if !indexes[name] {
			t.Errorf("index %s is missing", name)
		}
	}
	if countRows(t, db, "schema_migrations") != 1 {
		t.Errorf("schema_migrations row count = %d, want 1", countRows(t, db, "schema_migrations"))
	}
}

func TestChecksumNormalizesLineEndings(t *testing.T) {
	db, _ := openTestDB(t)
	crlf := fstest.MapFS{
		"0001_init.sql": &fstest.MapFile{Data: []byte("CREATE TABLE a (id INTEGER PRIMARY KEY);\r\n")},
	}
	if _, err := migrateFS(context.Background(), db, crlf, nil); err != nil {
		t.Fatal(err)
	}
	lf := fstest.MapFS{
		"0001_init.sql": &fstest.MapFile{Data: []byte("CREATE TABLE a (id INTEGER PRIMARY KEY);\n")},
	}
	applied, err := migrateFS(context.Background(), db, lf, nil)
	if err != nil {
		t.Fatalf("line-ending normalization failed: %v", err)
	}
	if len(applied) != 0 {
		t.Fatalf("applied = %v, want none", applied)
	}
}

func TestMigrateIsIdempotent(t *testing.T) {
	db, _ := openTestDB(t)
	if _, err := Migrate(context.Background(), db, nil); err != nil {
		t.Fatal(err)
	}
	applied, err := Migrate(context.Background(), db, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(applied) != 0 {
		t.Fatalf("second Migrate applied = %v, want none", applied)
	}
	if countRows(t, db, "schema_migrations") != 1 {
		t.Fatalf("migration row duplicated")
	}
}

func TestMigrateRejectsChecksumMismatch(t *testing.T) {
	db, _ := openTestDB(t)
	if _, err := Migrate(context.Background(), db, nil); err != nil {
		t.Fatal(err)
	}
	mustExec(t, db, `UPDATE schema_migrations SET checksum = 'tampered' WHERE version = 1`)
	_, err := Migrate(context.Background(), db, nil)
	if !errors.Is(err, ErrChecksumMismatch) {
		t.Fatalf("error = %v, want ErrChecksumMismatch", err)
	}
}

func TestMigrateBeforeOnlyWhenUpgrading(t *testing.T) {
	db, _ := openTestDB(t)
	first := fstest.MapFS{
		"0001_init.sql": &fstest.MapFile{Data: []byte("CREATE TABLE a (id INTEGER PRIMARY KEY);\n")},
	}
	called := 0
	if _, err := migrateFS(context.Background(), db, first, func([]string) error {
		called++
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if called != 0 {
		t.Fatalf("before called %d times on a fresh database, want 0", called)
	}

	second := fstest.MapFS{
		"0001_init.sql": &fstest.MapFile{Data: []byte("CREATE TABLE a (id INTEGER PRIMARY KEY);\n")},
		"0002_add.sql":  &fstest.MapFile{Data: []byte("CREATE TABLE b (id INTEGER PRIMARY KEY);\n")},
	}
	pendingSeen := []string(nil)
	applied, err := migrateFS(context.Background(), db, second, func(pending []string) error {
		called++
		pendingSeen = append([]string(nil), pending...)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if called != 1 {
		t.Fatalf("before called %d times, want 1", called)
	}
	if len(pendingSeen) != 1 || pendingSeen[0] != "0002_add.sql" {
		t.Fatalf("pending = %v", pendingSeen)
	}
	if len(applied) != 1 || applied[0] != "0002_add.sql" {
		t.Fatalf("applied = %v", applied)
	}
}

func TestMigrateRollsBackFailedSQL(t *testing.T) {
	db, _ := openTestDB(t)
	files := fstest.MapFS{
		"0001_init.sql": &fstest.MapFile{Data: []byte("CREATE TABLE good (id INTEGER);\nCREATE TABLE bad (;")},
	}
	if _, err := migrateFS(context.Background(), db, files, nil); err == nil {
		t.Fatal("migrate accepted invalid SQL")
	}
	if tableNames(t, db)["good"] {
		t.Fatal("failed migration left the good table behind")
	}
	if countRows(t, db, "schema_migrations") != 0 {
		t.Fatal("failed migration recorded a schema_migrations row")
	}
}

func TestConstraints(t *testing.T) {
	t.Run("workspace id must be 1", func(t *testing.T) {
		db, _ := openTestDB(t)
		if _, err := Migrate(context.Background(), db, nil); err != nil {
			t.Fatal(err)
		}
		mustExec(t, db, userInsert)
		execExpectError(t, db, `INSERT INTO workspace (id, team_name, initialized_at, updated_at, updated_by)
			VALUES (2, 'Team', 1, 1, 1)`)
	})

	t.Run("username_key unique", func(t *testing.T) {
		db, _ := openTestDB(t)
		if _, err := Migrate(context.Background(), db, nil); err != nil {
			t.Fatal(err)
		}
		mustExec(t, db, userInsert)
		execExpectError(t, db, `INSERT INTO users
			(id, username, username_key, display_name, role, password_hash, must_change_password,
			 created_at, created_by, updated_at, updated_by, version)
			VALUES (2, 'other', 'alice', 'Other', 'member', 'hash', 1, 1, 1, 1, 1, 1)`)
	})

	t.Run("progress between 0 and 100", func(t *testing.T) {
		db, _ := openTestDB(t)
		if _, err := Migrate(context.Background(), db, nil); err != nil {
			t.Fatal(err)
		}
		seedBase(t, db)
		execExpectError(t, db, `INSERT INTO projects
			(id, group_id, owner_id, name, name_key, status, progress, tags, created_at, created_by, updated_at, updated_by)
			VALUES (2, 1, 1, 'Other', 'other', 'active', 101, '[]', 1, 1, 1, 1)`)
	})

	t.Run("due date before start date", func(t *testing.T) {
		db, _ := openTestDB(t)
		if _, err := Migrate(context.Background(), db, nil); err != nil {
			t.Fatal(err)
		}
		seedBase(t, db)
		execExpectError(t, db, `INSERT INTO projects
			(id, group_id, owner_id, name, name_key, status, progress, start_date, due_date, tags,
			 created_at, created_by, updated_at, updated_by)
			VALUES (2, 1, 1, 'Other', 'other', 'active', 0, '2026-12-10', '2026-12-01', '[]', 1, 1, 1, 1)`)
	})

	t.Run("link must be http or https", func(t *testing.T) {
		db, _ := openTestDB(t)
		if _, err := Migrate(context.Background(), db, nil); err != nil {
			t.Fatal(err)
		}
		seedBase(t, db)
		execExpectError(t, db, `INSERT INTO projects
			(id, group_id, owner_id, name, name_key, status, progress, link, tags,
			 created_at, created_by, updated_at, updated_by)
			VALUES (2, 1, 1, 'Other', 'other', 'active', 0, 'javascript:alert(1)', '[]', 1, 1, 1, 1)`)
	})

	t.Run("active project names are unique, trashed names are not", func(t *testing.T) {
		db, _ := openTestDB(t)
		if _, err := Migrate(context.Background(), db, nil); err != nil {
			t.Fatal(err)
		}
		seedBase(t, db)
		execExpectError(t, db, `INSERT INTO projects
			(id, group_id, owner_id, name, name_key, status, progress, tags, created_at, created_by, updated_at, updated_by)
			VALUES (2, 1, 1, 'Project 2', 'project', 'active', 0, '[]', 1, 1, 1, 1)`)
		mustExec(t, db, `UPDATE projects SET trashed_at = 1, trashed_by = 1 WHERE id = 1`)
		mustExec(t, db, `INSERT INTO projects
			(id, group_id, owner_id, name, name_key, status, progress, tags, created_at, created_by, updated_at, updated_by)
			VALUES (2, 1, 1, 'Project 2', 'project', 'active', 0, '[]', 1, 1, 1, 1)`)
	})

	t.Run("done tasks need completion fields", func(t *testing.T) {
		db, _ := openTestDB(t)
		if _, err := Migrate(context.Background(), db, nil); err != nil {
			t.Fatal(err)
		}
		seedBase(t, db)
		execExpectError(t, db, `INSERT INTO tasks
			(id, project_id, title, status, created_at, created_by, updated_at, updated_by)
			VALUES (1, 1, 'Task', 'done', 1, 1, 1, 1)`)
	})

	t.Run("tags must be a JSON array", func(t *testing.T) {
		db, _ := openTestDB(t)
		if _, err := Migrate(context.Background(), db, nil); err != nil {
			t.Fatal(err)
		}
		seedBase(t, db)
		execExpectError(t, db, `INSERT INTO projects
			(id, group_id, owner_id, name, name_key, status, progress, tags, created_at, created_by, updated_at, updated_by)
			VALUES (2, 1, 1, 'Other', 'other', 'active', 0, '{}', 1, 1, 1, 1)`)
	})

	t.Run("deleting a project cascades tasks, logs and members", func(t *testing.T) {
		db, _ := openTestDB(t)
		if _, err := Migrate(context.Background(), db, nil); err != nil {
			t.Fatal(err)
		}
		seedBase(t, db)
		mustExec(t, db, `INSERT INTO project_members (project_id, user_id, added_at, added_by)
			VALUES (1, 1, 1, 1)`)
		mustExec(t, db, `INSERT INTO tasks (id, project_id, title, created_at, created_by, updated_at, updated_by)
			VALUES (1, 1, 'Task', 1, 1, 1, 1)`)
		mustExec(t, db, `INSERT INTO progress_logs (id, project_id, author_id, body, created_at)
			VALUES (1, 1, 1, 'Log', 1)`)
		mustExec(t, db, `DELETE FROM projects WHERE id = 1`)
		for _, table := range []string{"project_members", "tasks", "progress_logs"} {
			if countRows(t, db, table) != 0 {
				t.Errorf("%s still has rows after cascade", table)
			}
		}
	})
}

func TestTxRollsBackOnError(t *testing.T) {
	db, _ := openTestDB(t)
	if _, err := Migrate(context.Background(), db, nil); err != nil {
		t.Fatal(err)
	}
	mustExec(t, db, userInsert)
	wantErr := errors.New("stop")
	err := Tx(context.Background(), db, func(tx *sql.Tx) error {
		if _, err := tx.Exec(`INSERT INTO users
			(id, username, username_key, display_name, role, password_hash, must_change_password,
			 created_at, created_by, updated_at, updated_by, version)
			VALUES (2, 'bob', 'bob', 'Bob', 'member', 'hash', 1, 1, 1, 1, 1, 1)`); err != nil {
			return err
		}
		return wantErr
	})
	if !errors.Is(err, wantErr) {
		t.Fatalf("Tx error = %v, want original error", err)
	}
	if countRows(t, db, "users") != 1 {
		t.Fatal("Tx left a row after an error")
	}
}

func TestRecordChangeIncrementsSequence(t *testing.T) {
	db, _ := openTestDB(t)
	if _, err := Migrate(context.Background(), db, nil); err != nil {
		t.Fatal(err)
	}
	var first, second int64
	if err := Tx(context.Background(), db, func(tx *sql.Tx) error {
		var err error
		first, err = RecordChange(context.Background(), tx, Change{Entity: "project", EntityID: 1, Op: "create"})
		if err != nil {
			return err
		}
		second, err = RecordChange(context.Background(), tx, Change{Entity: "project", EntityID: 1, Op: "update"})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if second != first+1 {
		t.Fatalf("change seq = %d then %d, want increasing", first, second)
	}
}

func TestWithIdempotency(t *testing.T) {
	db, _ := openTestDB(t)
	if _, err := Migrate(context.Background(), db, nil); err != nil {
		t.Fatal(err)
	}
	key := IdemKey{RequestID: "req-1", UserID: 1, Entity: "user"}
	var firstID int64
	err := Tx(context.Background(), db, func(tx *sql.Tx) error {
		id, replayed, err := WithIdempotency(context.Background(), tx, key, func() (int64, error) {
			if _, err := tx.Exec(`INSERT INTO users
				(id, username, username_key, display_name, role, password_hash, must_change_password,
				 created_at, created_by, updated_at, updated_by, version)
				VALUES (2, 'bob', 'bob', 'Bob', 'member', 'hash', 1, 1, NULL, 1, 2, 1)`); err != nil {
				return 0, err
			}
			return 2, nil
		})
		firstID = id
		if err != nil || replayed {
			t.Fatalf("first call id=%d replayed=%v err=%v", id, replayed, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	var secondID int64
	err = Tx(context.Background(), db, func(tx *sql.Tx) error {
		id, replayed, err := WithIdempotency(context.Background(), tx, key, func() (int64, error) {
			t.Fatal("create called on replay")
			return 0, nil
		})
		secondID = id
		if err != nil || !replayed {
			t.Fatalf("second call id=%d replayed=%v err=%v", id, replayed, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if secondID != firstID {
		t.Fatalf("id = %d then %d, want same", firstID, secondID)
	}
	if countRows(t, db, "users") != 1 || countRows(t, db, "client_requests") != 1 {
		t.Fatal("idempotent replay created extra rows")
	}
}

func TestBackupTo(t *testing.T) {
	db, dir := openTestDB(t)
	if _, err := Migrate(context.Background(), db, nil); err != nil {
		t.Fatal(err)
	}
	seedBase(t, db)
	path := filepath.Join(dir, "backup.sqlite")
	if err := BackupTo(context.Background(), db, path); err != nil {
		t.Fatalf("BackupTo: %v", err)
	}
	backup, err := Open(path)
	if err != nil {
		t.Fatalf("open backup: %v", err)
	}
	defer func() {
		if err := backup.Close(); err != nil {
			t.Errorf("close backup: %v", err)
		}
	}()
	if err := QuickCheck(context.Background(), backup); err != nil {
		t.Fatalf("backup integrity: %v", err)
	}
	if countRows(t, backup, "users") != 1 {
		t.Fatal("backup does not contain seeded data")
	}
}

func TestQuickCheckRejectsCorruptFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "app.sqlite")
	original := bytes.Repeat([]byte("corrupt-database"), 256)
	if err := os.WriteFile(path, original, 0o644); err != nil {
		t.Fatal(err)
	}
	db, err := Open(path)
	if err != nil {
		return
	}
	defer func() {
		if err := db.Close(); err != nil {
			t.Errorf("close db: %v", err)
		}
	}()
	if err := QuickCheck(context.Background(), db); err == nil {
		t.Fatal("QuickCheck accepted a corrupt database")
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(original, after) {
		t.Fatal("QuickCheck changed the corrupt database file")
	}
}
