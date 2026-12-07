package app

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestLogHTTPAppendListDetailAndDelete(t *testing.T) {
	handler, db, _ := newTestAppWithAuth(t)
	admin := setupAdmin(t, handler)
	headers := map[string]string{"Cookie": "ph_sid=" + admin}
	if rec := doJSON(t, handler, "POST", "/api/projects", projectCreateBody("22222222-2222-4222-8222-222222222222", "Alpha"), headers); rec.Code != http.StatusCreated {
		t.Fatalf("create project = %d; body=%s", rec.Code, rec.Body)
	}
	body := `{"requestId":"33333333-3333-4333-8333-333333333333","kind":"blocker","body":"生产环境 Kafka ACL 审批卡住"}`
	created := doJSON(t, handler, "POST", "/api/projects/1/logs", body, headers)
	if created.Code != http.StatusCreated {
		t.Fatalf("append = %d; body=%s", created.Code, created.Body)
	}
	var item struct {
		ID        int64  `json:"id"`
		Kind      string `json:"kind"`
		Body      string `json:"body"`
		ProjectID int64  `json:"projectId"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &item); err != nil {
		t.Fatal(err)
	}
	if item.Kind != "blocker" || item.ProjectID != 1 || item.Body == "" {
		t.Fatalf("log = %#v", item)
	}
	replay := doJSON(t, handler, "POST", "/api/projects/1/logs", body, headers)
	if replay.Code != http.StatusCreated {
		t.Fatalf("replay = %d; body=%s", replay.Code, replay.Body)
	}
	var count int
	if err := db.QueryRow("SELECT count(*) FROM progress_logs").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("logs = %d, want 1", count)
	}
	var status string
	var version int64
	if err := db.QueryRow("SELECT status, version FROM projects WHERE id = 1").Scan(&status, &version); err != nil {
		t.Fatal(err)
	}
	if status != "active" || version != 1 {
		t.Fatalf("blocker changed project: %s v%d", status, version)
	}

	list := doJSON(t, handler, "GET", "/api/projects/1/logs?limit=50", "", headers)
	if list.Code != http.StatusOK {
		t.Fatalf("list = %d; body=%s", list.Code, list.Body)
	}
	var page struct {
		Items []struct {
			ID int64 `json:"id"`
		} `json:"items"`
	}
	if err := json.Unmarshal(list.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 1 || page.Items[0].ID != item.ID {
		t.Fatalf("items = %#v", page.Items)
	}
	detail := doJSON(t, handler, "GET", "/api/projects/1", "", headers)
	if detail.Code != http.StatusOK {
		t.Fatalf("detail = %d; body=%s", detail.Code, detail.Body)
	}
	var detailBody struct {
		Logs struct {
			Items []struct {
				ID int64 `json:"id"`
			} `json:"items"`
		} `json:"logs"`
	}
	if err := json.Unmarshal(detail.Body.Bytes(), &detailBody); err != nil {
		t.Fatal(err)
	}
	if len(detailBody.Logs.Items) != 1 || detailBody.Logs.Items[0].ID != item.ID {
		t.Fatalf("detail logs = %#v", detailBody.Logs)
	}

	if bad := doJSON(t, handler, "GET", "/api/projects/1/logs?before=bad-cursor", "", headers); bad.Code != http.StatusBadRequest || !hasFieldPath(t, bad, "before") {
		t.Fatalf("bad cursor = %d; body=%s", bad.Code, bad.Body)
	}
	if zero := doJSON(t, handler, "GET", "/api/projects/1/logs?limit=0", "", headers); zero.Code != http.StatusBadRequest || !hasFieldPath(t, zero, "limit") {
		t.Fatalf("limit zero = %d; body=%s", zero.Code, zero.Body)
	}
	if deleted := doJSON(t, handler, "DELETE", "/api/tasks/1", "", headers); deleted.Code == http.StatusNoContent {
		t.Fatal("task delete should not match log route")
	}
	if deleted := doJSON(t, handler, "DELETE", "/api/logs/1", "", headers); deleted.Code != http.StatusNoContent {
		t.Fatalf("delete = %d; body=%s", deleted.Code, deleted.Body)
	}
}
