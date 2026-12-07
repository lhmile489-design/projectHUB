package app

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"projecthub/internal/auth"
)

func TestTaskHTTPCreateUpdateQuickDelete(t *testing.T) {
	handler, db, authService := newTestAppWithAuth(t)
	admin := setupAdmin(t, handler)
	headers := map[string]string{"Cookie": "ph_sid=" + admin}
	if rec := doJSON(t, handler, "POST", "/api/projects", projectCreateBody("22222222-2222-4222-8222-222222222222", "Alpha"), headers); rec.Code != http.StatusCreated {
		t.Fatalf("create project = %d; body=%s", rec.Code, rec.Body)
	}
	now := time.Now().UnixMilli()
	hash, err := auth.HashPassword("member-pass-1234")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO users
		(id, username, username_key, display_name, role, password_hash, must_change_password,
		 created_at, created_by, updated_at, updated_by, version)
		VALUES (2, 'member', 'member', '成员', 'member', ?, 0, ?, 1, ?, 1, 1)`,
		hash, now, now); err != nil {
		t.Fatal(err)
	}

	createBody := `{"requestId":"33333333-3333-4333-8333-333333333333","title":"First task","dueDate":"2026-12-10","assigneeId":2}`
	invalidAssignee := doJSON(t, handler, "POST", "/api/projects/1/tasks", createBody, headers)
	if invalidAssignee.Code != http.StatusBadRequest || !hasFieldPath(t, invalidAssignee, "assigneeId") {
		t.Fatalf("invalid assignee = %d; body=%s", invalidAssignee.Code, invalidAssignee.Body)
	}
	if _, err := db.Exec("INSERT INTO project_members (project_id, user_id, added_at, added_by) VALUES (1, 2, ?, 1)", now); err != nil {
		t.Fatal(err)
	}
	created := doJSON(t, handler, "POST", "/api/projects/1/tasks", createBody, headers)
	if created.Code != http.StatusCreated {
		t.Fatalf("create task = %d; body=%s", created.Code, created.Body)
	}
	var task struct {
		ID                int64  `json:"id"`
		Title             string `json:"title"`
		Priority          string `json:"priority"`
		Status            string `json:"status"`
		AssigneeInProject bool   `json:"assigneeInProject"`
		Version           int64  `json:"version"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &task); err != nil {
		t.Fatal(err)
	}
	if task.Title != "First task" || task.Priority != "medium" || task.Status != "todo" || !task.AssigneeInProject || task.Version != 1 {
		t.Fatalf("task = %#v", task)
	}
	replay := doJSON(t, handler, "POST", "/api/projects/1/tasks", createBody, headers)
	if replay.Code != http.StatusCreated {
		t.Fatalf("replay = %d; body=%s", replay.Code, replay.Body)
	}
	var replayTask struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal(replay.Body.Bytes(), &replayTask); err != nil {
		t.Fatal(err)
	}
	if replayTask.ID != task.ID {
		t.Fatalf("replay id = %d, want %d", replayTask.ID, task.ID)
	}
	var count int
	if err := db.QueryRow("SELECT count(*) FROM tasks").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("tasks = %d, want 1", count)
	}

	detail := doJSON(t, handler, "GET", "/api/projects/1", "", headers)
	if detail.Code != http.StatusOK {
		t.Fatalf("detail = %d; body=%s", detail.Code, detail.Body)
	}
	var detailBody struct {
		Tasks []struct {
			ID int64 `json:"id"`
		} `json:"tasks"`
	}
	if err := json.Unmarshal(detail.Body.Bytes(), &detailBody); err != nil {
		t.Fatal(err)
	}
	if len(detailBody.Tasks) != 1 || detailBody.Tasks[0].ID != task.ID {
		t.Fatalf("detail tasks = %#v", detailBody.Tasks)
	}

	patch := `{"baseVersion":1,"title":"Renamed"}`
	updated := doJSON(t, handler, "PATCH", "/api/tasks/1", patch, headers)
	if updated.Code != http.StatusOK {
		t.Fatalf("update = %d; body=%s", updated.Code, updated.Body)
	}
	stale := doJSON(t, handler, "PATCH", "/api/tasks/1", patch, headers)
	if stale.Code != http.StatusConflict || errorBody(t, stale)["code"] != "VERSION_CONFLICT" {
		t.Fatalf("stale = %d; body=%s", stale.Code, stale.Body)
	}
	done := doJSON(t, handler, "POST", "/api/tasks/1/quick", `{"field":"status","value":"done"}`, headers)
	if done.Code != http.StatusOK {
		t.Fatalf("done = %d; body=%s", done.Code, done.Body)
	}
	var doneBody struct {
		Status      string  `json:"status"`
		CompletedAt *string `json:"completedAt"`
	}
	if err := json.Unmarshal(done.Body.Bytes(), &doneBody); err != nil {
		t.Fatal(err)
	}
	if doneBody.Status != "done" || doneBody.CompletedAt == nil {
		t.Fatalf("done = %#v", doneBody)
	}
	if deleted := doJSON(t, handler, "DELETE", "/api/tasks/1", "", headers); deleted.Code != http.StatusNoContent {
		t.Fatalf("delete = %d; body=%s", deleted.Code, deleted.Body)
	}

	if _, err := db.Exec("DELETE FROM project_members WHERE project_id = 1 AND user_id = 2"); err != nil {
		t.Fatal(err)
	}
	login, err := authService.Login(t.Context(), "member", "member-pass-1234", "test")
	if err != nil {
		t.Fatal(err)
	}
	memberHeaders := map[string]string{"Cookie": "ph_sid=" + login.Token}
	forbidden := doJSON(t, handler, "POST", "/api/projects/1/tasks", `{"requestId":"44444444-4444-4444-8444-444444444444","title":"Nope"}`, memberHeaders)
	if forbidden.Code != http.StatusForbidden {
		t.Fatalf("viewer create = %d; body=%s", forbidden.Code, forbidden.Body)
	}
	if rec := doJSON(t, handler, "POST", "/api/projects/1/trash", "", headers); rec.Code != http.StatusNoContent {
		t.Fatalf("trash = %d; body=%s", rec.Code, rec.Body)
	}
	if trashed := doJSON(t, handler, "POST", "/api/projects/1/tasks", `{"requestId":"55555555-5555-4555-8555-555555555555","title":"Nope"}`, headers); trashed.Code != http.StatusNotFound {
		t.Fatalf("trashed create = %d; body=%s", trashed.Code, trashed.Body)
	}
}
