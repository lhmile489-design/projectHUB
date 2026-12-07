package app

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"projecthub/internal/auth"
	"projecthub/internal/store"
)

var setupPassword = strings.Repeat("p", 12)

func setupBody(requestID, teamName, username, password string) string {
	encoded, err := json.Marshal(map[string]string{
		"requestId":   requestID,
		"teamName":    teamName,
		"username":    username,
		"displayName": "张三",
		"password":    password,
	})
	if err != nil {
		panic(err)
	}
	return string(encoded)
}

func newTestApp(t *testing.T) (http.Handler, *sql.DB) {
	t.Helper()
	handler, db, _ := newTestAppWithAuth(t)
	return handler, db
}

func newTestAppWithAuth(t *testing.T) (http.Handler, *sql.DB, *auth.Service) {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "app.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("close db: %v", err)
		}
	})
	if _, err := store.Migrate(context.Background(), db, nil); err != nil {
		t.Fatal(err)
	}
	service := auth.New(db)
	service.Now = func() time.Time {
		return time.Date(2026, 12, 5, 9, 30, 0, 0, time.Local)
	}
	return New(Deps{
		DB:      db,
		Auth:    service,
		Log:     slog.New(slog.NewTextHandler(io.Discard, nil)),
		Version: "test",
	}), db, service
}

