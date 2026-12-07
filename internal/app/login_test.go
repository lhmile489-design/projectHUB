package app

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"projecthub/internal/auth"
	"projecthub/internal/store"
)

func loginBody(username, password string) string {
	encoded, err := json.Marshal(map[string]string{"username": username, "password": password})
	if err != nil {
		panic(err)
	}
	return string(encoded)
}

func setupAdmin(t *testing.T, handler http.Handler) string {
	t.Helper()
	rec := doJSON(t, handler, "POST", "/api/setup", setupBody(
		"11111111-1111-4111-8111-111111111111", "研发效能与平台组", "ZhangSan", setupPassword,
	), nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("setup status = %d; body=%s", rec.Code, rec.Body)
	}
	return cookieValue(rec)
}

func cookieValue(rec *httptest.ResponseRecorder) string {
	cookies := rec.Header().Values("Set-Cookie")
	if len(cookies) == 0 {
		return ""
	}
	nameValue := strings.SplitN(cookies[0], ";", 2)[0]
	_, value, _ := strings.Cut(nameValue, "=")
	return value
}

func errorBody(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var body map[string]map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	return body["error"]
}

func TestLoginHTTPAndLockout(t *testing.T) {
	handler, _, service := newTestAppWithAuth(t)
	setupAdmin(t, handler)

	for i := 1; i <= 4; i++ {
		rec := doJSON(t, handler, "POST", "/api/auth/login", loginBody("zhangsan", "wrong-password"), nil)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d status = %d; body=%s", i, rec.Code, rec.Body)
		}
		body := errorBody(t, rec)
		if body["code"] != "LOGIN_FAILED" || body["message"] != "用户名或密码错误" {
			t.Fatalf("attempt %d error = %#v", i, body)
		}
	}
	locked := doJSON(t, handler, "POST", "/api/auth/login", loginBody("zhangsan", "wrong-password"), nil)
	if locked.Code != http.StatusForbidden {
		t.Fatalf("fifth status = %d; body=%s", locked.Code, locked.Body)
	}
	body := errorBody(t, locked)
	if body["code"] != "ACCOUNT_LOCKED" {
		t.Fatalf("fifth error = %#v", body)
	}
	details, _ := body["details"].(map[string]any)
	if details["retryAfterSeconds"] != float64(600) {
		t.Fatalf("retryAfterSeconds = %#v", details["retryAfterSeconds"])
	}

	stillLocked := doJSON(t, handler, "POST", "/api/auth/login", loginBody("ZHANGSAN", setupPassword), nil)
	if stillLocked.Code != http.StatusForbidden {
		t.Fatalf("locked correct status = %d; body=%s", stillLocked.Code, stillLocked.Body)
	}
	unlockBase := service.Now()
	service.Now = func() time.Time { return unlockBase.Add(10*time.Minute + time.Second) }
	success := doJSON(t, handler, "POST", "/api/auth/login", loginBody("ZHANGSAN", setupPassword), nil)
	if success.Code != http.StatusOK {
		t.Fatalf("unlocked status = %d; body=%s", success.Code, success.Body)
	}
	if cookieValue(success) == "" {
		t.Fatal("successful login did not set a cookie")
	}
}

func TestLoginLogsDoNotContainPasswordOrToken(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "app.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := db.Close(); err != nil {
			t.Errorf("close db: %v", err)
		}
	}()
	if _, err := store.Migrate(context.Background(), db, nil); err != nil {
		t.Fatal(err)
	}
	service := auth.New(db)
	service.Now = func() time.Time {
		return time.Date(2026, 12, 5, 9, 30, 0, 0, time.Local)
	}
	var logs bytes.Buffer
	handler := New(Deps{
		DB:      db,
		Auth:    service,
		Log:     slog.New(slog.NewTextHandler(&logs, nil)),
		Version: "test",
	})
	setupAdmin(t, handler)
	login := doJSON(t, handler, "POST", "/api/auth/login", loginBody("zhangsan", setupPassword), nil)
	if login.Code != http.StatusOK {
		t.Fatalf("login status = %d", login.Code)
	}
	token := cookieValue(login)
	text := logs.String()
	if strings.Contains(text, setupPassword) {
		t.Fatalf("logs contain password: %s", text)
	}
	if strings.Contains(text, token) {
		t.Fatalf("logs contain session token: %s", text)
	}
}

