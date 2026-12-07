// 阶段 07 技术验证 V2（Go 版）：net/http SSE 广播时效、服务重启后按 Last-Event-ID 补发、过旧编号 resync。
// 探索性脚本，不是正式实现。运行：cd spikes/stage07-go && go run ./v2
// 服务端与 20 个客户端在同一进程的不同 goroutine 中运行；客户端模拟 EventSource（自动重连 + Last-Event-ID）。
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const addr = "127.0.0.1:18766"
const clients = 20
const keep = 1000

type event struct {
	Seq    int64 `json:"seq"`
	Entity string `json:"entity"`
	SentAt int64 `json:"sentAt"` // UnixNano
}

// hub：变更日志（正式实现来自数据库 change_log）+ 连接集合
type hub struct {
	mu    sync.Mutex
	log   []event
	seq   int64
	conns map[chan string]struct{}
}

func (h *hub) emit(entity string) {
	h.mu.Lock()
	h.seq++
	e := event{Seq: h.seq, Entity: entity, SentAt: time.Now().UnixNano()}
	h.log = append(h.log, e)
	if len(h.log) > keep {
		h.log = h.log[1:]
	}
	msg := frame(e)
	for c := range h.conns {
		select {
		case c <- msg:
		default: // 慢客户端：正式实现中断开该连接让其重连补发
		}
	}
	h.mu.Unlock()
}

func frame(e event) string {
	b, _ := json.Marshal(e)
	return fmt.Sprintf("id: %d\nevent: change\ndata: %s\n\n", e.Seq, b)
}

func (h *hub) handler(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "no flush", 500)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	ch := make(chan string, 256)
	h.mu.Lock()
	fmt.Fprint(w, "retry: 1000\n\n")
	if last, err := strconv.ParseInt(r.Header.Get("Last-Event-ID"), 10, 64); err == nil && last > 0 {
		if len(h.log) > 0 && last < h.log[0].Seq-1 {
			fmt.Fprintf(w, "id: %d\nevent: resync\ndata: {}\n\n", h.seq)
		} else {
			for _, e := range h.log {
				if e.Seq > last {
					fmt.Fprint(w, frame(e))
				}
			}
		}
	}
	h.conns[ch] = struct{}{}
	h.mu.Unlock()
	fl.Flush()
	defer func() { h.mu.Lock(); delete(h.conns, ch); h.mu.Unlock() }()
	hb := time.NewTicker(15 * time.Second)
	defer hb.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case m := <-ch:
			fmt.Fprint(w, m)
			fl.Flush()
		case <-hb.C:
			fmt.Fprint(w, ": hb\n\n")
			fl.Flush()
		}
	}
}

func (h *hub) count() int { h.mu.Lock(); defer h.mu.Unlock(); return len(h.conns) }

type client struct {
	mu      sync.Mutex
	seqs    []int64
	lat     []float64
	resyncs int
	lastID  string
}

func (c *client) run(ctx context.Context) {
	for ctx.Err() == nil {
		req, _ := http.NewRequestWithContext(ctx, "GET", "http://"+addr+"/events", nil)
		c.mu.Lock()
		if c.lastID != "" {
			req.Header.Set("Last-Event-ID", c.lastID)
		}
		c.mu.Unlock()
		res, err := http.DefaultClient.Do(req)
		if err == nil {
			sc := bufio.NewScanner(res.Body)
			ev := map[string]string{}
			for sc.Scan() {
				line := sc.Text()
				if line == "" {
					c.mu.Lock()
					if id, ok := ev["id"]; ok {
						c.lastID = id
					}
					switch ev["event"] {
					case "resync":
						c.resyncs++
					case "change":
						var e event
						_ = json.Unmarshal([]byte(ev["data"]), &e)
						c.seqs = append(c.seqs, e.Seq)
						c.lat = append(c.lat, float64(time.Now().UnixNano()-e.SentAt)/1e6)
					}
					c.mu.Unlock()
					ev = map[string]string{}
					continue
				}
				if k := strings.Index(line, ":"); k > 0 {
					ev[line[:k]] = strings.TrimSpace(line[k+1:])
				}
			}
			res.Body.Close()
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
	}
}

var failed []string

func check(name string, pass bool, detail string) {
	tag := "PASS"
	if !pass {
		tag = "FAIL"
		failed = append(failed, name)
	}
	fmt.Printf("%s  %s %s\n", tag, name, detail)
}

func start(h *hub) *http.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /events", h.handler)
	srv := &http.Server{Handler: mux}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		panic(err)
	}
	go srv.Serve(ln)
	return srv
}

