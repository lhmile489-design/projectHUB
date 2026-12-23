package desktop

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func newTestSetup(t *testing.T, currentPort int, running bool) (*portSetup, *atomic.Int64, string) {
	t.Helper()
	dir := t.TempDir()
	saved := new(atomic.Int64)
	setup := &portSetup{
		dataDir:        dir,
		host:           "127.0.0.1",
		currentPort:    currentPort,
		currentRunning: running,
		token:          "tok123",
		onSaved:        func(port int) { saved.Store(int64(port)) },
		ips:            func() []net.IP { return []net.IP{net.ParseIP("192.168.1.20")} },
	}
	return setup, saved, dir
}

func freePort(t *testing.T) int {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	return port
}

func doSetup(t *testing.T, handler http.Handler, method, target, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	req.Host = "127.0.0.1:5555"
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func TestPortSetupRequiresTokenAndLocalHost(t *testing.T) {
	setup, _, _ := newTestSetup(t, 8080, false)
	handler := setup.Handler()

	if rec := doSetup(t, handler, http.MethodGet, "/wrong/", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("wrong token = %d, want 404", rec.Code)
	}
	if rec := doSetup(t, handler, http.MethodGet, "/tok123/", ""); rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), "修改服务端口") {
		t.Fatalf("page = %d %q", rec.Code, rec.Body.String())
	}

	req := httptest.NewRequest(http.MethodGet, "/tok123/", nil)
	req.Host = "evil.example.com"
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("foreign Host = %d, want 403", rec.Code)
	}
}

func TestPortSetupCheck(t *testing.T) {
	setup, _, _ := newTestSetup(t, 8080, false)
	handler := setup.Handler()

	held, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = held.Close() }()
	heldPort := held.Addr().(*net.TCPAddr).Port

	var body struct {
		OK      bool     `json:"ok"`
		Message string   `json:"message"`
		URLs    []string `json:"urls"`
	}
	rec := doSetup(t, handler, http.MethodGet, "/tok123/check?port="+strconv.Itoa(heldPort), "")
	if rec.Code != http.StatusOK {
		t.Fatalf("check busy = %d", rec.Code)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.OK || !strings.Contains(body.Message, "已被占用") {
		t.Fatalf("busy port body = %#v", body)
	}

	free := freePort(t)
	rec = doSetup(t, handler, http.MethodGet, "/tok123/check?port="+strconv.Itoa(free), "")
	body.URLs = nil
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if !body.OK || len(body.URLs) != 1 || body.URLs[0] != "http://192.168.1.20:"+strconv.Itoa(free)+"/" {
		t.Fatalf("free port body = %#v", body)
	}

	rec = doSetup(t, handler, http.MethodGet, "/tok123/check?port=abc", "")
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.OK {
		t.Fatalf("non numeric port must be invalid: %#v", body)
	}
}

func TestPortSetupSaveWritesConfigAndNotifies(t *testing.T) {
	setup, saved, dir := newTestSetup(t, 8080, false)
	handler := setup.Handler()
	free := freePort(t)

	rec := doSetup(t, handler, http.MethodPost, "/tok123/save", `{"port":`+strconv.Itoa(free)+`}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("save = %d %s", rec.Code, rec.Body)
	}
	data, err := os.ReadFile(filepath.Join(dir, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), strconv.Itoa(free)) {
		t.Fatalf("config.json = %s", data)
	}
	deadline := time.Now().Add(time.Second)
	for saved.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if saved.Load() != int64(free) {
		t.Fatalf("onSaved port = %d, want %d", saved.Load(), free)
	}
}

func TestPortSetupSaveRejectsBadRequests(t *testing.T) {
	setup, saved, dir := newTestSetup(t, 8080, true)
	handler := setup.Handler()

	held, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = held.Close() }()
	heldPort := held.Addr().(*net.TCPAddr).Port

	cases := []struct {
		name, body, contentType string
		want                    int
	}{
		{"busy port", `{"port":` + strconv.Itoa(heldPort) + `}`, "application/json", http.StatusConflict},
		{"out of range", `{"port":70000}`, "application/json", http.StatusBadRequest},
		{"same as running port", `{"port":8080}`, "application/json", http.StatusBadRequest},
		{"bad json", `{"port":`, "application/json", http.StatusBadRequest},
		{"wrong content type", `{"port":9000}`, "text/plain", http.StatusUnsupportedMediaType},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/tok123/save", strings.NewReader(tc.body))
			req.Host = "127.0.0.1:5555"
			req.Header.Set("Content-Type", tc.contentType)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d; body=%s", rec.Code, tc.want, rec.Body)
			}
		})
	}
	time.Sleep(50 * time.Millisecond)
	if saved.Load() != 0 {
		t.Fatalf("onSaved must not run for rejected requests, got %d", saved.Load())
	}
	if _, err := os.Stat(filepath.Join(dir, "config.json")); !os.IsNotExist(err) {
		t.Fatalf("rejected requests must not write config.json: %v", err)
	}
}

func TestPortSetupFailedStateAllowsCurrentPortCheckToReportBusy(t *testing.T) {
	setup, _, _ := newTestSetup(t, 8080, false)
	if setup.sameAsRunning(8080) {
		t.Fatal("when the service is not running the current port is not 'the running port'")
	}
	setup.currentRunning = true
	if !setup.sameAsRunning(8080) || setup.sameAsRunning(8081) {
		t.Fatal("sameAsRunning mismatch")
	}
}

func TestPortSetupCancelNotifies(t *testing.T) {
	setup, _, _ := newTestSetup(t, 8080, false)
	var cancelled atomic.Bool
	setup.onCancel = func() { cancelled.Store(true) }
	handler := setup.Handler()

	if rec := doSetup(t, handler, http.MethodPost, "/tok123/cancel", `{}`); rec.Code != http.StatusOK {
		t.Fatalf("cancel = %d", rec.Code)
	}
	deadline := time.Now().Add(time.Second)
	for !cancelled.Load() && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if !cancelled.Load() {
		t.Fatal("onCancel was not called")
	}
}
