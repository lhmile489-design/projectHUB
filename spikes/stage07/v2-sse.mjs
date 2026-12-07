// 阶段 07 技术验证 V2：SSE 广播时效、断线重连与 Last-Event-ID 补发。
// 探索性脚本，不是正式实现。运行：node spikes/stage07/v2-sse.mjs
// 服务端在主进程；20 个客户端在子进程（模拟浏览器 EventSource：自动重连 + Last-Event-ID）。
import { createServer } from 'node:http';
import { fork } from 'node:child_process';
import { performance } from 'node:perf_hooks';

const PORT = 18765;
const CLIENTS = 20;
const now = () => performance.timeOrigin + performance.now();

// ---------------- 客户端子进程 ----------------
if (process.argv[2] === 'client') {
  const id = Number(process.argv[3]);
  const got = []; // { seq, latency }
  let lastId = null, resyncs = 0, connects = 0;
  const sleep = ms => new Promise(r => setTimeout(r, ms));
  async function connectLoop() {
    for (;;) {
      try {
        connects++;
        const res = await fetch(`http://127.0.0.1:${PORT}/events`, { headers: lastId ? { 'Last-Event-ID': lastId } : {} });
        const reader = res.body.getReader();
        const dec = new TextDecoder();
        let buf = '';
        for (;;) {
          const { value, done } = await reader.read();
          if (done) break;
          buf += dec.decode(value, { stream: true });
          let i;
          while ((i = buf.indexOf('\n\n')) >= 0) {
            const raw = buf.slice(0, i); buf = buf.slice(i + 2);
            const ev = {}; for (const line of raw.split('\n')) { const k = line.indexOf(':'); if (k > 0) ev[line.slice(0, k)] = line.slice(k + 1).trim(); }
            if (ev.id) lastId = ev.id;
            if (ev.event === 'resync') { resyncs++; continue; }
            if (ev.event === 'change') { const d = JSON.parse(ev.data); got.push({ seq: d.seq, latency: now() - d.sentAt }); }
          }
        }
      } catch {}
      await sleep(1000); // EventSource 默认重连间隔量级
    }
  }
  if (id === 0 && process.argv[4] === 'stale') { lastId = '1'; } // 用于“过旧 Last-Event-ID”场景，须在首次连接前设置
  connectLoop();
  process.on('message', m => { if (m === 'report') process.send({ id, got, resyncs, connects }); if (m === 'exit') process.exit(0); });
} else {
  await main();
}

async function main() {
  // 变更日志：正式实现中来自数据库 change_log 表（seq 自增），重启后仍在；这里用模块级数组模拟“持久化”。
  const log = []; const KEEP = 1000; let seq = 0;
  const conns = new Set();
  const emit = (entity, entityId, version) => {
    const e = { seq: ++seq, entity, entityId, version, sentAt: now() };
    log.push(e); if (log.length > KEEP) log.shift();
    const msg = `id: ${e.seq}\nevent: change\ndata: ${JSON.stringify(e)}\n\n`;
    for (const res of conns) res.write(msg);
  };
  function startServer() {
    const server = createServer((req, res) => {
      if (req.url !== '/events') { res.writeHead(404).end(); return; }
      res.writeHead(200, { 'Content-Type': 'text/event-stream', 'Cache-Control': 'no-cache', Connection: 'keep-alive' });
      res.write('retry: 1000\n\n');
      const last = Number(req.headers['last-event-id'] ?? 0);
      if (last) {
        if (log.length && last < log[0].seq - 1) res.write(`id: ${seq}\nevent: resync\ndata: {}\n\n`); // 缺口超出保留范围：让客户端全量刷新
        else for (const e of log) if (e.seq > last) res.write(`id: ${e.seq}\nevent: change\ndata: ${JSON.stringify(e)}\n\n`);
      }
      conns.add(res);
      const hb = setInterval(() => res.write(': hb\n\n'), 15000);
      req.on('close', () => { clearInterval(hb); conns.delete(res); });
    });
    return new Promise(r => server.listen(PORT, '127.0.0.1', () => r(server)));
  }
  const sleep = ms => new Promise(r => setTimeout(r, ms));
  const waitConns = async n => { const t = Date.now(); while (conns.size < n && Date.now() - t < 10000) await sleep(20); return conns.size; };
  const report = kids => Promise.all(kids.map(k => new Promise(r => { k.once('message', r); k.send('report'); })));
  const results = [];
  const check = (name, pass, detail) => { results.push({ name, pass }); console.log(`${pass ? 'PASS' : 'FAIL'}  ${name}`, JSON.stringify(detail)); };

  let server = await startServer();
  const kids = Array.from({ length: CLIENTS }, (_, i) => fork(new URL(import.meta.url).pathname.replace(/^\/(\w:)/, '$1'), ['client', String(i)]));
  check(`${CLIENTS} 个客户端连上`, (await waitConns(CLIENTS)) === CLIENTS, { conns: conns.size });

  // 场景 1：50 次写入，每 100ms 一次
  for (let i = 0; i < 50; i++) { emit('project', 1 + (i % 12), i + 1); await sleep(100); }
  await sleep(500);
  let reps = await report(kids);
  const lat = reps.flatMap(r => r.got.map(g => g.latency)).sort((a, b) => a - b);
  const within1s = lat.filter(x => x < 1000).length / lat.length;
  check('广播时效：95% 在 1 秒内收到', lat.length === 50 * CLIENTS && within1s >= 0.95,
    { delivered: lat.length, expected: 50 * CLIENTS, p50ms: +lat[Math.floor(lat.length / 2)].toFixed(1), p95ms: +lat[Math.floor(lat.length * 0.95)].toFixed(1), maxms: +lat.at(-1).toFixed(1), within1s });

  // 场景 2：服务重启，停机期间产生 10 次变更，重启后再 10 次
  server.closeAllConnections(); await new Promise(r => server.close(r));
  for (let i = 0; i < 10; i++) emit('task', 100 + i, 1);
  await sleep(1500);
  server = await startServer();
  check('重启后 20 个客户端自动重连', (await waitConns(CLIENTS)) === CLIENTS, { conns: conns.size });
  for (let i = 0; i < 10; i++) { emit('task', 200 + i, 1); await sleep(50); }
  await sleep(500);
  reps = await report(kids);
  const gaps = reps.filter(r => { const s = r.got.map(g => g.seq); return s.length !== seq || s.some((v, i) => v !== i + 1); });
  check('重连后按 Last-Event-ID 补发，无遗漏无重复', gaps.length === 0, { totalEvents: seq, badClients: gaps.map(g => g.id), sample: reps[0].got.length });

  // 场景 3：Last-Event-ID 已超出保留范围 -> 发 resync，客户端全量刷新
  for (let i = 0; i < KEEP + 5; i++) emit('task', 1, i);
  const stale = fork(new URL(import.meta.url).pathname.replace(/^\/(\w:)/, '$1'), ['client', '0', 'stale']);
  await sleep(800);
  const [sr] = await report([stale]);
  check('过旧 Last-Event-ID 收到 resync（全量刷新信号）', sr.resyncs === 1, { resyncs: sr.resyncs });

  for (const k of [...kids, stale]) k.send('exit');
  server.closeAllConnections(); server.close();
  const failed = results.filter(r => !r.pass);
  console.log(failed.length ? `\nV2 结果：未通过 -> ${failed.map(f => f.name).join('；')}` : '\nV2 结果：全部通过');
  process.exitCode = failed.length ? 1 : 0;
}
