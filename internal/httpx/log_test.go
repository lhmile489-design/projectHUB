package httpx

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestNewLoggerRedactsSensitiveAttrs(t *testing.T) {
	dir := t.TempDir()
	logger, closer, err := NewLogger(dir, -4)
	if err != nil {
		t.Fatalf("NewLogger: %v", err)
	}
	logger.Info("test",
		"cookie", "session-secret",
		"Authorization", "Bearer token-secret",
		"password", "password-secret",
		"token", "token-secret",
		"safe", "visible",
	)
	if err := closer.Close(); err != nil {
		t.Fatalf("close logger: %v", err)
	}

	path := filepath.Join(dir, "app-"+time.Now().Format("2006-01-02")+".log")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read log: %v", err)
	}
	text := string(data)
	if !strings.Contains(text, "[已隐藏]") {
		t.Fatalf("log does not contain redaction marker: %s", text)
	}
	for _, secret := range []string{"session-secret", "token-secret", "password-secret"} {
		if strings.Contains(text, secret) {
			t.Fatalf("log contains secret %q: %s", secret, text)
		}
	}
	if !strings.Contains(text, "visible") {
		t.Fatalf("log lost safe attribute: %s", text)
	}
}

func TestNewLoggerPrunesOldLogs(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, "app-"+time.Now().AddDate(0, 0, -15).Format("2006-01-02")+".log")
	keep := filepath.Join(dir, "app-"+time.Now().AddDate(0, 0, -13).Format("2006-01-02")+".log")
	for _, path := range []string{old, keep} {
		if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	logger, closer, err := NewLogger(dir, -4)
	if err != nil {
		t.Fatalf("NewLogger: %v", err)
	}
	logger.Info("test")
	if err := closer.Close(); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Errorf("15-day-old log still exists: %v", err)
	}
	if _, err := os.Stat(keep); err != nil {
		t.Errorf("13-day-old log was removed: %v", err)
	}
}
