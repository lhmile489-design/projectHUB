package app

import (
	"encoding/json"
	"net/http"
	"testing"
)

func memberBody(requestID, username, displayName, role string) string {
	encoded, err := json.Marshal(map[string]string{
		"requestId": requestID, "username": username, "displayName": displayName,
		"role": role, "initialPassword": setupPassword,
	})
	if err != nil {
		panic(err)
	}
	return string(encoded)
}

func createMemberHTTP(t *testing.T, handler http.Handler, adminCookie, requestID, username string) map[string]any {
	t.Helper()
	rec := doJSON(t, handler, "POST", "/api/users", memberBody(requestID, username, "成员"+username, "member"),
		map[string]string{"Cookie": "ph_sid=" + adminCookie})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create %s = %d; body=%s", username, rec.Code, rec.Body)
	}
	var member map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &member); err != nil {
		t.Fatal(err)
	}
	return member
}

func TestMemberCreateListAndDuplicate(t *testing.T) {
	handler, db, _ := newTestAppWithAuth(t)
	admin := setupAdmin(t, handler)
	member := createMemberHTTP(t, handler, admin, "22222222-2222-4222-8222-222222222222", "lisi")
	if member["username"] != "lisi" || member["disabled"] != false || member["version"] != float64(1) {
		t.Fatalf("member = %#v", member)
	}
	var mustChange int
	if err := db.QueryRow("SELECT must_change_password FROM users WHERE username_key = 'lisi'").Scan(&mustChange); err != nil {
		t.Fatal(err)
	}
	if mustChange != 1 {
		t.Fatalf("must_change = %d, want 1", mustChange)
	}

	replay := doJSON(t, handler, "POST", "/api/users",
		memberBody("22222222-2222-4222-8222-222222222222", "lisi", "成员lisi", "member"),
		map[string]string{"Cookie": "ph_sid=" + admin})
	if replay.Code != http.StatusCreated {
		t.Fatalf("replay = %d; body=%s", replay.Code, replay.Body)
	}
	var users int
	if err := db.QueryRow("SELECT count(*) FROM users WHERE username_key = 'lisi'").Scan(&users); err != nil {
		t.Fatal(err)
	}
	if users != 1 {
		t.Fatalf("lisi rows = %d, want 1", users)
	}

	duplicate := doJSON(t, handler, "POST", "/api/users",
		memberBody("33333333-3333-4333-8333-333333333333", "LISI", "重复", "member"),
		map[string]string{"Cookie": "ph_sid=" + admin})
	if duplicate.Code != http.StatusConflict {
		t.Fatalf("duplicate = %d; body=%s", duplicate.Code, duplicate.Body)
	}
	if errorBody(t, duplicate)["code"] != "NAME_TAKEN" {
		t.Fatalf("duplicate body = %s", duplicate.Body)
	}

	list := doJSON(t, handler, "GET", "/api/users?q=LI", "", map[string]string{"Cookie": "ph_sid=" + admin})
	if list.Code != http.StatusOK {
		t.Fatalf("list = %d; body=%s", list.Code, list.Body)
	}
	var listBody struct {
		Items []map[string]any `json:"items"`
	}
	if err := json.Unmarshal(list.Body.Bytes(), &listBody); err != nil {
		t.Fatal(err)
	}
	if len(listBody.Items) != 1 || listBody.Items[0]["username"] != "lisi" {
		t.Fatalf("list items = %#v", listBody.Items)
	}
}

