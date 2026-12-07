package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"projecthub/internal/config"
)

func TestBackupHTTPCreateListDownloadAndHealth(t *testing.T) {
	_, db, authService := newTestAppWithAuth(t)
	handler := New(Deps{
		Config: config.Config{DataDir: t.TempDir()},
		DB:     db,
		Auth:   authService,
	})
	admin := setupAdmin(t, handler)
	headers := map[string]string{"Cookie": "ph_sid=" + admin}

	list := doJSON(t, handler, "GET", "/api/backups", "", headers)
	if list.Code != http.StatusOK {
		t.Fatalf("list = %d; body=%s", list.Code, list.Body)
	}
	created := doJSON(t, handler, "POST", "/api/backups", "", headers)
	if created.Code != http.StatusCreated {
		t.Fatalf("create = %d; body=%s", created.Code, created.Body)
	}
	var item struct {
		ID       int64  `json:"id"`
		FileName string `json:"fileName"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &item); err != nil {
		t.Fatal(err)
	}
	download := doJSON(t, handler, "GET", "/api/backups/1/file", "", headers)
	if download.Code != http.StatusOK {
		t.Fatalf("download = %d; body=%s", download.Code, download.Body)
	}
	if got := download.Header().Get("Content-Type"); got != "application/vnd.sqlite3" {
		t.Fatalf("content type = %q", got)
	}
	if got := download.Header().Get("Content-Disposition"); !strings.Contains(got, item.FileName) {
		t.Fatalf("content disposition = %q", got)
	}
	if download.Body.Len() == 0 {
		t.Fatal("download is empty")
	}

	health := doJSON(t, handler, "GET", "/api/health", "", nil)
	var healthBody struct {
		LastBackupAt *string `json:"lastBackupAt"`
	}
	if err := json.Unmarshal(health.Body.Bytes(), &healthBody); err != nil {
		t.Fatal(err)
	}
	if healthBody.LastBackupAt == nil {
		t.Fatal("lastBackupAt is null after a successful backup")
	}

	missing := doJSON(t, handler, "GET", "/api/backups/99/file", "", headers)
	if missing.Code != http.StatusNotFound {
		t.Fatalf("missing = %d", missing.Code)
	}
	_ = httptest.NewRecorder()
}
