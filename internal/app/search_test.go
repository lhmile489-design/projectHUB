package app

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestProjectSearchHTTP(t *testing.T) {
	handler, _ := newOverviewApp(t)
	admin := setupAdmin(t, handler)
	headers := map[string]string{"Cookie": "ph_sid=" + admin}
	projectBody := `{"requestId":"22222222-2222-4222-8222-222222222222","name":"Alpha Platform","groupId":1,"status":"active","progress":0,"startDate":"2026-12-04","dueDate":"2026-12-18"}`
	if rec := doJSON(t, handler, "POST", "/api/projects", projectBody, headers); rec.Code != http.StatusCreated {
		t.Fatalf("create project = %d; body=%s", rec.Code, rec.Body)
	}

	rec := doJSON(t, handler, "GET", "/api/projects/search?q=alpha", "", headers)
	if rec.Code != http.StatusOK {
		t.Fatalf("search = %d; body=%s", rec.Code, rec.Body)
	}
	var body struct {
		IDs []int64 `json:"ids"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.IDs) != 1 || body.IDs[0] != 1 {
		t.Fatalf("ids = %v", body.IDs)
	}

	for _, path := range []string{
		"/api/projects/search?q=",
		"/api/projects/search?q=" + strings.Repeat("a", 101),
	} {
		bad := doJSON(t, handler, "GET", path, "", headers)
		if bad.Code != http.StatusBadRequest {
			t.Fatalf("%s = %d; body=%s", path, bad.Code, bad.Body)
		}
		errorBody := errorBody(t, bad)
		if errorBody["code"] != "VALIDATION_FAILED" {
			t.Fatalf("error = %#v", errorBody)
		}
		details, ok := errorBody["details"].(map[string]any)
		if !ok {
			t.Fatalf("details = %#v", errorBody["details"])
		}
		fields, ok := details["fields"].([]any)
		if !ok || len(fields) != 1 {
			t.Fatalf("fields = %#v", details["fields"])
		}
		field, ok := fields[0].(map[string]any)
		if !ok || field["path"] != "q" {
			t.Fatalf("field = %#v", fields[0])
		}
	}

	if unauth := doJSON(t, handler, "GET", "/api/projects/search?q=alpha", "", nil); unauth.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated search = %d", unauth.Code)
	}
}
