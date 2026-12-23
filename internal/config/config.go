package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"projecthub/internal/domain"
)

// Config is the runtime configuration of the HTTP service.
type Config struct {
	Port     int
	Host     string
	DataDir  string
	LogLevel slog.Level
	// PublicOrigin is the https origin users type when the service sits behind
	// a reverse proxy, for example https://hub.example.com. Empty means LAN mode.
	PublicOrigin string
}

// PublicHTTPS reports whether users reach the service over https.
func (c Config) PublicHTTPS() bool { return strings.HasPrefix(c.PublicOrigin, "https://") }

type fileConfig struct {
	Port     *int    `json:"port"`
	Host     *string `json:"host"`
	DataDir  *string `json:"dataDir"`
	LogLevel *string `json:"logLevel"`
	// PublicOrigin is the address users type behind a reverse proxy.
	PublicOrigin *string `json:"publicOrigin"`
}

// Load reads defaults, then an optional DATA_DIR/config.json, then environment
// variables. Invalid values are returned as errors instead of silent defaults.
func Load(env func(string) string, dataDirOverride string) (Config, error) {
	if env == nil {
		env = os.Getenv
	}

	cfg := Config{
		Port:     8080,
		Host:     "0.0.0.0",
		LogLevel: slog.LevelInfo,
	}

	baseDataDir := strings.TrimSpace(env("DATA_DIR"))
	if baseDataDir == "" {
		baseDataDir = strings.TrimSpace(dataDirOverride)
	}
	if baseDataDir == "" {
		cwd, err := os.Getwd()
		if err != nil {
			return Config{}, fmt.Errorf("resolve data directory: %w", err)
		}
		baseDataDir = filepath.Join(cwd, "data")
	}
	cfg.DataDir = filepath.Clean(baseDataDir)

	configPath := filepath.Join(cfg.DataDir, "config.json")
	if err := loadFile(configPath, &cfg); err != nil {
		return Config{}, err
	}

	if value := strings.TrimSpace(env("PORT")); value != "" {
		port, err := strconv.Atoi(value)
		if err != nil {
			return Config{}, fmt.Errorf("PORT %q is not a number: %w", value, err)
		}
		cfg.Port = port
	}
	if value := strings.TrimSpace(env("HOST")); value != "" {
		cfg.Host = value
	}
	if value := strings.TrimSpace(env("DATA_DIR")); value != "" {
		cfg.DataDir = filepath.Clean(value)
	}
	if value := strings.TrimSpace(env("LOG_LEVEL")); value != "" {
		level, err := parseLogLevel(value)
		if err != nil {
			return Config{}, err
		}
		cfg.LogLevel = level
	}

	if value := strings.TrimSpace(env("PUBLIC_ORIGIN")); value != "" {
		cfg.PublicOrigin = value
	}
	if cfg.PublicOrigin != "" {
		origin, err := domain.CanonicalOrigin(cfg.PublicOrigin)
		if err != nil {
			return Config{}, fmt.Errorf("PUBLIC_ORIGIN %q: %w", cfg.PublicOrigin, err)
		}
		cfg.PublicOrigin = origin
	}

	if cfg.Port < 1 || cfg.Port > 65535 {
		return Config{}, fmt.Errorf("PORT %d is outside 1-65535", cfg.Port)
	}
	if strings.TrimSpace(cfg.Host) == "" {
		return Config{}, errors.New("HOST is empty")
	}
	if strings.TrimSpace(cfg.DataDir) == "" {
		return Config{}, errors.New("DATA_DIR is empty")
	}
	return cfg, nil
}

func loadFile(path string, cfg *Config) error {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("read %s: %w", path, err)
	}

	var file fileConfig
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&file); err != nil {
		return fmt.Errorf("parse %s: %w", path, err)
	}

	if file.Port != nil {
		cfg.Port = *file.Port
	}
	if file.Host != nil {
		cfg.Host = *file.Host
	}
	if file.DataDir != nil {
		cfg.DataDir = filepath.Clean(*file.DataDir)
	}
	if file.PublicOrigin != nil {
		cfg.PublicOrigin = strings.TrimSpace(*file.PublicOrigin)
	}
	if file.LogLevel != nil {
		level, err := parseLogLevel(*file.LogLevel)
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		cfg.LogLevel = level
	}
	return nil
}

func parseLogLevel(value string) (slog.Level, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "debug":
		return slog.LevelDebug, nil
	case "info":
		return slog.LevelInfo, nil
	case "warn", "warning":
		return slog.LevelWarn, nil
	case "error":
		return slog.LevelError, nil
	default:
		return slog.LevelInfo, fmt.Errorf("unknown LOG_LEVEL %q", value)
	}
}
