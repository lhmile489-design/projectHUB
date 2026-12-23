package config

import (
	"log/slog"
	"net"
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

func TestSavePortCreatesAndPreservesOtherKeys(t *testing.T) {
	dir := t.TempDir()
	if err := SavePort(dir, 9091); err != nil {
		t.Fatalf("SavePort new file: %v", err)
	}
	cfg, err := Load(envFrom(nil), dir)
	if err != nil {
		t.Fatalf("Load after save: %v", err)
	}
	if cfg.Port != 9091 {
		t.Fatalf("Port = %d, want 9091", cfg.Port)
	}

	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, []byte(`{"port": 8080, "host": "127.0.0.1", "logLevel": "debug"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := SavePort(dir, 9092); err != nil {
		t.Fatalf("SavePort existing file: %v", err)
	}
	cfg, err = Load(envFrom(nil), dir)
	if err != nil {
		t.Fatalf("Load after merge: %v", err)
	}
	if cfg.Port != 9092 || cfg.Host != "127.0.0.1" || cfg.LogLevel != slog.LevelDebug {
		t.Fatalf("merged config = %#v", cfg)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.Name() != "config.json" {
			t.Fatalf("unexpected leftover file %q", entry.Name())
		}
	}
}

func TestSavePortRejectsInvalidPortAndKeepsBrokenFile(t *testing.T) {
	dir := t.TempDir()
	if err := SavePort(dir, 0); err == nil {
		t.Fatal("port 0 must be rejected")
	}
	if err := SavePort(dir, 70000); err == nil {
		t.Fatal("port 70000 must be rejected")
	}
	if _, err := os.Stat(filepath.Join(dir, "config.json")); !os.IsNotExist(err) {
		t.Fatalf("invalid port must not create config.json: %v", err)
	}

	path := filepath.Join(dir, "config.json")
	broken := []byte(`{"port": `)
	if err := os.WriteFile(path, broken, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := SavePort(dir, 9093); err == nil {
		t.Fatal("broken config.json must not be overwritten silently")
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(broken) {
		t.Fatalf("broken file changed to %q", got)
	}
}

func TestCheckPortAvailable(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	if err := CheckPortAvailable("127.0.0.1", port); err == nil {
		t.Fatalf("port %d is held and must be reported as unavailable", port)
	}
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	if err := CheckPortAvailable("127.0.0.1", port); err != nil {
		t.Fatalf("port %d was released: %v", port, err)
	}
	if err := CheckPortAvailable("127.0.0.1", 0); err == nil {
		t.Fatal("port 0 must be invalid")
	}
}

func TestPublicOriginNormalisedAndValidated(t *testing.T) {
	valid := map[string]string{
		"https://hub.example.com":       "https://hub.example.com",
		"HTTPS://Hub.Example.com:443":   "https://hub.example.com",
		"https://hub.example.com:8486":  "https://hub.example.com:8486",
		"HTTP://Localhost:80":           "http://localhost",
		"https://[::1]:443":             "https://[::1]",
		"http://[::1]:9000":             "http://[::1]:9000",
		"https://hub.example.com:08486": "https://hub.example.com:8486",
		"http://my_nas:8080":            "http://my_nas:8080",
	}
	for input, want := range valid {
		cfg, err := Load(envFrom(map[string]string{"PUBLIC_ORIGIN": input}), t.TempDir())
		if err != nil {
			t.Errorf("Load(%q): %v", input, err)
			continue
		}
		if cfg.PublicOrigin != want {
			t.Errorf("PublicOrigin(%q) = %q, want %q", input, cfg.PublicOrigin, want)
		}
	}

	invalid := []string{
		"hub.example.com", "ftp://hub.example.com", "https://", "https://hub.example.com/",
		"https://hub.example.com/app", "https://hub.example.com?x=1", "https://hub.example.com#top",
		"https://user:pw@hub.example.com", "https://hub.example.com:", "https://hub.example.com:70000",
		"https://hub.example.com:0", "https://项目.example.com", "https://a.example.com,b.example.com",
		"https://*.example.com",
	}
	for _, input := range invalid {
		if _, err := Load(envFrom(map[string]string{"PUBLIC_ORIGIN": input}), t.TempDir()); err == nil {
			t.Errorf("Load(%q) must fail", input)
		}
	}
}

func TestPublicOriginFromFileAndHTTPSFlag(t *testing.T) {
	cfg, err := Load(envFrom(nil), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if cfg.PublicOrigin != "" || cfg.PublicHTTPS() {
		t.Fatalf("LAN default = %q/%v", cfg.PublicOrigin, cfg.PublicHTTPS())
	}

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "config.json"),
		[]byte(`{"publicOrigin": "https://Hub.example.com"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err = Load(envFrom(nil), dir)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.PublicOrigin != "https://hub.example.com" || !cfg.PublicHTTPS() {
		t.Fatalf("from file = %q/%v", cfg.PublicOrigin, cfg.PublicHTTPS())
	}
	cfg, err = Load(envFrom(map[string]string{"PUBLIC_ORIGIN": "http://127.0.0.1:8787"}), dir)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.PublicOrigin != "http://127.0.0.1:8787" || cfg.PublicHTTPS() {
		t.Fatalf("env override = %q/%v", cfg.PublicOrigin, cfg.PublicHTTPS())
	}
}
