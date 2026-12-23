package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// ValidatePort reports whether port can be used as the service port.
func ValidatePort(port int) error {
	if port < 1 || port > 65535 {
		return fmt.Errorf("端口需为 1–65535 的整数")
	}
	return nil
}

// CheckPortAvailable reports whether host:port can be listened on right now.
// The listener is closed again immediately, so the answer is advisory: the
// real Start still has to handle a port taken in between.
func CheckPortAvailable(host string, port int) error {
	if err := ValidatePort(port); err != nil {
		return err
	}
	if strings.TrimSpace(host) == "" {
		host = "0.0.0.0"
	}
	listener, err := net.Listen("tcp", net.JoinHostPort(host, strconv.Itoa(port)))
	if err != nil {
		return fmt.Errorf("端口 %d 已被占用或没有权限使用", port)
	}
	return listener.Close()
}

// SavePort writes port into DATA_DIR/config.json and keeps every other key.
// A config.json that cannot be parsed is left untouched and reported.
func SavePort(dataDir string, port int) error {
	if err := ValidatePort(port); err != nil {
		return err
	}
	if strings.TrimSpace(dataDir) == "" {
		return errors.New("数据目录为空")
	}
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return fmt.Errorf("create data directory: %w", err)
	}

	path := filepath.Join(dataDir, "config.json")
	values := map[string]json.RawMessage{}
	data, err := os.ReadFile(path)
	switch {
	case err == nil:
		if len(strings.TrimSpace(string(data))) > 0 {
			if err := json.Unmarshal(data, &values); err != nil {
				return fmt.Errorf("parse %s: %w", path, err)
			}
		}
	case errors.Is(err, os.ErrNotExist):
	default:
		return fmt.Errorf("read %s: %w", path, err)
	}

	values["port"] = json.RawMessage(strconv.Itoa(port))
	out, err := json.MarshalIndent(values, "", "  ")
	if err != nil {
		return fmt.Errorf("encode config: %w", err)
	}
	out = append(out, '\n')

	tmp, err := os.CreateTemp(dataDir, "config-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp config: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := func() { _ = os.Remove(tmpName) }
	if _, err := tmp.Write(out); err != nil {
		_ = tmp.Close()
		cleanup()
		return fmt.Errorf("write temp config: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		cleanup()
		return fmt.Errorf("sync temp config: %w", err)
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return fmt.Errorf("close temp config: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		cleanup()
		return fmt.Errorf("replace %s: %w", path, err)
	}
	return nil
}
