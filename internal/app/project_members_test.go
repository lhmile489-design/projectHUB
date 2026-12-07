package app

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"projecthub/internal/auth"
)

func TestProjectMembersAndTrashHTTP(t *testing.T) {
	handler, db, _ := newTestAppWithAuth(t)
	admin := setupAdmin(t, handler)
	headers := map[string]string{"Cookie": "ph_sid=" + admin}
	now := time.Now().UnixMilli()
	if _, err := db.Exec(`INSERT INTO users
		(id, username, username_key, display_name, role, password_hash, must_change_password,
		 created_at, created_by, updated_at, updated_by, version)
		VALUES (2, 'member', 'member', '成员', 'member', 'x', 0, ?, 1, ?, 1, 1),
		       (3, 'disabled', 'disabled', '停用成员', 'member', 'x', 0, ?, 1, ?, 1, 1)`,
		now, now, now, now); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("UPDATE users SET disabled_at = ? WHERE id = 3", now); err != nil {
		t.Fatal(err)
	}
	created := doJSON(t, handler, "POST", "/api/projects", projectCreateBody("22222222-2222-4222-8222-222222222222", "Alpha"), headers)
	if created.Code != http.StatusCreated {
		t.Fatalf("create = %d; body=%s", created.Code, created.Body)
	}
	add, _ := json.Marshal(map[string]any{"userIds": []int64{2, 2}})
	added := doJSON(t, handler, "POST", "/api/projects/1/members", string(add), headers)
	if added.Code != http.StatusOK {
		t.Fatalf("add = %d; body=%s", added.Code, added.Body)
	}
	var addBody struct {
		Members []struct {
			User struct {
				ID int64 `json:"id"`
			} `json:"user"`
		} `json:"members"`
	}
	if err := json.Unmarshal(added.Body.Bytes(), &addBody); err != nil {
		t.Fatal(err)
	}
	if len(addBody.Members) != 2 || addBody.Members[1].User.ID != 2 {
		t.Fatalf("members = %#v", addBody.Members)
	}
	var version int64
	if err := db.QueryRow("SELECT version FROM projects WHERE id = 1").Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != 1 {
		t.Fatalf("version after add = %d, want 1", version)
	}

	disabled, _ := json.Marshal(map[string]any{"userIds": []int64{3}})
	disabledRec := doJSON(t, handler, "POST", "/api/projects/1/members", string(disabled), headers)
	if disabledRec.Code != http.StatusBadRequest || !hasFieldPath(t, disabledRec, "userIds") {
		t.Fatalf("disabled add = %d; body=%s", disabledRec.Code, disabledRec.Body)
	}

	if _, err := db.Exec(`INSERT INTO tasks
		(project_id, title, status, priority, assignee_id, created_at, created_by, updated_at, updated_by, version)
		VALUES (1, 'assigned', 'todo', 'medium', 2, ?, 1, ?, 1, 1)`, now, now); err != nil {
		t.Fatal(err)
	}
	removed := doJSON(t, handler, "DELETE", "/api/projects/1/members/2", "", headers)
	if removed.Code != http.StatusNoContent {
		t.Fatalf("remove = %d; body=%s", removed.Code, removed.Body)
	}
	var assignee int64
	if err := db.QueryRow("SELECT assignee_id FROM tasks WHERE project_id = 1").Scan(&assignee); err != nil {
		t.Fatal(err)
	}
	if assignee != 2 {
		t.Fatalf("assignee = %d, want 2", assignee)
	}
	ownerRemove := doJSON(t, handler, "DELETE", "/api/projects/1/members/1", "", headers)
	if ownerRemove.Code != http.StatusConflict || errorBody(t, ownerRemove)["code"] != "RULE_VIOLATION" {
		t.Fatalf("remove owner = %d; body=%s", ownerRemove.Code, ownerRemove.Body)
	}
	if addedAgain := doJSON(t, handler, "POST", "/api/projects/1/members", string(add), headers); addedAgain.Code != http.StatusOK {
		t.Fatalf("re-add = %d; body=%s", addedAgain.Code, addedAgain.Body)
	}
	transfer, _ := json.Marshal(map[string]any{"userId": 2})
	transferred := doJSON(t, handler, "POST", "/api/projects/1/owner", string(transfer), headers)
	if transferred.Code != http.StatusOK {
		t.Fatalf("transfer = %d; body=%s", transferred.Code, transferred.Body)
	}
	var transferBody struct {
		Owner struct {
			ID int64 `json:"id"`
		} `json:"owner"`
		Version   int64   `json:"version"`
		MemberIDs []int64 `json:"memberIds"`
	}
	if err := json.Unmarshal(transferred.Body.Bytes(), &transferBody); err != nil {
		t.Fatal(err)
	}
	if transferBody.Owner.ID != 2 || transferBody.Version != 2 || len(transferBody.MemberIDs) != 2 {
		t.Fatalf("transfer = %#v", transferBody)
	}

	trashed := doJSON(t, handler, "POST", "/api/projects/1/trash", "", headers)
	if trashed.Code != http.StatusNoContent {
		t.Fatalf("trash = %d; body=%s", trashed.Code, trashed.Body)
	}
	detail := doJSON(t, handler, "GET", "/api/projects/1", "", headers)
	if detail.Code != http.StatusNotFound {
		t.Fatalf("trashed detail = %d; body=%s", detail.Code, detail.Body)
	}
	var errorInfo struct {
		Error struct {
			Details struct {
				Entity    string `json:"entity"`
				TrashedBy struct {
					ID          int64  `json:"id"`
					DisplayName string `json:"displayName"`
				} `json:"trashedBy"`
			} `json:"details"`
		} `json:"error"`
	}
	if err := json.Unmarshal(detail.Body.Bytes(), &errorInfo); err != nil {
		t.Fatal(err)
	}
	if errorInfo.Error.Details.Entity != "project" || errorInfo.Error.Details.TrashedBy.ID != 1 {
		t.Fatalf("trashed details = %#v", errorInfo)
	}
}

