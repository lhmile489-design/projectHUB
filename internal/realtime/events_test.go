package realtime_test

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"projecthub/internal/app"
	"projecthub/internal/auth"
	"projecthub/internal/domain"
	"projecthub/internal/projectaccess"
	"projecthub/internal/projects"
	"projecthub/internal/realtime"
	"projecthub/internal/store"
)

const (
	adminPassword  = "test-admin-1234"
	memberPassword = "test-member-1234"
)

type testEnv struct {
	t         *testing.T
	db        *sql.DB
	hub       *realtime.Hub
	server    *httptest.Server
	admin     string
	projectID int64
	nowMu     sync.Mutex
	now       time.Time
	cancel    context.CancelFunc
}

var testUUIDCounter atomic.Uint64

func newTestUUID(prefix string) string {
	return uuidFor(prefix, int(testUUIDCounter.Add(1)))
}

func uuidFor(prefix string, index int) string {
	group := 0
	for _, char := range prefix {
		group = (group*31 + int(char)) & 0xffff
	}
	return fmt.Sprintf("%04x%04x-0000-4000-8000-%012x", group, index&0xffff, index+1)
}

func (e *testEnv) clock() time.Time {
	e.nowMu.Lock()
	defer e.nowMu.Unlock()
	return e.now
}

func (e *testEnv) setNow(value time.Time) {
	e.nowMu.Lock()
	e.now = value
	e.nowMu.Unlock()
}

func (e *testEnv) close() {
	e.hub.Close()
	e.server.Close()
	e.cancel()
	_ = e.db.Close()
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "app.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Migrate(context.Background(), db, nil); err != nil {
		t.Fatal(err)
	}
	authService := auth.New(db)
	if _, err := authService.Setup(context.Background(), auth.SetupInput{
		TeamName: "推送测试", Username: "admin", DisplayName: "管理员", Password: adminPassword,
	}, uuidFor("setup", 1), "test"); err != nil {
		t.Fatal(err)
	}
	project, err := projects.New(db).Create(context.Background(), projectaccess.Actor{ID: 1, Admin: true},
		projects.CreateInput{
			RequestID: uuidFor("project", 1), Name: "Alpha", GroupID: 1,
		})
	if err != nil {
		t.Fatal(err)
	}
	env := &testEnv{
		t: t, db: db, projectID: project.ID, now: time.Date(2026, 12, 4, 9, 0, 0, 0, time.Local),
	}
	env.hub = realtime.New(db, env.clock, slog.New(slog.NewTextHandler(io.Discard, nil)))
	env.hub.PollInterval = 10 * time.Millisecond
	env.hub.HeartbeatInterval = 50 * time.Millisecond
	env.hub.DayInterval = 20 * time.Millisecond
	env.hub.QueueSize = 256
	ctx, cancel := context.WithCancel(context.Background())
	env.cancel = cancel
	go env.hub.Run(ctx)
	env.server = httptest.NewServer(app.New(app.Deps{
		DB: db, Realtime: env.hub, Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Version: "test",
	}))
	env.admin = loginHTTP(t, env.server.URL, "admin", adminPassword)
	return env
}

func loginHTTP(t *testing.T, baseURL, username, password string) string {
	t.Helper()
	body := fmt.Sprintf(`{"username":%q,"password":%q}`, username, password)
	request, err := http.NewRequest("POST", baseURL+"/api/auth/login", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", baseURL)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		payload, _ := io.ReadAll(response.Body)
		t.Fatalf("login %s = %d: %s", username, response.StatusCode, payload)
	}
	cookies := response.Cookies()
	if len(cookies) == 0 {
		t.Fatalf("login %s returned no cookie", username)
	}
	return cookies[0].Name + "=" + cookies[0].Value
}

func doHTTP(t *testing.T, baseURL, cookie, method, path, body string) (int, []byte) {
	t.Helper()
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	request, err := http.NewRequest(method, baseURL+path, reader)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	if method != http.MethodGet {
		request.Header.Set("Origin", baseURL)
	}
	request.Header.Set("Cookie", cookie)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	payload, _ := io.ReadAll(response.Body)
	return response.StatusCode, payload
}

type sseEvent struct {
	Event   string
	ID      string
	Data    string
	Comment string
	Retry   string
}

type sseStream struct {
	body   io.Closer
	header http.Header
	events chan sseEvent
}

