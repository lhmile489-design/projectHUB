package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// Change is one row in change_log. Version and the nullable IDs are optional.
type Change struct {
	Entity    string
	EntityID  int64
	ProjectID *int64
	Op        string
	Version   *int64
	ActorID   *int64
}

// RecordChange appends a change_log row using the current time.
func RecordChange(ctx context.Context, tx *sql.Tx, change Change) (int64, error) {
	return RecordChangeAt(ctx, tx, change, time.Now())
}

// RecordChangeAt appends a change_log row with an injected clock.
func RecordChangeAt(ctx context.Context, tx *sql.Tx, change Change, at time.Time) (int64, error) {
	result, err := tx.ExecContext(ctx, `INSERT INTO change_log
		(entity, entity_id, project_id, op, version, actor_id, at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		change.Entity, change.EntityID, change.ProjectID, change.Op, change.Version, change.ActorID, at.UnixMilli(),
	)
	if err != nil {
		return 0, fmt.Errorf("record change: %w", err)
	}
	seq, err := result.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("change sequence: %w", err)
	}
	return seq, nil
}
