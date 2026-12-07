package app

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"projecthub/internal/config"
	"projecthub/internal/httpx"

	_ "modernc.org/sqlite"
)

func testDeps(db *sql.DB) Deps {
	return Deps{
		Config:  config.Config{},
		DB:      db,
		Log:     slog.New(slog.NewTextHandler(io.Discard, nil)),
		Version: "test-version",
	}
}

func TestHealthOK(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := db.Close(); err != nil {
			t.Errorf("close db: %v", err)
		}
	}()

	rec := httptest.NewRecorder()
	New(testDeps(db)).ServeHTTP(rec, httptest.NewRequest("GET", "/api/health", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body["status"] != "ok" || body["db"] != "ok" || body["version"] != "test-version" {
		t.Fatalf("health = %#v", body)
	}
	if value, ok := body["lastBackupAt"]; !ok || value != nil {
		t.Fatalf("lastBackupAt = %#v, want null", value)
	}
}

func TestHealthDegraded(t *testing.T) {
	for name, db := range map[string]*sql.DB{
		"nil":    nil,
		"closed": closedDB(t),
	} {
		t.Run(name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			New(testDeps(db)).ServeHTTP(rec, httptest.NewRequest("GET", "/api/health", nil))
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200", rec.Code)
			}
			var body map[string]any
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatalf("decode: %v", err)
			}
			if body["status"] != "degraded" || body["db"] != "unavailable" {
				t.Fatalf("health = %#v", body)
			}
		})
	}
}

func closedDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestWriteErrorKeepsTraceID(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/test", func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteError(w, r, &httpx.Error{Status: 404, Code: "NOT_FOUND", Message: "该对象已被删除"})
	})
	rec := httptest.NewRecorder()
	newHandler(mux, testDeps(nil)).ServeHTTP(rec, httptest.NewRequest("GET", "/api/test", nil))

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
	var body map[string]map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	errorBody := body["error"]
	if len(errorBody) != 3 {
		t.Fatalf("error fields = %#v, want exactly code, message, traceId", errorBody)
	}
	if errorBody["code"] != "NOT_FOUND" || errorBody["message"] != "该对象已被删除" {
		t.Fatalf("error = %#v", errorBody)
	}
	traceID, _ := errorBody["traceId"].(string)
	if traceID == "" || traceID != rec.Header().Get("X-Trace-Id") {
		t.Fatalf("traceId body=%q header=%q", traceID, rec.Header().Get("X-Trace-Id"))
	}
}

func TestRecoveryHidesInternalErrors(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/panic", func(http.ResponseWriter, *http.Request) { panic("boom") })
	mux.HandleFunc("/api/error", func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteError(w, r, errors.New("sql: database is locked"))
	})
	handler := newHandler(mux, testDeps(nil))

	for _, path := range []string{"/api/panic", "/api/error"} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("%s status = %d, want 500", path, rec.Code)
		}
		text := rec.Body.String()
		if !strings.Contains(text, `"code":"INTERNAL_ERROR"`) || !strings.Contains(text, "保存失败，请稍后重试") {
			t.Fatalf("%s body = %s", path, text)
		}
		if strings.Contains(text, "database is locked") || strings.Contains(text, "boom") {
			t.Fatalf("%s leaked internal error: %s", path, text)
		}
	}
}

func TestOriginValidation(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/test", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
	handler := newHandler(mux, testDeps(nil))

	cases := []struct {
		name       string
		method     string
		origin     string
		referer    string
		wantStatus int
	}{
		{name: "evil origin", method: "POST", origin: "http://evil.example", wantStatus: 403},
		{name: "same origin", method: "POST", origin: "http://example.com", wantStatus: 204},
		{name: "referer fallback", method: "POST", referer: "http://example.com/page", wantStatus: 204},
		{name: "missing both", method: "POST", wantStatus: 403},
		{name: "get is not checked", method: "GET", wantStatus: 204},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, "http://example.com/api/test", nil)
			if tc.origin != "" {
				req.Header.Set("Origin", tc.origin)
			}
			if tc.referer != "" {
				req.Header.Set("Referer", tc.referer)
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", rec.Code, tc.wantStatus, rec.Body.String())
			}
		})
	}
}

func TestBodyLimit(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/echo", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.WriteHeader(http.StatusNoContent)
	})
	handler := newHandler(mux, testDeps(nil))

	tooLarge := httptest.NewRequest("POST", "http://example.com/api/echo", bytes.NewReader(bytes.Repeat([]byte("a"), httpx.MaxBodyBytes+1)))
	tooLarge.Header.Set("Origin", "http://example.com")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, tooLarge)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversize status = %d, want 413", rec.Code)
	}

	exact := httptest.NewRequest("POST", "http://example.com/api/echo", bytes.NewReader(bytes.Repeat([]byte("a"), httpx.MaxBodyBytes)))
	exact.Header.Set("Origin", "http://example.com")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, exact)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("exact-size status = %d, want 204", rec.Code)
	}
}

func TestSecurityHeaders(t *testing.T) {
	rec := httptest.NewRecorder()
	New(testDeps(nil)).ServeHTTP(rec, httptest.NewRequest("GET", "/api/health", nil))

	csp := rec.Header().Get("Content-Security-Policy")
	if !strings.HasPrefix(csp, "default-src 'self'") || !strings.Contains(csp, "frame-ancestors 'none'") {
		t.Fatalf("CSP = %q", csp)
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("X-Content-Type-Options = %q", rec.Header().Get("X-Content-Type-Options"))
	}
	if rec.Header().Get("Referrer-Policy") != "same-origin" {
		t.Fatalf("Referrer-Policy = %q", rec.Header().Get("Referrer-Policy"))
	}
}

func TestUnknownAPIRouteIsJSON404(t *testing.T) {
	rec := httptest.NewRecorder()
	New(testDeps(nil)).ServeHTTP(rec, httptest.NewRequest("GET", "/api/unknown", nil))

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
	var body map[string]map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body["error"]["code"] != "NOT_FOUND" {
		t.Fatalf("body = %#v", body)
	}
}

func TestStaticFrontendRoute(t *testing.T) {
	deps := testDeps(nil)
	deps.Web = fstest.MapFS{
		"index.html": &fstest.MapFile{Data: []byte("<html>app</html>"), Mode: 0o644},
	}
	rec := httptest.NewRecorder()
	New(deps).ServeHTTP(rec, httptest.NewRequest("GET", "/projects", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "<html>app</html>") {
		t.Fatalf("static status=%d body=%q", rec.Code, rec.Body.String())
	}
}

func TestDataUnavailable(t *testing.T) {
	deps := testDeps(nil)
	deps.DataUnavailable = true
	handler := New(deps)

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest("GET", "/api/unknown", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("business route status = %d, want 503", rec.Code)
	}
	var body map[string]map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body["error"]["code"] != "DATA_UNAVAILABLE" {
		t.Fatalf("body = %#v", body)
	}

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest("GET", "/api/health", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("health status = %d, want 200", rec.Code)
	}
	var health map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &health); err != nil {
		t.Fatalf("decode health: %v", err)
	}
	if health["status"] != "degraded" || health["db"] != "unavailable" {
		t.Fatalf("health = %#v", health)
	}
}
