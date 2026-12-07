// 阶段 07 技术验证 V3（Go 版）：版本冲突、覆盖保存只写改过字段、快捷操作、新建请求幂等（含真并发）。
// 探索性脚本，不是正式实现。运行：cd spikes/stage07-go && go run ./v3
package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	_ "modernc.org/sqlite"
)

var ctx = context.Background()
var failed []string

func check(name string, pass bool, detail string) {
	tag := "PASS"
	if !pass {
		tag = "FAIL"
		failed = append(failed, name)
	}
	fmt.Printf("%s  %s %s\n", tag, name, detail)
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}

var fields = map[string]bool{"title": true, "status": true, "assignee_id": true, "due_date": true, "priority": true}

type result struct {
	OK      bool
	Code    string
	Version int
	Latest  map[string]any
}

// saveForm：只提交改过的字段 + 打开时的版本；版本不符返回 CONFLICT 与最新对象。
func saveForm(db *sql.DB, id, base int, dirty map[string]any, user int) result {
	tx, err := db.BeginTx(ctx, nil) // DSN _txlock=immediate -> BEGIN IMMEDIATE
	must(err)
	defer tx.Rollback()
	var sets []string
	var args []any
	for k, v := range dirty {
		if !fields[k] {
			panic("bad field")
		}
		sets = append(sets, k+" = ?")
		args = append(args, v)
	}
	args = append(args, user, id, base)
	r, err := tx.Exec("UPDATE tasks SET "+strings.Join(sets, ", ")+", version = version + 1, updated_by = ? WHERE id = ? AND version = ? AND deleted_at IS NULL", args...)
	must(err)
	if n, _ := r.RowsAffected(); n == 1 {
		must(tx.Commit())
		return result{OK: true, Version: base + 1}
	}
	var title, status string
	var ver int
	var del sql.NullInt64
	err = tx.QueryRow("SELECT title, status, version, deleted_at FROM tasks WHERE id = ?", id).Scan(&title, &status, &ver, &del)
	if errors.Is(err, sql.ErrNoRows) || del.Valid {
		return result{Code: "NOT_FOUND"}
	}
	must(err)
	return result{Code: "VERSION_CONFLICT", Latest: map[string]any{"title": title, "status": status, "version": ver}}
}

func quickSet(db *sql.DB, id int, field string, v any, user int) result {
	r, err := db.Exec("UPDATE tasks SET "+field+" = ?, version = version + 1, updated_by = ? WHERE id = ? AND deleted_at IS NULL", v, user, id)
	must(err)
	if n, _ := r.RowsAffected(); n == 1 {
		return result{OK: true}
	}
	return result{Code: "NOT_FOUND"}
}

type created struct {
	ID       int64
	Replayed bool
	Err      error
}

func createTask(db *sql.DB, reqID string, user int, title string) created {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return created{Err: err}
	}
	defer tx.Rollback()
	var id int64
	err = tx.QueryRow("SELECT entity_id FROM client_requests WHERE request_id = ? AND user_id = ?", reqID, user).Scan(&id)
	if err == nil {
		must(tx.Commit())
		return created{ID: id, Replayed: true}
	}
	r, err := tx.Exec("INSERT INTO tasks (project_id, title, status, priority, version, updated_by) VALUES (1, ?, 'todo', 'medium', 1, ?)", title, user)
	if err != nil {
		return created{Err: err}
	}
	id, _ = r.LastInsertId()
	if _, err := tx.Exec("INSERT INTO client_requests (request_id, user_id, entity, entity_id, created_at) VALUES (?, ?, 'task', ?, 0)", reqID, user, id); err != nil {
		return created{Err: err}
	}
	return created{ID: id, Err: tx.Commit()}
}

func race(n int, fn func(i int)) {
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() { defer wg.Done(); <-start; fn(i) }()
	}
	close(start) // 同时放行
	wg.Wait()
}

