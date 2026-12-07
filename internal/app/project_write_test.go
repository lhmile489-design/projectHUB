package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func projectCreateBody(requestID, name string) string {
	encoded, err := json.Marshal(map[string]any{
		"requestId": requestID,
		"name":      name,
		"groupId":   1,
		"status":    "active",
		"progress":  10,
		"startDate": "2026-10-01",
		"dueDate":   "2026-10-31",
		"tags":      []string{"平台"},
	})
	if err != nil {
		panic(err)
	}
	return string(encoded)
}

func TestCreateProjectHTTPAndValidation(t *testing.T) {
	handler, db, _ := newTestAppWithAuth(t)
	admin := setupAdmin(t, handler)
	headers := map[string]string{"Cookie": "ph_sid=" + admin}

	rec := doJSON(t, handler, "POST", "/api/projects", projectCreateBody("22222222-2222-4222-8222-222222222222", "Alpha"), headers)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create = %d; body=%s", rec.Code, rec.Body)
	}
	var detail struct {
		ID        int64   `json:"id"`
		Name      string  `json:"name"`
		Version   int64   `json:"version"`
		Role      string  `json:"role"`
		MemberIDs []int64 `json:"memberIds"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &detail); err != nil {
		t.Fatal(err)
	}
	if detail.Name != "Alpha" || detail.Version != 1 || detail.Role != "admin" || len(detail.MemberIDs) != 1 || detail.MemberIDs[0] != 1 {
		t.Fatalf("detail = %#v", detail)
	}
	replay := doJSON(t, handler, "POST", "/api/projects", projectCreateBody("22222222-2222-4222-8222-222222222222", "Alpha"), headers)
	if replay.Code != http.StatusCreated {
		t.Fatalf("replay = %d; body=%s", replay.Code, replay.Body)
	}
	var rows int
	if err := db.QueryRow("SELECT count(*) FROM projects").Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if rows != 1 {
		t.Fatalf("projects = %d, want 1", rows)
	}

	duplicate := doJSON(t, handler, "POST", "/api/projects", projectCreateBody("33333333-3333-4333-8333-333333333333", "alpha"), headers)
	if duplicate.Code != http.StatusConflict {
		t.Fatalf("duplicate = %d; body=%s", duplicate.Code, duplicate.Body)
	}
	if errorBody(t, duplicate)["code"] != "NAME_TAKEN" {
		t.Fatalf("duplicate body = %s", duplicate.Body)
	}

	badLink, _ := json.Marshal(map[string]any{
		"requestId": "44444444-4444-4444-8444-444444444444", "name": "Bad Link", "groupId": 1,
		"startDate": "2026-10-01", "dueDate": "2026-10-31", "link": "javascript:alert(1)",
	})
	linkRec := doJSON(t, handler, "POST", "/api/projects", string(badLink), headers)
	if linkRec.Code != http.StatusBadRequest {
		t.Fatalf("bad link = %d; body=%s", linkRec.Code, linkRec.Body)
	}
	if !hasFieldPath(t, linkRec, "link") {
		t.Fatalf("bad link fields = %s", linkRec.Body)
	}

	badDates, _ := json.Marshal(map[string]any{
		"requestId": "55555555-5555-4555-8555-555555555555", "name": "Bad Dates", "groupId": 1,
		"startDate": "2026-10-10", "dueDate": "2026-10-09",
	})
	dateRec := doJSON(t, handler, "POST", "/api/projects", string(badDates), headers)
	if dateRec.Code != http.StatusBadRequest || !hasFieldPath(t, dateRec, "dueDate") {
		t.Fatalf("bad dates = %d; body=%s", dateRec.Code, dateRec.Body)
	}
}

func TestUpdateProjectHTTPConflictsAndDoneConfirm(t *testing.T) {
	handler, db, _ := newTestAppWithAuth(t)
	admin := setupAdmin(t, handler)
	headers := map[string]string{"Cookie": "ph_sid=" + admin}
	created := doJSON(t, handler, "POST", "/api/projects", projectCreateBody("22222222-2222-4222-8222-222222222222", "Alpha"), headers)
	var detail struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &detail); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UnixMilli()
	if _, err := db.Exec(`INSERT INTO tasks
		(project_id, title, status, priority, created_at, created_by, updated_at, updated_by, version)
		VALUES (?, 'open 1', 'todo', 'medium', ?, 1, ?, 1, 1), (?, 'open 2', 'doing', 'medium', ?, 1, ?, 1, 1)`,
		detail.ID, now, now, detail.ID, now, now); err != nil {
		t.Fatal(err)
	}

	patch, _ := json.Marshal(map[string]any{"baseVersion": 1, "name": "Alpha Updated", "progress": 40})
	updated := doJSON(t, handler, "PATCH", "/api/projects/1", string(patch), headers)
	if updated.Code != http.StatusOK {
		t.Fatalf("update = %d; body=%s", updated.Code, updated.Body)
	}
	stale := doJSON(t, handler, "PATCH", "/api/projects/1", string(patch), headers)
	if stale.Code != http.StatusConflict {
		t.Fatalf("stale = %d; body=%s", stale.Code, stale.Body)
	}
	if errorBody(t, stale)["code"] != "VERSION_CONFLICT" {
		t.Fatalf("stale body = %s", stale.Body)
	}

	done, _ := json.Marshal(map[string]any{"baseVersion": 2, "status": "done"})
	needs := doJSON(t, handler, "PATCH", "/api/projects/1", string(done), headers)
	if needs.Code != http.StatusConflict {
		t.Fatalf("needs confirm = %d; body=%s", needs.Code, needs.Body)
	}
	errorInfo := errorBody(t, needs)
	if errorInfo["code"] != "NEEDS_CONFIRM" {
		t.Fatalf("needs body = %s", needs.Body)
	}
	if details, _ := errorInfo["details"].(map[string]any); details["openTaskCount"] != float64(2) {
		t.Fatalf("needs details = %#v", details)
	}

	confirmed, _ := json.Marshal(map[string]any{"baseVersion": 2, "status": "done", "confirmOpenTasks": true})
	doneRec := doJSON(t, handler, "PATCH", "/api/projects/1", string(confirmed), headers)
	if doneRec.Code != http.StatusOK {
		t.Fatalf("confirmed = %d; body=%s", doneRec.Code, doneRec.Body)
	}
	var doneBody struct {
		Status   string `json:"status"`
		Progress int    `json:"progress"`
	}
	if err := json.Unmarshal(doneRec.Body.Bytes(), &doneBody); err != nil {
		t.Fatal(err)
	}
	if doneBody.Status != "done" || doneBody.Progress != 100 {
		t.Fatalf("done = %#v", doneBody)
	}
}

func hasFieldPath(t *testing.T, rec *httptest.ResponseRecorder, path string) bool {
	t.Helper()
	var body struct {
		Error struct {
			Details struct {
				Fields []struct {
					Path string `json:"path"`
				} `json:"fields"`
			} `json:"details"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		return false
	}
	for _, field := range body.Error.Details.Fields {
		if field.Path == path {
			return true
		}
	}
	return false
}