func TestLoginHTTPUnknownAndWrongBodiesMatch(t *testing.T) {
	handler, _, _ := newTestAppWithAuth(t)
	setupAdmin(t, handler)
	unknown := doJSON(t, handler, "POST", "/api/auth/login", loginBody("nobody", setupPassword), nil)
	wrong := doJSON(t, handler, "POST", "/api/auth/login", loginBody("zhangsan", "wrong-password"), nil)
	if unknown.Code != http.StatusUnauthorized || wrong.Code != http.StatusUnauthorized {
		t.Fatalf("statuses = %d/%d", unknown.Code, wrong.Code)
	}
	unknownBody := errorBody(t, unknown)
	wrongBody := errorBody(t, wrong)
	delete(unknownBody, "traceId")
	delete(wrongBody, "traceId")
	if !reflect.DeepEqual(unknownBody, wrongBody) {
		t.Fatalf("bodies differ\nunknown: %#v\nwrong:   %#v", unknownBody, wrongBody)
	}
}

func TestLoginHTTPDisabled(t *testing.T) {
	handler, db, _ := newTestAppWithAuth(t)
	setupAdmin(t, handler)
	if _, err := db.Exec("UPDATE users SET disabled_at = ? WHERE id = 1", time.Now().UnixMilli()); err != nil {
		t.Fatal(err)
	}
	wrong := doJSON(t, handler, "POST", "/api/auth/login", loginBody("zhangsan", "wrong-password"), nil)
	if wrong.Code != http.StatusUnauthorized {
		t.Fatalf("disabled wrong status = %d", wrong.Code)
	}
	correct := doJSON(t, handler, "POST", "/api/auth/login", loginBody("zhangsan", setupPassword), nil)
	if correct.Code != http.StatusForbidden {
		t.Fatalf("disabled correct status = %d; body=%s", correct.Code, correct.Body)
	}
	if errorBody(t, correct)["code"] != "ACCOUNT_DISABLED" {
		t.Fatalf("disabled error = %s", correct.Body)
	}
}

func TestSessionMiddlewareReasonsAndTouch(t *testing.T) {
	handler, _, service := newTestAppWithAuth(t)
	token := setupAdmin(t, handler)
	base := service.Now()

	missing := doJSON(t, handler, "GET", "/api/users", "", nil)
	if missing.Code != http.StatusUnauthorized {
		t.Fatalf("missing status = %d", missing.Code)
	}
	if details, _ := errorBody(t, missing)["details"].(map[string]any); details["reason"] != "missing" {
		t.Fatalf("missing details = %#v", details)
	}

	forged := doJSON(t, handler, "GET", "/api/users", "", map[string]string{"Cookie": "ph_sid=not-real"})
	if forged.Code != http.StatusUnauthorized {
		t.Fatalf("forged status = %d", forged.Code)
	}
	if details, _ := errorBody(t, forged)["details"].(map[string]any); details["reason"] != "revoked" {
		t.Fatalf("forged details = %#v", details)
	}

	service.Now = func() time.Time { return base.Add(2 * time.Minute) }
	touched := doJSON(t, handler, "GET", "/api/users", "", map[string]string{"Cookie": "ph_sid=" + token})
	if touched.Code != http.StatusOK {
		t.Fatalf("touched status = %d; body=%s", touched.Code, touched.Body)
	}
	if got := touched.Header().Values("Set-Cookie"); len(got) != 1 {
		t.Fatalf("touch Set-Cookie = %#v, want one", got)
	}
	again := doJSON(t, handler, "GET", "/api/users", "", map[string]string{"Cookie": "ph_sid=" + token})
	if got := again.Header().Values("Set-Cookie"); len(got) != 0 {
		t.Fatalf("second request Set-Cookie = %#v, want none", got)
	}

	service.Now = func() time.Time { return base.Add(7*24*time.Hour + 2*time.Minute + time.Second) }
	expired := doJSON(t, handler, "GET", "/api/users", "", map[string]string{"Cookie": "ph_sid=" + token})
	if expired.Code != http.StatusUnauthorized {
		t.Fatalf("expired status = %d", expired.Code)
	}
	if details, _ := errorBody(t, expired)["details"].(map[string]any); details["reason"] != "expired" {
		t.Fatalf("expired details = %#v", details)
	}
}