func doJSON(t *testing.T, handler http.Handler, method, path, body string, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if method != http.MethodGet && method != http.MethodHead {
		req.Header.Set("Origin", "http://example.com")
	}
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func TestSetupHTTPCreatesAdminAndCookie(t *testing.T) {
	handler, db := newTestApp(t)

	pre := doJSON(t, handler, "GET", "/api/users", "", nil)
	if pre.Code != http.StatusConflict {
		t.Fatalf("pre-init /api/users status = %d, want 409; body=%s", pre.Code, pre.Body)
	}
	var preBody map[string]map[string]any
	if err := json.Unmarshal(pre.Body.Bytes(), &preBody); err != nil {
		t.Fatal(err)
	}
	if preBody["error"]["code"] != "NOT_INITIALIZED" {
		t.Fatalf("pre-init code = %#v", preBody["error"]["code"])
	}

	rec := doJSON(t, handler, "POST", "/api/setup", setupBody("11111111-1111-4111-8111-111111111111", "研发效能与平台组", "ZhangSan", setupPassword), nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("setup status = %d, want 201; body=%s", rec.Code, rec.Body)
	}
	var body struct {
		User struct {
			ID                 int64  `json:"id"`
			Username           string `json:"username"`
			DisplayName        string `json:"displayName"`
			Role               string `json:"role"`
			MustChangePassword bool   `json:"mustChangePassword"`
		} `json:"user"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.User.Role != "admin" || body.User.MustChangePassword || body.User.Username != "ZhangSan" {
		t.Fatalf("setup user = %#v", body.User)
	}

	cookies := rec.Header().Values("Set-Cookie")
	if len(cookies) != 1 {
		t.Fatalf("Set-Cookie count = %d, want 1: %#v", len(cookies), cookies)
	}
	cookiePattern := regexp.MustCompile(`^ph_sid=[0-9a-f]{64}; Path=/; Max-Age=604800; HttpOnly; SameSite=Lax$`)
	if !cookiePattern.MatchString(cookies[0]) {
		t.Fatalf("Set-Cookie = %q", cookies[0])
	}
	if strings.Contains(cookies[0], "Secure") {
		t.Fatalf("Set-Cookie must not contain Secure: %q", cookies[0])
	}
	token := strings.SplitN(strings.TrimPrefix(cookies[0], "ph_sid="), ";", 2)[0]

	var stored string
	if err := db.QueryRow("SELECT token_hash FROM sessions").Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if stored == token || len(stored) != 64 {
		t.Fatalf("stored token hash = %q", stored)
	}

	withCookie := doJSON(t, handler, "GET", "/api/bootstrap", "", map[string]string{"Cookie": "ph_sid=" + token})
	if withCookie.Code != http.StatusOK {
		t.Fatalf("bootstrap status = %d", withCookie.Code)
	}
	var boot struct {
		Initialized bool    `json:"initialized"`
		TeamName    *string `json:"teamName"`
		User        *struct {
			ID int64 `json:"id"`
		} `json:"user"`
	}
	if err := json.Unmarshal(withCookie.Body.Bytes(), &boot); err != nil {
		t.Fatal(err)
	}
	if !boot.Initialized || boot.TeamName == nil || *boot.TeamName != "研发效能与平台组" {
		t.Fatalf("bootstrap = %#v", boot)
	}
	if boot.User == nil || boot.User.ID != 1 {
		t.Fatalf("bootstrap user = %#v", boot.User)
	}

	guest := doJSON(t, handler, "GET", "/api/bootstrap", "", nil)
	if guest.Code != http.StatusOK {
		t.Fatalf("guest bootstrap status = %d", guest.Code)
	}
	var guestBody struct {
		Initialized bool `json:"initialized"`
		User        any  `json:"user"`
	}
	if err := json.Unmarshal(guest.Body.Bytes(), &guestBody); err != nil {
		t.Fatal(err)
	}
	if !guestBody.Initialized || guestBody.User != nil {
		t.Fatalf("guest bootstrap = %#v", guestBody)
	}
}

func TestSetupHTTPReplayAndAlreadyInitialized(t *testing.T) {
	handler, db := newTestApp(t)
	first := doJSON(t, handler, "POST", "/api/setup", setupBody("11111111-1111-4111-8111-111111111111", "研发效能与平台组", "ZhangSan", setupPassword), nil)
	if first.Code != http.StatusCreated {
		t.Fatalf("first status = %d", first.Code)
	}

	replay := doJSON(t, handler, "POST", "/api/setup", setupBody("11111111-1111-4111-8111-111111111111", "研发效能与平台组", "ZhangSan", setupPassword), nil)
	if replay.Code != http.StatusOK {
		t.Fatalf("replay status = %d, want 200; body=%s", replay.Code, replay.Body)
	}
	if got := replay.Header().Values("Set-Cookie"); len(got) != 0 {
		t.Fatalf("replay Set-Cookie = %#v, want none", got)
	}
	var replayBody map[string]any
	if err := json.Unmarshal(replay.Body.Bytes(), &replayBody); err != nil {
		t.Fatal(err)
	}
	if replayBody["replayed"] != true {
		t.Fatalf("replayed = %#v", replayBody["replayed"])
	}

	var sessions int
	if err := db.QueryRow("SELECT count(*) FROM sessions").Scan(&sessions); err != nil {
		t.Fatal(err)
	}
	if sessions != 1 {
		t.Fatalf("sessions = %d, want 1", sessions)
	}

	other := setupBody("22222222-2222-4222-8222-222222222222", "研发效能与平台组", "ZhangSan", setupPassword)
	conflict := doJSON(t, handler, "POST", "/api/setup", other, nil)
	if conflict.Code != http.StatusConflict {
		t.Fatalf("conflict status = %d, want 409; body=%s", conflict.Code, conflict.Body)
	}
	var conflictBody map[string]map[string]any
	if err := json.Unmarshal(conflict.Body.Bytes(), &conflictBody); err != nil {
		t.Fatal(err)
	}
	if conflictBody["error"]["code"] != "ALREADY_INITIALIZED" {
		t.Fatalf("conflict code = %#v", conflictBody["error"]["code"])
	}
}

func TestSetupHTTPValidation(t *testing.T) {
	handler, _ := newTestApp(t)
	tests := []struct {
		name string
		body string
		path string
	}{
		{
			name: "password short",
			body: setupBody("11111111-1111-4111-8111-111111111111", "团队", "alice", "1234567"),
			path: "password",
		},
		{
			name: "username invalid",
			body: setupBody("11111111-1111-4111-8111-111111111111", "团队", "a b", setupPassword),
			path: "username",
		},
		{
			name: "team long",
			body: setupBody("11111111-1111-4111-8111-111111111111", strings.Repeat("团", 31), "alice", setupPassword),
			path: "teamName",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := doJSON(t, handler, "POST", "/api/setup", tt.body, nil)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400; body=%s", rec.Code, rec.Body)
			}
			var body struct {
				Error struct {
					Code    string `json:"code"`
					Details struct {
						Fields []struct {
							Path string `json:"path"`
						} `json:"fields"`
					} `json:"details"`
				} `json:"error"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if body.Error.Code != "VALIDATION_FAILED" {
				t.Fatalf("code = %q", body.Error.Code)
			}
			found := false
			for _, field := range body.Error.Details.Fields {
				if field.Path == tt.path {
					found = true
				}
			}
			if !found {
				t.Fatalf("fields = %#v, want %q", body.Error.Details.Fields, tt.path)
			}
		})
	}
}

func TestBootstrapBeforeSetup(t *testing.T) {
	handler, _ := newTestApp(t)
	rec := doJSON(t, handler, "GET", "/api/bootstrap", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var body struct {
		Initialized bool   `json:"initialized"`
		TeamName    any    `json:"teamName"`
		User        any    `json:"user"`
		Today       string `json:"today"`
		WeekStart   string `json:"weekStart"`
		WeekEnd     string `json:"weekEnd"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Initialized || body.TeamName != nil || body.User != nil {
		t.Fatalf("bootstrap = %#v", body)
	}
	if body.Today == "" || body.WeekStart == "" || body.WeekEnd == "" {
		t.Fatalf("date fields = %#v", body)
	}
}

func TestSetupRejectsMalformedJSON(t *testing.T) {
	handler, _ := newTestApp(t)
	rec := doJSON(t, handler, "POST", "/api/setup", `{`, nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
	if !bytes.Contains(rec.Body.Bytes(), []byte("VALIDATION_FAILED")) {
		t.Fatalf("body = %s", rec.Body)
	}
}