func connectSSE(t *testing.T, baseURL, cookie, lastID string) *sseStream {
	t.Helper()
	request, err := http.NewRequest("GET", baseURL+"/api/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	if cookie != "" {
		request.Header.Set("Cookie", cookie)
	}
	if lastID != "" {
		request.Header.Set("Last-Event-ID", lastID)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK {
		payload, _ := io.ReadAll(response.Body)
		_ = response.Body.Close()
		t.Fatalf("events = %d: %s", response.StatusCode, payload)
	}
	stream := &sseStream{body: response.Body, header: response.Header, events: make(chan sseEvent, 1000)}
	go func() {
		defer close(stream.events)
		reader := bufio.NewReader(response.Body)
		var current sseEvent
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				return
			}
			line = strings.TrimRight(line, "\r\n")
			if line == "" {
				if current != (sseEvent{}) {
					stream.events <- current
				}
				current = sseEvent{}
				continue
			}
			if strings.HasPrefix(line, ":") {
				current.Comment = strings.TrimSpace(line[1:])
				continue
			}
			key, value, ok := strings.Cut(line, ":")
			if !ok {
				continue
			}
			value = strings.TrimSpace(value)
			switch key {
			case "event":
				current.Event = value
			case "id":
				current.ID = value
			case "data":
				current.Data = value
			case "retry":
				current.Retry = value
			}
		}
	}()
	return stream
}

func (s *sseStream) next(timeout time.Duration) (sseEvent, bool) {
	select {
	case event, ok := <-s.events:
		return event, ok
	case <-time.After(timeout):
		return sseEvent{}, false
	}
}

func (s *sseStream) waitEvent(t *testing.T, name string, timeout time.Duration) sseEvent {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		remaining := time.Until(deadline)
		if remaining <= 0 {
			t.Fatalf("timed out waiting for event %q", name)
		}
		event, ok := s.next(remaining)
		if !ok {
			t.Fatalf("stream closed while waiting for event %q", name)
		}
		if event.Event == name {
			return event
		}
	}
}

func (s *sseStream) waitClosed(t *testing.T, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		remaining := time.Until(deadline)
		if remaining <= 0 {
			t.Fatal("stream did not close")
		}
		if _, ok := s.next(remaining); !ok {
			return
		}
	}
}

func (s *sseStream) close() { _ = s.body.Close() }

func retryFrame(t *testing.T, stream *sseStream) {
	t.Helper()
	event, ok := stream.next(2 * time.Second)
	if !ok || event.Retry != "3000" {
		t.Fatalf("first frame = %#v, ok=%v", event, ok)
	}
}

func createTaskHTTP(t *testing.T, env *testEnv, title string) map[string]any {
	t.Helper()
	body := fmt.Sprintf(`{"requestId":%q,"title":%q}`, newTestUUID("task-"+title), title)
	status, payload := doHTTP(t, env.server.URL, env.admin, "POST",
		fmt.Sprintf("/api/projects/%d/tasks", env.projectID), body)
	if status != http.StatusCreated {
		t.Fatalf("create task = %d: %s", status, payload)
	}
	var task map[string]any
	if err := json.Unmarshal(payload, &task); err != nil {
		t.Fatal(err)
	}
	return task
}

type changeData struct {
	Seq       int64  `json:"seq"`
	Entity    string `json:"entity"`
	EntityID  int64  `json:"entityId"`
	ProjectID *int64 `json:"projectId"`
	Op        string `json:"op"`
	Version   *int64 `json:"version"`
	ActorID   *int64 `json:"actorId"`
	At        string `json:"at"`
}

func parseChange(t *testing.T, event sseEvent) changeData {
	t.Helper()
	var data changeData
	if err := json.Unmarshal([]byte(event.Data), &data); err != nil {
		t.Fatalf("change data: %v: %s", err, event.Data)
	}
	if event.ID != fmt.Sprintf("%d", data.Seq) {
		t.Fatalf("event id %q != seq %d", event.ID, data.Seq)
	}
	if _, err := time.Parse(time.RFC3339, data.At); err != nil {
		t.Fatalf("at %q is not RFC3339: %v", data.At, err)
	}
	return data
}