func TestSessionRenewedBeforeSevenDays(t *testing.T) {
	handler, _, service := newTestAppWithAuth(t)
	token := setupAdmin(t, handler)
	base := service.Now()
	service.Now = func() time.Time { return base.Add(6*24*time.Hour + 23*time.Hour) }
	rec := doJSON(t, handler, "GET", "/api/users", "", map[string]string{"Cookie": "ph_sid=" + token})
	if rec.Code != http.StatusOK {
		t.Fatalf("renewed request status = %d; body=%s", rec.Code, rec.Body)
	}
	if got := rec.Header().Values("Set-Cookie"); len(got) != 1 {
		t.Fatalf("renewed Set-Cookie = %#v, want one", got)
	}
}

func TestLogoutHTTPClearsCookieAndSession(t *testing.T) {
	handler, _, _ := newTestAppWithAuth(t)
	token := setupAdmin(t, handler)
	rec := doJSON(t, handler, "POST", "/api/auth/logout", "", map[string]string{"Cookie": "ph_sid=" + token})
	if rec.Code != http.StatusNoContent {
		t.Fatalf("logout status = %d; body=%s", rec.Code, rec.Body)
	}
	cookies := rec.Header().Values("Set-Cookie")
	if len(cookies) != 1 || !strings.Contains(cookies[0], "Max-Age=0") {
		t.Fatalf("logout Set-Cookie = %#v", cookies)
	}
	after := doJSON(t, handler, "GET", "/api/users", "", map[string]string{"Cookie": "ph_sid=" + token})
	if after.Code != http.StatusUnauthorized {
		t.Fatalf("after logout status = %d", after.Code)
	}
	invalid := doJSON(t, handler, "POST", "/api/auth/logout", "", map[string]string{"Cookie": "ph_sid=invalid"})
	if invalid.Code != http.StatusNoContent {
		t.Fatalf("invalid logout status = %d", invalid.Code)
	}
}

func TestForcedPasswordChangeGate(t *testing.T) {
	handler, db, _ := newTestAppWithAuth(t)
	setupAdmin(t, handler)
	if _, err := db.Exec("UPDATE users SET must_change_password = 1 WHERE id = 1"); err != nil {
		t.Fatal(err)
	}
	login := doJSON(t, handler, "POST", "/api/auth/login", loginBody("zhangsan", setupPassword), nil)
	if login.Code != http.StatusOK {
		t.Fatalf("login status = %d; body=%s", login.Code, login.Body)
	}
	token := cookieValue(login)
	if token == "" {
		t.Fatal("login did not set a cookie")
	}
	blocked := doJSON(t, handler, "GET", "/api/users", "", map[string]string{"Cookie": "ph_sid=" + token})
	if blocked.Code != http.StatusForbidden {
		t.Fatalf("forced change status = %d; body=%s", blocked.Code, blocked.Body)
	}
	if errorBody(t, blocked)["code"] != "PASSWORD_CHANGE_REQUIRED" {
		t.Fatalf("forced change error = %s", blocked.Body)
	}
	bootstrap := doJSON(t, handler, "GET", "/api/bootstrap", "", map[string]string{"Cookie": "ph_sid=" + token})
	if bootstrap.Code != http.StatusOK {
		t.Fatalf("bootstrap under forced change = %d", bootstrap.Code)
	}
	password := doJSON(t, handler, "POST", "/api/me/password", "", map[string]string{"Cookie": "ph_sid=" + token})
	if password.Code == http.StatusForbidden {
		t.Fatalf("me/password was blocked by forced change: %s", password.Body)
	}
	logout := doJSON(t, handler, "POST", "/api/auth/logout", "", map[string]string{"Cookie": "ph_sid=" + token})
	if logout.Code != http.StatusNoContent {
		t.Fatalf("logout under forced change = %d", logout.Code)
	}
}

func TestUninitializedLoginAndBusinessRoutes(t *testing.T) {
	handler, _, _ := newTestAppWithAuth(t)
	login := doJSON(t, handler, "POST", "/api/auth/login", loginBody("admin", "password"), nil)
	if login.Code != http.StatusConflict {
		t.Fatalf("uninitialized login = %d; body=%s", login.Code, login.Body)
	}
	business := doJSON(t, handler, "GET", "/api/users", "", nil)
	if business.Code != http.StatusConflict {
		t.Fatalf("uninitialized business = %d; body=%s", business.Code, business.Body)
	}
}