func main() {
	dir, err := os.MkdirTemp("", "ph-v3go-")
	must(err)
	defer os.RemoveAll(dir)
	dsn := "file:" + filepath.ToSlash(filepath.Join(dir, "app.sqlite")) + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_txlock=immediate"
	db, err := sql.Open("sqlite", dsn)
	must(err)
	defer db.Close()
	db.SetMaxOpenConns(8)
	_, err = db.Exec(`
CREATE TABLE tasks (id INTEGER PRIMARY KEY, project_id INTEGER NOT NULL, title TEXT NOT NULL, status TEXT NOT NULL, assignee_id INTEGER,
  due_date TEXT, priority TEXT NOT NULL, version INTEGER NOT NULL, updated_by INTEGER, deleted_at INTEGER);
CREATE TABLE client_requests (request_id TEXT NOT NULL, user_id INTEGER NOT NULL, entity TEXT NOT NULL, entity_id INTEGER NOT NULL,
  created_at INTEGER NOT NULL, PRIMARY KEY (request_id, user_id));
INSERT INTO tasks VALUES (1, 1, '核对映射口径', 'todo', 2, '2026-12-10', 'medium', 1, 1, NULL);`)
	must(err)
	get := func() (title, status, due string, ver int) {
		must(db.QueryRow("SELECT title, status, due_date, version FROM tasks WHERE id = 1").Scan(&title, &status, &due, &ver))
		return
	}
	count := func() (n int) { must(db.QueryRow("SELECT count(*) FROM tasks").Scan(&n)); return }

	a := saveForm(db, 1, 1, map[string]any{"title": "核对映射口径（A 改）"}, 10)
	b := saveForm(db, 1, 1, map[string]any{"due_date": "2026-12-20"}, 20)
	check("后保存者收到冲突并拿到最新对象", a.OK && b.Code == "VERSION_CONFLICT" && b.Latest["title"] == "核对映射口径（A 改）", fmt.Sprintf("%+v", b))

	b2 := saveForm(db, 1, b.Latest["version"].(int), map[string]any{"due_date": "2026-12-20"}, 20)
	t, _, d, _ := get()
	check("覆盖保存只写改过字段，不冲掉他人修改", b2.OK && t == "核对映射口径（A 改）" && d == "2026-12-20", t+" / "+d)

	_, _, _, v := get()
	q := quickSet(db, 1, "status", "doing", 30)
	c := saveForm(db, 1, v, map[string]any{"priority": "high"}, 20)
	_, s, _, _ := get()
	check("快捷操作直接生效；打开中的表单随后得到冲突", q.OK && s == "doing" && c.Code == "VERSION_CONFLICT", c.Code)

	_, _, _, v4 := get()
	res := make([]result, 2)
	race(2, func(i int) { res[i] = saveForm(db, 1, v4, map[string]any{"title": fmt.Sprintf("并发 %d", i)}, 40+i) })
	oks, confl := 0, 0
	for _, r := range res {
		if r.OK {
			oks++
		}
		if r.Code == "VERSION_CONFLICT" {
			confl++
		}
	}
	check("同时保存：恰好 1 成功 1 冲突", oks == 1 && confl == 1, fmt.Sprintf("ok=%d conflict=%d", oks, confl))

	n0 := count()
	x1 := createTask(db, "req-aaa", 10, "新任务")
	x2 := createTask(db, "req-aaa", 10, "新任务")
	check("同一请求标识重试只建一条", x1.ID == x2.ID && x2.Replayed && count() == n0+1, fmt.Sprintf("%+v %+v", x1, x2))

	n1 := count()
	cr := make([]created, 4)
	race(4, func(i int) { cr[i] = createTask(db, "req-bbb", 10, "并发新建") })
	ids := map[int64]bool{}
	errs := 0
	for _, r := range cr {
		ids[r.ID] = true
		if r.Err != nil {
			errs++
		}
	}
	check("同一请求标识 4 路并发只建一条", len(ids) == 1 && errs == 0 && count() == n1+1, fmt.Sprintf("%+v", cr))

	y1 := createTask(db, "req-ccc", 10, "u10")
	y2 := createTask(db, "req-ccc", 11, "u11")
	check("请求标识按用户隔离", y1.ID != y2.ID && !y2.Replayed, "")

	_, err = db.Exec("UPDATE tasks SET deleted_at = 1 WHERE id = 1")
	must(err)
	_, _, _, vd := get()
	d1 := saveForm(db, 1, vd, map[string]any{"title": "x"}, 20)
	d2 := quickSet(db, 1, "status", "done", 20)
	check("对象已删除时返回不存在", d1.Code == "NOT_FOUND" && d2.Code == "NOT_FOUND", d1.Code+" "+d2.Code)

	if len(failed) > 0 {
		fmt.Println("\nV3(Go) 结果：未通过 ->", strings.Join(failed, "；"))
		os.Exit(1)
	}
	fmt.Println("\nV3(Go) 结果：全部通过")
}
