// 阶段 07 技术验证 V1（Go 版）：modernc.org/sqlite 在 PRD 规模下是否满足需要。
// 探索性脚本，不是正式实现。运行：cd spikes/stage07-go && go run ./v1
package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

const users, projects, tasks, logs = 20, 500, 10000, 50000

var failed []string

func check(name string, pass bool, detail string) {
	tag := "PASS"
	if !pass {
		tag = "FAIL"
		failed = append(failed, name)
	}
	fmt.Printf("%s  %s %s\n", tag, name, detail)
}

func open(file string) *sql.DB {
	dsn := "file:" + filepath.ToSlash(file) +
		"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_pragma=synchronous(NORMAL)&_txlock=immediate"
	db, err := sql.Open("sqlite", dsn)
	must(err)
	return db
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func p95(n int, fn func(i int)) (p50, p95, max float64) {
	t := make([]float64, n)
	for i := 0; i < n; i++ {
		s := time.Now()
		fn(i)
		t[i] = float64(time.Since(s).Microseconds()) / 1000
	}
	sort.Float64s(t)
	return t[n/2], t[n*95/100], t[n-1]
}

const schema = `
CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT NOT NULL);
CREATE TABLE groups (id INTEGER PRIMARY KEY, name TEXT NOT NULL, sort_order INTEGER NOT NULL);
CREATE TABLE projects (id INTEGER PRIMARY KEY, group_id INTEGER NOT NULL REFERENCES groups(id), owner_id INTEGER NOT NULL REFERENCES users(id),
  name TEXT NOT NULL, name_key TEXT NOT NULL, status TEXT NOT NULL, progress INTEGER NOT NULL CHECK (progress BETWEEN 0 AND 100),
  start_date TEXT, due_date TEXT, trashed_at INTEGER, version INTEGER NOT NULL DEFAULT 1, updated_at INTEGER NOT NULL);
CREATE UNIQUE INDEX ux_projects_name_active ON projects(name_key) WHERE trashed_at IS NULL;
CREATE TABLE project_members (project_id INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE, user_id INTEGER NOT NULL REFERENCES users(id), PRIMARY KEY (project_id, user_id));
CREATE TABLE tasks (id INTEGER PRIMARY KEY, project_id INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE, assignee_id INTEGER REFERENCES users(id),
  title TEXT NOT NULL, status TEXT NOT NULL, priority TEXT NOT NULL, due_date TEXT, version INTEGER NOT NULL DEFAULT 1, updated_at INTEGER NOT NULL);
CREATE INDEX ix_tasks_project ON tasks(project_id, status);
CREATE INDEX ix_tasks_assignee ON tasks(assignee_id, status, due_date);
CREATE INDEX ix_tasks_due_open ON tasks(due_date) WHERE status <> 'done';
CREATE TABLE progress_logs (id INTEGER PRIMARY KEY, project_id INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE, author_id INTEGER NOT NULL REFERENCES users(id),
  kind TEXT NOT NULL, body TEXT NOT NULL, created_at INTEGER NOT NULL);
CREATE INDEX ix_logs_project ON progress_logs(project_id, created_at DESC);
`

func main() {
	ctx := context.Background()
	dir, err := os.MkdirTemp("", "ph-v1go-")
	must(err)
	defer os.RemoveAll(dir)
	file := filepath.Join(dir, "app.sqlite")
	db := open(file)
	defer db.Close()

	var mode string
	must(db.QueryRow("PRAGMA journal_mode").Scan(&mode))
	check("WAL 模式", mode == "wal", mode)
	_, err = db.Exec(schema)
	must(err)

	// 造数
	s := time.Now()
	tx, err := db.BeginTx(ctx, nil)
	must(err)
	for i := 1; i <= users; i++ {
		_, err = tx.Exec("INSERT INTO users VALUES (?, ?)", i, fmt.Sprintf("成员%d", i))
		must(err)
	}
	_, err = tx.Exec("INSERT INTO groups VALUES (1,'公司项目',1),(2,'日常工作',2),(3,'其他项目',3)")
	must(err)
	st := []string{"active", "active", "active", "pending", "blocked", "paused", "done"}
	now := time.Now().UnixMilli()
	for i := 1; i <= projects; i++ {
		var due any
		if i%9 != 0 {
			due = fmt.Sprintf("2026-12-%02d", 1+i%28)
		}
		var trashed any
		if i%50 == 0 {
			trashed = now
		}
		name := fmt.Sprintf("项目 %d 订单结算与数据中台", i)
		_, err = tx.Exec(`INSERT INTO projects (id, group_id, owner_id, name, name_key, status, progress, start_date, due_date, trashed_at, updated_at)
			VALUES (?,?,?,?,?,?,?,?,?,?,?)`, i, 1+i%3, 1+i%users, name, strings.ToLower(name), st[i%7], i%101, "2026-11-01", due, trashed, now)
		must(err)
		for k := 0; k < 4; k++ {
			_, err = tx.Exec("INSERT OR IGNORE INTO project_members VALUES (?, ?)", i, 1+(i+k*5)%users)
			must(err)
		}
	}
	ins, err := tx.Prepare("INSERT INTO tasks (project_id, assignee_id, title, status, priority, due_date, updated_at) VALUES (?,?,?,?,?,?,?)")
	must(err)
	for i := 1; i <= tasks; i++ {
		var a, due any
		if i%11 != 0 {
			a = 1 + i%users
		}
		if i%7 != 0 {
			due = fmt.Sprintf("2026-12-%02d", 1+i%28)
		}
		_, err = ins.Exec(1+i%projects, a, fmt.Sprintf("任务 %d 核对映射口径", i), []string{"todo", "doing", "done"}[i%3], []string{"high", "medium", "low"}[i%3], due, now)
		must(err)
	}
	logIns, err := tx.Prepare("INSERT INTO progress_logs (project_id, author_id, kind, body, created_at) VALUES (?,?,?,?,?)")
	must(err)
	body := strings.Repeat("生产环境 Kafka 集群 ACL 审批单卡在安全合规复核，已协调当面沟通催办。", 3)
	for i := 1; i <= logs; i++ {
		_, err = logIns.Exec(1+i%projects, 1+i%users, []string{"note", "progress", "blocker", "decision"}[i%4], body, now-int64(i)*60000)
		must(err)
	}
	must(tx.Commit())
	check("规模造数", true, fmt.Sprintf("%dms users=%d projects=%d tasks=%d logs=%d", time.Since(s).Milliseconds(), users, projects, tasks, logs))

	// 事务回滚
	count := func(q string) (n int) { must(db.QueryRow(q).Scan(&n)); return }
	before := count("SELECT count(*) FROM tasks")
	func() {
		tx, err := db.BeginTx(ctx, nil)
		must(err)
		defer tx.Rollback()
		_, err = tx.Exec("INSERT INTO tasks (project_id, title, status, priority, updated_at) VALUES (1,'回滚测试','todo','medium',0)")
		must(err)
		_, _ = tx.Exec("UPDATE projects SET progress = 50 WHERE id = 1")
		// 模拟中途失败：不提交
	}()
	check("事务回滚", count("SELECT count(*) FROM tasks") == before, fmt.Sprintf("before=%d after=%d", before, count("SELECT count(*) FROM tasks")))

	_, err = db.Exec("INSERT INTO projects (group_id, owner_id, name, name_key, status, progress, updated_at) VALUES (1,1,'x',?, 'active',0,0)", strings.ToLower("项目 1 订单结算与数据中台"))
	check("同名项目部分唯一索引", err != nil && strings.Contains(err.Error(), "UNIQUE"), "")
	_, err = db.Exec("UPDATE projects SET progress = 101 WHERE id = 2")
	check("CHECK 约束", err != nil && strings.Contains(err.Error(), "CHECK"), "")

	// 常用查询 p95
	type q struct {
		name string
		n    int
		fn   func(i int)
	}
	scanAll := func(rows *sql.Rows, err error) {
		must(err)
		for rows.Next() {
		}
		must(rows.Err())
		rows.Close()
	}
	qs := []q{
		{"总览项目汇总", 60, func(int) {
			scanAll(db.Query(`SELECT p.id, p.name, p.status, p.progress, p.start_date, p.due_date, p.group_id, p.owner_id,
				(SELECT count(*) FROM tasks t WHERE t.project_id = p.id AND t.status <> 'done') FROM projects p WHERE p.trashed_at IS NULL`))
		}},
		{"逾期任务数", 200, func(int) {
			var n int
			must(db.QueryRow(`SELECT count(*) FROM tasks t JOIN projects p ON p.id = t.project_id WHERE p.trashed_at IS NULL AND t.status <> 'done' AND t.due_date < ?`, "2026-12-04").Scan(&n))
		}},
		{"项目详情任务", 200, func(i int) {
			scanAll(db.Query("SELECT * FROM tasks WHERE project_id = ? ORDER BY status = 'done', due_date IS NULL, due_date", 1+i%projects))
		}},
		{"进展最近50条", 200, func(i int) {
			scanAll(db.Query("SELECT * FROM progress_logs WHERE project_id = ? ORDER BY created_at DESC LIMIT 50", 1+i%projects))
		}},
		{"我的任务", 200, func(i int) {
			scanAll(db.Query(`SELECT t.*, p.name FROM tasks t JOIN projects p ON p.id = t.project_id WHERE t.assignee_id = ? AND t.status <> 'done' AND p.trashed_at IS NULL ORDER BY t.due_date IS NULL, t.due_date`, 1+i%users))
		}},
		{"关键字搜索（含进展与任务标题）", 100, func(i int) {
			kw := fmt.Sprintf("%%%d%%", i%400)
			scanAll(db.Query(`SELECT p.id FROM projects p WHERE p.trashed_at IS NULL AND (p.name LIKE ?1
				OR EXISTS (SELECT 1 FROM tasks t WHERE t.project_id = p.id AND t.status <> 'done' AND t.title LIKE ?1)
				OR (SELECT body FROM progress_logs l WHERE l.project_id = p.id ORDER BY created_at DESC LIMIT 1) LIKE ?1)`, kw))
		}},
	}
	for _, x := range qs {
		a, b, c := p95(x.n, x.fn)
		check("查询 p95 < 50ms："+x.name, b < 50, fmt.Sprintf("p50=%.2f p95=%.2f max=%.2f ms", a, b, c))
	}

	// 并发写（4 个 goroutine，各自独立连接池中的连接，BEGIN IMMEDIATE）+ 并发读
	writer := func(id, n int, errs *int64, mu *sync.Mutex) {
		for i := 0; i < n; i++ {
			taskID := 1 + (id*7919+i*104729)%tasks
			err := func() error {
				tx, err := db.BeginTx(ctx, nil)
				if err != nil {
					return err
				}
				defer tx.Rollback()
				var v int
				if err := tx.QueryRow("SELECT version FROM tasks WHERE id = ?", taskID).Scan(&v); err != nil {
					return err
				}
				if _, err := tx.Exec("UPDATE tasks SET status = ?, version = version + 1, updated_at = ? WHERE id = ? AND version = ?", "doing", time.Now().UnixMilli(), taskID, v); err != nil {
					return err
				}
				if _, err := tx.Exec("INSERT INTO progress_logs (project_id, author_id, kind, body, created_at) VALUES (?,?,?,?,?)", 1+taskID%projects, 1+id, "note", "w", time.Now().UnixMilli()); err != nil {
					return err
				}
				return tx.Commit()
			}()
			if err != nil {
				mu.Lock()
				*errs++
				if *errs <= 3 {
					fmt.Println("  write error sample:", err)
				}
				mu.Unlock()
			}
		}
	}
	db.SetMaxOpenConns(8)
	var werr int64
	var mu sync.Mutex
	var reads, rerr int64
	stop := make(chan struct{})
	var rg sync.WaitGroup
	rg.Add(1)
	go func() {
		defer rg.Done()
		for {
			select {
			case <-stop:
				return
			default:
				var n int
				if err := db.QueryRow("SELECT count(*) FROM tasks WHERE status <> 'done'").Scan(&n); err != nil {
					rerr++
				} else {
					reads++
				}
			}
		}
	}()
	s = time.Now()
	var wg sync.WaitGroup
	for id := 0; id < 4; id++ {
		wg.Add(1)
		go func(id int) { defer wg.Done(); writer(id, 500, &werr, &mu) }(id)
	}
	wg.Wait()
	close(stop)
	rg.Wait()
	check("4 写 goroutine × 500 事务并发 + 持续读", werr == 0 && rerr == 0, fmt.Sprintf("%dms writeErrors=%d reads=%d readErr=%d", time.Since(s).Milliseconds(), werr, reads, rerr))

	// 写入期间在线备份：VACUUM INTO 生成一致快照
	bfile := filepath.Join(dir, "backup.sqlite")
	var bwg sync.WaitGroup
	for id := 0; id < 2; id++ {
		bwg.Add(1)
		go func(id int) { defer bwg.Done(); writer(10+id, 400, &werr, &mu) }(id)
	}
	s = time.Now()
	_, err = db.Exec("VACUUM INTO ?", bfile)
	bms := time.Since(s).Milliseconds()
	bwg.Wait()
	check("VACUUM INTO 执行成功", err == nil, fmt.Sprint(err))
	bdb := open(bfile)
	var integrity string
	must(bdb.QueryRow("PRAGMA integrity_check").Scan(&integrity))
	var fk int
	rows, err := bdb.Query("PRAGMA foreign_key_check")
	must(err)
	for rows.Next() {
		fk++
	}
	rows.Close()
	var bt int
	must(bdb.QueryRow("SELECT count(*) FROM tasks").Scan(&bt))
	bdb.Close()
	fi, _ := os.Stat(bfile)
	check("写入期间备份，可打开且完整", integrity == "ok" && fk == 0 && bt == tasks && werr == 0,
		fmt.Sprintf("%dms integrity=%s fk=%d tasks=%d size=%.2fMB", bms, integrity, fk, bt, float64(fi.Size())/1048576))

	if len(failed) > 0 {
		fmt.Println("\nV1(Go) 结果：未通过 ->", strings.Join(failed, "；"))
		os.Exit(1)
	}
	fmt.Println("\nV1(Go) 结果：全部通过")
	_ = errors.New
}
