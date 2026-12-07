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
	"projecthub/internal/projects"
	"projecthub/internal/store"
	"projecthub/internal/tasks"
	"projecthub/internal/views"
)

func newOverviewApp(t *testing.T) (http.Handler, *sql.DB) {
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
	projectService := projects.New(db)
	projectService.Now = now
	taskService := tasks.New(db)
	taskService.Now = now
	viewService := views.New(projectService, taskService)
	viewService.Now = now
	return New(Deps{
		DB:       db,
		Auth:     authService,
		Projects: projectService,
		Tasks:    taskService,
		Views:    viewService,
		Log:      slog.New(slog.NewTextHandler(io.Discard, nil)),
		Version:  "test",
	}), db
}

func TestOverviewHTTP(t *testing.T) {
	handler, _ := newOverviewApp(t)

	if pre := doJSON(t, handler, "GET", "/api/overview", "", nil); pre.Code != http.StatusConflict {
		t.Fatalf("uninitialized overview = %d; body=%s", pre.Code, pre.Body)
	}

	admin := setupAdmin(t, handler)
	headers := map[string]string{"Cookie": "ph_sid=" + admin}
	empty := doJSON(t, handler, "GET", "/api/overview", "", headers)
	if empty.Code != http.StatusOK {
		t.Fatalf("empty overview = %d; body=%s", empty.Code, empty.Body)
	}
	var emptyBody struct {
		Today      string `json:"today"`
		Conclusion struct {
			Kind  string `json:"kind"`
			Total int    `json:"total"`
		} `json:"conclusion"`
		Attention struct {
			Items []any `json:"items"`
			Total int   `json:"total"`
		} `json:"attention"`
		DueThisWeek []any `json:"dueThisWeek"`
		MyTasks     []any `json:"myTasks"`
	}
	if err := json.Unmarshal(empty.Body.Bytes(), &emptyBody); err != nil {
		t.Fatal(err)
	}
	if emptyBody.Today != "2026-12-04" || emptyBody.Conclusion.Kind != "empty" || emptyBody.Conclusion.Total != 0 {
		t.Fatalf("empty overview = %#v", emptyBody)
	}
	if emptyBody.Attention.Items == nil || emptyBody.DueThisWeek == nil || emptyBody.MyTasks == nil {
		t.Fatalf("empty lists must be arrays: %s", empty.Body)
	}

	projectBody := `{"requestId":"22222222-2222-4222-8222-222222222222","name":"Alpha","groupId":1,"status":"active","progress":0,"startDate":"2026-12-04","dueDate":"2026-12-18"}`
	if rec := doJSON(t, handler, "POST", "/api/projects", projectBody, headers); rec.Code != http.StatusCreated {
		t.Fatalf("create project = %d; body=%s", rec.Code, rec.Body)
	}
	if rec := doJSON(t, handler, "POST", "/api/projects/1/tasks", `{"requestId":"33333333-3333-4333-8333-333333333333","title":"Today","assigneeId":1,"dueDate":"2026-12-04"}`, headers); rec.Code != http.StatusCreated {
		t.Fatalf("create task = %d; body=%s", rec.Code, rec.Body)
	}

	full := doJSON(t, handler, "GET", "/api/overview", "", headers)
	if full.Code != http.StatusOK {
		t.Fatalf("overview = %d; body=%s", full.Code, full.Body)
	}
	var body struct {
		KPIs struct {
			TotalProjects   int  `json:"totalProjects"`
			ActiveProjects  int  `json:"activeProjects"`
			MyOpenTasks     int  `json:"myOpenTasks"`
			MyDueTodayTasks int  `json:"myDueTodayTasks"`
			AvgProgress     *int `json:"avgProgress"`
		} `json:"kpis"`
		Conclusion struct {
			Kind string `json:"kind"`
		} `json:"conclusion"`
		MyTasks []struct {
			Title string `json:"title"`
		} `json:"myTasks"`
	}
	if err := json.Unmarshal(full.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.KPIs.TotalProjects != 1 || body.KPIs.ActiveProjects != 1 || body.KPIs.MyOpenTasks != 1 || body.KPIs.MyDueTodayTasks != 1 {
		t.Fatalf("kpis = %#v", body.KPIs)
	}
	if body.KPIs.AvgProgress == nil || *body.KPIs.AvgProgress != 0 {
		t.Fatalf("avgProgress = %#v", body.KPIs.AvgProgress)
	}
	if body.Conclusion.Kind != "normal" {
		t.Fatalf("conclusion = %#v", body.Conclusion)
	}
	if len(body.MyTasks) != 1 || body.MyTasks[0].Title != "Today" {
		t.Fatalf("myTasks = %#v", body.MyTasks)
	}

	if unauth := doJSON(t, handler, "GET", "/api/overview", "", nil); unauth.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated overview = %d", unauth.Code)
	}
}
