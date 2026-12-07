package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"strconv"
	"strings"
	"time"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

// ErrChecksumMismatch means an already-applied migration file changed.
var ErrChecksumMismatch = errors.New("migration checksum mismatch")

const schemaMigrationsTable = `
CREATE TABLE IF NOT EXISTS schema_migrations (
    version INTEGER PRIMARY KEY,
    name TEXT NOT NULL,
    checksum TEXT NOT NULL,
    applied_at INTEGER NOT NULL
)`

type migration struct {
	version  int
	name     string
	sql      string
	checksum string
}

// Migrate applies embedded migrations. before is called only when the database
// already has applied migrations and has pending work.
func Migrate(ctx context.Context, db *sql.DB, before func(pending []string) error) ([]string, error) {
	files, err := fs.Sub(migrationFiles, "migrations")
	if err != nil {
		return nil, fmt.Errorf("open embedded migrations: %w", err)
	}
	return migrateFS(ctx, db, files, before)
}

func migrateFS(ctx context.Context, db *sql.DB, files fs.FS, before func(pending []string) error) ([]string, error) {
	if db == nil {
		return nil, fmt.Errorf("database is nil")
	}
	if _, err := db.ExecContext(ctx, schemaMigrationsTable); err != nil {
		return nil, fmt.Errorf("create schema_migrations: %w", err)
	}

	names, err := fs.Glob(files, "*.sql")
	if err != nil {
		return nil, fmt.Errorf("list migrations: %w", err)
	}
	sort.Strings(names)

	migrations := make([]migration, 0, len(names))
	byVersion := make(map[int]string, len(names))
	for _, name := range names {
		data, err := fs.ReadFile(files, name)
		if err != nil {
			return nil, fmt.Errorf("read migration %s: %w", name, err)
		}
		versionText, _, ok := strings.Cut(strings.TrimSuffix(name, ".sql"), "_")
		if !ok {
			return nil, fmt.Errorf("migration %s has no version prefix", name)
		}
		version, err := strconv.Atoi(versionText)
		if err != nil {
			return nil, fmt.Errorf("migration %s has invalid version: %w", name, err)
		}
		if other, exists := byVersion[version]; exists {
			return nil, fmt.Errorf("migrations %s and %s share version %d", other, name, version)
		}
		byVersion[version] = name
		normalized := normalizeMigration(string(data))
		sum := sha256.Sum256([]byte(normalized))
		migrations = append(migrations, migration{
			version:  version,
			name:     name,
			sql:      normalized,
			checksum: hex.EncodeToString(sum[:]),
		})
	}

	appliedRows, err := db.QueryContext(ctx, "SELECT version, name, checksum FROM schema_migrations")
	if err != nil {
		return nil, fmt.Errorf("read schema_migrations: %w", err)
	}

	applied := make(map[int]string)
	for appliedRows.Next() {
		var version int
		var name, checksum string
		if err := appliedRows.Scan(&version, &name, &checksum); err != nil {
			_ = appliedRows.Close()
			return nil, fmt.Errorf("scan schema_migrations: %w", err)
		}
		applied[version] = checksum
	}
	if err := appliedRows.Err(); err != nil {
		_ = appliedRows.Close()
		return nil, fmt.Errorf("read schema_migrations: %w", err)
	}
	if err := appliedRows.Close(); err != nil {
		return nil, fmt.Errorf("close schema_migrations: %w", err)
	}

	var pending []migration
	for _, item := range migrations {
		stored, exists := applied[item.version]
		if !exists {
			pending = append(pending, item)
			continue
		}
		if stored != item.checksum {
			return nil, fmt.Errorf("%w: %s", ErrChecksumMismatch, item.name)
		}
	}
	if len(applied) > 0 {
		for version := range applied {
			if _, exists := byVersion[version]; !exists {
				return nil, fmt.Errorf("applied migration version %d is missing from the embedded files", version)
			}
		}
	}

	if len(pending) > 0 && len(applied) > 0 && before != nil {
		pendingNames := make([]string, 0, len(pending))
		for _, item := range pending {
			pendingNames = append(pendingNames, item.name)
		}
		if err := before(pendingNames); err != nil {
			return nil, err
		}
	}

	var appliedNames []string
	for _, item := range pending {
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return appliedNames, fmt.Errorf("begin migration %s: %w", item.name, err)
		}
		if _, err := tx.ExecContext(ctx, item.sql); err != nil {
			_ = tx.Rollback()
			return appliedNames, fmt.Errorf("apply migration %s: %w", item.name, err)
		}
		if _, err := tx.ExecContext(ctx,
			"INSERT INTO schema_migrations (version, name, checksum, applied_at) VALUES (?, ?, ?, ?)",
			item.version, item.name, item.checksum, time.Now().UnixMilli(),
		); err != nil {
			_ = tx.Rollback()
			return appliedNames, fmt.Errorf("record migration %s: %w", item.name, err)
		}
		if err := tx.Commit(); err != nil {
			_ = tx.Rollback()
			return appliedNames, fmt.Errorf("commit migration %s: %w", item.name, err)
		}
		appliedNames = append(appliedNames, item.name)
	}
	return appliedNames, nil
}

func normalizeMigration(sqlText string) string {
	sqlText = strings.ReplaceAll(sqlText, "\r\n", "\n")
	return strings.ReplaceAll(sqlText, "\r", "\n")
}
