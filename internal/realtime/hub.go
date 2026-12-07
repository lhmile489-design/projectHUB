// Package realtime streams change-log events to browsers with SSE.
package realtime

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"projecthub/internal/auth"
	"projecthub/internal/domain"
)

const (
	defaultPollInterval      = 250 * time.Millisecond
	defaultHeartbeatInterval = 15 * time.Second
	defaultDayInterval       = time.Minute
	defaultQueueSize         = 256
	heartbeatFrame           = ": hb\n\n"
)

// Hub polls change_log while clients are connected and broadcasts SSE events.
// PollInterval, HeartbeatInterval, DayInterval and QueueSize are tunables for
// tests; New sets the production defaults.
type Hub struct {
	PollInterval      time.Duration
	HeartbeatInterval time.Duration
	DayInterval       time.Duration
	QueueSize         int

	db   *sql.DB
	now  func() time.Time
	log  *slog.Logger
	done chan struct{}

	mu        sync.Mutex
	clients   map[*client]struct{}
	lastSeq   int64
	lastDay   string
	closed    bool
	closeOnce sync.Once
}

// New builds a hub and starts its event cursor at the current change_log max.
func New(db *sql.DB, now func() time.Time, log *slog.Logger) *Hub {
	if now == nil {
		now = time.Now
	}
	if log == nil {
		log = slog.Default()
	}
	hub := &Hub{
		PollInterval:      defaultPollInterval,
		HeartbeatInterval: defaultHeartbeatInterval,
		DayInterval:       defaultDayInterval,
		QueueSize:         defaultQueueSize,
		db:                db,
		now:               now,
		log:               log,
		done:              make(chan struct{}),
		clients:           map[*client]struct{}{},
	}
	hub.lastDay = domain.TodayIn(now(), time.Local)
	if db != nil {
		var max sql.NullInt64
		if err := db.QueryRow("SELECT COALESCE(MAX(seq), 0) FROM change_log").Scan(&max); err == nil {
			hub.lastSeq = max.Int64
		} else {
			log.Error("realtime cursor", "error", err)
		}
	}
	return hub
}

// Run polls the change log and sends heartbeats until ctx is canceled or Close
// is called.
func (h *Hub) Run(ctx context.Context) {
	poll := time.NewTicker(h.PollInterval)
	heartbeat := time.NewTicker(h.HeartbeatInterval)
	day := time.NewTicker(h.DayInterval)
	defer poll.Stop()
	defer heartbeat.Stop()
	defer day.Stop()
	defer h.closeClients()
	for {
		select {
		case <-ctx.Done():
			return
		case <-h.done:
			return
		case <-poll.C:
			h.poll()
		case <-heartbeat.C:
			h.heartbeat()
		case <-day.C:
			h.dayTick()
		}
	}
}

// Close ends every stream and stops Run. It is safe to call more than once.
func (h *Hub) Close() {
	h.closeOnce.Do(func() {
		h.mu.Lock()
		h.closed = true
		clients := make([]*client, 0, len(h.clients))
		for c := range h.clients {
			clients = append(clients, c)
		}
		h.clients = map[*client]struct{}{}
		h.mu.Unlock()
		close(h.done)
		for _, c := range clients {
			c.close("")
		}
	})
}

// ServeHTTP streams EVT-01 for an already authenticated user and session.
func (h *Hub) ServeHTTP(w http.ResponseWriter, r *http.Request, userID, sessionID int64) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	maxSeq, minSeq, err := h.seqRange(r.Context())
	if err != nil {
		h.log.Error("realtime sequence range", "error", err)
		http.Error(w, "events unavailable", http.StatusInternalServerError)
		return
	}
	lastID, hasLastID := parseLastEventID(r.Header.Get("Last-Event-ID"))
	cursor := maxSeq
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	if err := writeSSE(w, flusher, "retry: 3000\n\n"); err != nil {
		return
	}
	if hasLastID {
		if lastID > maxSeq {
			cursor = maxSeq
			if err := writeSSE(w, flusher, resyncFrame(maxSeq)); err != nil {
				return
			}
		} else if maxSeq > 0 && lastID < minSeq-1 {
			cursor = maxSeq
			if err := writeSSE(w, flusher, resyncFrame(maxSeq)); err != nil {
				return
			}
		} else {
			cursor = lastID
			if err := h.replay(r.Context(), w, flusher, &cursor, maxSeq); err != nil {
				return
			}
		}
	}

	c := h.newClient(userID, sessionID)
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		c.close("")
		return
	}
	if err := h.catchUpLocked(r.Context(), w, flusher, &cursor); err != nil {
		h.mu.Unlock()
		c.close("")
		return
	}
	c.cursor = cursor
	h.clients[c] = struct{}{}
	h.mu.Unlock()

	defer h.remove(c)
	for {
		select {
		case <-r.Context().Done():
			return
		case <-c.closed:
			if final := c.takeFinal(); final != "" {
				_ = writeSSE(w, flusher, final)
			}
			return
		case frame := <-c.ch:
			if err := writeSSE(w, flusher, frame); err != nil {
				return
			}
		}
	}
}

