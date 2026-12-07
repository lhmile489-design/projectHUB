package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"projecthub/internal/auth"
	"projecthub/internal/store"
	"projecthub/internal/tasks"
)

func newMyTasksApp(t *testing.T) (http.Handler, *sql.DB) {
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
	now := func() time.Time { return time.Date(2026, 12, 4, 9, 30, 0, 0, time.Local) }
	authService := auth.New(db)
	authService.Now = now
	taskService := tasks.New(db)
	taskService.Now = now
	return New(Deps{
		DB:      db,
		Auth:    authService,
		Tasks:   taskService,
		Log:     slog.New(slog.NewTextHandler(io.Discard, nil)),
		Version: "test",
	}), db
}

func TestMyTasksHTTP(t *testing.T) {
	handler, db := newMyTasksApp(t)
	admin := setupAdmin(t, handler)
	headers := map[string]string{"Cookie": "ph_sid=" + admin}
	if rec := doJSON(t, handler, "POST", "/api/projects", projectCreateBody("22222222-2222-4222-8222-222222222222", "Alpha"), headers); rec.Code != http.StatusCreated {
		t.Fatalf("create project = %d; body=%s", rec.Code, rec.Body)
	}
	createdAt := time.Date(2026, 12, 1, 9, 0, 0, 0, time.Local).UnixMilli()
	for index, due := range []any{"2026-12-02", "2026-12-04", nil} {
		if _, err := db.Exec(`INSERT INTO tasks
			(project_id, title, assignee_id, due_date, priority, status,
			 created_at, created_by, updated_at, updated_by, version)
			VALUES (1, ?, 1, ?, 'medium', 'todo', ?, 1, ?, 1, 1)`,
			"Task "+string(rune('A'+index)), due, createdAt+int64(index), createdAt+int64(index)); err != nil {
			t.Fatal(err)
		}
	}

	rec := doJSON(t, handler, "GET", "/api/me/tasks", "", headers)
	if rec.Code != http.StatusOK {
		t.Fatalf("my tasks = %d; body=%s", rec.Code, rec.Body)
	}
	var open struct {
		Today   string `json:"today"`
		WeekEnd string `json:"weekEnd"`
		Buckets struct {
			Overdue     []struct{ Title string } `json:"overdue"`
			Today       []struct{ Title string } `json:"today"`
			ThisWeek    []struct{ Title string } `json:"thisWeek"`
			Later       []struct{ Title string } `json:"later"`
			Unscheduled []struct{ Title string } `json:"unscheduled"`
		} `json:"buckets"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &open); err != nil {
		t.Fatal(err)
	}
	if open.Today != "2026-12-04" || open.WeekEnd != "2026-12-06" {
		t.Fatalf("today/weekEnd = %q/%q", open.Today, open.WeekEnd)
	}
	if len(open.Buckets.Overdue) != 1 || open.Buckets.Overdue[0].Title != "Task A" {
		t.Fatalf("overdue = %#v", open.Buckets.Overdue)
	}
	if len(open.Buckets.Today) != 1 || open.Buckets.Today[0].Title != "Task B" {
		t.Fatalf("today = %#v", open.Buckets.Today)
	}
	if len(open.Buckets.Unscheduled) != 1 || open.Buckets.Unscheduled[0].Title != "Task C" {
		t.Fatalf("unscheduled = %#v", open.Buckets.Unscheduled)
	}

	done := doJSON(t, handler, "GET", "/api/me/tasks?view=done30", "", headers)
	if done.Code != http.StatusOK {
		t.Fatalf("done30 = %d; body=%s", done.Code, done.Body)
	}
	var doneBody map[string]json.RawMessage
	if err := json.Unmarshal(done.Body.Bytes(), &doneBody); err != nil {
		t.Fatal(err)
	}
	var items []any
	if err := json.Unmarshal(doneBody["items"], &items); err != nil {
		t.Fatalf("items is not an array: %v; body=%s", err, done.Body)
	}
	if len(items) != 0 {
		t.Fatalf("done30 items = %d, want 0", len(items))
	}

	bad := doJSON(t, handler, "GET", "/api/me/tasks?view=weekly", "", headers)
	if bad.Code != http.StatusBadRequest {
		t.Fatalf("invalid view = %d; body=%s", bad.Code, bad.Body)
	}
	body := errorBody(t, bad)
	if body["code"] != "VALIDATION_FAILED" {
		t.Fatalf("error = %#v", body)
	}
	details, ok := body["details"].(map[string]any)
	if !ok {
		t.Fatalf("details = %#v", body["details"])
	}
	fields, ok := details["fields"].([]any)
	if !ok || len(fields) != 1 {
		t.Fatalf("fields = %#v", details["fields"])
	}
	field, ok := fields[0].(map[string]any)
	if !ok || field["path"] != "view" {
		t.Fatalf("field = %#v", fields[0])
	}

	unauthenticated := doJSON(t, handler, "GET", "/api/me/tasks", "", nil)
	if unauthenticated.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated = %d", unauthenticated.Code)
	}
}
