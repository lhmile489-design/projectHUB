// 阶段 07 技术验证 V3：版本冲突检测、覆盖保存、快捷单字段更新、新建请求幂等（含真并发）。
// 探索性脚本，不是正式实现。运行：node spikes/stage07/v3-conflict-idempotency.mjs
import { DatabaseSync } from 'node:sqlite';
import { Worker, isMainThread, workerData, parentPort } from 'node:worker_threads';
import { mkdtempSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

function open(file) {
  const db = new DatabaseSync(file);
  db.exec('PRAGMA journal_mode = WAL; PRAGMA busy_timeout = 5000; PRAGMA foreign_keys = ON;');
  return db;
}

const FIELDS = ['title', 'status', 'assignee_id', 'due_date', 'priority'];

// 编辑表单保存：只提交用户改过的字段 + 打开时的版本号。版本不符 -> 冲突并返回最新对象。
function saveForm(db, taskId, baseVersion, dirty, userId) {
  const cols = Object.keys(dirty).filter(k => FIELDS.includes(k));
  db.exec('BEGIN IMMEDIATE');
  try {
    const r = db.prepare(`UPDATE tasks SET ${cols.map(c => `${c} = ?`).join(', ')}, version = version + 1, updated_by = ?
      WHERE id = ? AND version = ? AND deleted_at IS NULL`).run(...cols.map(c => dirty[c]), userId, taskId, baseVersion);
    if (r.changes === 1) { db.exec('COMMIT'); return { ok: true, version: baseVersion + 1 }; }
    const latest = db.prepare('SELECT * FROM tasks WHERE id = ?').get(taskId);
    db.exec('ROLLBACK');
    if (!latest || latest.deleted_at) return { ok: false, code: 'NOT_FOUND' };
    return { ok: false, code: 'CONFLICT', latest };
  } catch (e) { db.exec('ROLLBACK'); throw e; }
}

// 快捷操作：单字段，直接作用于最新数据，不比较版本（但版本照常 +1，让打开的表单能感知变化）。
function quickSet(db, taskId, field, value, userId) {
  const r = db.prepare(`UPDATE tasks SET ${field} = ?, version = version + 1, updated_by = ? WHERE id = ? AND deleted_at IS NULL`).run(value, userId, taskId);
  return r.changes === 1 ? { ok: true } : { ok: false, code: 'NOT_FOUND' };
}

// 新建：请求标识与业务数据在同一事务写入；重复标识直接返回第一次的结果。
function createTask(db, requestId, userId, data) {
  db.exec('BEGIN IMMEDIATE');
  try {
    const seen = db.prepare('SELECT entity_id FROM client_requests WHERE request_id = ? AND user_id = ?').get(requestId, userId);
    if (seen) { db.exec('COMMIT'); return { id: Number(seen.entity_id), replayed: true }; }
    const id = Number(db.prepare('INSERT INTO tasks (project_id, title, status, priority, version, updated_by) VALUES (?, ?, ?, ?, 1, ?)')
      .run(data.project_id, data.title, 'todo', 'mid', userId).lastInsertRowid);
    db.prepare('INSERT INTO client_requests (request_id, user_id, entity, entity_id, created_at) VALUES (?, ?, ?, ?, ?)').run(requestId, userId, 'task', id, Date.now());
    db.exec('COMMIT');
    return { id, replayed: false };
  } catch (e) { db.exec('ROLLBACK'); throw e; }
}

if (!isMainThread) {
  const { file, op, gate } = workerData;
  const db = open(file);
  const flag = new Int32Array(gate);
  Atomics.wait(flag, 0, 0); // 等主线程同时放行，制造真并发
  let res;
  try {
    res = op.kind === 'save' ? saveForm(db, op.taskId, op.baseVersion, op.dirty, op.userId)
      : createTask(db, op.requestId, op.userId, op.data);
  } catch (e) { res = { error: e.message }; }
  db.close();
  parentPort.postMessage(res);
} else {
  main();
}

async function race(file, ops) {
  const gate = new SharedArrayBuffer(4);
  const ps = ops.map(op => new Promise((resolve, reject) => {
    const w = new Worker(new URL(import.meta.url), { workerData: { file, op, gate } });
    w.once('message', resolve); w.once('error', reject);
  }));
  await new Promise(r => setTimeout(r, 300));
  const flag = new Int32Array(gate); Atomics.store(flag, 0, 1); Atomics.notify(flag, 0);
  return Promise.all(ps);
}

async function main() {
  const dir = mkdtempSync(join(tmpdir(), 'ph-v3-'));
  const file = join(dir, 'app.sqlite');
  const db = open(file);
  db.exec(`
    CREATE TABLE tasks (id INTEGER PRIMARY KEY, project_id INTEGER NOT NULL, title TEXT NOT NULL, status TEXT NOT NULL, assignee_id INTEGER,
      due_date TEXT, priority TEXT NOT NULL, version INTEGER NOT NULL, updated_by INTEGER, deleted_at INTEGER);
    CREATE TABLE client_requests (request_id TEXT NOT NULL, user_id INTEGER NOT NULL, entity TEXT NOT NULL, entity_id INTEGER NOT NULL,
      created_at INTEGER NOT NULL, PRIMARY KEY (request_id, user_id));
    INSERT INTO tasks VALUES (1, 1, '核对映射口径', 'todo', 2, '2026-12-10', 'mid', 1, 1, NULL);
  `);
  const results = [];
  const check = (name, pass, detail = {}) => { results.push({ name, pass }); console.log(`${pass ? 'PASS' : 'FAIL'}  ${name}`, JSON.stringify(detail)); };
  const task = () => db.prepare('SELECT title, status, due_date, version FROM tasks WHERE id = 1').get();

  // 1. A、B 都在 v1 打开编辑；A 先改标题；B 再改截止日期 -> B 冲突并拿到最新值
  const a = saveForm(db, 1, 1, { title: '核对映射口径（A 改）' }, 10);
  const b = saveForm(db, 1, 1, { due_date: '2026-12-20' }, 20);
  check('后保存者收到冲突，并拿到对方改后的最新对象', a.ok && !b.ok && b.code === 'CONFLICT' && b.latest.title === '核对映射口径（A 改）', { a, b: { code: b.code, latestVersion: b.latest?.version } });

  // 2. B 选“覆盖保存”：以最新版本为基准，只提交自己改过的字段 -> A 的标题保留
  const b2 = saveForm(db, 1, b.latest.version, { due_date: '2026-12-20' }, 20);
  check('覆盖保存只写自己改过的字段，不冲掉他人修改', b2.ok && task().title === '核对映射口径（A 改）' && task().due_date === '2026-12-20', task());

  // 3. 快捷改状态不比版本、直接生效；之后基于旧版本的表单保存会冲突（PRD F13）
  const v = task().version;
  const q = quickSet(db, 1, 'status', 'doing', 30);
  const c = saveForm(db, 1, v, { priority: 'high' }, 20);
  check('快捷操作直接生效；打开中的表单随后提交得到冲突', q.ok && task().status === 'doing' && c.code === 'CONFLICT', { quick: q, form: c.code });

  // 4. 真并发：两个连接同时以同一版本保存 -> 恰好一个成功、一个冲突
  const v4 = task().version;
  const r4 = await race(file, [
    { kind: 'save', taskId: 1, baseVersion: v4, dirty: { title: '并发 X' }, userId: 41 },
    { kind: 'save', taskId: 1, baseVersion: v4, dirty: { title: '并发 Y' }, userId: 42 },
  ]);
  check('同时保存：恰好 1 个成功、1 个冲突，无静默覆盖', r4.filter(r => r.ok).length === 1 && r4.filter(r => r.code === 'CONFLICT').length === 1, { results: r4.map(r => r.ok ? 'ok' : r.code ?? r.error) });

  // 5. 幂等：同一请求标识顺序重试 -> 只产生 1 条
  const n0 = db.prepare('SELECT count(*) c FROM tasks').get().c;
  const x1 = createTask(db, 'req-aaa', 10, { project_id: 1, title: '新任务' });
  const x2 = createTask(db, 'req-aaa', 10, { project_id: 1, title: '新任务' });
  check('同一请求标识重试只产生一条，并返回同一 id', x1.id === x2.id && x2.replayed && db.prepare('SELECT count(*) c FROM tasks').get().c === n0 + 1, { x1, x2 });

  // 6. 幂等真并发：超时重发与原请求同时到达
  const n1 = db.prepare('SELECT count(*) c FROM tasks').get().c;
  const r6 = await race(file, Array.from({ length: 4 }, () => ({ kind: 'create', requestId: 'req-bbb', userId: 10, data: { project_id: 1, title: '并发新建' } })));
  const ids = new Set(r6.map(r => r.id));
  check('同一请求标识 4 路并发只产生一条', ids.size === 1 && db.prepare('SELECT count(*) c FROM tasks').get().c === n1 + 1 && !r6.some(r => r.error), { results: r6 });

  // 7. 不同用户恰好用了同一请求标识不应互相吞掉
  const y1 = createTask(db, 'req-ccc', 10, { project_id: 1, title: 'u10' });
  const y2 = createTask(db, 'req-ccc', 11, { project_id: 1, title: 'u11' });
  check('请求标识按用户隔离', y1.id !== y2.id && !y2.replayed, { y1, y2 });

  // 8. 已删除对象：表单保存与快捷操作都返回 NOT_FOUND
  db.prepare('UPDATE tasks SET deleted_at = 1 WHERE id = 1').run();
  const d1 = saveForm(db, 1, task().version, { title: 'x' }, 20), d2 = quickSet(db, 1, 'status', 'done', 20);
  check('对象已删除时提示不存在', d1.code === 'NOT_FOUND' && d2.code === 'NOT_FOUND', { d1, d2 });

  db.close();
  rmSync(dir, { recursive: true, force: true });
  const failed = results.filter(r => !r.pass);
  console.log(failed.length ? `\nV3 结果：未通过 -> ${failed.map(f => f.name).join('；')}` : '\nV3 结果：全部通过');
  process.exitCode = failed.length ? 1 : 0;
}
