package app

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestTrashHTTPListRestorePurge(t *testing.T) {
	handler, _, _ := newTestAppWithAuth(t)
	admin := setupAdmin(t, handler)
	headers := map[string]string{"Cookie": "ph_sid=" + admin}
	created := doJSON(t, handler, "POST", "/api/projects", projectCreateBody("aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", "Trash HTTP"), headers)
	if created.Code != http.StatusCreated {
		t.Fatalf("create = %d; body=%s", created.Code, created.Body)
	}
	var project struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &project); err != nil {
		t.Fatal(err)
	}
	if rec := doJSON(t, handler, "POST", "/api/projects/1/trash", "", headers); rec.Code != http.StatusNoContent {
		t.Fatalf("trash = %d; body=%s", rec.Code, rec.Body)
	}
	list := doJSON(t, handler, "GET", "/api/trash", "", headers)
	if list.Code != http.StatusOK {
		t.Fatalf("list = %d; body=%s", list.Code, list.Body)
	}
	var body struct {
		Items []struct {
			ID         int64  `json:"id"`
			Name       string `json:"name"`
			PurgeOn    string `json:"purgeOn"`
			DaysLeft   int    `json:"daysLeft"`
			CanRestore bool   `json:"canRestore"`
			CanPurge   bool   `json:"canPurge"`
		} `json:"items"`
	}
	if err := json.Unmarshal(list.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Items) != 1 || body.Items[0].ID != project.ID || !body.Items[0].CanRestore || !body.Items[0].CanPurge {
		t.Fatalf("trash list = %#v", body.Items)
	}
	restored := doJSON(t, handler, "POST", "/api/trash/1/restore", `{}`, headers)
	if restored.Code != http.StatusOK {
		t.Fatalf("restore = %d; body=%s", restored.Code, restored.Body)
	}
	if rec := doJSON(t, handler, "POST", "/api/projects/1/trash", "", headers); rec.Code != http.StatusNoContent {
		t.Fatalf("trash again = %d", rec.Code)
	}
	if rec := doJSON(t, handler, "DELETE", "/api/trash/1", "", headers); rec.Code != http.StatusNoContent {
		t.Fatalf("purge = %d; body=%s", rec.Code, rec.Body)
	}
	empty := doJSON(t, handler, "GET", "/api/trash", "", headers)
	var emptyBody struct {
		Items []any `json:"items"`
	}
	if err := json.Unmarshal(empty.Body.Bytes(), &emptyBody); err != nil {
		t.Fatal(err)
	}
	if len(emptyBody.Items) != 0 {
		t.Fatalf("trash after purge = %#v", emptyBody.Items)
	}
}
