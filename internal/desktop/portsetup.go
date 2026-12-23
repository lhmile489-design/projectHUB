package desktop

import (
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"projecthub/internal/config"
)

//go:embed portsetup.html
var portSetupHTML string

// portSetup is the tiny local web service behind the "修改端口" window. It
// listens on 127.0.0.1 only, on a random port, and every URL carries an
// unguessable token so a web page in the user's browser cannot drive it.
type portSetup struct {
	dataDir        string
	host           string
	currentPort    int
	currentRunning bool
	envPortSet     bool
	token          string
	onSaved        func(port int)
	onCancel       func()
	ips            func() []net.IP
}

type setupBootstrap struct {
	CurrentPort int  `json:"currentPort"`
	Running     bool `json:"running"`
	EnvPortSet  bool `json:"envPortSet"`
}

type checkResponse struct {
	OK      bool     `json:"ok"`
	Message string   `json:"message"`
	URLs    []string `json:"urls,omitempty"`
}

func (p *portSetup) sameAsRunning(port int) bool {
	return p.currentRunning && port == p.currentPort
}

// Handler returns the HTTP handler served inside the setup window.
func (p *portSetup) Handler() http.Handler {
	mux := http.NewServeMux()
	prefix := "/" + p.token
	mux.HandleFunc("GET "+prefix+"/{$}", p.page)
	mux.HandleFunc("GET "+prefix+"/check", p.check)
	mux.HandleFunc("POST "+prefix+"/save", p.save)
	mux.HandleFunc("POST "+prefix+"/cancel", p.cancel)
	return localOnly(mux)
}

// localOnly rejects requests whose Host is not a loopback address, which
// blocks DNS-rebinding style access from other sites.
func localOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.Host)
		if err != nil {
			host = r.Host
		}
		if host != "127.0.0.1" && host != "localhost" && host != "[::1]" && host != "::1" {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}

func (p *portSetup) page(w http.ResponseWriter, _ *http.Request) {
	boot, err := json.Marshal(setupBootstrap{
		CurrentPort: p.currentPort, Running: p.currentRunning, EnvPortSet: p.envPortSet,
	})
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy",
		"default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; connect-src 'self'; base-uri 'none'; form-action 'none'")
	_, _ = w.Write([]byte(strings.Replace(portSetupHTML, "__BOOTSTRAP__", string(boot), 1)))
}

func writeSetupJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func (p *portSetup) evaluate(port int) (checkResponse, int) {
	if err := config.ValidatePort(port); err != nil {
		return checkResponse{Message: err.Error()}, http.StatusBadRequest
	}
	if p.sameAsRunning(port) {
		return checkResponse{Message: "与当前正在使用的端口相同，无需修改"}, http.StatusBadRequest
	}
	if err := config.CheckPortAvailable(p.host, port); err != nil {
		return checkResponse{Message: err.Error()}, http.StatusConflict
	}
	return checkResponse{
		OK:      true,
		Message: "端口可用",
		URLs:    LANURLs(port, p.ips()),
	}, http.StatusOK
}

func (p *portSetup) check(w http.ResponseWriter, r *http.Request) {
	port, err := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("port")))
	if err != nil {
		writeSetupJSON(w, http.StatusOK, checkResponse{Message: "请输入 1–65535 的数字"})
		return
	}
	result, _ := p.evaluate(port)
	writeSetupJSON(w, http.StatusOK, result)
}

func (p *portSetup) save(w http.ResponseWriter, r *http.Request) {
	if !strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")), "application/json") {
		writeSetupJSON(w, http.StatusUnsupportedMediaType, checkResponse{Message: "请求格式不正确"})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1024)
	var input struct {
		Port int `json:"port"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeSetupJSON(w, http.StatusBadRequest, checkResponse{Message: "请求内容不正确"})
		return
	}
	result, status := p.evaluate(input.Port)
	if !result.OK {
		writeSetupJSON(w, status, result)
		return
	}
	if err := config.SavePort(p.dataDir, input.Port); err != nil {
		writeSetupJSON(w, http.StatusInternalServerError, checkResponse{Message: "保存失败：" + err.Error()})
		return
	}
	result.Message = "已保存，正在重启 ProjectHub…"
	writeSetupJSON(w, http.StatusOK, result)
	if p.onSaved != nil {
		go p.onSaved(input.Port)
	}
}

func (p *portSetup) cancel(w http.ResponseWriter, r *http.Request) {
	if !strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")), "application/json") {
		writeSetupJSON(w, http.StatusUnsupportedMediaType, checkResponse{Message: "请求格式不正确"})
		return
	}
	writeSetupJSON(w, http.StatusOK, checkResponse{OK: true})
	if p.onCancel != nil {
		go p.onCancel()
	}
}

func newSetupToken() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

// serve starts the setup service on a random loopback port and returns the
// page URL and a function that stops it.
func (p *portSetup) serve() (string, func(), error) {
	if p.token == "" {
		token, err := newSetupToken()
		if err != nil {
			return "", nil, err
		}
		p.token = token
	}
	if p.ips == nil {
		p.ips = localIPs
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", nil, err
	}
	server := &http.Server{Handler: p.Handler(), ReadHeaderTimeout: 5 * time.Second}
	go func() {
		if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			_ = err
		}
	}()
	url := "http://" + listener.Addr().String() + "/" + p.token + "/"
	stop := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = server.Shutdown(ctx)
	}
	return url, stop, nil
}