func insertChanges(t *testing.T, db *sql.DB, projectID int64, count int) {
	t.Helper()
	if err := store.Tx(context.Background(), db, func(tx *sql.Tx) error {
		for index := 0; index < count; index++ {
			if _, err := store.RecordChange(context.Background(), tx, store.Change{
				Entity: "task", EntityID: int64(1000 + index), ProjectID: &projectID, Op: "update",
			}); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestEventsAuthAndRetryFrame(t *testing.T) {
	env := newTestEnv(t)
	defer env.close()

	response, err := http.Get(env.server.URL + "/api/events")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauthenticated events = %d", response.StatusCode)
	}

	stream := connectSSE(t, env.server.URL, env.admin, "")
	defer stream.close()
	if contentType := stream.header.Get("Content-Type"); !strings.HasPrefix(contentType, "text/event-stream") {
		t.Fatalf("content type = %q", contentType)
	}
	retryFrame(t, stream)
}

func TestEventsBroadcastTaskCreate(t *testing.T) {
	env := newTestEnv(t)
	defer env.close()
	stream := connectSSE(t, env.server.URL, env.admin, "")
	defer stream.close()
	retryFrame(t, stream)

	task := createTaskHTTP(t, env, "event task")
	event := stream.waitEvent(t, "change", 2*time.Second)
	data := parseChange(t, event)
	if data.Entity != "task" || data.Op != "create" {
		t.Fatalf("change = %#v", data)
	}
	if data.ProjectID == nil || *data.ProjectID != env.projectID {
		t.Fatalf("projectId = %#v", data.ProjectID)
	}
	if data.EntityID != int64(task["id"].(float64)) {
		t.Fatalf("entityId = %d, task = %v", data.EntityID, task["id"])
	}
	if data.ActorID == nil || *data.ActorID != 1 {
		t.Fatalf("actorId = %#v", data.ActorID)
	}
}

func TestEventsOrderInOneTransaction(t *testing.T) {
	env := newTestEnv(t)
	defer env.close()
	stream := connectSSE(t, env.server.URL, env.admin, "")
	defer stream.close()
	retryFrame(t, stream)

	insertChanges(t, env.db, env.projectID, 2)
	first := parseChange(t, stream.waitEvent(t, "change", 2*time.Second))
	second := parseChange(t, stream.waitEvent(t, "change", 2*time.Second))
	if second.Seq != first.Seq+1 {
		t.Fatalf("seq order = %d then %d", first.Seq, second.Seq)
	}
}

func TestEventsReplayAfterReconnect(t *testing.T) {
	env := newTestEnv(t)
	defer env.close()
	stream := connectSSE(t, env.server.URL, env.admin, "")
	retryFrame(t, stream)
	createTaskHTTP(t, env, "first")
	first := stream.waitEvent(t, "change", 2*time.Second)
	lastID := first.ID
	stream.close()

	for index := 0; index < 3; index++ {
		createTaskHTTP(t, env, fmt.Sprintf("replay-%d", index))
	}
	replayed := connectSSE(t, env.server.URL, env.admin, lastID)
	defer replayed.close()
	seq := parseChange(t, first).Seq
	for index := 0; index < 3; index++ {
		event := replayed.waitEvent(t, "change", 2*time.Second)
		data := parseChange(t, event)
		if data.Seq != seq+int64(index)+1 {
			t.Fatalf("replayed seq = %d, want %d", data.Seq, seq+int64(index)+1)
		}
	}
	createTaskHTTP(t, env, "after-replay")
	live := parseChange(t, replayed.waitEvent(t, "change", 2*time.Second))
	if live.Seq != seq+4 {
		t.Fatalf("live seq = %d, want %d", live.Seq, seq+4)
	}
}

func TestEventsReplayAfterRestart(t *testing.T) {
	env := newTestEnv(t)
	stream := connectSSE(t, env.server.URL, env.admin, "")
	retryFrame(t, stream)
	createTaskHTTP(t, env, "before restart")
	last := parseChange(t, stream.waitEvent(t, "change", 2*time.Second))
	stream.close()
	env.hub.Close()
	env.server.Close()
	env.cancel()

	insertChanges(t, env.db, env.projectID, 3)
	hub := realtime.New(env.db, env.clock, slog.New(slog.NewTextHandler(io.Discard, nil)))
	hub.PollInterval = 10 * time.Millisecond
	hub.HeartbeatInterval = time.Second
	hub.DayInterval = time.Second
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go hub.Run(ctx)
	server := httptest.NewServer(app.New(app.Deps{
		DB: env.db, Realtime: hub, Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Version: "test",
	}))
	defer server.Close()
	defer hub.Close()

	replayed := connectSSE(t, server.URL, env.admin, fmt.Sprintf("%d", last.Seq))
	defer replayed.close()
	for index := 0; index < 3; index++ {
		data := parseChange(t, replayed.waitEvent(t, "change", 2*time.Second))
		if data.Seq != last.Seq+int64(index)+1 {
			t.Fatalf("restart replay seq = %d, want %d", data.Seq, last.Seq+int64(index)+1)
		}
	}
	_ = env.db.Close()
}

func TestEventsResync(t *testing.T) {
	env := newTestEnv(t)
	defer env.close()
	insertChanges(t, env.db, env.projectID, 120)
	if _, err := env.db.Exec("DELETE FROM change_log WHERE seq < 100"); err != nil {
		t.Fatal(err)
	}
	var max int64
	if err := env.db.QueryRow("SELECT MAX(seq) FROM change_log").Scan(&max); err != nil {
		t.Fatal(err)
	}
	stream := connectSSE(t, env.server.URL, env.admin, "10")
	defer stream.close()
	event := stream.waitEvent(t, "resync", 2*time.Second)
	if event.ID != fmt.Sprintf("%d", max) {
		t.Fatalf("resync id = %q, want %d", event.ID, max)
	}
}

func TestEventsResyncWhenLastIDIsBeyondMax(t *testing.T) {
	env := newTestEnv(t)
	defer env.close()
	insertChanges(t, env.db, env.projectID, 3)
	var max int64
	if err := env.db.QueryRow("SELECT MAX(seq) FROM change_log").Scan(&max); err != nil {
		t.Fatal(err)
	}
	stream := connectSSE(t, env.server.URL, env.admin, fmt.Sprintf("%d", max+10))
	defer stream.close()
	event := stream.waitEvent(t, "resync", 2*time.Second)
	if event.ID != fmt.Sprintf("%d", max) {
		t.Fatalf("resync id = %q, want %d", event.ID, max)
	}
}

func createMemberHTTP(t *testing.T, env *testEnv, username, password string) int64 {
	t.Helper()
	body := fmt.Sprintf(`{"requestId":%q,"username":%q,"displayName":%q,"role":"member","initialPassword":%q}`,
		newTestUUID("member-"+username), username, username, password)
	status, payload := doHTTP(t, env.server.URL, env.admin, "POST", "/api/users", body)
	if status != http.StatusCreated {
		t.Fatalf("create member = %d: %s", status, payload)
	}
	var member struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal(payload, &member); err != nil {
		t.Fatal(err)
	}
	if _, err := env.db.Exec("UPDATE users SET must_change_password = 0 WHERE id = ?", member.ID); err != nil {
		t.Fatal(err)
	}
	return member.ID
}

func TestEventsSessionRevoked(t *testing.T) {
	env := newTestEnv(t)
	defer env.close()
	memberID := createMemberHTTP(t, env, "member-one", memberPassword)
	memberCookie1 := loginHTTP(t, env.server.URL, "member-one", memberPassword)
	memberCookie2 := loginHTTP(t, env.server.URL, "member-one", memberPassword)
	stream1 := connectSSE(t, env.server.URL, memberCookie1, "")
	stream2 := connectSSE(t, env.server.URL, memberCookie2, "")
	defer stream1.close()
	defer stream2.close()
	retryFrame(t, stream1)
	retryFrame(t, stream2)

	status, payload := doHTTP(t, env.server.URL, env.admin, "POST", fmt.Sprintf("/api/users/%d/disable", memberID), "")
	if status != http.StatusOK {
		t.Fatalf("disable = %d: %s", status, payload)
	}
	for _, stream := range []*sseStream{stream1, stream2} {
		event := stream.waitEvent(t, "session-revoked", 2*time.Second)
		if !strings.Contains(event.Data, `"disabled"`) {
			t.Fatalf("revoked data = %s", event.Data)
		}
		stream.waitClosed(t, 2*time.Second)
	}

	if status, payload := doHTTP(t, env.server.URL, env.admin, "POST", fmt.Sprintf("/api/users/%d/enable", memberID), ""); status != http.StatusOK {
		t.Fatalf("enable = %d: %s", status, payload)
	}
	resetCookie := loginHTTP(t, env.server.URL, "member-one", memberPassword)
	resetStream := connectSSE(t, env.server.URL, resetCookie, "")
	defer resetStream.close()
	retryFrame(t, resetStream)
	status, payload = doHTTP(t, env.server.URL, env.admin, "POST",
		fmt.Sprintf("/api/users/%d/reset-password", memberID), `{"newPassword":"reset-member-1234"}`)
	if status != http.StatusNoContent {
		t.Fatalf("reset = %d: %s", status, payload)
	}
	event := resetStream.waitEvent(t, "session-revoked", 2*time.Second)
	if !strings.Contains(event.Data, `"password_reset"`) {
		t.Fatalf("reset data = %s", event.Data)
	}

	otherID := createMemberHTTP(t, env, "member-two", memberPassword)
	otherCookie1 := loginHTTP(t, env.server.URL, "member-two", memberPassword)
	otherCookie2 := loginHTTP(t, env.server.URL, "member-two", memberPassword)
	otherStream1 := connectSSE(t, env.server.URL, otherCookie1, "")
	otherStream2 := connectSSE(t, env.server.URL, otherCookie2, "")
	defer otherStream1.close()
	defer otherStream2.close()
	retryFrame(t, otherStream1)
	retryFrame(t, otherStream2)
	status, payload = doHTTP(t, env.server.URL, otherCookie1, "POST", "/api/me/password",
		fmt.Sprintf(`{"currentPassword":%q,"newPassword":"member-two-new-1234"}`, memberPassword))
	if status != http.StatusNoContent {
		t.Fatalf("change password = %d: %s", status, payload)
	}
	changed := otherStream2.waitEvent(t, "session-revoked", 2*time.Second)
	if !strings.Contains(changed.Data, `"password_changed"`) {
		t.Fatalf("change data = %s", changed.Data)
	}
	createTaskHTTP(t, env, "keeps current session")
	live := otherStream1.waitEvent(t, "change", 2*time.Second)
	if live.Event != "change" {
		t.Fatalf("current session event = %#v", live)
	}
	_ = otherID
}

func TestEventsHeartbeatClosesInvalidSession(t *testing.T) {
	env := newTestEnv(t)
	defer env.close()
	memberID := createMemberHTTP(t, env, "member-expire", memberPassword)
	cookie := loginHTTP(t, env.server.URL, "member-expire", memberPassword)
	stream := connectSSE(t, env.server.URL, cookie, "")
	defer stream.close()
	retryFrame(t, stream)
	if _, err := env.db.Exec("DELETE FROM sessions WHERE user_id = ?", memberID); err != nil {
		t.Fatal(err)
	}
	stream.waitClosed(t, 2*time.Second)

	adminStream := connectSSE(t, env.server.URL, env.admin, "")
	defer adminStream.close()
	retryFrame(t, adminStream)
	env.setNow(env.clock().Add(8 * 24 * time.Hour))
	adminStream.waitClosed(t, 2*time.Second)
}

func TestEventsDayChanged(t *testing.T) {
	env := newTestEnv(t)
	defer env.close()
	stream := connectSSE(t, env.server.URL, env.admin, "")
	defer stream.close()
	retryFrame(t, stream)
	next := env.clock().Add(24 * time.Hour)
	env.setNow(next)
	event := stream.waitEvent(t, "day-changed", 2*time.Second)
	var data struct {
		Today string `json:"today"`
	}
	if err := json.Unmarshal([]byte(event.Data), &data); err != nil {
		t.Fatal(err)
	}
	if data.Today != domain.TodayIn(next, time.Local) {
		t.Fatalf("today = %q", data.Today)
	}
}

func TestEventsHeartbeatComment(t *testing.T) {
	env := newTestEnv(t)
	defer env.close()
	stream := connectSSE(t, env.server.URL, env.admin, "")
	defer stream.close()
	retryFrame(t, stream)
	deadline := time.Now().Add(2 * time.Second)
	for {
		event, ok := stream.next(time.Until(deadline))
		if !ok {
			t.Fatal("heartbeat not received")
		}
		if event.Comment == "hb" {
			return
		}
	}
}

func TestEventsShutdown(t *testing.T) {
	env := newTestEnv(t)
	stream := connectSSE(t, env.server.URL, env.admin, "")
	retryFrame(t, stream)
	started := time.Now()
	env.hub.Close()
	stream.waitClosed(t, 2*time.Second)
	env.server.Close()
	if elapsed := time.Since(started); elapsed > 10*time.Second {
		t.Fatalf("shutdown took %s", elapsed)
	}
	env.cancel()
	_ = env.db.Close()
}
