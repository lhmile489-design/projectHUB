import { execFileSync, spawn } from "node:child_process";
import fs from "node:fs";
import net from "node:net";
import os from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";

import { chromium } from "@playwright/test";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..", "..");
const selfTest = process.argv.includes("--self-test");
const dataDir = fs.mkdtempSync(path.join(os.tmpdir(), "projecthub-perf-"));
const binary = path.join(dataDir, "projecthub-perf.exe");
let server = null;
let browser = null;
let failed = false;

function log(message) {
  console.log(message);
}

function freePort() {
  return new Promise((resolve, reject) => {
    const probe = net.createServer();
    probe.once("error", reject);
    probe.listen(0, "127.0.0.1", () => {
      const address = probe.address();
      const port = typeof address === "object" && address ? address.port : 19080;
      probe.close(() => resolve(port));
    });
  });
}

async function waitForHealth(baseURL) {
  const durationSeconds = Number(process.env.PERF_SECONDS ?? "60");
  const deadline = Date.now() + durationSeconds * 1000;
  while (Date.now() < deadline) {
    try {
      const response = await fetch(`${baseURL}/api/health`);
      if (response.ok) {
        return;
      }
    } catch {
      // Server starting.
    }
    await new Promise((resolve) => setTimeout(resolve, 200));
  }
  throw new Error("perf server did not become healthy");
}

function cookieFrom(response) {
  const values = response.headers.getSetCookie?.() ?? [];
  const raw = values[0] ?? response.headers.get("set-cookie") ?? "";
  return raw.split(";")[0];
}

async function httpLogin(baseURL, username, password) {
  const response = await fetch(`${baseURL}/api/auth/login`, {
    method: "POST",
    headers: { "Content-Type": "application/json", Origin: baseURL },
    body: JSON.stringify({ username, password }),
  });
  if (!response.ok) {
    throw new Error(`login ${username} = ${response.status}: ${await response.text()}`);
  }
  const cookie = cookieFrom(response);
  if (!cookie) {
    throw new Error(`login ${username} returned no cookie`);
  }
  return cookie;
}