func waitConns(h *hub, n int) int {
	deadline := time.Now().Add(10 * time.Second)
	for h.count() < n && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	return h.count()
}

func main() {
	h := &hub{conns: map[chan string]struct{}{}}
	srv := start(h)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cs := make([]*client, clients)
	for i := range cs {
		cs[i] = &client{}
		go cs[i].run(ctx)
	}
	check("20 个客户端连上", waitConns(h, clients) == clients, fmt.Sprint(h.count()))

	for i := 0; i < 50; i++ {
		h.emit("project")
		time.Sleep(100 * time.Millisecond)
	}
	time.Sleep(500 * time.Millisecond)
	var lat []float64
	for _, c := range cs {
		c.mu.Lock()
		lat = append(lat, c.lat...)
		c.mu.Unlock()
	}
	sort.Float64s(lat)
	in1s := 0
	for _, x := range lat {
		if x < 1000 {
			in1s++
		}
	}
	ok := len(lat) == 50*clients && float64(in1s)/float64(len(lat)) >= 0.95
	check("广播时效：95% 在 1 秒内收到", ok, fmt.Sprintf("delivered=%d p50=%.2fms p95=%.2fms max=%.2fms", len(lat), lat[len(lat)/2], lat[len(lat)*95/100], lat[len(lat)-1]))

	// 服务重启：停机期间 10 次变更，重启后再 10 次
	sctx, scancel := context.WithTimeout(context.Background(), 2*time.Second)
	_ = srv.Shutdown(sctx) // 等待活动连接结束会超时，下面强制关闭
	scancel()
	_ = srv.Close()
	for i := 0; i < 10; i++ {
		h.emit("task")
	}
	time.Sleep(1500 * time.Millisecond)
	srv = start(h)
	check("重启后 20 个客户端自动重连", waitConns(h, clients) == clients, fmt.Sprint(h.count()))
	for i := 0; i < 10; i++ {
		h.emit("task")
		time.Sleep(50 * time.Millisecond)
	}
	time.Sleep(500 * time.Millisecond)
	bad := 0
	for _, c := range cs {
		c.mu.Lock()
		if int64(len(c.seqs)) != h.seq {
			bad++
		} else {
			for i, s := range c.seqs {
				if s != int64(i+1) {
					bad++
					break
				}
			}
		}
		c.mu.Unlock()
	}
	check("重连后按 Last-Event-ID 补发，无遗漏无重复", bad == 0, fmt.Sprintf("total=%d badClients=%d", h.seq, bad))

	for i := 0; i < keep+5; i++ {
		h.emit("task")
	}
	stale := &client{lastID: "1"}
	sctx2, scancel2 := context.WithCancel(context.Background())
	go stale.run(sctx2)
	time.Sleep(800 * time.Millisecond)
	stale.mu.Lock()
	r := stale.resyncs
	stale.mu.Unlock()
	scancel2()
	check("过旧 Last-Event-ID 收到 resync", r == 1, fmt.Sprint(r))

	cancel()
	_ = srv.Close()
	if len(failed) > 0 {
		fmt.Println("\nV2(Go) 结果：未通过 ->", strings.Join(failed, "；"))
		os.Exit(1)
	}
	fmt.Println("\nV2(Go) 结果：全部通过")
}