func TestMemberAdminRulesAndSessions(t *testing.T) {
	handler, db, _ := newTestAppWithAuth(t)
	admin := setupAdmin(t, handler)
	member := createMemberHTTP(t, handler, admin, "22222222-2222-4222-8222-222222222222", "lisi")
	memberID := int64(member["id"].(float64))

	// Make the member normal (not forced-change) for the role tests.
	if _, err := db.Exec("UPDATE users SET must_change_password = 0 WHERE id = ?", memberID); err != nil {
		t.Fatal(err)
	}
	memberLogin := doJSON(t, handler, "POST", "/api/auth/login", loginBody("lisi", setupPassword), nil)
	if memberLogin.Code != http.StatusOK {
		t.Fatalf("member login = %d; body=%s", memberLogin.Code, memberLogin.Body)
	}
	memberCookie := cookieValue(memberLogin)

	forbidden := doJSON(t, handler, "GET", "/api/users", "", map[string]string{"Cookie": "ph_sid=" + memberCookie})
	if forbidden.Code != http.StatusForbidden {
		t.Fatalf("member list = %d; body=%s", forbidden.Code, forbidden.Body)
	}
	if errorBody(t, forbidden)["code"] != "FORBIDDEN" {
		t.Fatalf("forbidden body = %s", forbidden.Body)
	}
	directory := doJSON(t, handler, "GET", "/api/directory", "", map[string]string{"Cookie": "ph_sid=" + memberCookie})
	if directory.Code != http.StatusOK {
		t.Fatalf("directory = %d; body=%s", directory.Code, directory.Body)
	}

	// Self disable is rejected before the last-admin rule.
	selfDisable := doJSON(t, handler, "POST", "/api/users/1/disable", "", map[string]string{"Cookie": "ph_sid=" + admin})
	if selfDisable.Code != http.StatusConflict {
		t.Fatalf("self disable = %d; body=%s", selfDisable.Code, selfDisable.Body)
	}
	if details, _ := errorBody(t, selfDisable)["details"].(map[string]any); details["rule"] != "self_disable" {
		t.Fatalf("self disable details = %#v", details)
	}
	// Last enabled admin cannot be demoted.
	demoteBody, err := json.Marshal(map[string]any{"baseVersion": 1, "role": "member"})
	if err != nil {
		t.Fatal(err)
	}
	demote := doJSON(t, handler, "PATCH", "/api/users/1", string(demoteBody), map[string]string{"Cookie": "ph_sid=" + admin})
	if demote.Code != http.StatusConflict {
		t.Fatalf("last admin demote = %d; body=%s", demote.Code, demote.Body)
	}
	if details, _ := errorBody(t, demote)["details"].(map[string]any); details["rule"] != "last_admin" {
		t.Fatalf("last admin details = %#v", details)
	}

	disabled := doJSON(t, handler, "POST", "/api/users/2/disable", "", map[string]string{"Cookie": "ph_sid=" + admin})
	if disabled.Code != http.StatusOK {
		t.Fatalf("disable = %d; body=%s", disabled.Code, disabled.Body)
	}
	var disabledBody map[string]any
	if err := json.Unmarshal(disabled.Body.Bytes(), &disabledBody); err != nil {
		t.Fatal(err)
	}
	if disabledBody["disabled"] != true || disabledBody["version"] != float64(2) {
		t.Fatalf("disabled = %#v", disabledBody)
	}
	afterDisable := doJSON(t, handler, "GET", "/api/directory", "", map[string]string{"Cookie": "ph_sid=" + memberCookie})
	if afterDisable.Code != http.StatusUnauthorized {
		t.Fatalf("disabled session = %d; body=%s", afterDisable.Code, afterDisable.Body)
	}
	adminDirectory := doJSON(t, handler, "GET", "/api/directory", "", map[string]string{"Cookie": "ph_sid=" + admin})
	if adminDirectory.Code != http.StatusOK {
		t.Fatalf("admin directory = %d; body=%s", adminDirectory.Code, adminDirectory.Body)
	}
	var directoryBody struct {
		Items []struct {
			ID       int64 `json:"id"`
			Disabled bool  `json:"disabled"`
		} `json:"items"`
	}
	if err := json.Unmarshal(adminDirectory.Body.Bytes(), &directoryBody); err != nil {
		t.Fatal(err)
	}
	if len(directoryBody.Items) != 2 || directoryBody.Items[1].ID != 2 || !directoryBody.Items[1].Disabled {
		t.Fatalf("directory after disable = %#v", directoryBody.Items)
	}

	again := doJSON(t, handler, "POST", "/api/users/2/disable", "", map[string]string{"Cookie": "ph_sid=" + admin})
	if again.Code != http.StatusOK {
		t.Fatalf("repeat disable = %d", again.Code)
	}
	var againBody map[string]any
	if err := json.Unmarshal(again.Body.Bytes(), &againBody); err != nil {
		t.Fatal(err)
	}
	if againBody["version"] != disabledBody["version"] {
		t.Fatalf("repeat disable version = %#v, want %#v", againBody["version"], disabledBody["version"])
	}

	enabled := doJSON(t, handler, "POST", "/api/users/2/enable", "", map[string]string{"Cookie": "ph_sid=" + admin})
	if enabled.Code != http.StatusOK {
		t.Fatalf("enable = %d; body=%s", enabled.Code, enabled.Body)
	}
	var enabledBody map[string]any
	if err := json.Unmarshal(enabled.Body.Bytes(), &enabledBody); err != nil {
		t.Fatal(err)
	}
	if enabledBody["disabled"] != false || enabledBody["version"] != float64(3) {
		t.Fatalf("enabled = %#v", enabledBody)
	}
}

