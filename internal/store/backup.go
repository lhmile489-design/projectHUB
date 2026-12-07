package store

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
)

// BackupTo creates a consistent SQLite snapshot at path using VACUUM INTO.
func BackupTo(ctx context.Context, db *sql.DB, path string) error {
	if db == nil {
		return fmt.Errorf("database is nil")
	}
	if path == "" {
		return fmt.Errorf("backup path is empty")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create backup directory: %w", err)
	}

	tempFile, err := os.CreateTemp(filepath.Dir(path), ".projecthub-backup-*.sqlite")
	if err != nil {
		return fmt.Errorf("create temporary backup: %w", err)
	}
	tempPath := tempFile.Name()
	if err := tempFile.Close(); err != nil {
		_ = os.Remove(tempPath)
		return fmt.Errorf("close temporary backup: %w", err)
	}
	if err := os.Remove(tempPath); err != nil {
		return fmt.Errorf("prepare temporary backup path: %w", err)
	}

	if _, err := db.ExecContext(ctx, "VACUUM INTO ?", tempPath); err != nil {
		_ = os.Remove(tempPath)
		return fmt.Errorf("vacuum into backup: %w", err)
	}
	if err := os.Rename(tempPath, path); err != nil {
		_ = os.Remove(tempPath)
		return fmt.Errorf("rename backup: %w", err)
	}
	return nil
}