// RevokeUser closes every stream of userID after sending session-revoked.
func (h *Hub) RevokeUser(userID int64, reason string) {
	h.revoke(func(c *client) bool { return c.userID == userID }, reason)
}

// RevokeOtherSessions closes userID's streams except keepSessionID.
func (h *Hub) RevokeOtherSessions(userID, keepSessionID int64, reason string) {
	h.revoke(func(c *client) bool {
		return c.userID == userID && c.sessionID != keepSessionID
	}, reason)
}

func (h *Hub) revoke(match func(*client) bool, reason string) {
	frame := sessionRevokedFrame(reason)
	h.mu.Lock()
	targets := []*client{}
	for c := range h.clients {
		if match(c) {
			targets = append(targets, c)
			delete(h.clients, c)
		}
	}
	h.mu.Unlock()
	for _, c := range targets {
		c.close(frame)
	}
}

func (h *Hub) poll() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed || len(h.clients) == 0 {
		return
	}
	for {
		rows, err := h.db.QueryContext(context.Background(),
			`SELECT seq, entity, entity_id, project_id, op, version, actor_id, at
			   FROM change_log WHERE seq > ? ORDER BY seq LIMIT 500`, h.lastSeq)
		if err != nil {
			h.log.Error("realtime poll", "error", err)
			return
		}
		count := 0
		for rows.Next() {
			row, err := scanChange(rows)
			if err != nil {
				h.log.Error("realtime scan change", "error", err)
				_ = rows.Close()
				return
			}
			count++
			h.lastSeq = row.Seq
			frame := changeFrame(row)
			for c := range h.clients {
				if row.Seq <= c.cursor {
					continue
				}
				if c.send(frame) {
					c.cursor = row.Seq
				} else {
					delete(h.clients, c)
				}
			}
		}
		err = rows.Err()
		_ = rows.Close()
		if err != nil {
			h.log.Error("realtime iterate changes", "error", err)
			return
		}
		if count < 500 {
			return
		}
	}
}

func (h *Hub) heartbeat() {
	h.mu.Lock()
	clients := make([]*client, 0, len(h.clients))
	for c := range h.clients {
		clients = append(clients, c)
	}
	h.mu.Unlock()
	for _, c := range clients {
		if !h.sessionValid(c) {
			c.close("")
			h.remove(c)
			continue
		}
		if !c.send(heartbeatFrame) {
			h.remove(c)
		}
	}
}

func (h *Hub) dayTick() {
	today := domain.TodayIn(h.now(), time.Local)
	h.mu.Lock()
	if today == h.lastDay {
		count := len(h.clients)
		h.mu.Unlock()
		h.log.Info("sse connections", "count", count)
		return
	}
	h.lastDay = today
	clients := make([]*client, 0, len(h.clients))
	for c := range h.clients {
		clients = append(clients, c)
	}
	h.mu.Unlock()
	frame := dayChangedFrame(today)
	for _, c := range clients {
		c.send(frame)
	}
	h.log.Info("sse day changed", "today", today, "count", len(clients))
}

func (h *Hub) sessionValid(c *client) bool {
	if h.db == nil {
		return false
	}
	var lastSeen int64
	err := h.db.QueryRowContext(context.Background(),
		`SELECT s.last_seen_at FROM sessions s
		   JOIN users u ON u.id = s.user_id
		  WHERE s.id = ? AND s.user_id = ? AND u.disabled_at IS NULL`,
		c.sessionID, c.userID,
	).Scan(&lastSeen)
	if err != nil {
		return false
	}
	return h.now().Sub(time.UnixMilli(lastSeen)) <= auth.SessionMaxAge
}

func (h *Hub) replay(ctx context.Context, w http.ResponseWriter, flusher http.Flusher, cursor *int64, maxSeq int64) error {
	rows, err := h.db.QueryContext(ctx,
		`SELECT seq, entity, entity_id, project_id, op, version, actor_id, at
		   FROM change_log WHERE seq > ? AND seq <= ? ORDER BY seq`, *cursor, maxSeq)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		row, err := scanChange(rows)
		if err != nil {
			return err
		}
		if err := writeSSE(w, flusher, changeFrame(row)); err != nil {
			return err
		}
		*cursor = row.Seq
	}
	return rows.Err()
}

func (h *Hub) catchUpLocked(ctx context.Context, w http.ResponseWriter, flusher http.Flusher, cursor *int64) error {
	rows, err := h.db.QueryContext(ctx,
		`SELECT seq, entity, entity_id, project_id, op, version, actor_id, at
		   FROM change_log WHERE seq > ? ORDER BY seq`, *cursor)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		row, err := scanChange(rows)
		if err != nil {
			return err
		}
		if err := writeSSE(w, flusher, changeFrame(row)); err != nil {
			return err
		}
		*cursor = row.Seq
	}
	return rows.Err()
}