async function api(baseURL, cookie, method, path, body) {
  const headers = { Cookie: cookie };
  if (method !== "GET") {
    headers.Origin = baseURL;
    headers["Content-Type"] = "application/json";
  }
  const response = await fetch(`${baseURL}${path}`, {
    method,
    headers,
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  const text = await response.text();
  return { status: response.status, body: text ? JSON.parse(text) : null };
}

function flattenOpenTasks(body) {
  const buckets = body?.buckets ?? {};
  return Object.values(buckets).flat();
}

function percentile(values, fraction) {
  if (values.length === 0) {
    return 0;
  }
  const sorted = [...values].sort((a, b) => a - b);
  return sorted[Math.min(sorted.length - 1, Math.ceil(sorted.length * fraction) - 1)];
}

function sleep(ms) {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

async function openEventStream(baseURL, cookie, onEvent) {
  const controller = new AbortController();
  const response = await fetch(`${baseURL}/api/events`, {
    headers: { Cookie: cookie, Accept: "text/event-stream" },
    signal: controller.signal,
  });
  if (!response.ok || !response.body) {
    throw new Error(`events = ${response.status}`);
  }
  const reader = response.body.getReader();
  const decoder = new TextDecoder();
  let buffer = "";
  (async () => {
    while (true) {
      const { done, value } = await reader.read();
      if (done) {
        break;
      }
      buffer += decoder.decode(value, { stream: true });
      let boundary = buffer.indexOf("\n\n");
      while (boundary >= 0) {
        const chunk = buffer.slice(0, boundary);
        buffer = buffer.slice(boundary + 2);
        let name = "message";
        const data = [];
        for (const line of chunk.split("\n")) {
          if (line.startsWith("event:")) {
            name = line.slice(6).trim();
          } else if (line.startsWith("data:")) {
            data.push(line.slice(5).trim());
          }
        }
        if (name === "change" && data.length > 0) {
          onEvent(JSON.parse(data.join("\n")));
        }
        boundary = buffer.indexOf("\n\n");
      }
    }
  })().catch(() => {});
  return controller;
}

async function measurePush(baseURL, cookies, projectID) {
  const latencies = [];
  const pending = new Map();
  const controllers = [];
  const connections = cookies.length;
  try {
    for (let index = 0; index < cookies.length; index += 1) {
      controllers.push(
        await openEventStream(baseURL, cookies[index], (event) => {
          if (event.entity !== "task" || !event.entityId) {
            return;
          }
          const entry = pending.get(event.entityId);
          if (!entry || entry.seen.has(index)) {
            return;
          }
          entry.seen.add(index);
          latencies.push(performance.now() - entry.started);
          if (entry.seen.size === connections) {
            pending.delete(event.entityId);
          }
        }),
      );
    }
    const deadline = Date.now() + Number(process.env.PERF_PUSH_SECONDS ?? "60") * 1000;
    let writes = 0;
    let errors = 0;
    while (Date.now() < deadline) {
      const result = await api(baseURL, cookies[0], "POST", `/api/projects/${projectID}/tasks`, {
        requestId: crypto.randomUUID(),
        title: `推送测量 ${Date.now()}`,
      });
      if (result.status !== 201) {
        errors += 1;
      } else {
        writes += 1;
        pending.set(result.body.id, { started: performance.now(), seen: new Set() });
      }
      await sleep(20);
    }
    await sleep(1200);
    const p95 = percentile(latencies, 0.95);
    const max = latencies.length > 0 ? Math.max(...latencies) : 0;
    log(
      `push layer: ${connections} connections, ${writes} writes, ${latencies.length} samples, p95 ${Math.round(p95)}ms, max ${Math.round(max)}ms, errors ${errors} (target p95 ≤ 1000ms)`,
    );
    return { p95, max, errors, writes };
  } finally {
    for (const controller of controllers) {
      controller.abort();
    }
  }
}

async function measureEndToEnd(baseURL, cookies) {
  const tasksResult = await api(baseURL, cookies[1], "GET", "/api/me/tasks?view=open");
  const tasks = flattenOpenTasks(tasksResult.body);
  if (tasks.length === 0) {
    throw new Error("end-to-end measurement has no open tasks");
  }
  const task = tasks[0];
  const projectID = task.projectId;
  const separator = cookies[1].indexOf("=");
  const contextB = await browser.newContext({ viewport: { width: 1440, height: 900 } });
  await contextB.addCookies([
    {
      name: cookies[1].slice(0, separator),
      value: cookies[1].slice(separator + 1),
      url: baseURL,
    },
  ]);
  const pageB = await contextB.newPage();
  try {
    await pageB.goto(`${baseURL}/projects?project=${projectID}`);
    await pageB.getByRole("dialog").first().waitFor();
    const taskButton = pageB.getByRole("button", { name: task.title, exact: true });
    await taskButton.waitFor();
    const status = pageB.getByRole("combobox", { name: `任务状态：${task.title}` });
    await status.waitFor();
    const times = [];
    for (let index = 0; index < 10; index++) {
      const value = index % 2 === 0 ? "done" : "doing";
      const started = performance.now();
      const response = await api(baseURL, cookies[0], "POST", `/api/tasks/${task.id}/quick`, {
        field: "status",
        value,
      });
      if (response.status !== 200) {
        throw new Error(`quick measurement = ${response.status}`);
      }
      const waitDeadline = Date.now() + 5000;
      let observed = false;
      while (Date.now() < waitDeadline) {
        if ((await status.inputValue()) === value) {
          observed = true;
          break;
        }
        await sleep(25);
      }
      if (!observed) {
        throw new Error(`task status ${value} not visible within 5s`);
      }
      times.push(performance.now() - started);
    }
    const max = Math.max(...times);
    log(
      `end-to-end visibility: 10 writes, times ${times.map((value) => `${Math.round(value)}ms`).join(", ")}, max ${Math.round(max)}ms (target ≤ 5000ms each)`,
    );
    return { max, times };
  } finally {
    await contextB.close();
  }
}

async function runUser(baseURL, cookie, tasks, index, deadline) {
  if (tasks.length === 0) {
    return { latencies: [], errors: 0, writes: 0, failures: [] };
  }
  const latencies = [];
  const failures = [];
  let errors = 0;
  let writes = 0;
  let counter = 0;
  const projectID = tasks[0]?.projectId;
  while (Date.now() < deadline) {
    const operation = counter % 4;
    const task = tasks[counter % tasks.length];
    const started = performance.now();
    try {
      if (operation === 0) {
        const value = task.status === "doing" ? "todo" : "doing";
        const result = await api(baseURL, cookie, "POST", `/api/tasks/${task.id}/quick`, {
          field: "status",
          value,
        });
        if (result.status !== 200) {
          throw new Error(`quick ${result.status}`);
        }
        task.version = result.body.version;
        task.status = result.body.status;
        latencies.push(performance.now() - started);
        writes += 1;
      } else if (operation === 1) {
        const result = await api(baseURL, cookie, "PATCH", `/api/tasks/${task.id}`, {
          baseVersion: task.version,
          title: task.title,
        });
        if (result.status !== 200) {
          throw new Error(`patch ${result.status}`);
        }
        task.version = result.body.version;
        latencies.push(performance.now() - started);
        writes += 1;
      } else if (operation === 2) {
        const result = await api(baseURL, cookie, "POST", `/api/projects/${projectID}/logs`, {
          requestId: crypto.randomUUID(),
          kind: "progress",
          body: `并发性能进展 ${index}-${counter}`,
        });
        if (result.status !== 201) {
          throw new Error(`log ${result.status}`);
        }
        latencies.push(performance.now() - started);
        writes += 1;
      } else {
        const result = await api(baseURL, cookie, "GET", "/api/overview");
        if (result.status !== 200) {
          throw new Error(`overview ${result.status}`);
        }
      }
    } catch (error) {
      errors += 1;
      if (failures.length < 5) {
        failures.push(String(error));
      }
    }
    counter += 1;
    await new Promise((resolve) => setTimeout(resolve, 5));
  }
  return { latencies, errors, writes, failures };
}

try {
  log("seeding 500 projects / 10,000 tasks / 50,000 logs ...");
  const seeded = execFileSync(
    "go",
    ["run", "-tags", "perf", "./scripts/perf", "--data-dir", dataDir],
    { cwd: root, encoding: "utf8" },
  );
  const seedLine = seeded.split(/\r?\n/).find((line) => line.startsWith("PERF_SEED "));
  if (!seedLine) {
    throw new Error(`perf seeder did not return PERF_SEED: ${seeded}`);
  }
  const seed = JSON.parse(seedLine.slice("PERF_SEED ".length));
  log(`seeded in ${seed.seedMs} ms`);

  execFileSync("go", ["build", "-tags", "release", "-o", binary, "."], {
    cwd: root,
    stdio: "inherit",
  });
  const port = await freePort();
  const baseURL = `http://127.0.0.1:${port}`;
  server = spawn(binary, ["--headless"], {
    cwd: root,
    env: { ...process.env, PORT: String(port), DATA_DIR: dataDir },
    stdio: "ignore",
    windowsHide: true,
  });
  await waitForHealth(baseURL);

  browser = await chromium.launch({ channel: "msedge" });
  const context = await browser.newContext({ viewport: { width: 1440, height: 900 } });
  const page = await context.newPage();
  await page.goto(`${baseURL}/login`);
  await page.locator("#login-user").fill(seed.adminUsername);
  await page.locator("#login-secret").fill(seed.adminPassword);
  await page.getByRole("button", { name: "登录", exact: true }).click();
  await page.waitForURL(/\/$/);

  const overviewTimes = [];
  for (let index = 0; index < 10; index++) {
    const started = Date.now();
    await page.goto(`${baseURL}/`);
    await page.locator('[data-ready="overview"]').waitFor();
    if (selfTest) {
      await page.waitForTimeout(2100);
    }
    overviewTimes.push(Date.now() - started);
  }
  log(`overview first paint: ${overviewTimes.map((value) => `${value}ms`).join(", ")}`);

  const searchTimes = await page.evaluate(async () => {
    const times = [];
    for (let index = 0; index < 10; index++) {
      const started = performance.now();
      const response = await fetch(`/api/projects/search?q=${encodeURIComponent("性能项目")}`);
      await response.json();
      times.push(performance.now() - started);
    }
    return times;
  });
  log(
    `search reference: avg ${Math.round(searchTimes.reduce((sum, value) => sum + value, 0) / searchTimes.length)}ms, max ${Math.round(Math.max(...searchTimes))}ms (target ≤ 200ms)`,
  );

  const usernames = Array.from(
    { length: seed.members - 1 },
    (_, index) => `perf-user-${String(index + 1).padStart(2, "0")}`,
  );
  const cookies = await Promise.all([
    httpLogin(baseURL, seed.adminUsername, seed.adminPassword),
    ...usernames.map((username) => httpLogin(baseURL, username, seed.memberPassword)),
  ]);
  const userTasks = await Promise.all(
    cookies.map(async (cookie) => {
      const result = await api(baseURL, cookie, "GET", "/api/me/tasks?view=open");
      if (result.status !== 200) {
        throw new Error(`my tasks = ${result.status}`);
      }
      return flattenOpenTasks(result.body).slice(0, 30);
    }),
  );
  const durationSeconds = Number(process.env.PERF_SECONDS ?? "60");
  const deadline = Date.now() + durationSeconds * 1000;
  const results = await Promise.all(
    userTasks.map((tasks, index) => runUser(baseURL, cookies[index], tasks, index, deadline)),
  );
  const latencies = results.flatMap((result) => result.latencies);
  const writes = results.reduce((sum, result) => sum + result.writes, 0);
  const errors = results.reduce((sum, result) => sum + result.errors, 0);
  const p95 = percentile(latencies, 0.95);
  const errorRate = writes === 0 ? 1 : errors / writes;
  const failureSamples = [...new Set(results.flatMap((result) => result.failures))].slice(0, 5);
  log(
    `concurrent writes: ${writes} writes, p95 ${Math.round(p95)}ms, errors ${errors} (${(errorRate * 100).toFixed(2)}%)`,
  );
  if (failureSamples.length > 0) {
    log(`error samples: ${failureSamples.join(" | ")}`);
  }

  const pushProject = userTasks[0]?.[0]?.projectId;
  if (!pushProject) {
    throw new Error("push measurement has no project");
  }
  const pushResult = await measurePush(baseURL, cookies, pushProject);
  log("replay/resync correctness: covered by Go realtime tests");

  const e2eResult = await measureEndToEnd(baseURL, cookies);

  await page.goto(`${baseURL}/`);
  await page.locator('[data-ready="overview"]').waitFor();
  await page.locator(".overview-kpi").filter({ hasText: "需关注项目" }).click();
  await page.waitForURL(/quick=attention/);
  await page.locator(".kanban-section").first().waitFor();
  await page.getByLabel("按关键字筛选当前项目列表").fill("性能项目");
  await page.waitForTimeout(500);
  await page.reload();
  await page.locator(".kanban-section").first().waitFor();
  const card = page.locator(".project-card").first();
  await card.waitFor();
  const cardName = await card.getAttribute("aria-label");
  await card.click();
  const drawer = page.getByRole("dialog").first();
  await drawer.waitFor();
  await drawer.getByRole("button", { name: "关闭项目详情" }).click();
  await page.locator(".kanban-section").first().waitFor();
  log(`M4 loop: ok (opened and closed ${cardName})`);

  const overviewOK = overviewTimes.every((value) => value <= 2000);
  const writesOK = p95 <= 1000 && errorRate === 0;
  const pushOK = pushResult.p95 <= 1000 && pushResult.errors === 0;
  const e2eOK = e2eResult.max <= 5000;
  if (!overviewOK) {
    log("FAIL: overview first paint exceeded 2s");
    failed = true;
  }
  if (!writesOK) {
    log("FAIL: write p95 exceeded 1s or errors > 0");
    failed = true;
  }
  if (!pushOK) {
    log("FAIL: push p95 exceeded 1s or errors > 0");
    failed = true;
  }
  if (!e2eOK) {
    log("FAIL: end-to-end visibility exceeded 5s");
    failed = true;
  }
  if (selfTest) {
    log("self-test: artificial delay was applied; non-zero exit is expected");
    failed = true;
  }
  log(overviewOK && writesOK && pushOK && e2eOK ? "PERF PASS" : "PERF FAIL");
} catch (error) {
  console.error(error);
  failed = true;
} finally {
  if (browser) {
    await browser.close().catch(() => {});
  }
  if (server?.pid) {
    try {
      execFileSync("taskkill", ["/PID", String(server.pid), "/T", "/F"], { stdio: "ignore" });
    } catch {
      // Already stopped.
    }
  }
  await new Promise((resolve) => setTimeout(resolve, 500));
  try {
    fs.rmSync(dataDir, { recursive: true, force: true });
  } catch {
    // Windows may keep SQLite handles briefly.
  }
}
process.exit(failed ? 1 : 0);
