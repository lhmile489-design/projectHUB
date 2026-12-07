package config

import (
	"log/slog"
	"os"
	"path/filepath"
	"testing"
)

func envFrom(values map[string]string) func(string) string {
	return func(key string) string {
		return values[key]
	}
}

func TestLoadDefaults(t *testing.T) {
	dir := t.TempDir()
	cfg, err := Load(envFrom(nil), dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Port != 8080 {
		t.Errorf("Port = %d, want 8080", cfg.Port)
	}
	if cfg.Host != "0.0.0.0" {
		t.Errorf("Host = %q, want 0.0.0.0", cfg.Host)
	}
	if cfg.DataDir != filepath.Clean(dir) {
		t.Errorf("DataDir = %q, want %q", cfg.DataDir, filepath.Clean(dir))
	}
	if cfg.LogLevel != slog.LevelInfo {
		t.Errorf("LogLevel = %v, want info", cfg.LogLevel)
	}
}

func TestLoadConfigFileAndEnvOverrides(t *testing.T) {
	dir := t.TempDir()
	configJSON := `{"port": 9090, "host": "127.0.0.1", "logLevel": "debug"}`
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(configJSON), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(envFrom(nil), dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Port != 9090 || cfg.Host != "127.0.0.1" || cfg.LogLevel != slog.LevelDebug {
		t.Fatalf("config file not applied: %+v", cfg)
	}

	cfg, err = Load(envFrom(map[string]string{
		"PORT":      "9091",
		"HOST":      "192.168.1.10",
		"DATA_DIR":  dir,
		"LOG_LEVEL": "error",
	}), dir)
	if err != nil {
		t.Fatalf("Load with env: %v", err)
	}
	if cfg.Port != 9091 || cfg.Host != "192.168.1.10" || cfg.LogLevel != slog.LevelError {
		t.Fatalf("environment did not override config: %+v", cfg)
	}
	if cfg.DataDir != filepath.Clean(dir) {
		t.Fatalf("DataDir = %q, want %q", cfg.DataDir, filepath.Clean(dir))
	}
}

func TestLoadRejectsInvalidPort(t *testing.T) {
	_, err := Load(envFrom(map[string]string{"PORT": "70000"}), t.TempDir())
	if err == nil {
		t.Fatal("Load accepted PORT=70000")
	}
}

func TestLoadRejectsBrokenConfigFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(`{"port":`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(envFrom(nil), dir); err == nil {
		t.Fatal("Load accepted broken config.json")
	}
}

func TestLoadRejectsInvalidLogLevel(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(`{"logLevel": "verbose"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(envFrom(nil), dir); err == nil {
		t.Fatal("Load accepted invalid log level")
	}
}
