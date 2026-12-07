package realtime

import (
	"context"
	"database/sql"
	"io"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"projecthub/internal/store"
)

func TestPollBackpressureClosesSlowClient(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "app.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	if _, err := store.Migrate(context.Background(), db, nil); err != nil {
		t.Fatal(err)
	}
	if err := store.Tx(context.Background(), db, func(tx *sql.Tx) error {
		for index := 0; index < 300; index++ {
			if _, err := store.RecordChange(context.Background(), tx, store.Change{
				Entity: "task", EntityID: int64(index + 1), Op: "update",
			}); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	hub := New(db, time.Now, slog.New(slog.NewTextHandler(io.Discard, nil)))
	hub.QueueSize = 1
	hub.lastSeq = 0
	fast := &client{ch: make(chan string, 400), closed: make(chan struct{})}
	slow := &client{ch: make(chan string, 1), closed: make(chan struct{})}
	hub.clients = map[*client]struct{}{fast: {}, slow: {}}
	hub.poll()

	select {
	case <-slow.closed:
	default:
		t.Fatal("slow client was not closed")
	}
	if len(fast.ch) != 300 {
		t.Fatalf("fast client received %d events, want 300", len(fast.ch))
	}
	if _, ok := hub.clients[slow]; ok {
		t.Fatal("slow client still registered")
	}
}