func (h *Hub) seqRange(ctx context.Context) (int64, int64, error) {
	if h.db == nil {
		return 0, 0, fmt.Errorf("no database")
	}
	var maxSeq, minSeq sql.NullInt64
	if err := h.db.QueryRowContext(ctx,
		"SELECT MAX(seq), MIN(seq) FROM change_log").Scan(&maxSeq, &minSeq); err != nil {
		return 0, 0, err
	}
	return maxSeq.Int64, minSeq.Int64, nil
}

func (h *Hub) remove(c *client) {
	h.mu.Lock()
	delete(h.clients, c)
	h.mu.Unlock()
}

func (h *Hub) closeClients() {
	h.mu.Lock()
	clients := make([]*client, 0, len(h.clients))
	for c := range h.clients {
		clients = append(clients, c)
	}
	h.clients = map[*client]struct{}{}
	h.mu.Unlock()
	for _, c := range clients {
		c.close("")
	}
}

func (h *Hub) newClient(userID, sessionID int64) *client {
	queue := h.QueueSize
	if queue <= 0 {
		queue = defaultQueueSize
	}
	return &client{
		ch: make(chan string, queue), closed: make(chan struct{}),
		userID: userID, sessionID: sessionID,
	}
}

type changeRow struct {
	Seq       int64
	Entity    string
	EntityID  int64
	ProjectID *int64
	Op        string
	Version   *int64
	ActorID   *int64
	At        int64
}

func scanChange(scanner interface{ Scan(...any) error }) (changeRow, error) {
	var (
		row       changeRow
		projectID sql.NullInt64
		version   sql.NullInt64
		actorID   sql.NullInt64
	)
	if err := scanner.Scan(
		&row.Seq, &row.Entity, &row.EntityID, &projectID, &row.Op, &version, &actorID, &row.At,
	); err != nil {
		return changeRow{}, err
	}
	if projectID.Valid {
		value := projectID.Int64
		row.ProjectID = &value
	}
	if version.Valid {
		value := version.Int64
		row.Version = &value
	}
	if actorID.Valid {
		value := actorID.Int64
		row.ActorID = &value
	}
	return row, nil
}

type changePayload struct {
	Seq       int64  `json:"seq"`
	Entity    string `json:"entity"`
	EntityID  int64  `json:"entityId"`
	ProjectID *int64 `json:"projectId"`
	Op        string `json:"op"`
	Version   *int64 `json:"version"`
	ActorID   *int64 `json:"actorId"`
	At        string `json:"at"`
}

func changeFrame(row changeRow) string {
	payload := changePayload{
		Seq: row.Seq, Entity: row.Entity, EntityID: row.EntityID, ProjectID: row.ProjectID,
		Op: row.Op, Version: row.Version, ActorID: row.ActorID,
		At: time.UnixMilli(row.At).In(time.Local).Format(time.RFC3339),
	}
	encoded, _ := json.Marshal(payload)
	return fmt.Sprintf("id: %d\nevent: change\ndata: %s\n\n", row.Seq, encoded)
}

func resyncFrame(maxSeq int64) string {
	return fmt.Sprintf("event: resync\nid: %d\ndata: {}\n\n", maxSeq)
}

func dayChangedFrame(today string) string {
	return fmt.Sprintf("event: day-changed\ndata: {\"today\":%q}\n\n", today)
}

func sessionRevokedFrame(reason string) string {
	return fmt.Sprintf("event: session-revoked\ndata: {\"reason\":%q}\n\n", reason)
}

func parseLastEventID(value string) (int64, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, false
	}
	parsed, err := strconv.ParseInt(value, 10, 64)
	if err != nil || parsed < 0 {
		return 0, false
	}
	return parsed, true
}

func writeSSE(w http.ResponseWriter, flusher http.Flusher, frame string) error {
	controller := http.NewResponseController(w)
	_ = controller.SetWriteDeadline(time.Now().Add(5 * time.Second))
	if _, err := io.WriteString(w, frame); err != nil {
		return err
	}
	flusher.Flush()
	return nil
}

type client struct {
	ch        chan string
	closed    chan struct{}
	closeOnce sync.Once
	finalMu   sync.Mutex
	final     string
	cursor    int64
	userID    int64
	sessionID int64
}

func (c *client) send(frame string) bool {
	select {
	case <-c.closed:
		return false
	default:
	}
	select {
	case c.ch <- frame:
		return true
	case <-c.closed:
		return false
	default:
		c.close("")
		return false
	}
}

func (c *client) close(final string) {
	c.finalMu.Lock()
	if c.final == "" {
		c.final = final
	}
	c.finalMu.Unlock()
	c.closeOnce.Do(func() { close(c.closed) })
}

func (c *client) takeFinal() string {
	c.finalMu.Lock()
	defer c.finalMu.Unlock()
	return c.final
}