func TestQuickStatusHTTP(t *testing.T) {
	handler, db, _ := newTestAppWithAuth(t)
	admin := setupAdmin(t, handler)
	headers := map[string]string{"Cookie": "ph_sid=" + admin}
	created := doJSON(t, handler, "POST", "/api/projects", projectCreateBody("22222222-2222-4222-8222-222222222222", "Alpha"), headers)
	var detail struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &detail); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UnixMilli()
	if _, err := db.Exec(`INSERT INTO tasks
		(project_id, title, status, priority, created_at, created_by, updated_at, updated_by, version)
		VALUES (?, 'open', 'todo', 'medium', ?, 1, ?, 1, 1)`, detail.ID, now, now); err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(map[string]any{"field": "status", "value": "done"})
	needs := doJSON(t, handler, "POST", "/api/projects/1/quick", string(body), headers)
	if needs.Code != http.StatusConflict || errorBody(t, needs)["code"] != "NEEDS_CONFIRM" {
		t.Fatalf("needs = %d; body=%s", needs.Code, needs.Body)
	}
	confirmed, _ := json.Marshal(map[string]any{"field": "status", "value": "done", "confirmOpenTasks": true})
	rec := doJSON(t, handler, "POST", "/api/projects/1/quick", string(confirmed), headers)
	if rec.Code != http.StatusOK {
		t.Fatalf("quick = %d; body=%s", rec.Code, rec.Body)
	}
	var summary struct {
		Status   string `json:"status"`
		Progress int    `json:"progress"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &summary); err != nil {
		t.Fatal(err)
	}
	if summary.Status != "done" || summary.Progress != 100 {
		t.Fatalf("summary = %#v", summary)
	}
}

func TestUpdateProjectHTTPClearsNullableDates(t *testing.T) {
	handler, _, _ := newTestAppWithAuth(t)
	admin := setupAdmin(t, handler)
	headers := map[string]string{"Cookie": "ph_sid=" + admin}
	doJSON(t, handler, "POST", "/api/projects", projectCreateBody("88888888-8888-4888-8888-888888888888", "Clear HTTP"), headers)
	patch, _ := json.Marshal(map[string]any{"baseVersion": 1, "startDate": nil, "dueDate": nil})
	rec := doJSON(t, handler, "PATCH", "/api/projects/1", string(patch), headers)
	if rec.Code != http.StatusOK {
		t.Fatalf("clear = %d; body=%s", rec.Code, rec.Body)
	}
	var detail struct {
		StartDate *string `json:"startDate"`
		DueDate   *string `json:"dueDate"`
		Risk      struct {
			Level string `json:"level"`
		} `json:"risk"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &detail); err != nil {
		t.Fatal(err)
	}
	if detail.StartDate != nil || detail.DueDate != nil || detail.Risk.Level != "unscheduled" {
		t.Fatalf("cleared = %#v", detail)
	}
}
