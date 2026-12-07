package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// IdemKey identifies one create request by user and entity.
type IdemKey struct {
	RequestID string
	UserID    int64
	Entity    string
}

// WithIdempotency returns the first created id for the key, or calls create
// and records it using the current time. The lookup and insert run in the
// caller's transaction.
func WithIdempotency(ctx context.Context, tx *sql.Tx, key IdemKey, create func() (int64, error)) (int64, bool, error) {
	return WithIdempotencyAt(ctx, tx, key, time.Now(), create)
}

// WithIdempotencyAt is WithIdempotency with an injected clock.
func WithIdempotencyAt(ctx context.Context, tx *sql.Tx, key IdemKey, at time.Time, create func() (int64, error)) (int64, bool, error) {
	var existingEntity string
	var existingID int64
	err := tx.QueryRowContext(ctx,
		"SELECT entity, entity_id FROM client_requests WHERE request_id = ? AND user_id = ?",
		key.RequestID, key.UserID,
	).Scan(&existingEntity, &existingID)
	switch {
	case err == nil:
		if existingEntity != key.Entity {
			return 0, false, fmt.Errorf("request id %q was already used for entity %q", key.RequestID, existingEntity)
		}
		return existingID, true, nil
	case !errors.Is(err, sql.ErrNoRows):
		return 0, false, fmt.Errorf("look up idempotency key: %w", err)
	}

	id, err := create()
	if err != nil {
		return 0, false, err
	}
	if _, err := tx.ExecContext(ctx,
		"INSERT INTO client_requests (request_id, user_id, entity, entity_id, created_at) VALUES (?, ?, ?, ?, ?)",
		key.RequestID, key.UserID, key.Entity, id, at.UnixMilli(),
	); err != nil {
		return 0, false, fmt.Errorf("record idempotency key: %w", err)
	}
	return id, false, nil
}