func TestNonMemberProjectWritesForbidden(t *testing.T) {
	handler, db, authService := newTestAppWithAuth(t)
	admin := setupAdmin(t, handler)
	adminHeaders := map[string]string{"Cookie": "ph_sid=" + admin}
	hash, err := auth.HashPassword("member-pass-1234")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UnixMilli()
	if _, err := db.Exec(`INSERT INTO users
		(id, username, username_key, display_name, role, password_hash, must_change_password,
		 created_at, created_by, updated_at, updated_by, version)
		VALUES (2, 'member', 'member', '成员', 'member', ?, 0, ?, 1, ?, 1, 1)`,
		hash, now, now); err != nil {
		t.Fatal(err)
	}
	if rec := doJSON(t, handler, "POST", "/api/projects", projectCreateBody("22222222-2222-4222-8222-222222222222", "Alpha"), adminHeaders); rec.Code != http.StatusCreated {
		t.Fatalf("create = %d; body=%s", rec.Code, rec.Body)
	}
	login, err := authService.Login(t.Context(), "member", "member-pass-1234", "test")
	if err != nil {
		t.Fatal(err)
	}
	headers := map[string]string{"Cookie": "ph_sid=" + login.Token}
	detail := doJSON(t, handler, "GET", "/api/projects/1", "", headers)
	if detail.Code != http.StatusOK {
		t.Fatalf("viewer detail = %d; body=%s", detail.Code, detail.Body)
	}
	var body struct {
		Role string `json:"role"`
	}
	if err := json.Unmarshal(detail.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Role != "viewer" {
		t.Fatalf("role = %s, want viewer", body.Role)
	}
	add, _ := json.Marshal(map[string]any{"userIds": []int64{2}})
	for _, request := range []struct {
		method, path, body string
	}{
		{"POST", "/api/projects/1/members", string(add)},
		{"PATCH", "/api/projects/1", `{"baseVersion":1,"name":"Nope"}`},
		{"POST", "/api/projects/1/quick", `{"field":"status","value":"blocked"}`},
		{"POST", "/api/projects/1/trash", ""},
	} {
		rec := doJSON(t, handler, request.method, request.path, request.body, headers)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("%s %s = %d; body=%s", request.method, request.path, rec.Code, rec.Body)
		}
	}
}
