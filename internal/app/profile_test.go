package app

import (
	"encoding/json"
	"net/http"
	"testing"
)

func profileBody(baseVersion int64, displayName string) string {
	encoded, err := json.Marshal(map[string]any{"baseVersion": baseVersion, "displayName": displayName})
	if err != nil {
		panic(err)
	}
	return string(encoded)
}

func passwordBody(current, next string) string {
	encoded, err := json.Marshal(map[string]string{"currentPassword": current, "newPassword": next})
	if err != nil {
		panic(err)
	}
	return string(encoded)
}

func TestChangePasswordHTTPKeepsCurrentAndDropsOthers(t *testing.T) {
	handler, db, _ := newTestAppWithAuth(t)
	first := setupAdmin(t, handler)
	login := doJSON(t, handler, "POST", "/api/auth/login", loginBody("zhangsan", setupPassword), nil)
	if login.Code != http.StatusOK {
		t.Fatalf("second login = %d; body=%s", login.Code, login.Body)
	}
	second := cookieValue(login)

	wrong := doJSON(t, handler, "POST", "/api/me/password", passwordBody("wrong-password", "new-password-123"), map[string]string{"Cookie": "ph_sid=" + first})
	if wrong.Code != http.StatusBadRequest {
		t.Fatalf("wrong current = %d; body=%s", wrong.Code, wrong.Body)
	}
	fields, _ := errorBody(t, wrong)["details"].(map[string]any)["fields"].([]any)
	if len(fields) != 1 || fields[0].(map[string]any)["path"] != "currentPassword" || fields[0].(map[string]any)["rule"] != "incorrect" {
		t.Fatalf("wrong fields = %#v", fields)
	}

	ok := doJSON(t, handler, "POST", "/api/me/password", passwordBody(setupPassword, "new-password-123"), map[string]string{"Cookie": "ph_sid=" + first})
	if ok.Code != http.StatusNoContent {
		t.Fatalf("change password = %d; body=%s", ok.Code, ok.Body)
	}
	current := doJSON(t, handler, "GET", "/api/users", "", map[string]string{"Cookie": "ph_sid=" + first})
	if current.Code != http.StatusOK {
		t.Fatalf("current session = %d; body=%s", current.Code, current.Body)
	}
	other := doJSON(t, handler, "GET", "/api/users", "", map[string]string{"Cookie": "ph_sid=" + second})
	if other.Code != http.StatusUnauthorized {
		t.Fatalf("other session = %d; body=%s", other.Code, other.Body)
	}

	var version int
	if err := db.QueryRow("SELECT version FROM users WHERE id = 1").Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != 1 {
		t.Fatalf("version = %d, want 1 after password change", version)
	}
}

func TestUpdateProfileHTTPVersionConflict(t *testing.T) {
	handler, db, _ := newTestAppWithAuth(t)
	token := setupAdmin(t, handler)
	headers := map[string]string{"Cookie": "ph_sid=" + token}

	updated := doJSON(t, handler, "PATCH", "/api/me", profileBody(1, "新管理员"), headers)
	if updated.Code != http.StatusOK {
		t.Fatalf("update = %d; body=%s", updated.Code, updated.Body)
	}
	var body struct {
		User struct {
			DisplayName string `json:"displayName"`
			Version     int64  `json:"version"`
		} `json:"user"`
	}
	if err := json.Unmarshal(updated.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.User.DisplayName != "新管理员" || body.User.Version != 2 {
		t.Fatalf("updated user = %#v", body.User)
	}

	stale := doJSON(t, handler, "PATCH", "/api/me", profileBody(1, "过期版本"), headers)
	if stale.Code != http.StatusConflict {
		t.Fatalf("stale = %d; body=%s", stale.Code, stale.Body)
	}
	errorInfo := errorBody(t, stale)
	if errorInfo["code"] != "VERSION_CONFLICT" {
		t.Fatalf("stale error = %#v", errorInfo)
	}
	details, _ := errorInfo["details"].(map[string]any)
	latest, _ := details["latest"].(map[string]any)
	if latest["displayName"] != "新管理员" || latest["version"] != float64(2) {
		t.Fatalf("latest = %#v", latest)
	}

	var changes int
	if err := db.QueryRow("SELECT count(*) FROM change_log WHERE entity = 'user' AND entity_id = 1 AND op = 'update'").Scan(&changes); err != nil {
		t.Fatal(err)
	}
	if changes != 1 {
		t.Fatalf("user/update changes = %d, want 1", changes)
	}
}

func TestForcedPasswordChangeHTTP(t *testing.T) {
	handler, db, _ := newTestAppWithAuth(t)
	setupAdmin(t, handler)
	if _, err := db.Exec("UPDATE users SET must_change_password = 1 WHERE id = 1"); err != nil {
		t.Fatal(err)
	}
	login := doJSON(t, handler, "POST", "/api/auth/login", loginBody("zhangsan", setupPassword), nil)
	if login.Code != http.StatusOK {
		t.Fatalf("login = %d; body=%s", login.Code, login.Body)
	}
	token := cookieValue(login)
	headers := map[string]string{"Cookie": "ph_sid=" + token}

	blocked := doJSON(t, handler, "GET", "/api/users", "", headers)
	if blocked.Code != http.StatusForbidden {
		t.Fatalf("forced change = %d; body=%s", blocked.Code, blocked.Body)
	}
	changed := doJSON(t, handler, "POST", "/api/me/password", passwordBody(setupPassword, "new-password-123"), headers)
	if changed.Code != http.StatusNoContent {
		t.Fatalf("forced change submit = %d; body=%s", changed.Code, changed.Body)
	}
	after := doJSON(t, handler, "GET", "/api/users", "", headers)
	if after.Code != http.StatusOK {
		t.Fatalf("after change = %d; body=%s", after.Code, after.Body)
	}
	bootstrap := doJSON(t, handler, "GET", "/api/bootstrap", "", headers)
	var boot struct {
		User *struct {
			MustChangePassword bool `json:"mustChangePassword"`
		} `json:"user"`
	}
	if err := json.Unmarshal(bootstrap.Body.Bytes(), &boot); err != nil {
		t.Fatal(err)
	}
	if boot.User == nil || boot.User.MustChangePassword {
		t.Fatalf("bootstrap user = %#v", boot.User)
	}
}
