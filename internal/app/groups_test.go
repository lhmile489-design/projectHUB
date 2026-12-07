package app

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"
)

func groupBody(requestID, name string) string {
	encoded, err := json.Marshal(map[string]string{"requestId": requestID, "name": name})
	if err != nil {
		panic(err)
	}
	return string(encoded)
}

func TestGroupHTTPCRUDAndPermissions(t *testing.T) {
	handler, db, _ := newTestAppWithAuth(t)
	admin := setupAdmin(t, handler)
	headers := map[string]string{"Cookie": "ph_sid=" + admin}

	list := doJSON(t, handler, "GET", "/api/groups", "", headers)
	if list.Code != http.StatusOK {
		t.Fatalf("list = %d; body=%s", list.Code, list.Body)
	}
	var listBody struct {
		Items []struct {
			ID   int64  `json:"id"`
			Name string `json:"name"`
		} `json:"items"`
	}
	if err := json.Unmarshal(list.Body.Bytes(), &listBody); err != nil {
		t.Fatal(err)
	}
	if len(listBody.Items) != 3 {
		t.Fatalf("groups = %#v", listBody.Items)
	}

	created := doJSON(t, handler, "POST", "/api/groups", groupBody("22222222-2222-4222-8222-222222222222", "基础设施"), headers)
	if created.Code != http.StatusCreated {
		t.Fatalf("create = %d; body=%s", created.Code, created.Body)
	}
	var group struct {
		ID      int64  `json:"id"`
		Name    string `json:"name"`
		Version int64  `json:"version"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &group); err != nil {
		t.Fatal(err)
	}
	if group.Name != "基础设施" || group.Version != 1 {
		t.Fatalf("created = %#v", group)
	}

	duplicate := doJSON(t, handler, "POST", "/api/groups", groupBody("33333333-3333-4333-8333-333333333333", "基础设施"), headers)
	if duplicate.Code != http.StatusConflict {
		t.Fatalf("duplicate = %d; body=%s", duplicate.Code, duplicate.Body)
	}
	if errorBody(t, duplicate)["code"] != "NAME_TAKEN" {
		t.Fatalf("duplicate body = %s", duplicate.Body)
	}

	rename, err := json.Marshal(map[string]any{"baseVersion": 1, "name": "基础设施组"})
	if err != nil {
		t.Fatal(err)
	}
	renamed := doJSON(t, handler, "PATCH", "/api/groups/4", string(rename), headers)
	if renamed.Code != http.StatusOK {
		t.Fatalf("rename = %d; body=%s", renamed.Code, renamed.Body)
	}
	stale := doJSON(t, handler, "PATCH", "/api/groups/4", string(rename), headers)
	if stale.Code != http.StatusConflict {
		t.Fatalf("stale = %d; body=%s", stale.Code, stale.Body)
	}

	order, err := json.Marshal(map[string]any{"ids": []int64{3, 1, 2, 4}})
	if err != nil {
		t.Fatal(err)
	}
	reordered := doJSON(t, handler, "PUT", "/api/groups/order", string(order), headers)
	if reordered.Code != http.StatusOK {
		t.Fatalf("reorder = %d; body=%s", reordered.Code, reordered.Body)
	}
	var reorderedBody struct {
		Items []struct {
			ID        int64 `json:"id"`
			SortOrder int   `json:"sortOrder"`
		} `json:"items"`
	}
	if err := json.Unmarshal(reordered.Body.Bytes(), &reorderedBody); err != nil {
		t.Fatal(err)
	}
	if len(reorderedBody.Items) != 4 || reorderedBody.Items[0].ID != 3 || reorderedBody.Items[0].SortOrder != 1 {
		t.Fatalf("reordered = %#v", reorderedBody.Items)
	}

	// A normal member can read groups but cannot write them.
	member := createMemberHTTP(t, handler, admin, "44444444-4444-4444-8444-444444444444", "member1")
	if _, err := db.Exec("UPDATE users SET must_change_password = 0 WHERE id = ?", member["id"]); err != nil {
		t.Fatal(err)
	}
	login := doJSON(t, handler, "POST", "/api/auth/login", loginBody("member1", setupPassword), nil)
	memberCookie := cookieValue(login)
	memberList := doJSON(t, handler, "GET", "/api/groups", "", map[string]string{"Cookie": "ph_sid=" + memberCookie})
	if memberList.Code != http.StatusOK {
		t.Fatalf("member list = %d; body=%s", memberList.Code, memberList.Body)
	}
	memberCreate := doJSON(t, handler, "POST", "/api/groups", groupBody("55555555-5555-4555-8555-555555555555", "成员分组"), map[string]string{"Cookie": "ph_sid=" + memberCookie})
	if memberCreate.Code != http.StatusForbidden {
		t.Fatalf("member create = %d; body=%s", memberCreate.Code, memberCreate.Body)
	}
}

func TestGroupHTTPDeleteProjectRules(t *testing.T) {
	handler, db, _ := newTestAppWithAuth(t)
	admin := setupAdmin(t, handler)
	headers := map[string]string{"Cookie": "ph_sid=" + admin}
	now := time.Now().UnixMilli()
	if _, err := db.Exec(`INSERT INTO projects
		(group_id, owner_id, name, name_key, status, progress, tags, created_at, created_by, updated_at, updated_by)
		VALUES (1, 1, '分组项目', '分组项目', 'active', 0, '[]', ?, 1, ?, 1)`, now, now); err != nil {
		t.Fatal(err)
	}
	blocked := doJSON(t, handler, "DELETE", "/api/groups/1", "", headers)
	if blocked.Code != http.StatusConflict {
		t.Fatalf("delete with projects = %d; body=%s", blocked.Code, blocked.Body)
	}
	details, _ := errorBody(t, blocked)["details"].(map[string]any)
	if details["rule"] != "group_has_projects" || details["projectCount"] != float64(1) {
		t.Fatalf("delete details = %#v", details)
	}
	moved := doJSON(t, handler, "DELETE", "/api/groups/1?moveTo=2", "", headers)
	if moved.Code != http.StatusNoContent {
		t.Fatalf("delete with moveTo = %d; body=%s", moved.Code, moved.Body)
	}
	var groupID int64
	if err := db.QueryRow("SELECT group_id FROM projects WHERE name_key = '分组项目'").Scan(&groupID); err != nil {
		t.Fatal(err)
	}
	if groupID != 2 {
		t.Fatalf("project group = %d, want 2", groupID)
	}
}