func TestMemberResetPasswordAndEditConflict(t *testing.T) {
	handler, db, _ := newTestAppWithAuth(t)
	admin := setupAdmin(t, handler)
	member := createMemberHTTP(t, handler, admin, "22222222-2222-4222-8222-222222222222", "lisi")
	memberID := int64(member["id"].(float64))
	if _, err := db.Exec("UPDATE users SET must_change_password = 0 WHERE id = ?", memberID); err != nil {
		t.Fatal(err)
	}
	login := doJSON(t, handler, "POST", "/api/auth/login", loginBody("lisi", setupPassword), nil)
	memberCookie := cookieValue(login)

	update, err := json.Marshal(map[string]any{"baseVersion": 1, "displayName": "李四改"})
	if err != nil {
		t.Fatal(err)
	}
	updated := doJSON(t, handler, "PATCH", "/api/users/2", string(update), map[string]string{"Cookie": "ph_sid=" + admin})
	if updated.Code != http.StatusOK {
		t.Fatalf("update = %d; body=%s", updated.Code, updated.Body)
	}
	stale := doJSON(t, handler, "PATCH", "/api/users/2", string(update), map[string]string{"Cookie": "ph_sid=" + admin})
	if stale.Code != http.StatusConflict {
		t.Fatalf("stale = %d; body=%s", stale.Code, stale.Body)
	}
	errorInfo := errorBody(t, stale)
	if errorInfo["code"] != "VERSION_CONFLICT" {
		t.Fatalf("stale body = %s", stale.Body)
	}
	latest, _ := errorInfo["details"].(map[string]any)["latest"].(map[string]any)
	if latest["displayName"] != "李四改" || latest["version"] != float64(2) {
		t.Fatalf("latest = %#v", latest)
	}

	resetBody, err := json.Marshal(map[string]string{"newPassword": "reset-pass-1234"})
	if err != nil {
		t.Fatal(err)
	}
	reset := doJSON(t, handler, "POST", "/api/users/2/reset-password", string(resetBody), map[string]string{"Cookie": "ph_sid=" + admin})
	if reset.Code != http.StatusNoContent {
		t.Fatalf("reset = %d; body=%s", reset.Code, reset.Body)
	}
	afterReset := doJSON(t, handler, "GET", "/api/directory", "", map[string]string{"Cookie": "ph_sid=" + memberCookie})
	if afterReset.Code != http.StatusUnauthorized {
		t.Fatalf("reset session = %d; body=%s", afterReset.Code, afterReset.Body)
	}
	var mustChange int
	var version int
	if err := db.QueryRow("SELECT must_change_password, version FROM users WHERE id = 2").Scan(&mustChange, &version); err != nil {
		t.Fatal(err)
	}
	if mustChange != 1 || version != 2 {
		t.Fatalf("must_change/version = %d/%d, want 1/2", mustChange, version)
	}
}
