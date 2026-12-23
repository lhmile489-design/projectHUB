package app

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"projecthub/internal/auth"
	"projecthub/internal/config"
	"projecthub/internal/store"
)

func newPublicApp(t *testing.T, publicOrigin string) (http.Handler, *auth.Service, *time.Time) {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "app.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := store.Migrate(context.Background(), db, nil); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 22, 9, 30, 0, 0, time.Local)
	service := auth.New(db)
	service.Now = func() time.Time { return now }
	handler := New(Deps{
		Config: config.Config{PublicOrigin: publicOrigin},
		DB:     db,
		Auth:   service,
		Log:    slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	return handler, service, &now
}

// proxied sends a request the way nginx forwards it: plain HTTP to the service
// with the public Host header.
func proxied(t *testing.T, handler http.Handler, method, path, body, origin string, extra map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, "http://127.0.0.1:8787"+path, strings.NewReader(body))
	req.Host = "hub.example.com"
	req.Header.Set("Content-Type", "application/json")
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	for key, value := range extra {
		req.Header.Set(key, value)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

var loginJSON = `{"username":"zhangsan","password":"` + setupPassword + `"}`

func TestPublicOriginAllowsProxiedWritesAndRejectsOthers(t *testing.T) {
	handler, _, _ := newPublicApp(t, "https://hub.example.com")
	setup := proxied(t, handler, "POST", "/api/setup",
		setupBody("11111111-1111-4111-8111-111111111111", "团队", "zhangsan", setupPassword), "https://hub.example.com", nil)
	if setup.Code != http.StatusCreated {
		t.Fatalf("setup behind proxy = %d; body=%s", setup.Code, setup.Body)
	}

	for _, origin := range []string{"https://hub.example.com", "https://HUB.example.com:443"} {
		if rec := proxied(t, handler, "POST", "/api/auth/login", loginJSON, origin, nil); rec.Code != http.StatusOK {
			t.Errorf("origin %q = %d; body=%s", origin, rec.Code, rec.Body)
		}
	}
	rec := proxied(t, handler, "POST", "/api/auth/login", loginJSON, "",
		map[string]string{"Referer": "https://hub.example.com/login"})
	if rec.Code != http.StatusOK {
		t.Errorf("referer fallback = %d; body=%s", rec.Code, rec.Body)
	}

	for _, origin := range []string{
		"http://hub.example.com", "https://hub.example.com:8443", "https://evil.example",
		"http://127.0.0.1:8787", "null", "",
	} {
		if rec := proxied(t, handler, "POST", "/api/auth/login", loginJSON, origin, nil); rec.Code != http.StatusForbidden {
			t.Errorf("origin %q = %d, want 403; body=%s", origin, rec.Code, rec.Body)
		}
	}
}

func TestPublicOriginWithCustomPort(t *testing.T) {
	handler, _, _ := newPublicApp(t, "https://hub.example.com:8486")
	rec := proxied(t, handler, "POST", "/api/setup",
		setupBody("11111111-1111-4111-8111-111111111111", "团队", "zhangsan", setupPassword), "https://hub.example.com:8486", nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("setup = %d; body=%s", rec.Code, rec.Body)
	}
	if rec := proxied(t, handler, "POST", "/api/auth/login", loginJSON, "https://hub.example.com", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("missing port = %d, want 403", rec.Code)
	}
}

func assertSecureResponse(t *testing.T, step string, rec *httptest.ResponseRecorder) {
	t.Helper()
	cookies := rec.Header().Values("Set-Cookie")
	if len(cookies) != 1 || !strings.Contains(cookies[0], "; Secure") || !strings.Contains(cookies[0], "HttpOnly") {
		t.Errorf("%s: Set-Cookie = %q, want one Secure HttpOnly cookie", step, cookies)
	}
	if got := rec.Header().Get("Strict-Transport-Security"); got != "max-age=31536000" {
		t.Errorf("%s: HSTS = %q", step, got)
	}
}

func TestPublicHTTPSSetsSecureCookiesAndHSTS(t *testing.T) {
	handler, _, now := newPublicApp(t, "https://hub.example.com")
	origin := "https://hub.example.com"
	setup := proxied(t, handler, "POST", "/api/setup",
		setupBody("11111111-1111-4111-8111-111111111111", "团队", "zhangsan", setupPassword), origin, nil)
	assertSecureResponse(t, "setup", setup)

	login := proxied(t, handler, "POST", "/api/auth/login", loginJSON, origin, nil)
	assertSecureResponse(t, "login", login)
	cookie := strings.SplitN(login.Header().Get("Set-Cookie"), ";", 2)[0]

	*now = now.Add(2 * time.Minute)
	renew := proxied(t, handler, "GET", "/api/groups", "", "", map[string]string{"Cookie": cookie})
	assertSecureResponse(t, "sliding renewal", renew)

	logout := proxied(t, handler, "POST", "/api/auth/logout", "", origin, map[string]string{"Cookie": cookie})
	assertSecureResponse(t, "logout", logout)
}

func TestLANModeHasNoSecureCookieOrHSTS(t *testing.T) {
	handler, _, _ := newPublicApp(t, "")
	rec := doJSON(t, handler, "POST", "/api/setup",
		setupBody("11111111-1111-4111-8111-111111111111", "团队", "zhangsan", setupPassword), nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("setup = %d; body=%s", rec.Code, rec.Body)
	}
	if cookie := rec.Header().Get("Set-Cookie"); strings.Contains(cookie, "Secure") {
		t.Fatalf("LAN cookie = %q", cookie)
	}
	if got := rec.Header().Get("Strict-Transport-Security"); got != "" {
		t.Fatalf("LAN HSTS = %q", got)
	}
}

func TestPublicOriginIgnoresForwardedHeaders(t *testing.T) {
	handler, _, _ := newPublicApp(t, "https://hub.example.com")
	forged := map[string]string{
		"X-Forwarded-Host": "evil.example", "X-Forwarded-Proto": "https",
		"Forwarded": "host=evil.example;proto=https",
	}
	if rec := proxied(t, handler, "POST", "/api/setup", "{}", "https://evil.example", forged); rec.Code != http.StatusForbidden {
		t.Fatalf("forged headers = %d, want 403", rec.Code)
	}
}

// The runtime builds the auth service itself, so the Secure flag must reach it.
func TestPublicHTTPSAppliesToTheDefaultAuthService(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "app.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := store.Migrate(context.Background(), db, nil); err != nil {
		t.Fatal(err)
	}
	handler := New(Deps{
		Config: config.Config{PublicOrigin: "https://hub.example.com"},
		DB:     db,
		Log:    slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	rec := proxied(t, handler, "POST", "/api/setup",
		setupBody("11111111-1111-4111-8111-111111111111", "团队", "zhangsan", setupPassword), "https://hub.example.com", nil)
	assertSecureResponse(t, "setup", rec)
}
