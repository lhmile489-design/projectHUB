// 阶段 07 技术验证 V1：node:sqlite（Node 26）在 PRD 规模下是否满足需要。
// 探索性脚本，不是正式实现。运行：node spikes/stage07/v1-sqlite.mjs
import { DatabaseSync, backup } from 'node:sqlite';
import { Worker, isMainThread, parentPort, workerData } from 'node:worker_threads';
import { mkdtempSync, rmSync, statSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { performance } from 'node:perf_hooks';

const SCALE = { users: 20, projects: 500, tasks: 10_000, logs: 50_000 };

function open(file) {
  const db = new DatabaseSync(file);
  db.exec('PRAGMA journal_mode = WAL; PRAGMA busy_timeout = 5000; PRAGMA foreign_keys = ON; PRAGMA synchronous = NORMAL;');
  return db;
}

// ---------- worker：并发写入 ----------
if (!isMainThread) {
  const { file, id, n } = workerData;
  const db = open(file);
  const sel = db.prepare('SELECT version FROM tasks WHERE id = ?');
  const upd = db.prepare('UPDATE tasks SET status = ?, version = version + 1, updated_at = ? WHERE id = ? AND version = ?');
  const ins = db.prepare('INSERT INTO progress_logs (project_id, author_id, kind, body, created_at) VALUES (?, ?, ?, ?, ?)');
  let ok = 0, conflicts = 0, errors = 0;
  for (let i = 0; i < n; i++) {
    const taskId = 1 + ((id * 7919 + i * 104729) % SCALE.tasks);
    try {
      db.exec('BEGIN IMMEDIATE');
      const v = sel.get(taskId).version;
      const r = upd.run(i % 2 ? 'doing' : 'todo', Date.now(), taskId, v);
      if (r.changes === 0) conflicts++;
      ins.run(1 + (taskId % SCALE.projects), 1 + id, 'note', `worker ${id} write ${i}`, Date.now());
      db.exec('COMMIT');
      ok++;
    } catch (e) {
      errors++;
      try { db.exec('ROLLBACK'); } catch {}
      if (errors <= 3) parentPort.postMessage({ type: 'err', msg: `${e.code ?? ''} ${e.message}` });
    }
  }
  db.close();
  parentPort.postMessage({ type: 'done', id, ok, conflicts, errors });
} else {
  await main();
}

function p95(fn, runs = 200) {
  const t = [];
  for (let i = 0; i < runs; i++) { const s = performance.now(); fn(i); t.push(performance.now() - s); }
  t.sort((a, b) => a - b);
  return { p50: +t[Math.floor(runs * 0.5)].toFixed(2), p95: +t[Math.floor(runs * 0.95)].toFixed(2), max: +t[runs - 1].toFixed(2) };
}

function runWorkers(file, count, n) {
  return Promise.all(Array.from({ length: count }, (_, id) => new Promise((resolve, reject) => {
    const w = new Worker(new URL(import.meta.url), { workerData: { file, id, n } });
    w.on('message', m => (m.type === 'done' ? resolve(m) : console.log('  worker error sample:', m.msg)));
    w.on('error', reject);
  })));
}

async function main() {
  const dir = mkdtempSync(join(tmpdir(), 'ph-v1-'));
  const file = join(dir, 'app.sqlite');
  const results = {};
  const check = (name, pass, detail) => { results[name] = { pass, ...detail }; console.log(`${pass ? 'PASS' : 'FAIL'}  ${name}`, JSON.stringify(detail)); };

  const db = open(file);
  check('WAL 模式', db.prepare('PRAGMA journal_mode').get().journal_mode === 'wal', { mode: db.prepare('PRAGMA journal_mode').get().journal_mode });

  db.exec(`
    CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT NOT NULL, disabled INTEGER NOT NULL DEFAULT 0);
    CREATE TABLE groups (id INTEGER PRIMARY KEY, name TEXT NOT NULL, sort INTEGER NOT NULL);
    CREATE TABLE projects (id INTEGER PRIMARY KEY, group_id INTEGER NOT NULL REFERENCES groups(id), owner_id INTEGER NOT NULL REFERENCES users(id),
      name TEXT NOT NULL, status TEXT NOT NULL, progress INTEGER NOT NULL, start_date TEXT, due_date TEXT,
      deleted_at INTEGER, version INTEGER NOT NULL DEFAULT 1, updated_at INTEGER NOT NULL);
    CREATE UNIQUE INDEX ux_projects_name ON projects(lower(name)) WHERE deleted_at IS NULL;
    CREATE TABLE project_members (project_id INTEGER NOT NULL REFERENCES projects(id), user_id INTEGER NOT NULL REFERENCES users(id), PRIMARY KEY (project_id, user_id));
    CREATE TABLE tasks (id INTEGER PRIMARY KEY, project_id INTEGER NOT NULL REFERENCES projects(id), assignee_id INTEGER REFERENCES users(id),
      title TEXT NOT NULL, status TEXT NOT NULL, priority TEXT NOT NULL, due_date TEXT, version INTEGER NOT NULL DEFAULT 1, updated_at INTEGER NOT NULL);
    CREATE INDEX ix_tasks_project ON tasks(project_id, status);
    CREATE INDEX ix_tasks_assignee ON tasks(assignee_id, status, due_date);
    CREATE TABLE progress_logs (id INTEGER PRIMARY KEY, project_id INTEGER NOT NULL REFERENCES projects(id), author_id INTEGER NOT NULL REFERENCES users(id),
      kind TEXT NOT NULL, body TEXT NOT NULL, created_at INTEGER NOT NULL);
    CREATE INDEX ix_logs_project ON progress_logs(project_id, created_at DESC);
  `);

  // ---------- 造数据 ----------
  let s = performance.now();
  db.exec('BEGIN');
  const iu = db.prepare('INSERT INTO users (id, name) VALUES (?, ?)');
  for (let i = 1; i <= SCALE.users; i++) iu.run(i, `成员${i}`);
  db.exec("INSERT INTO groups VALUES (1,'公司项目',1),(2,'日常工作',2),(3,'其他项目',3)");
  const ip = db.prepare('INSERT INTO projects (id, group_id, owner_id, name, status, progress, start_date, due_date, deleted_at, updated_at) VALUES (?,?,?,?,?,?,?,?,?,?)');
  const im = db.prepare('INSERT INTO project_members VALUES (?, ?)');
  const statuses = ['active', 'active', 'active', 'pending', 'blocked', 'paused', 'done'];
  for (let i = 1; i <= SCALE.projects; i++) {
    ip.run(i, 1 + (i % 3), 1 + (i % SCALE.users), `项目 ${i} 订单结算与数据中台`, statuses[i % 7], i % 101,
      '2026-11-01', i % 9 === 0 ? null : `2026-12-${String(1 + (i % 28)).padStart(2, '0')}`, i % 50 === 0 ? Date.now() : null, Date.now());
    for (let k = 0; k < 4; k++) im.run(i, 1 + ((i + k * 5) % SCALE.users));
  }
  const it = db.prepare('INSERT INTO tasks (project_id, assignee_id, title, status, priority, due_date, updated_at) VALUES (?,?,?,?,?,?,?)');
  for (let i = 1; i <= SCALE.tasks; i++) {
    it.run(1 + (i % SCALE.projects), i % 11 === 0 ? null : 1 + (i % SCALE.users), `任务 ${i} 核对映射口径`, ['todo', 'doing', 'done'][i % 3],
      ['high', 'mid', 'low'][i % 3], i % 7 === 0 ? null : `2026-12-${String(1 + (i % 28)).padStart(2, '0')}`, Date.now());
  }
  const il = db.prepare('INSERT INTO progress_logs (project_id, author_id, kind, body, created_at) VALUES (?,?,?,?,?)');
  const body = '生产环境 Kafka 集群 ACL 审批单卡在安全合规复核，已协调当面沟通催办。'.repeat(3);
  for (let i = 1; i <= SCALE.logs; i++) il.run(1 + (i % SCALE.projects), 1 + (i % SCALE.users), ['note', 'progress', 'blocker', 'decision'][i % 4], body, Date.now() - i * 60_000);
  db.exec('COMMIT');
  check('规模造数', true, { ms: Math.round(performance.now() - s), ...SCALE });

  // ---------- 事务回滚 ----------
  const before = db.prepare('SELECT count(*) c FROM tasks').get().c;
  try {
    db.exec('BEGIN');
    it.run(1, 1, '回滚测试', 'todo', 'mid', null, Date.now());
    db.prepare('UPDATE projects SET progress = 999 WHERE id = 1').run();
    throw new Error('模拟中途失败');
  } catch { db.exec('ROLLBACK'); }
  const after = db.prepare('SELECT count(*) c FROM tasks').get().c;
  check('事务回滚（一次保存全部生效或全部不生效）', before === after && db.prepare('SELECT progress FROM projects WHERE id=1').get().progress !== 999, { before, after });

  // 唯一约束（同名项目，不区分大小写，回收站除外）
  let dupBlocked = false;
  try { db.prepare("INSERT INTO projects (group_id, owner_id, name, status, progress, updated_at) VALUES (1,1,'项目 1 订单结算与数据中台','active',0,0)").run(); } catch (e) { dupBlocked = /UNIQUE/.test(e.message); }
  check('同名项目唯一约束', dupBlocked, {});

  // ---------- 常用查询 p95 ----------
  const q = {
    总览项目汇总: db.prepare(`SELECT p.id, p.name, p.status, p.progress, p.start_date, p.due_date, p.group_id, p.owner_id,
        (SELECT count(*) FROM tasks t WHERE t.project_id = p.id AND t.status <> 'done') open_tasks
      FROM projects p WHERE p.deleted_at IS NULL`),
    逾期任务数: db.prepare(`SELECT count(*) c FROM tasks t JOIN projects p ON p.id = t.project_id
      WHERE p.deleted_at IS NULL AND t.status <> 'done' AND t.due_date < ?`),
    项目详情: db.prepare(`SELECT * FROM tasks WHERE project_id = ? ORDER BY status = 'done', due_date IS NULL, due_date`),
    进展最近50条: db.prepare('SELECT * FROM progress_logs WHERE project_id = ? ORDER BY created_at DESC LIMIT 50'),
    我的任务: db.prepare(`SELECT t.*, p.name project_name FROM tasks t JOIN projects p ON p.id = t.project_id
      WHERE t.assignee_id = ? AND t.status <> 'done' AND p.deleted_at IS NULL ORDER BY t.due_date IS NULL, t.due_date`),
    关键字搜索: db.prepare(`SELECT id, name FROM projects WHERE deleted_at IS NULL AND name LIKE ? LIMIT 50`),
  };
  const perf = {
    总览项目汇总: p95(() => q.总览项目汇总.all(), 60),
    逾期任务数: p95(() => q.逾期任务数.get('2026-12-04')),
    项目详情: p95(i => q.项目详情.all(1 + (i % SCALE.projects))),
    进展最近50条: p95(i => q.进展最近50条.all(1 + (i % SCALE.projects))),
    我的任务: p95(i => q.我的任务.all(1 + (i % SCALE.users))),
    关键字搜索: p95(i => q.关键字搜索.all(`%${i % 400}%`)),
  };
  for (const [k, v] of Object.entries(perf)) check(`查询 p95 < 50ms：${k}`, v.p95 < 50, v);

  // ---------- 多连接并发写入 + 读 ----------
  s = performance.now();
  const reader = open(file);
  let reads = 0, readErr = 0;
  const readTimer = setInterval(() => { try { q.总览项目汇总.all(); reader.prepare('SELECT count(*) FROM tasks').get(); reads++; } catch { readErr++; } }, 5);
  const ws = await runWorkers(file, 4, 500);
  clearInterval(readTimer);
  const totalErr = ws.reduce((a, w) => a + w.errors, 0);
  check('4 个写连接 × 500 事务并发（busy_timeout 5s）', totalErr === 0 && readErr === 0,
    { ms: Math.round(performance.now() - s), writes: ws.reduce((a, w) => a + w.ok, 0), conflicts: ws.reduce((a, w) => a + w.conflicts, 0), writeErrors: totalErr, reads, readErr });

  // ---------- 写入期间在线备份 ----------
  const bfile = join(dir, 'backup.sqlite');
  const bw = runWorkers(file, 2, 400);
  s = performance.now();
  await backup(db, bfile);
  const bms = Math.round(performance.now() - s);
  await bw;
  const bdb = new DatabaseSync(bfile, { readOnly: true });
  const integrity = bdb.prepare('PRAGMA integrity_check').get().integrity_check;
  const fk = bdb.prepare('PRAGMA foreign_key_check').all().length;
  const counts = { tasks: bdb.prepare('SELECT count(*) c FROM tasks').get().c, logs: bdb.prepare('SELECT count(*) c FROM progress_logs').get().c };
  bdb.close();
  check('写入期间 backup()，备份可打开且完整', integrity === 'ok' && fk === 0 && counts.tasks === SCALE.tasks, { ms: bms, integrity, fkViolations: fk, ...counts, sizeMB: +(statSync(bfile).size / 1048576).toFixed(2) });

  reader.close(); db.close();
  rmSync(dir, { recursive: true, force: true });
  const failed = Object.entries(results).filter(([, r]) => !r.pass).map(([k]) => k);
  console.log(failed.length ? `\nV1 结果：未通过 -> ${failed.join('；')}` : '\nV1 结果：全部通过');
  process.exitCode = failed.length ? 1 : 0;
}
