import { execFileSync, spawn, type ChildProcess } from "node:child_process";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

import { expect, test } from "@playwright/test";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const adminPassword = "e2e-" + "admin-1234";
const memberPassword = "e2e-" + "member-1234";
const memberNewPassword = "e2e-" + "newpass-1234";
let baseURL = "";
let dataDir = "";
let dbPath = "";
let server: ChildProcess | null = null;

async function waitForHealth(url: string): Promise<void> {
  const deadline = Date.now() + 30_000;
  while (Date.now() < deadline) {
    try {
      const response = await fetch(`${url}/api/health`);
      if (response.ok) {
        return;
      }
    } catch {
      // Server is still starting.
    }
    await new Promise((resolve) => setTimeout(resolve, 200));
  }
  throw new Error(`server did not become healthy: ${url}`);
}

async function fillSetup(page: import("@playwright/test").Page): Promise<void> {
  await page.locator("#init-team").fill("E2E 团队");
  await page.locator("#init-user").fill("admin");
  await page.locator("#init-display").fill("管理员");
  await page.locator("#init-secret").fill(adminPassword);
  await page.locator("#init-confirm").fill(adminPassword);
  await page.getByRole("button", { name: "完成初始化并进入总览" }).click();
  await expect(page).toHaveURL(/\/$/);
}

async function login(page: import("@playwright/test").Page, username: string, password: string) {
  await page.goto(`${baseURL}/login`);
  await page.locator("#login-user").fill(username);
  await page.locator("#login-secret").fill(password);
  await page.getByRole("button", { name: "登录", exact: true }).click();
}

function addDays(value: string, days: number): string {
  const date = new Date(`${value}T00:00:00`);
  date.setDate(date.getDate() + days);
  return `${date.getFullYear()}-${String(date.getMonth() + 1).padStart(2, "0")}-${String(date.getDate()).padStart(2, "0")}`;
}

async function createProjectWithMember(
  page: import("@playwright/test").Page,
  name: string,
  memberID: number,
): Promise<number> {
  return page.evaluate(
    async ({ projectName, member }) => {
      const created = await fetch("/api/projects", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          requestId: crypto.randomUUID(),
          name: projectName,
          groupId: 1,
          ownerId: 1,
        }),
      });
      if (!created.ok) {
        throw new Error(`create project ${created.status}: ${await created.text()}`);
      }
      const project = (await created.json()) as { id: number };
      const added = await fetch(`/api/projects/${project.id}/members`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ userIds: [member] }),
      });
      if (!added.ok) {
        throw new Error(`add member ${added.status}: ${await added.text()}`);
      }
      return project.id;
    },
    { projectName: name, member: memberID },
  );
}

test.describe.configure({ mode: "serial" });

test.beforeAll(async ({ browser }, testInfo) => {
  void browser;
  const project = testInfo.project.name;
  const port = project === "edge" ? 18100 : 18101;
  baseURL = `http://127.0.0.1:${port}`;
  dataDir = path.join(root, "test-results", `m1-auth-${project}`);
  dbPath = path.join(dataDir, "app.sqlite");
  const binary = path.join(root, "test-results", `projecthub-m1-${project}.exe`);
  try {
    fs.rmSync(dataDir, { recursive: true, force: true });
  } catch {
    // A previous run may still be shutting down.
  }
  fs.mkdirSync(dataDir, { recursive: true });
  execFileSync("go", ["build", "-tags", "release", "-o", binary, "."], {
    cwd: root,
    stdio: "inherit",
  });
  server = spawn(binary, ["--headless"], {
    cwd: root,
    env: { ...process.env, PORT: String(port), DATA_DIR: dataDir },
    stdio: "ignore",
    windowsHide: true,
  });
  await waitForHealth(baseURL);
});

test.afterAll(async () => {
  if (server?.pid) {
    if (process.platform === "win32") {
      try {
        execFileSync("taskkill", ["/PID", String(server.pid), "/T", "/F"], {
          stdio: "ignore",
        });
      } catch {
        // Already stopped.
      }
    } else {
      server.kill();
    }
  }
  await new Promise((resolve) => setTimeout(resolve, 800));
  try {
    fs.rmSync(dataDir, { recursive: true, force: true });
  } catch {
    // Windows may keep SQLite handles briefly; test-results is disposable.
  }
});

test("AC01 全新部署初始化并自动登录，生成 3 个默认分组且没有示例项目", async ({ page }) => {
  await page.goto(`${baseURL}/`);
  await expect(page).toHaveURL(/\/setup$/);
  await fillSetup(page);
  await expect(page.getByRole("button", { name: "当前用户菜单：管理员" })).toBeVisible();

  const groups = execFileSync("sqlite3", [dbPath, "SELECT name FROM groups ORDER BY sort_order;"], {
    encoding: "utf8",
  })
    .trim()
    .split(/\r?\n/);
  expect(groups).toEqual(["公司项目", "日常工作", "其他项目"]);
  const projects = execFileSync("sqlite3", [dbPath, "SELECT count(*) FROM projects;"], {
    encoding: "utf8",
  }).trim();
  expect(projects).toBe("0");
});

test("M4-01 空库总览显示空状态与新建项目", async ({ page }) => {
  await login(page, "admin", adminPassword);
  await expect(page).toHaveURL(/\/$/);
  await expect(page.locator('[data-ready="overview"]')).toBeVisible();
  await expect(page.getByText("还没有任何项目")).toBeVisible();
  await expect(
    page.locator(".overview-empty").getByRole("link", { name: "新建项目" }),
  ).toBeVisible();
});

test("AC02 已初始化访问初始化页跳登录，重复初始化返回 409", async ({ browser }) => {
  const context = await browser.newContext();
  const page = await context.newPage();
  await page.goto(`${baseURL}/setup`);
  await expect(page).toHaveURL(/\/login$/);

  const result = await page.evaluate(async () => {
    const response = await fetch("/api/setup", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        requestId: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa",
        teamName: "另一个团队",
        username: "another",
        displayName: "另一个管理员",
        password: "another-" + "pass-1234",
      }),
    });
    return { status: response.status, body: await response.json() };
  });
  expect(result.status).toBe(409);
  expect(result.body.error.code).toBe("ALREADY_INITIALIZED");
  await context.close();
});

test("M2-02 项目列表按风险排序", async ({ page }) => {
  execFileSync("sqlite3", [
    dbPath,
    `INSERT INTO projects
      (group_id, owner_id, name, name_key, status, progress, start_date, due_date, tags,
       created_at, created_by, updated_at, updated_by)
      VALUES
      (1, 1, 'Overdue Project', 'overdue project', 'active', 20, '2026-11-01', '2026-12-03', '[]', 0, 1, 0, 1),
      (1, 1, 'Unscheduled Project', 'unscheduled project', 'active', 0, NULL, NULL, '[]', 0, 1, 0, 1),
      (2, 1, 'Done Project', 'done project', 'done', 100, '2026-10-01', '2026-11-30', '[]', 0, 1, 0, 1);`,
  ]);
  await login(page, "admin", adminPassword);
  await expect(page).toHaveURL(/\/$/);
  await page.goto(`${baseURL}/projects?view=list`);
  await expect(page.getByRole("heading", { name: "项目" })).toBeVisible();
  const rows = page.getByRole("row");
  await expect(rows.nth(1)).toContainText("Overdue Project");
  await expect(rows.nth(1)).toContainText("已逾期");
  await expect(rows.nth(2)).toContainText("Unscheduled Project");
  await expect(rows.nth(2)).toContainText("未排期");
  await expect(rows.nth(3)).toContainText("Done Project");
  await expect(rows.nth(3)).toContainText("已完成");
});

test("M2-03 新建、校验、编辑与快捷状态", async ({ page }) => {
  await login(page, "admin", adminPassword);
  await expect(page).toHaveURL(/\/$/);
  await page.goto(`${baseURL}/projects?view=list`);

  await page.getByRole("button", { name: "新建项目" }).click();
  await expect(page.getByRole("dialog", { name: "新建项目" })).toBeVisible();
  await page.locator("#project-name").fill("UI Project");
  await page.locator("#project-progress").fill("30");
  await page.getByRole("button", { name: "创建项目" }).click();
  await expect(page.getByRole("cell", { name: /UI Project/ })).toBeVisible();

  await page.getByRole("button", { name: "新建项目" }).click();
  await page.locator("#project-name").fill("UI Project");
  await page.getByRole("button", { name: "创建项目" }).click();
  await expect(page.getByText("已有同名项目")).toBeVisible();
  await page.getByRole("button", { name: "关闭" }).click();

  await page.getByRole("button", { name: "新建项目" }).click();
  await page.locator("#project-name").fill("Bad Link Project");
  await page.locator("#project-link").fill("javascript:alert(1)");
  await page.getByRole("button", { name: "创建项目" }).click();
  await expect(page.getByText("链接只允许 http:// 或 https://")).toBeVisible();
  await page.getByRole("button", { name: "关闭" }).click();

  await page.getByRole("button", { name: "新建项目" }).click();
  await page.locator("#project-name").fill("Bad Dates Project");
  await page.locator("#project-start").fill("2026-12-10");
  await page.locator("#project-due").fill("2026-12-09");
  await page.getByRole("button", { name: "创建项目" }).click();
  await expect(page.getByText("截止日期不能早于开始日期")).toBeVisible();
  await page.getByRole("button", { name: "关闭" }).click();

  await page.getByRole("button", { name: /编辑项目 UI Project/ }).click();
  await expect(page.getByRole("dialog", { name: "编辑项目" })).toBeVisible();
  await page.locator("#project-name").fill("UI Project Edited");
  await page.getByRole("button", { name: "保存修改" }).click();
  await expect(page.getByRole("cell", { name: /UI Project Edited/ })).toBeVisible();

  const quick = page.getByLabel("快速修改 UI Project Edited 的状态");
  await quick.selectOption("blocked");
  await expect(quick).toHaveValue("blocked");
  await page.reload();
  await expect(page.getByLabel("快速修改 UI Project Edited 的状态")).toHaveValue("blocked");
});

test("M2-04 项目详情、成员、移交与只读权限", async ({ page, browser }) => {
  await login(page, "admin", adminPassword);
  await expect(page).toHaveURL(/\/$/);

  await page.goto(`${baseURL}/settings/members`);
  for (const member of [
    { user: "drawer-member", name: "抽屉成员" },
    { user: "viewer-member", name: "旁观成员" },
  ]) {
    await page.getByRole("button", { name: "新建成员" }).click();
    await page.locator("#nm-user").fill(member.user);
    await page.locator("#nm-name").fill(member.name);
    await page.locator("#nm-secret").fill(memberPassword);
    await page.getByRole("button", { name: "创建账号" }).click();
    await expect(page.getByRole("row", { name: new RegExp(member.user) })).toBeVisible();
  }

  await page.goto(`${baseURL}/projects?view=list`);
  await page.getByRole("button", { name: "UI Project Edited", exact: true }).click();
  const drawer = page.getByRole("dialog", { name: "UI Project Edited" });
  await expect(drawer).toBeVisible();
  await expect(drawer.getByText("你是管理员")).toBeVisible();

  await drawer.getByRole("button", { name: "添加成员" }).click();
  await page.getByRole("checkbox", { name: "抽屉成员" }).check();
  await page.getByRole("button", { name: /添加 \(1\)/ }).click();
  await expect(drawer.getByText("抽屉成员").first()).toBeVisible();
  await drawer.getByRole("button", { name: "移除 抽屉成员" }).click();
  await page.getByRole("button", { name: "移除成员" }).click();
  await expect(drawer.getByRole("button", { name: "移除 抽屉成员" })).toHaveCount(0);

  await drawer.getByRole("button", { name: "添加成员" }).click();
  await page.getByRole("checkbox", { name: "抽屉成员" }).check();
  await page.getByRole("button", { name: /添加 \(1\)/ }).click();
  await drawer.getByRole("button", { name: "移交负责人" }).click();
  await page.getByLabel("选择新负责人").selectOption({ label: "抽屉成员" });
  await page.getByRole("button", { name: "确认移交" }).click();
  await expect(drawer.getByText("抽屉成员").first()).toBeVisible();
  await drawer.getByRole("button", { name: "关闭项目详情" }).click();

  const memberContext = await browser.newContext();
  const memberPage = await memberContext.newPage();
  await login(memberPage, "drawer-member", memberPassword);
  await expect(memberPage).toHaveURL(/\/change-password$/);
  await memberPage.locator("#fp-current").fill(memberPassword);
  await memberPage.locator("#fp-new").fill(memberNewPassword);
  await memberPage.locator("#fp-confirm").fill(memberNewPassword);
  await memberPage.getByRole("button", { name: "保存新密码并进入工作区" }).click();
  await expect(memberPage).toHaveURL(/\/$/);
  await memberPage.goto(`${baseURL}/projects?view=list`);
  await memberPage.getByRole("button", { name: "UI Project Edited", exact: true }).click();
  const ownerDrawer = memberPage.getByRole("dialog", { name: "UI Project Edited" });
  await expect(ownerDrawer.getByText("你是项目负责人")).toBeVisible();
  await expect(ownerDrawer.getByRole("button", { name: "编辑" })).toBeVisible();
  await ownerDrawer.getByRole("button", { name: "编辑" }).click();
  await expect(memberPage.getByRole("dialog", { name: "编辑项目" })).toBeVisible();
  await memberPage.getByRole("button", { name: "关闭" }).click();
  await memberContext.close();

  const viewerContext = await browser.newContext();
  const viewerPage = await viewerContext.newPage();
  await login(viewerPage, "viewer-member", memberPassword);
  await expect(viewerPage).toHaveURL(/\/change-password$/);
  await viewerPage.locator("#fp-current").fill(memberPassword);
  await viewerPage.locator("#fp-new").fill(memberNewPassword);
  await viewerPage.locator("#fp-confirm").fill(memberNewPassword);
  await viewerPage.getByRole("button", { name: "保存新密码并进入工作区" }).click();
  await expect(viewerPage).toHaveURL(/\/$/);
  await viewerPage.goto(`${baseURL}/projects?view=list`);
  await viewerPage.getByRole("button", { name: "UI Project Edited", exact: true }).click();
  const viewerDrawer = viewerPage.getByRole("dialog", { name: "UI Project Edited" });
  await expect(viewerDrawer.getByText("你不是项目成员，只能查看", { exact: true })).toBeVisible();
  await expect(viewerDrawer.getByRole("button", { name: "编辑" })).toHaveCount(0);
  const forbidden = await viewerPage.evaluate(async () => {
    const list = await (await fetch("/api/projects")).json();
    const project = list.items.find((item: { name: string }) => item.name === "UI Project Edited");
    const response = await fetch(`/api/projects/${project.id}/members`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ userIds: [1] }),
    });
    return response.status;
  });
  expect(forbidden).toBe(403);
  await viewerContext.close();

  await page.goto(`${baseURL}/projects?view=list`);
  await page.getByRole("button", { name: "UI Project Edited", exact: true }).click();
  await page.getByRole("button", { name: "移入回收站" }).click();
  await page.getByRole("button", { name: "移入回收站", exact: true }).last().click();
  await expect(page.getByRole("button", { name: "UI Project Edited", exact: true })).toHaveCount(0);
});

test("M3-01 任务创建、编辑、快捷操作与移除成员确认", async ({ page, browser }) => {
  await login(page, "admin", adminPassword);
  await expect(page).toHaveURL(/\/$/);
  await page.goto(`${baseURL}/projects?view=list`);
  await page.getByRole("button", { name: "Overdue Project", exact: true }).click();
  const drawer = page.getByRole("dialog", { name: "Overdue Project" });
  await expect(drawer).toBeVisible();

  await drawer.getByRole("button", { name: "添加成员" }).click();
  await page.getByRole("checkbox", { name: "抽屉成员" }).check();
  await page.getByRole("button", { name: /添加 \(1\)/ }).click();
  await expect(drawer.getByText("抽屉成员")).toBeVisible();

  await drawer.getByRole("button", { name: "新建任务" }).click();
  await page.locator("#task-title").fill("Task One");
  await page.locator("#task-assignee").selectOption({ label: "抽屉成员" });
  await page.locator("#task-due").fill("2026-12-10");
  await page.getByRole("button", { name: "保存任务" }).click();
  await expect(drawer.getByText("Task One")).toBeVisible();

  await drawer.getByRole("button", { name: "Task One", exact: true }).click();
  await page.locator("#task-title").fill("Task Edited");
  await page.getByRole("button", { name: "保存任务" }).click();
  await expect(drawer.getByText("Task Edited")).toBeVisible();

  await drawer.getByRole("checkbox", { name: "完成任务：Task Edited" }).click();
  await drawer.getByRole("button", { name: /^已完成 1/ }).click();
  await expect(drawer.getByRole("checkbox", { name: "取消完成任务：Task Edited" })).toBeChecked();

  await drawer.getByRole("button", { name: "Task Edited", exact: true }).click();
  await page.getByRole("button", { name: "删除任务" }).click();
  await page.getByRole("button", { name: "删除任务" }).last().click();
  await expect(drawer.getByText("Task Edited")).toHaveCount(0);

  for (const title of ["Task A", "Task B"]) {
    await drawer.getByRole("button", { name: "新建任务" }).click();
    await page.locator("#task-title").fill(title);
    await page.locator("#task-assignee").selectOption({ label: "抽屉成员" });
    await page.getByRole("button", { name: "保存任务" }).click();
    await expect(drawer.getByText(title)).toBeVisible();
  }
  await drawer.getByRole("button", { name: "新建任务" }).click();
  await page.locator("#task-title").fill("Task Done");
  await page.locator("#task-assignee").selectOption({ label: "抽屉成员" });
  await page.getByRole("button", { name: "保存任务" }).click();
  await expect(drawer.getByText("Task Done")).toBeVisible();
  await drawer.getByRole("checkbox", { name: "完成任务：Task Done" }).click();
  await expect(drawer.getByRole("checkbox", { name: "取消完成任务：Task Done" })).toBeChecked();

  await drawer.getByRole("button", { name: "新建任务" }).click();
  await page.locator("#task-title").fill("Task Other");
  await page.getByRole("button", { name: "保存任务" }).click();
  await expect(drawer.getByText("Task Other")).toBeVisible();

  await drawer.getByRole("button", { name: "移除 抽屉成员" }).click();
  await expect(page.getByText(/仍有 2 个未完成任务/)).toBeVisible();
  await page.getByRole("button", { name: "移除成员" }).click();
  await expect(drawer.locator(".task-not-in-project")).toHaveCount(3);

  const viewerContext = await browser.newContext();
  const viewerPage = await viewerContext.newPage();
  await login(viewerPage, "viewer-member", memberNewPassword);
  await expect(viewerPage).toHaveURL(/\/$/);
  await viewerPage.goto(`${baseURL}/projects?view=list`);
  await viewerPage.getByRole("button", { name: "Overdue Project", exact: true }).click();
  const viewerDrawer = viewerPage.getByRole("dialog", { name: "Overdue Project" });
  await expect(viewerDrawer.getByText("只读模式")).toBeVisible();
  await expect(viewerDrawer.getByRole("checkbox", { name: /完成任务/ }).first()).toBeDisabled();
  await viewerContext.close();

  const removedContext = await browser.newContext();
  const removedPage = await removedContext.newPage();
  await login(removedPage, "drawer-member", memberNewPassword);
  await expect(removedPage).toHaveURL(/\/$/);
  await removedPage.goto(`${baseURL}/projects?view=list`);
  await removedPage.getByRole("button", { name: "Overdue Project", exact: true }).click();
  const removedDrawer = removedPage.getByRole("dialog", { name: "Overdue Project" });
  await expect(removedDrawer.getByText("你不是项目成员，只能查看", { exact: true })).toBeVisible();
  const removedTaskStatus = await removedPage.evaluate(async () => {
    const list = await (await fetch("/api/projects")).json();
    const project = list.items.find((item: { name: string }) => item.name === "Overdue Project");
    const detail = await (await fetch(`/api/projects/${project.id}`)).json();
    const task = detail.tasks.find((item: { title: string }) => item.title === "Task A");
    const response = await fetch(`/api/tasks/${task.id}`, {
      method: "PATCH",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ title: "Task A hacked" }),
    });
    return { status: response.status, assignee: task.assignee?.displayName ?? null };
  });
  expect(removedTaskStatus.status).toBe(403);
  expect(removedTaskStatus.assignee).toBe("抽屉成员");
  await removedContext.close();
});

test("M3-02 进展追加、删除与只读", async ({ page, browser }) => {
  await login(page, "admin", adminPassword);
  await expect(page).toHaveURL(/\/$/);
  await page.goto(`${baseURL}/projects?view=list`);
  await page.getByRole("button", { name: "Overdue Project", exact: true }).click();
  const drawer = page.getByRole("dialog", { name: "Overdue Project" });
  await expect(drawer.getByRole("button", { name: "发布记录" })).toBeVisible();
  await page.getByLabel("进展类型").selectOption("blocker");
  await page.getByLabel("进展内容").fill("生产环境 Kafka ACL 审批卡住");
  await drawer.getByRole("button", { name: "发布记录" }).click();
  await expect(drawer.getByText("生产环境 Kafka ACL 审批卡住")).toBeVisible();

  const status = await page.evaluate(async () => {
    const list = await (await fetch("/api/projects")).json();
    const project = list.items.find((item: { name: string }) => item.name === "Overdue Project");
    const detail = await (await fetch(`/api/projects/${project.id}`)).json();
    return detail.status;
  });
  expect(status).toBe("active");

  await drawer.locator(".log-delete").first().click();
  await page.getByRole("button", { name: "删除进展", exact: true }).click();
  await expect(drawer.getByText("生产环境 Kafka ACL 审批卡住")).toHaveCount(0);

  const viewerContext = await browser.newContext();
  const viewerPage = await viewerContext.newPage();
  await login(viewerPage, "viewer-member", memberNewPassword);
  await expect(viewerPage).toHaveURL(/\/$/);
  await viewerPage.goto(`${baseURL}/projects?view=list`);
  await viewerPage.getByRole("button", { name: "Overdue Project", exact: true }).click();
  const viewerDrawer = viewerPage.getByRole("dialog", { name: "Overdue Project" });
  await expect(viewerDrawer.getByRole("heading", { name: "进展记录" })).toBeVisible();
  await expect(viewerDrawer.getByRole("button", { name: "发布记录" })).toHaveCount(0);
  await expect(viewerDrawer.locator(".log-delete")).toHaveCount(0);
  await viewerContext.close();
});

test("M3-03 我的任务分桶、完成切换与地址参数抽屉", async ({ page, browser }) => {
  await login(page, "admin", adminPassword);
  await expect(page).toHaveURL(/\/$/);
  const projectID = await createProjectWithMember(page, "My Tasks Project", 2);
  const { today, weekEnd } = await page.evaluate(async () => {
    const response = await fetch("/api/bootstrap");
    const body = (await response.json()) as { today: string; weekEnd: string };
    return { today: body.today, weekEnd: body.weekEnd };
  });
  const createdAt = Date.now();
  const statements = [
    ["Mine Overdue", addDays(today, -2), "high"],
    ["Mine Today", today, "medium"],
    ["Mine Later", addDays(weekEnd, 1), "low"],
    ["Mine Unscheduled", null, "medium"],
  ]
    .map(
      ([title, due, priority], index) =>
        `(${projectID}, '${title}', 2, ${due ? `'${due}'` : "NULL"}, '${priority}', 'todo', ${createdAt + index}, 1, ${createdAt + index}, 1, 1)`,
    )
    .join(",");
  execFileSync("sqlite3", [
    dbPath,
    `INSERT INTO tasks
      (project_id, title, assignee_id, due_date, priority, status,
       created_at, created_by, updated_at, updated_by, version)
      VALUES ${statements};`,
  ]);

  const memberContext = await browser.newContext();
  const memberPage = await memberContext.newPage();
  await login(memberPage, "drawer-member", memberNewPassword);
  await expect(memberPage).toHaveURL(/\/$/);
  await memberPage.goto(`${baseURL}/my-tasks`);
  await expect(memberPage.getByRole("heading", { name: "我的任务" })).toBeVisible();

  const overdue = memberPage.getByRole("group", { name: "已逾期" });
  const todayBucket = memberPage.getByRole("group", { name: "今天" });
  const later = memberPage.getByRole("group", { name: "以后" });
  const unscheduled = memberPage.getByRole("group", { name: "未排期" });
  await expect(overdue.getByText("Mine Overdue")).toBeVisible();
  await expect(todayBucket.getByText("Mine Today")).toBeVisible();
  await expect(later.getByText("Mine Later")).toBeVisible();
  await expect(unscheduled.getByText("Mine Unscheduled")).toBeVisible();
  await expect(memberPage.getByRole("group", { name: "本周" })).toHaveCount(0);

  const status = overdue.getByLabel("任务状态：Mine Overdue");
  await status.selectOption("doing");
  await expect(status).toHaveValue("doing");

  await memberPage.getByRole("button", { name: "按项目" }).click();
  await expect(
    memberPage.getByRole("group", { name: "My Tasks Project" }).getByRole("listitem"),
  ).toHaveCount(4);
  await memberPage.reload();
  await expect(memberPage.getByRole("button", { name: "按项目" })).toHaveAttribute(
    "aria-pressed",
    "true",
  );
  await memberPage.getByRole("button", { name: "按时间" }).click();

  // 改期后移到对应分组，撤销后移回。
  await unscheduled.getByRole("button", { name: "修改截止日期：Mine Unscheduled" }).click();
  await memberPage
    .getByRole("dialog", { name: "修改截止日期" })
    .getByRole("button", { name: /^今天/ })
    .click();
  await expect(todayBucket.getByText("Mine Unscheduled")).toBeVisible();
  await memberPage.getByRole("button", { name: "撤销" }).click();
  await expect(unscheduled.getByText("Mine Unscheduled")).toBeVisible();

  await todayBucket.getByRole("checkbox", { name: "完成任务：Mine Today" }).click();
  await expect(memberPage.getByText("Mine Today", { exact: true })).toHaveCount(0);
  const doneGroup = memberPage.getByRole("group", { name: "最近 30 天已完成" });
  await doneGroup.getByRole("button", { name: /^最近 30 天已完成 \d+/ }).click();
  await expect(doneGroup.getByText("Mine Today", { exact: true })).toBeVisible();
  await expect(doneGroup.getByText(/完成$/).first()).toBeVisible();

  await overdue.getByRole("button", { name: "Mine Overdue", exact: true }).click();
  await expect(memberPage).toHaveURL(new RegExp(`project=${projectID}`));
  const drawer = memberPage.getByRole("dialog", { name: "My Tasks Project" });
  await expect(drawer).toBeVisible();
  await expect(memberPage.locator(".task-row--focus")).toHaveCount(1, { timeout: 3000 });
  await drawer.getByRole("button", { name: "关闭项目详情" }).click();
  await expect(memberPage).not.toHaveURL(/project=/);
  await expect(memberPage.getByRole("heading", { name: "我的任务" })).toBeVisible();

  await memberPage.goto(`${baseURL}/projects?project=${projectID}`);
  await expect(memberPage.getByRole("dialog", { name: "My Tasks Project" })).toBeVisible();
  await memberPage.reload();
  await expect(memberPage.getByRole("dialog", { name: "My Tasks Project" })).toBeVisible();
  await memberPage.getByRole("button", { name: "关闭项目详情" }).click();
  await expect(memberPage).not.toHaveURL(/project=/);
  await memberContext.close();
});

test("M3 闭环：成员建任务、我的任务处理、追加进展并完成", async ({ page, browser }) => {
  await login(page, "admin", adminPassword);
  await expect(page).toHaveURL(/\/$/);
  const projectID = await createProjectWithMember(page, "M3 Loop Project", 2);
  const { today } = await page.evaluate(async () => {
    const response = await fetch("/api/bootstrap");
    const body = (await response.json()) as { today: string };
    return { today: body.today };
  });

  const memberContext = await browser.newContext();
  const memberPage = await memberContext.newPage();
  await login(memberPage, "drawer-member", memberNewPassword);
  await expect(memberPage).toHaveURL(/\/$/);
  await memberPage.goto(`${baseURL}/projects?project=${projectID}`);
  const drawer = memberPage.getByRole("dialog", { name: "M3 Loop Project" });
  await expect(drawer).toBeVisible();
  await drawer.getByRole("button", { name: "新建任务" }).click();
  await memberPage.locator("#task-title").fill("Loop Task");
  await memberPage.locator("#task-assignee").selectOption({ label: "抽屉成员" });
  await memberPage.locator("#task-due").fill(today);
  await memberPage.getByRole("button", { name: "保存任务" }).click();
  await expect(drawer.getByText("Loop Task")).toBeVisible();

  await memberPage.goto(`${baseURL}/my-tasks`);
  const todayBucket = memberPage.getByRole("group", { name: "今天" });
  await expect(todayBucket.getByText("Loop Task")).toBeVisible();
  await todayBucket.getByRole("button", { name: "Loop Task", exact: true }).click();
  const loopDrawer = memberPage.getByRole("dialog", { name: "M3 Loop Project" });
  await expect(loopDrawer).toBeVisible();
  await memberPage.getByLabel("进展类型").selectOption("progress");
  await memberPage.getByLabel("进展内容").fill("闭环进展记录");
  await loopDrawer.getByRole("button", { name: "发布记录" }).click();
  await expect(loopDrawer.getByText("闭环进展记录")).toBeVisible();
  await loopDrawer.getByRole("button", { name: "关闭项目详情" }).click();
  await expect(memberPage.getByRole("heading", { name: "我的任务" })).toBeVisible();

  await memberPage.getByRole("checkbox", { name: "完成任务：Loop Task" }).click();
  await expect(memberPage.getByText("Loop Task", { exact: true })).toHaveCount(0);
  const openTaskCount = await memberPage.evaluate(async (id) => {
    const response = await fetch("/api/projects");
    const body = (await response.json()) as {
      items: { id: number; openTaskCount: number }[];
    };
    return body.items.find((item) => item.id === id)?.openTaskCount;
  }, projectID);
  expect(openTaskCount).toBe(0);
  await memberContext.close();
});

test("M4-01 总览 KPI、跳转、抽屉与完成任务", async ({ page }) => {
  await login(page, "admin", adminPassword);
  await expect(page).toHaveURL(/\/$/);
  const { today } = await page.evaluate(async () => {
    const response = await fetch("/api/bootstrap");
    const body = (await response.json()) as { today: string };
    return { today: body.today };
  });
  const projectID = execFileSync(
    "sqlite3",
    [dbPath, "SELECT id FROM projects WHERE name='Overdue Project';"],
    { encoding: "utf8" },
  ).trim();
  const now = Date.now();
  execFileSync("sqlite3", [
    dbPath,
    `INSERT INTO tasks
      (project_id, title, assignee_id, due_date, priority, status,
       created_at, created_by, updated_at, updated_by, version)
      VALUES
      (${projectID}, 'Overview Overdue', 1, '${addDays(today, -1)}', 'high', 'todo',
       ${now}, 1, ${now}, 1, 1),
      (${projectID}, 'Overview Task Today', 1, '${today}', 'medium', 'todo',
       ${now + 1}, 1, ${now + 1}, 1, 1);`,
  ]);

  await page.goto(`${baseURL}/`);
  await expect(page.locator('[data-ready="overview"]')).toBeVisible();
  for (const label of ["进行中项目", "需关注", "本周到期", "逾期任务", "平均进度"]) {
    await expect(page.locator(".kpi-strip").getByText(label, { exact: true })).toBeVisible();
  }
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(/^今天有 \d+ 个任务要处理$/);
  await expect(page.locator(".overview-conclusion")).toContainText("已逾期");

  const todo = page.getByRole("region", { name: /我的待办/ });
  const count = todo.locator(".todo-count");
  const before = Number(await count.innerText());
  expect(before).toBeGreaterThanOrEqual(2);
  await expect(todo.getByRole("button", { name: /^已逾期/ })).toBeVisible();

  // 分组可折叠，刷新后保持。
  const todayHeader = todo.getByRole("button", { name: /^今天 \d+/ });
  await expect(todo.getByText("Overview Task Today")).toBeVisible();
  await todayHeader.click();
  await expect(todo.getByText("Overview Task Today")).toHaveCount(0);
  await page.reload();
  await expect(todayHeader).toHaveAttribute("aria-expanded", "false");
  await todayHeader.click();
  await expect(todo.getByText("Overview Task Today")).toBeVisible();

  await todo.getByRole("button", { name: "按项目" }).click();
  await expect(todo.getByRole("button", { name: /^Overdue Project \d+/ })).toBeVisible();
  await todo.getByRole("button", { name: "按时间" }).click();

  await page
    .locator(".kpi-strip")
    .getByRole("link", { name: /需关注/ })
    .click();
  await expect(page).toHaveURL(/\/projects\?quick=attention$/);
  await page.goBack();
  await expect(page.locator('[data-ready="overview"]')).toBeVisible();

  const progress = page.getByRole("region", { name: "项目进度" });
  await expect(progress.locator(".progress-item").first()).toContainText("已逾期");
  await progress.getByRole("button", { name: /^需关注/ }).click();
  await progress.getByRole("button", { name: /^Overdue Project/ }).click();
  await expect(page).toHaveURL(/project=\d+/);
  const drawer = page.getByRole("dialog", { name: "Overdue Project" });
  await expect(drawer).toBeVisible();
  await drawer.getByRole("button", { name: "关闭项目详情" }).click();
  await expect(page).not.toHaveURL(/project=/);

  // 点日期改期，可撤销。
  const due = todo.getByRole("button", { name: "修改截止日期：Overview Task Today" });
  await expect(due).toHaveText("今天");
  await due.click();
  await page
    .getByRole("dialog", { name: "修改截止日期" })
    .getByRole("button", { name: /^明天/ })
    .click();
  await expect(due).toHaveText("明天");
  await page.getByRole("button", { name: "撤销" }).click();
  await expect(due).toHaveText("今天");

  // 完成任务，可撤销。
  await todo.getByRole("checkbox", { name: "完成任务：Overview Task Today" }).click();
  await expect(todo.getByText("Overview Task Today")).toHaveCount(0);
  await expect(count).toHaveText(String(before - 1));
  await page.getByRole("button", { name: "撤销" }).click();
  await expect(todo.getByText("Overview Task Today")).toBeVisible();
  await expect(count).toHaveText(String(before));
  await todo.getByRole("checkbox", { name: "完成任务：Overview Task Today" }).click();
  await expect(count).toHaveText(String(before - 1));
});

test("M4-02 筛选、条件记忆、侧栏计数与全局搜索", async ({ page }) => {
  await login(page, "admin", adminPassword);
  await expect(page).toHaveURL(/\/$/);
  await page.goto(`${baseURL}/projects?view=list`);
  await expect(page.locator(".project-filter-bar")).toBeVisible();

  // M4-01 item 9: the attention KPI count equals the filtered project rows.
  await page.goto(`${baseURL}/`);
  await page.locator('[data-ready="overview"]').waitFor();
  const attentionKPI = page.locator(".overview-kpi").filter({ hasText: "需关注" });
  const attention = Number(await attentionKPI.locator(".overview-kpi-value").innerText());
  await attentionKPI.click();
  await expect(page).toHaveURL(/\/projects\?quick=attention$/);
  await expect(page.locator(".kanban-section").first()).toBeVisible();
  await expect.poll(async () => page.locator(".project-card").count()).toBe(attention);

  await page.goto(`${baseURL}/`);
  await page.locator('[data-ready="overview"]').waitFor();
  const dueKPI = page.locator(".overview-kpi").filter({ hasText: "本周到期" });
  const due = Number(await dueKPI.locator(".overview-kpi-value").innerText());
  await dueKPI.click();
  await expect(page).toHaveURL(/\/projects\?quick=dueThisWeek$/);
  await expect.poll(async () => page.locator(".project-card").count()).toBe(due);

  await page.goto(`${baseURL}/projects?view=list`);
  await page
    .locator(".app-sidebar")
    .getByRole("link", { name: /公司项目/ })
    .click();
  await expect(page).toHaveURL(/group=1/);
  await expect(page.getByLabel("按分组筛选")).toHaveValue("1");
  await page
    .locator(".app-sidebar")
    .getByRole("link", { name: /^需关注/ })
    .click();
  await expect(page).toHaveURL(/quick=attention/);

  await page.getByLabel("按分组筛选").selectOption("1");
  await page.getByRole("button", { name: /^需关注/ }).click();
  await page.getByLabel("按关键字筛选当前项目列表").fill("Overdue");
  await expect(page).toHaveURL(/q=Overdue/);
  await expect(page.getByRole("cell", { name: /Overdue Project/ })).toBeVisible();
  const params = await page.evaluate(() =>
    Object.fromEntries(new URLSearchParams(location.search)),
  );
  expect(params.group).toBe("1");
  expect(params.quick).toBe("attention");
  expect(params.q).toBe("Overdue");
  await expect(page.locator(".project-table tbody tr")).toHaveCount(1);

  await page.reload();
  await expect(page.getByLabel("按分组筛选")).toHaveValue("1");
  await expect(page.getByRole("button", { name: /^需关注/ })).toHaveAttribute(
    "aria-pressed",
    "true",
  );
  await expect(page.getByLabel("按关键字筛选当前项目列表")).toHaveValue("Overdue");
  await expect(page.getByRole("cell", { name: /Overdue Project/ })).toBeVisible();

  await page.goto(`${baseURL}/projects`);
  await expect(page.getByLabel("按分组筛选")).toHaveValue("1", { timeout: 5000 });
  await expect(page.getByLabel("按关键字筛选当前项目列表")).toHaveValue("Overdue");
  await expect(page.getByRole("button", { name: /^需关注/ })).toHaveAttribute(
    "aria-pressed",
    "true",
  );

  await page.getByRole("button", { name: "清除筛选", exact: true }).click();
  await expect(page.getByLabel("按分组筛选")).toHaveValue("");
  await expect(page.getByLabel("按关键字筛选当前项目列表")).toHaveValue("");
  const total = await page.evaluate(async () => {
    const response = await fetch("/api/projects");
    const body = (await response.json()) as { items: unknown[] };
    return body.items.length;
  });
  await expect.poll(async () => page.locator(".project-table tbody tr").count()).toBe(total);

  await page.getByLabel("按关键字筛选当前项目列表").fill("zzz-no-match");
  await expect(page.getByText("没有符合条件的项目")).toBeVisible();
  await page.getByRole("button", { name: "清除筛选条件" }).click();
  await expect(page.getByLabel("按关键字筛选当前项目列表")).toHaveValue("");
  await expect(page.locator(".project-table")).toBeVisible();

  await page.getByLabel("全局搜索项目或任务").fill("Overdue");
  await page.getByLabel("全局搜索项目或任务").press("Enter");
  await expect(page).toHaveURL(/q=Overdue/);
  await expect(page.getByRole("cell", { name: /Overdue Project/ })).toBeVisible();

  await page.getByRole("heading", { name: "项目" }).click();
  await page.keyboard.press("/");
  await expect(page.getByLabel("全局搜索项目或任务")).toBeFocused();
  await page.keyboard.type("n/");
  await expect(page.getByLabel("全局搜索项目或任务")).toHaveValue(/n\//);
  await expect(page.getByRole("dialog", { name: "新建项目" })).toHaveCount(0);
  await page.getByLabel("全局搜索项目或任务").fill("");
  await page.getByRole("heading", { name: "项目" }).click();
  await page.keyboard.press("n");
  await expect(page).toHaveURL(/new=1/);
  await expect(page.getByRole("dialog", { name: "新建项目" })).toBeVisible();
  await page.getByRole("button", { name: "关闭" }).click();
});

test("M4-03 分组看板、筛选、视图切换与详情更新", async ({ page }) => {
  await login(page, "admin", adminPassword);
  await expect(page).toHaveURL(/\/$/);
  await page.goto(`${baseURL}/projects`);
  await expect(page.locator(".kanban-section").first()).toBeVisible();
  await expect(page.getByRole("button", { name: "分组看板" })).toHaveAttribute(
    "aria-pressed",
    "true",
  );
  await expect(page.locator(".project-table")).toHaveCount(0);
  await expect(page.locator(".kanban-section-header").first()).toContainText("需关注");
  await expect(page.locator(".kanban-section-header").first()).toContainText("平均进度");

  await page.getByLabel("按分组筛选").selectOption("1");
  await page.getByRole("button", { name: /^需关注/ }).click();
  await page.getByLabel("按关键字筛选当前项目列表").fill("Overdue");
  await expect(page).toHaveURL(/q=Overdue/);
  await expect(page.locator(".project-card")).toHaveCount(1);
  await expect(page.locator(".kanban-section")).toHaveCount(1);
  await expect(page.getByRole("button", { name: "Overdue Project" })).toBeVisible();
  const progressFill = page.locator(".project-card .progress-fill").first();
  await expect.poll(async () => (await progressFill.boundingBox())?.width ?? 0).toBeGreaterThan(0);

  await page.getByRole("button", { name: "列表" }).click();
  await expect(page.locator(".project-table")).toBeVisible();
  await expect(page.locator(".project-table tbody tr")).toHaveCount(1);
  await expect(page).toHaveURL(/group=1/);
  await expect(page).toHaveURL(/quick=attention/);
  await expect(page).toHaveURL(/q=Overdue/);

  await page.getByRole("button", { name: "分组看板" }).click();
  await expect(page.locator(".project-card")).toHaveCount(1);
  await page.reload();
  await expect(page.getByRole("button", { name: "分组看板" })).toHaveAttribute(
    "aria-pressed",
    "true",
  );
  await expect(page.getByLabel("按分组筛选")).toHaveValue("1");
  await expect(page.getByLabel("按关键字筛选当前项目列表")).toHaveValue("Overdue");

  await page.getByRole("button", { name: "Overdue Project" }).click();
  await expect(page).toHaveURL(/project=\d+/);
  const drawer = page.getByRole("dialog", { name: "Overdue Project" });
  await expect(drawer).toBeVisible();
  await drawer.getByRole("button", { name: "关闭项目详情" }).click();
  await expect(page).not.toHaveURL(/project=/);
  await expect(page.locator(".project-card")).toHaveCount(1);

  await page.getByRole("button", { name: "清除筛选", exact: true }).click();
  await expect(page.locator(".project-card").first()).toBeVisible();
  const section = page.locator('.kanban-section[aria-label="分组：公司项目"]');
  const meta = section.locator(".kanban-section-meta");
  const beforeText = await meta.innerText();
  const before = Number(beforeText.match(/需关注\s+(\d+)/)?.[1] ?? "0");
  await page.getByRole("button", { name: "M3 Loop Project" }).click();
  const editDrawer = page.getByRole("dialog", { name: "M3 Loop Project" });
  await expect(editDrawer).toBeVisible();
  await editDrawer.getByRole("button", { name: "编辑" }).click();
  await expect(page.getByRole("dialog", { name: "编辑项目" })).toBeVisible();
  await page.locator("#project-status").selectOption("blocked");
  await page.getByRole("button", { name: "保存修改" }).click();
  await expect(page.getByRole("button", { name: "M3 Loop Project" })).toBeVisible();
  await expect(
    page.getByRole("button", { name: "M3 Loop Project" }).getByText("阻塞").first(),
  ).toBeVisible();
  await expect
    .poll(async () => {
      const text = await meta.innerText();
      return Number(text.match(/需关注\s+(\d+)/)?.[1] ?? "0");
    })
    .toBe(before + 1);
});

test("M4-04 三种视口无横向滚动、侧栏与抽屉适配", async ({ page }) => {
  test.setTimeout(60_000);
  const screenshotDir = path.join(root, "docs", "reviews", "m7-02");
  fs.mkdirSync(screenshotDir, { recursive: true });
  await login(page, "admin", adminPassword);
  await expect(page).toHaveURL(/\/$/);
  const projectID = await page.evaluate(async () => {
    const response = await fetch("/api/projects");
    const body = (await response.json()) as { items: { id: number }[] };
    return body.items[0]?.id ?? 1;
  });
  for (const viewport of [
    { width: 1440, height: 900 },
    { width: 1280, height: 800 },
    { width: 1024, height: 768 },
  ]) {
    await page.setViewportSize(viewport);
    for (const route of ["/", "/projects", "/projects?view=list", "/my-tasks"]) {
      await page.goto(`${baseURL}${route}`);
      if (route === "/") {
        await page.locator('[data-ready="overview"]').waitFor();
        await page.screenshot({ path: path.join(screenshotDir, `overview-${viewport.width}.png`) });
      } else if (route === "/my-tasks") {
        await page.getByRole("heading", { name: "我的任务" }).waitFor();
      } else {
        await page.locator(".project-filter-bar").waitFor();
        if (route === "/projects?view=list") {
          await page.screenshot({
            path: path.join(screenshotDir, `projects-list-${viewport.width}.png`),
          });
        }
      }
      const overflow = await page.evaluate(
        () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
      );
      expect(overflow, `${viewport.width} ${route}`).toBeLessThanOrEqual(0);
      if (route === "/projects?view=list") {
        const tableOverflow = await page
          .locator(".member-table-wrap")
          .evaluate((element) => element.scrollWidth - element.clientWidth);
        expect(tableOverflow, `${viewport.width} list table`).toBeLessThanOrEqual(0);
      }
    }
    await page.goto(`${baseURL}/projects?project=${projectID}`);
    const drawer = page.getByRole("dialog").first();
    await expect(drawer).toBeVisible();
    await page.screenshot({ path: path.join(screenshotDir, `drawer-${viewport.width}.png`) });
    const overflow = await page.evaluate(
      () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
    );
    expect(overflow, `${viewport.width} drawer`).toBeLessThanOrEqual(0);
    if (viewport.width === 1024) {
      const sidebarWidth = await page
        .locator(".app-sidebar")
        .evaluate((element) => element.getBoundingClientRect().width);
      expect(Math.round(sidebarWidth)).toBe(60);
      const drawerWidth = await drawer.evaluate((element) => element.getBoundingClientRect().width);
      expect(Math.abs(drawerWidth - viewport.width * 0.7)).toBeLessThanOrEqual(2);
    }
    await page.getByRole("button", { name: "关闭项目详情" }).click();
    if (viewport.width === 1024) {
      await page.locator(".app-sidebar").getByRole("link", { name: /^项目/ }).hover();
      await expect(page.getByText(/项目 · \d+ 个/)).toBeVisible();
    }
  }
});

test("M5-02 实时同步、断线通栏与即时会话失效", async ({ page, browser }) => {
  test.setTimeout(120_000);
  await login(page, "admin", adminPassword);
  await expect(page).toHaveURL(/\/$/);
  const projectID = await page.evaluate(async () => {
    const response = await fetch("/api/projects");
    const body = (await response.json()) as { items: { id: number; name: string }[] };
    return body.items.find((item) => item.name === "M3 Loop Project")?.id ?? 1;
  });

  const memberContext = await browser.newContext();
  const memberPage = await memberContext.newPage();
  await login(memberPage, "drawer-member", memberNewPassword);
  await expect(memberPage).toHaveURL(/\/$/);
  await memberPage.goto(`${baseURL}/projects?project=${projectID}`);
  const drawer = memberPage.getByRole("dialog", { name: "M3 Loop Project" });
  await expect(drawer).toBeVisible();
  await expect(memberPage.getByText("已连接", { exact: true })).toBeVisible({
    timeout: 10_000,
  });

  const title = `Realtime Task ${Date.now()}`;
  await page.evaluate(
    async ({ projectId, taskTitle }) => {
      const response = await fetch(`/api/projects/${projectId}/tasks`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          requestId: crypto.randomUUID(),
          title: taskTitle,
          assigneeId: 1,
        }),
      });
      if (!response.ok) {
        throw new Error(await response.text());
      }
    },
    { projectId: projectID, taskTitle: title },
  );
  await expect(drawer.getByText(title)).toBeVisible({ timeout: 5_000 });

  await drawer.getByRole("button", { name: title, exact: true }).click();
  await memberPage.locator("#task-title").fill("Half typed input");
  await page.evaluate(
    async ({ projectId }) => {
      const response = await fetch(`/api/projects/${projectId}/tasks`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          requestId: crypto.randomUUID(),
          title: `Other Task ${Date.now()}`,
          assigneeId: 1,
        }),
      });
      if (!response.ok) {
        throw new Error(await response.text());
      }
    },
    { projectId: projectID },
  );
  await memberPage.waitForTimeout(700);
  await expect(memberPage.locator("#task-title")).toHaveValue("Half typed input");
  await memberPage.getByRole("button", { name: "关闭", exact: true }).click();

  const tabs = await Promise.all(Array.from({ length: 8 }, () => memberContext.newPage()));
  for (const tab of tabs) {
    await tab.goto(`${baseURL}/projects`);
    await expect(tab.locator(".project-filter-bar")).toBeVisible();
  }
  for (const [index, tab] of tabs.entries()) {
    await tab.evaluate(
      async ({ projectId, suffix }) => {
        const response = await fetch(`/api/projects/${projectId}/tasks`, {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({
            requestId: crypto.randomUUID(),
            title: `Tab Task ${suffix}-${Date.now()}`,
            assigneeId: 1,
          }),
        });
        if (!response.ok) {
          throw new Error(await response.text());
        }
      },
      { projectId: projectID, suffix: index },
    );
  }

  await memberContext.setOffline(true);
  await expect(memberPage.getByText(/连接已断开，正在重连/)).toBeVisible({ timeout: 10_000 });
  await drawer.getByRole("button", { name: title, exact: true }).click();
  await expect(memberPage.getByRole("button", { name: "保存任务" })).toBeDisabled();
  await memberPage.getByRole("button", { name: "关闭", exact: true }).click();
  await memberContext.setOffline(false);
  await expect(memberPage.getByText(/已重新连接/)).toBeVisible({ timeout: 15_000 });

  const memberID = await page.evaluate(async () => {
    const response = await fetch("/api/users");
    const body = (await response.json()) as {
      items: { id: number; username: string }[];
    };
    return body.items.find((item) => item.username === "drawer-member")?.id ?? 2;
  });
  await page.evaluate(
    async ({ id }) => {
      const response = await fetch(`/api/users/${id}/disable`, {
        method: "POST",
        headers: { Origin: location.origin },
      });
      if (!response.ok) {
        throw new Error(await response.text());
      }
    },
    { id: memberID },
  );
  await expect(memberPage.getByText("登录已失效", { exact: true })).toBeVisible({
    timeout: 5_000,
  });
  await memberContext.close();
});

test("M5-03 冲突弹窗、未知新建、权限/删除/回收站异常", async ({ page, browser }) => {
  test.setTimeout(150_000);
  fs.mkdirSync(path.join(root, "docs", "reviews", "m5-03"), { recursive: true });
  await login(page, "admin", adminPassword);
  await expect(page).toHaveURL(/\/$/);

  const projectID = await page.evaluate(async () => {
    const response = await fetch("/api/projects");
    const body = (await response.json()) as { items: { id: number; name: string }[] };
    return body.items.find((item) => item.name === "M3 Loop Project")?.id ?? 1;
  });

  const editorName = `editor-${Date.now()}`;
  const editorID = await page.evaluate(
    async ({ username }) => {
      const response = await fetch("/api/users", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          requestId: crypto.randomUUID(),
          username,
          displayName: "编辑管理员",
          role: "admin",
          initialPassword: "e2e-" + "newpass-1234",
        }),
      });
      if (!response.ok) throw new Error(await response.text());
      return (await response.json()).id;
    },
    { username: editorName },
  );
  execFileSync("sqlite3", [
    dbPath,
    `UPDATE users SET must_change_password = 0 WHERE id = ${editorID};`,
  ]);
  const editorContext = await browser.newContext();
  const editorPage = await editorContext.newPage();
  await login(editorPage, editorName, "e2e-" + "newpass-1234");
  await expect(editorPage).toHaveURL(/\/$/);

  async function openEdit(target: import("@playwright/test").Page, id: number) {
    await target.goto(`${baseURL}/projects?project=${id}`);
    const drawer = target.getByRole("dialog", { name: "M3 Loop Project" });
    await expect(drawer).toBeVisible();
    await drawer.getByRole("button", { name: "编辑", exact: true }).click();
    const dialog = target.getByRole("dialog", { name: "编辑项目" });
    await expect(dialog).toBeVisible();
    return dialog;
  }

  await openEdit(page, projectID);
  const editorProjectDialog = await openEdit(editorPage, projectID);
  const originalDue = await page.locator("#project-due").inputValue();
  const changedDue = addDays(originalDue || "2026-12-20", 5);
  await page.locator("#project-due").fill(changedDue);
  await page.getByRole("button", { name: "保存修改" }).click();
  await expect(page.getByRole("dialog", { name: "编辑项目" })).toBeHidden();
  await editorPage.locator("#project-progress").fill("55");
  await editorProjectDialog.getByRole("button", { name: "保存修改" }).click();
  const conflict = editorPage.getByRole("dialog", { name: /并发冲突提示/ });
  await expect(conflict).toBeVisible();
  await expect(conflict).toContainText("截止日期");
  await expect(editorPage.locator("#project-progress")).toHaveValue("55");
  await conflict.screenshot({
    path: path.join(root, "docs", "reviews", "m5-03", "project-conflict-1440.png"),
  });
  await conflict.getByRole("button", { name: "覆盖保存" }).click();
  await expect(conflict).toBeHidden();
  await expect(editorPage.getByRole("dialog", { name: "编辑项目" })).toBeHidden();

  const reopened = await openEdit(editorPage, projectID);
  await expect(editorPage.locator("#project-due")).toHaveValue(changedDue);
  await expect(editorPage.locator("#project-progress")).toHaveValue("55");
  await editorPage.getByRole("button", { name: "取消", exact: true }).click();
  await expect(reopened).toBeHidden();

  await openEdit(page, projectID);
  const discardDialog = await openEdit(editorPage, projectID);
  await page.locator("#project-progress").fill("12");
  await page.getByRole("button", { name: "保存修改" }).click();
  await expect(page.getByRole("dialog", { name: "编辑项目" })).toBeHidden();
  await editorPage.locator("#project-due").fill(addDays(changedDue, 3));
  await discardDialog.getByRole("button", { name: "保存修改" }).click();
  const discardConflict = editorPage.getByRole("dialog", { name: /并发冲突提示/ });
  await expect(discardConflict).toBeVisible();
  await discardConflict.getByRole("button", { name: /放弃我的修改/ }).click();
  await expect(discardConflict).toBeHidden();
  const afterDiscard = await openEdit(editorPage, projectID);
  await expect(editorPage.locator("#project-progress")).toHaveValue("12");
  await expect(editorPage.locator("#project-due")).toHaveValue(changedDue);
  await editorPage.getByRole("button", { name: "取消", exact: true }).click();
  await expect(afterDiscard).toBeHidden();

  const taskTitle = `Conflict Task ${Date.now()}`;
  const taskID = await page.evaluate(
    async ({ projectId, title }) => {
      const response = await fetch(`/api/projects/${projectId}/tasks`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ requestId: crypto.randomUUID(), title }),
      });
      if (!response.ok) throw new Error(await response.text());
      return (await response.json()).id as number;
    },
    { projectId: projectID, title: taskTitle },
  );
  await page.goto(`${baseURL}/projects?project=${projectID}`);
  const adminDrawer = page.getByRole("dialog", { name: "M3 Loop Project" });
  await expect(adminDrawer).toBeVisible();
  await editorPage.goto(`${baseURL}/projects?project=${projectID}`);
  const editorDrawer = editorPage.getByRole("dialog", { name: "M3 Loop Project" });
  await expect(editorDrawer).toBeVisible();
  await adminDrawer.getByRole("button", { name: taskTitle, exact: true }).click();
  await editorDrawer.getByRole("button", { name: taskTitle, exact: true }).click();
  await expect(editorPage.getByRole("dialog", { name: "编辑任务" })).toBeVisible();
  await editorPage.evaluate(async (id) => {
    const response = await fetch(`/api/tasks/${id}/quick`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ field: "status", value: "done" }),
    });
    if (!response.ok) throw new Error(await response.text());
  }, taskID);
  const changedTitle = `${taskTitle} updated`;
  await page.locator("#task-title").fill(changedTitle);
  await page.getByRole("button", { name: "保存任务" }).click();
  const taskConflict = page.getByRole("dialog", { name: /编辑任务 · 并发冲突提示/ });
  await expect(taskConflict).toBeVisible();
  await expect(taskConflict).toContainText("状态");
  await expect(taskConflict).toContainText("已完成");
  await taskConflict.getByRole("button", { name: "覆盖保存" }).click();
  await expect(taskConflict).toBeHidden();
  const taskState = await page.evaluate(
    async ({ projectId, id }) => {
      const response = await fetch(`/api/projects/${projectId}`);
      const body = (await response.json()) as {
        tasks: { id: number; title: string; status: string }[];
      };
      return body.tasks.find((item) => item.id === id) ?? null;
    },
    { projectId: projectID, id: taskID },
  );
  expect(taskState).toMatchObject({ title: changedTitle, status: "done" });

  await page.goto(`${baseURL}/projects`);
  await page.getByRole("button", { name: "新建项目", exact: true }).first().click();
  const unknownName = `Unknown Project ${Date.now()}`;
  await page.locator("#project-name").fill(unknownName);
  let intercepted = false;
  await page.route("**/api/projects", async (route) => {
    if (route.request().method() === "POST" && !intercepted) {
      intercepted = true;
      await route.fetch();
      await route.abort();
      return;
    }
    await route.continue();
  });
  await page.getByRole("button", { name: "创建项目" }).click();
  await expect(page.getByText(/保存结果未知，正在核实/)).toBeVisible();
  await expect(page.locator("#project-name")).toHaveValue(unknownName);
  await page.screenshot({
    path: path.join(root, "docs", "reviews", "m5-03", "unknown-create-1440.png"),
  });
  await page.unroute("**/api/projects");
  await expect(page.getByRole("dialog", { name: "新建项目" })).toBeHidden({ timeout: 15_000 });
  const projectCount = await page.evaluate(async (name) => {
    const response = await fetch("/api/projects");
    const body = (await response.json()) as { items: { name: string }[] };
    return body.items.filter((item) => item.name === name).length;
  }, unknownName);
  expect(projectCount).toBe(1);

  const limitedName = `limited-${Date.now()}`;
  const limitedID = await page.evaluate(
    async ({ username }) => {
      const response = await fetch("/api/users", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          requestId: crypto.randomUUID(),
          username,
          displayName: "受限成员",
          role: "member",
          initialPassword: "e2e-" + "newpass-1234",
        }),
      });
      if (!response.ok) throw new Error(await response.text());
      return (await response.json()).id as number;
    },
    { username: limitedName },
  );
  execFileSync("sqlite3", [
    dbPath,
    `UPDATE users SET must_change_password = 0 WHERE id = ${limitedID};`,
  ]);
  const limitedProject = await page.evaluate(async (memberID) => {
    const created = await fetch("/api/projects", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        requestId: crypto.randomUUID(),
        name: `Limited Project ${Date.now()}`,
        groupId: 1,
        ownerId: 1,
      }),
    });
    const project = (await created.json()) as { id: number };
    await fetch(`/api/projects/${project.id}/members`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ userIds: [memberID] }),
    });
    return project.id;
  }, limitedID);
  await page.evaluate(async (projectId) => {
    const response = await fetch(`/api/projects/${projectId}/tasks`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ requestId: crypto.randomUUID(), title: "Limited Task" }),
    });
    if (!response.ok) throw new Error(await response.text());
  }, limitedProject);
  const limitedContext = await browser.newContext();
  const limitedPage = await limitedContext.newPage();
  await login(limitedPage, limitedName, "e2e-" + "newpass-1234");
  await expect(limitedPage).toHaveURL(/\/$/);
  await limitedPage.goto(`${baseURL}/projects?project=${limitedProject}`);
  const limitedDrawer = limitedPage.getByRole("dialog", { name: /Limited Project/ });
  await expect(limitedDrawer).toBeVisible();
  await limitedDrawer.getByRole("button", { name: "Limited Task", exact: true }).click();
  await limitedPage.locator("#task-title").fill("Limited Task edited");
  await page.evaluate(
    async ({ projectId, memberID }) => {
      const response = await fetch(`/api/projects/${projectId}/members/${memberID}`, {
        method: "DELETE",
        headers: { Origin: location.origin },
      });
      if (!response.ok) throw new Error(await response.text());
    },
    { projectId: limitedProject, memberID: limitedID },
  );
  await limitedPage.getByRole("button", { name: "保存任务" }).click();
  await expect(limitedPage.getByText(/你没有权限执行此操作/)).toBeVisible();
  await expect(limitedPage.locator("#task-title")).toHaveValue("Limited Task edited");
  await limitedContext.close();

  await page.goto(`${baseURL}/projects?project=${projectID}`);
  await expect(page.getByRole("dialog", { name: "M3 Loop Project" })).toBeVisible();
  await page
    .getByRole("dialog", { name: "M3 Loop Project" })
    .getByRole("button", { name: /^已完成 \d+/ })
    .click();
  await page
    .getByRole("dialog", { name: "M3 Loop Project" })
    .getByRole("button", {
      name: changedTitle,
      exact: true,
    })
    .click();
  await expect(page.getByRole("dialog", { name: "编辑任务" })).toBeVisible();
  await editorPage.evaluate(async (id) => {
    const response = await fetch(`/api/tasks/${id}`, {
      method: "DELETE",
      headers: { Origin: location.origin },
    });
    if (!response.ok) throw new Error(await response.text());
  }, taskID);
  await page.locator("#task-title").fill(`${changedTitle} deleted`);
  await page.getByRole("button", { name: "保存任务" }).click();
  await expect(page.getByText(/该对象已被删除/)).toBeVisible();

  await page.goto(`${baseURL}/projects?project=${limitedProject}`);
  await expect(page.getByRole("dialog", { name: /Limited Project/ })).toBeVisible();
  await editorPage.goto(`${baseURL}/projects?project=${limitedProject}`);
  const trashDrawer = editorPage.getByRole("dialog", { name: /Limited Project/ });
  await expect(trashDrawer).toBeVisible();
  await page.evaluate(async (id) => {
    const response = await fetch(`/api/projects/${id}/trash`, {
      method: "POST",
      headers: { Origin: location.origin },
    });
    if (!response.ok) throw new Error(await response.text());
  }, limitedProject);
  await expect(editorPage.getByText(/该项目已被 .* 移入回收站/)).toBeVisible();
  await editorPage.screenshot({
    path: path.join(root, "docs", "reviews", "m5-03", "trashed-drawer-1440.png"),
  });
  await expect(trashDrawer).toBeHidden({ timeout: 5_000 });
  await page.evaluate(async (id) => {
    const response = await fetch(`/api/users/${id}/disable`, {
      method: "POST",
      headers: { Origin: location.origin },
    });
    if (!response.ok) throw new Error(await response.text());
  }, editorID);
  await editorContext.close();
});

test("M5-03 修改超时核实为已保存，任务新建超时核实一次", async ({ page }) => {
  test.setTimeout(90_000);
  await login(page, "admin", adminPassword);
  await expect(page).toHaveURL(/\/$/);
  const projectID = await page.evaluate(async () => {
    const response = await fetch("/api/projects", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        requestId: crypto.randomUUID(),
        name: `Verify Project ${Date.now()}`,
        groupId: 1,
        ownerId: 1,
      }),
    });
    if (!response.ok) throw new Error(await response.text());
    return (await response.json()).id as number;
  });
  await page.goto(`${baseURL}/projects?project=${projectID}`);
  const drawer = page.getByRole("dialog").first();
  await expect(drawer).toBeVisible();
  await drawer.getByRole("button", { name: "编辑", exact: true }).click();
  const dialog = page.getByRole("dialog", { name: "编辑项目" });
  await expect(dialog).toBeVisible();
  await page.locator("#project-progress").fill("33");
  let patched = false;
  await page.route(`**/api/projects/${projectID}`, async (route) => {
    if (route.request().method() === "PATCH" && !patched) {
      patched = true;
      await route.fetch();
      await route.abort();
      return;
    }
    await route.continue();
  });
  await dialog.getByRole("button", { name: "保存修改" }).click();
  await expect(patched).toBe(true);
  await expect(dialog).toBeHidden({ timeout: 15_000 });
  await page.unroute(`**/api/projects/${projectID}`);
  const after = await page.evaluate(async (id) => {
    const response = await fetch(`/api/projects/${id}`);
    const body = (await response.json()) as { progress: number; version: number };
    return body;
  }, projectID);
  expect(after.progress).toBe(33);
  expect(after.version).toBe(2);

  await page.goto(`${baseURL}/projects?project=${projectID}`);
  const taskDrawer = page.getByRole("dialog").first();
  await expect(taskDrawer).toBeVisible();
  await taskDrawer.getByRole("button", { name: "新建任务", exact: true }).click();
  const taskDialog = page.getByRole("dialog", { name: "新建任务" });
  await expect(taskDialog).toBeVisible();
  const taskTitle = `Unknown Task ${Date.now()}`;
  await page.locator("#task-title").fill(taskTitle);
  let taskPosted = false;
  await page.route(`**/api/projects/${projectID}/tasks`, async (route) => {
    if (route.request().method() === "POST" && !taskPosted) {
      taskPosted = true;
      await route.fetch();
      await route.abort();
      return;
    }
    await route.continue();
  });
  await taskDialog.getByRole("button", { name: "保存任务" }).click();
  await expect(page.getByText(/保存结果未知，正在核实/)).toBeVisible();
  await expect(page.locator("#task-title")).toHaveValue(taskTitle);
  await page.unroute(`**/api/projects/${projectID}/tasks`);
  await expect(taskDialog).toBeHidden({ timeout: 15_000 });
  const count = await page.evaluate(
    async ({ id, title }) => {
      const response = await fetch(`/api/projects/${id}`);
      const body = (await response.json()) as { tasks: { title: string }[] };
      return body.tasks.filter((task) => task.title === title).length;
    },
    { id: projectID, title: taskTitle },
  );
  expect(count).toBe(1);
});

test("M6-01 回收站列表、恢复、同名改名、彻底删除与实时同步", async ({ page, browser }) => {
  test.setTimeout(120_000);
  fs.mkdirSync(path.join(root, "docs", "reviews", "m6-01"), { recursive: true });
  await login(page, "admin", adminPassword);
  await expect(page).toHaveURL(/\/$/);

  async function createProject(name: string): Promise<number> {
    return page.evaluate(async (projectName) => {
      const response = await fetch("/api/projects", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          requestId: crypto.randomUUID(),
          name: projectName,
          groupId: 1,
          ownerId: 1,
        }),
      });
      if (!response.ok) throw new Error(await response.text());
      return (await response.json()).id as number;
    }, name);
  }
  async function trashProject(id: number): Promise<void> {
    await page.evaluate(async (projectID) => {
      const response = await fetch(`/api/projects/${projectID}/trash`, {
        method: "POST",
        headers: { Origin: location.origin },
      });
      if (!response.ok) throw new Error(await response.text());
    }, id);
  }

  const firstName = `M6 Trash ${Date.now()}`;
  const firstID = await createProject(firstName);
  await page.evaluate(async (id) => {
    await fetch(`/api/projects/${id}/tasks`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ requestId: crypto.randomUUID(), title: "回收站任务" }),
    });
    await fetch(`/api/projects/${id}/logs`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ requestId: crypto.randomUUID(), kind: "note", body: "回收站进展" }),
    });
  }, firstID);
  await trashProject(firstID);
  await page.goto(`${baseURL}/trash`);
  const firstRow = page.getByRole("row", { name: new RegExp(firstName) });
  await expect(firstRow).toBeVisible();
  await expect(firstRow).toContainText("剩余 30 天");
  await page.screenshot({ path: path.join(root, "docs", "reviews", "m6-01", "trash-1440.png") });
  await firstRow.getByRole("button", { name: "恢复", exact: true }).click();
  await expect(page.getByText(/已恢复/)).toBeVisible();
  await expect(page.getByRole("row", { name: new RegExp(firstName) })).toBeHidden();
  const restored = await page.evaluate(async (id) => {
    const response = await fetch(`/api/projects/${id}`);
    if (!response.ok) return null;
    const body = (await response.json()) as { tasks: unknown[]; logs: { items: unknown[] } };
    return { tasks: body.tasks.length, logs: body.logs.items.length };
  }, firstID);
  expect(restored).toEqual({ tasks: 1, logs: 1 });

  const duplicateName = `M6 Duplicate ${Date.now()}`;
  const duplicateID = await createProject(duplicateName);
  await trashProject(duplicateID);
  await createProject(duplicateName);
  await page.goto(`${baseURL}/trash`);
  const duplicateRow = page.getByRole("row", { name: new RegExp(duplicateName) });
  await expect(duplicateRow).toBeVisible();
  await duplicateRow.getByRole("button", { name: "恢复", exact: true }).click();
  const renameDialog = page.getByRole("dialog", { name: "恢复项目遇到同名" });
  await expect(renameDialog).toBeVisible();
  await page.screenshot({
    path: path.join(root, "docs", "reviews", "m6-01", "rename-conflict-1440.png"),
  });
  const renamed = `${duplicateName} 归档`;
  await page.locator("#restore-name").fill(renamed);
  await renameDialog.getByRole("button", { name: "改名并恢复" }).click();
  await expect(renameDialog).toBeHidden();
  await expect(page.getByRole("row", { name: new RegExp(renamed) })).toBeHidden();

  const purgeName = `M6 Purge ${Date.now()}`;
  const purgeID = await createProject(purgeName);
  await trashProject(purgeID);
  await page.goto(`${baseURL}/trash`);
  const purgeRow = page.getByRole("row", { name: new RegExp(purgeName) });
  await expect(purgeRow).toBeVisible();
  await purgeRow.getByRole("button", { name: "彻底删除", exact: true }).click();
  const purgeDialog = page.getByRole("dialog", { name: "彻底删除项目？" });
  await expect(purgeDialog).toBeVisible();
  await purgeDialog.getByRole("button", { name: "彻底删除", exact: true }).click();
  await expect(purgeDialog).toBeHidden();
  await expect(page.getByRole("row", { name: new RegExp(purgeName) })).toBeHidden();
  const purged = await page.evaluate(async (id) => {
    const response = await fetch(`/api/projects/${id}`);
    return response.status;
  }, purgeID);
  expect(purged).toBe(404);

  const memberName = `trash-member-${Date.now()}`;
  const memberID = await page.evaluate(async (username) => {
    const response = await fetch("/api/users", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        requestId: crypto.randomUUID(),
        username,
        displayName: "回收站成员",
        role: "member",
        initialPassword: "e2e-" + "newpass-1234",
      }),
    });
    if (!response.ok) throw new Error(await response.text());
    return (await response.json()).id as number;
  }, memberName);
  execFileSync("sqlite3", [
    dbPath,
    `UPDATE users SET must_change_password = 0 WHERE id = ${memberID};`,
  ]);
  const memberProjectName = `M6 Member View ${Date.now()}`;
  const memberProjectID = await createProject(memberProjectName);
  await trashProject(memberProjectID);
  const memberContext = await browser.newContext();
  const memberPage = await memberContext.newPage();
  await login(memberPage, memberName, "e2e-" + "newpass-1234");
  await expect(memberPage).toHaveURL(/\/$/);
  await memberPage.goto(`${baseURL}/trash`);
  const memberRow = memberPage.getByRole("row", { name: new RegExp(memberProjectName) });
  await expect(memberRow).toBeVisible();
  const memberTrashCount = await memberPage.evaluate(async () => {
    const response = await fetch("/api/trash");
    const body = (await response.json()) as { items: unknown[] };
    return body.items.length;
  });
  await expect(memberPage.locator('a[href="/trash"]')).toContainText(String(memberTrashCount));
  await expect(memberRow).toContainText("仅负责人或管理员可操作");

  const syncName = `M6 Sync ${Date.now()}`;
  const syncID = await createProject(syncName);
  await trashProject(syncID);
  await expect(memberPage.getByRole("row", { name: new RegExp(syncName) })).toBeVisible({
    timeout: 5_000,
  });
  await memberContext.close();
  await page.evaluate(async (id) => {
    const response = await fetch(`/api/trash/${id}`, {
      method: "DELETE",
      headers: { Origin: location.origin },
    });
    if (!response.ok) throw new Error(await response.text());
  }, memberProjectID);

  await page.goto(`${baseURL}/projects`);
  await expect(page.getByRole("link", { name: /项目/ }).first()).toBeVisible();
  await page.evaluate(async (id) => {
    const response = await fetch(`/api/trash/${id}`, {
      method: "DELETE",
      headers: { Origin: location.origin },
    });
    if (!response.ok) throw new Error(await response.text());
  }, syncID);
  const cleanupProjects = await page.evaluate(
    async (names) => {
      const response = await fetch("/api/projects");
      const body = (await response.json()) as { items: { id: number; name: string }[] };
      const ids = body.items.filter((item) => names.includes(item.name)).map((item) => item.id);
      for (const id of ids) {
        await fetch(`/api/projects/${id}/trash`, {
          method: "POST",
          headers: { Origin: location.origin },
        });
        await fetch(`/api/trash/${id}`, { method: "DELETE", headers: { Origin: location.origin } });
      }
      return ids.length;
    },
    [renamed, firstName],
  );
  void cleanupProjects;
});

test("M6-02 数据备份页：立即备份、下载与成员不可见", async ({ page, browser }) => {
  test.setTimeout(90_000);
  fs.mkdirSync(path.join(root, "docs", "reviews", "m6-02"), { recursive: true });
  await login(page, "admin", adminPassword);
  await expect(page).toHaveURL(/\/$/);
  await page.goto(`${baseURL}/settings/backups`);
  await expect(page.getByRole("heading", { name: "数据备份" })).toBeVisible();
  await page.getByRole("button", { name: "立即备份", exact: true }).click();
  await expect(page.getByText(/已创建备份/)).toBeVisible({ timeout: 15_000 });
  const row = page.getByRole("row", { name: /projecthub-manual-/ }).first();
  await expect(row).toBeVisible();
  await page.screenshot({
    path: path.join(root, "docs", "reviews", "m6-02", "backups-1440.png"),
  });
  const downloadPromise = page.waitForEvent("download");
  await row.getByRole("link", { name: "下载备份" }).click();
  const download = await downloadPromise;
  expect(download.suggestedFilename()).toMatch(/^projecthub-manual-.*\.sqlite$/);

  const memberName = `backup-member-${Date.now()}`;
  const memberID = await page.evaluate(async (username) => {
    const response = await fetch("/api/users", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        requestId: crypto.randomUUID(),
        username,
        displayName: "备份成员",
        role: "member",
        initialPassword: "e2e-" + "newpass-1234",
      }),
    });
    if (!response.ok) throw new Error(await response.text());
    return (await response.json()).id as number;
  }, memberName);
  execFileSync("sqlite3", [
    dbPath,
    `UPDATE users SET must_change_password = 0 WHERE id = ${memberID};`,
  ]);
  const memberContext = await browser.newContext();
  const memberPage = await memberContext.newPage();
  await login(memberPage, memberName, "e2e-" + "newpass-1234");
  await expect(memberPage).toHaveURL(/\/$/);
  await memberPage.goto(`${baseURL}/settings/backups`);
  await expect(memberPage).toHaveURL(/\/settings$/);
  await expect(memberPage.getByRole("link", { name: "数据备份" })).toHaveCount(0);
  const forbidden = await memberPage.evaluate(async () => {
    const response = await fetch("/api/backups");
    return response.status;
  });
  expect(forbidden).toBe(403);
  await memberContext.close();
});

test("AC28 项目说明按纯文本显示且不执行脚本", async ({ page }) => {
  await login(page, "admin", adminPassword);
  await expect(page).toHaveURL(/\/$/);
  await page.goto(`${baseURL}/projects?view=list`);
  const name = `XSS Project ${Date.now()}`;
  const payload = `说明 <script>window.__xss=1</script><img src=x onerror="window.__xss=2">`;
  await page.getByRole("button", { name: "新建项目" }).click();
  await page.locator("#project-name").fill(name);
  await page.locator("#project-description").fill(payload);
  await page.getByRole("button", { name: "创建项目" }).click();
  await expect(page.getByRole("dialog", { name: "新建项目" })).toBeHidden();
  await page.getByRole("button", { name, exact: true }).click();
  const drawer = page.getByRole("dialog", { name });
  const description = drawer.locator(".drawer-description");
  await expect(description).toHaveText(payload);
  await expect(description.locator("script, img")).toHaveCount(0);
  expect(
    await page.evaluate(() => (window as unknown as { __xss?: number }).__xss),
  ).toBeUndefined();
  const stored = await page.evaluate(async (projectName) => {
    const list = await (await fetch("/api/projects")).json();
    const project = list.items.find((item: { name: string }) => item.name === projectName);
    const detail = await (await fetch(`/api/projects/${project.id}`)).json();
    return detail.description;
  }, name);
  expect(stored).toBe(payload);
  await page.getByRole("button", { name: "关闭项目详情" }).click();
});

test("M7-01 同一浏览器双标签连接、交接、断线与备份同步", async ({ page, browser }) => {
  test.setTimeout(150_000);
  fs.mkdirSync(path.join(root, "docs", "reviews", "m7-01"), { recursive: true });
  await login(page, "admin", adminPassword);
  await expect(page).toHaveURL(/\/$/);
  const projectID = await page.evaluate(async () => {
    const response = await fetch("/api/projects");
    const body = (await response.json()) as { items: { id: number; name: string }[] };
    return body.items.find((item) => item.name === "M3 Loop Project")?.id ?? 1;
  });
  const editorName = `m7-editor-${Date.now()}`;
  const editorID = await page.evaluate(async (username) => {
    const response = await fetch("/api/users", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        requestId: crypto.randomUUID(),
        username,
        displayName: "M7 编辑管理员",
        role: "admin",
        initialPassword: "e2e-" + "newpass-1234",
      }),
    });
    if (!response.ok) throw new Error(await response.text());
    return (await response.json()).id as number;
  }, editorName);
  execFileSync("sqlite3", [
    dbPath,
    `UPDATE users SET must_change_password = 0 WHERE id = ${editorID};`,
  ]);
  const editorContext = await browser.newContext();
  const editorPage = await editorContext.newPage();
  await login(editorPage, editorName, "e2e-" + "newpass-1234");
  await expect(editorPage).toHaveURL(/\/$/);

  const second = await page.context().newPage();
  await second.goto(`${baseURL}/projects?project=${projectID}`);
  await expect(second.getByRole("dialog", { name: "M3 Loop Project" })).toBeVisible();
  await expect(second.getByText("已连接", { exact: true })).toBeVisible({ timeout: 10_000 });
  await second.getByRole("button", { name: "关闭项目详情" }).click();
  await expect(second.getByRole("button", { name: "新建项目", exact: true }).first()).toBeEnabled();
  await second.getByRole("button", { name: "新建项目", exact: true }).first().click();
  const newProjectName = `M7 Tab Project ${Date.now()}`;
  await second.locator("#project-name").fill(newProjectName);
  await second.getByRole("button", { name: "创建项目" }).click();
  await expect(second.getByRole("dialog", { name: "新建项目" })).toBeHidden();
  await expect(second.getByText(newProjectName).first()).toBeVisible();
  await second.getByRole("button", { name: newProjectName, exact: true }).click();
  const tabDrawer = second.getByRole("dialog", { name: newProjectName });
  await expect(tabDrawer).toBeVisible();
  await tabDrawer.getByRole("button", { name: "新建任务", exact: true }).click();
  const tabTask = `Tab Task ${Date.now()}`;
  await second.locator("#task-title").fill(tabTask);
  await second.getByRole("button", { name: "保存任务" }).click();
  await expect(tabDrawer.getByText(tabTask)).toBeVisible();
  await second.screenshot({
    path: path.join(root, "docs", "reviews", "m7-01", "two-tabs-1440.png"),
  });
  await second.getByRole("button", { name: "关闭项目详情" }).click();

  await page.goto(`${baseURL}/projects?project=${projectID}`);
  await expect(page.getByRole("dialog", { name: "M3 Loop Project" })).toBeVisible();
  await second.goto(`${baseURL}/projects?project=${projectID}`);
  await expect(second.getByRole("dialog", { name: "M3 Loop Project" })).toBeVisible();
  const firstTask = `Tab Sync ${Date.now()}`;
  await editorPage.evaluate(
    async ({ projectId, title }) => {
      const response = await fetch(`/api/projects/${projectId}/tasks`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ requestId: crypto.randomUUID(), title }),
      });
      if (!response.ok) throw new Error(await response.text());
    },
    { projectId: projectID, title: firstTask },
  );
  await expect(second.getByRole("button", { name: firstTask, exact: true })).toBeVisible({
    timeout: 5_000,
  });
  await expect(page.getByRole("button", { name: firstTask, exact: true })).toBeVisible({
    timeout: 5_000,
  });

  const context = page.context();
  await context.setOffline(true);
  await expect(page.getByText(/连接已断开，正在重连/)).toBeVisible({ timeout: 10_000 });
  await expect(second.getByText(/连接已断开，正在重连/)).toBeVisible({ timeout: 10_000 });
  await context.setOffline(false);
  await expect(page.getByText(/已重新连接/)).toBeVisible({ timeout: 15_000 });
  await expect(second.getByText("已连接", { exact: true })).toBeVisible({ timeout: 15_000 });

  await page.close();
  await expect(second.getByText("已连接", { exact: true })).toBeVisible({ timeout: 10_000 });
  const secondTask = `After Takeover ${Date.now()}`;
  await editorPage.evaluate(
    async ({ projectId, title }) => {
      const response = await fetch(`/api/projects/${projectId}/tasks`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ requestId: crypto.randomUUID(), title }),
      });
      if (!response.ok) throw new Error(await response.text());
    },
    { projectId: projectID, title: secondTask },
  );
  await expect(second.getByRole("button", { name: secondTask, exact: true })).toBeVisible({
    timeout: 5_000,
  });

  await second.goto(`${baseURL}/settings/backups`);
  await expect(second.getByRole("heading", { name: "数据备份" })).toBeVisible();
  await editorPage.goto(`${baseURL}/settings/backups`);
  await expect(editorPage.getByRole("heading", { name: "数据备份" })).toBeVisible();
  await editorPage.getByRole("button", { name: "立即备份", exact: true }).click();
  await expect(second.getByRole("row", { name: /projecthub-manual-/ }).first()).toBeVisible({
    timeout: 5_000,
  });
  await second.evaluate(async (id) => {
    const response = await fetch(`/api/users/${id}/disable`, {
      method: "POST",
      headers: { Origin: location.origin },
    });
    if (!response.ok) throw new Error(await response.text());
  }, editorID);
  await editorContext.close();
  await second.close();
});

test("AC04 管理员建成员、成员首登改密、停用后会话失效且无法再登录", async ({ page, browser }) => {
  await login(page, "admin", adminPassword);
  await expect(page).toHaveURL(/\/$/);

  await page.goto(`${baseURL}/settings/members`);
  await page.getByRole("button", { name: "新建成员" }).click();
  await page.locator("#nm-user").fill("member1");
  await page.locator("#nm-name").fill("成员一");
  await page.locator("#nm-secret").fill(memberPassword);
  await page.getByRole("button", { name: "创建账号" }).click();
  await expect(page.getByRole("row", { name: /member1/ })).toBeVisible();

  const memberContext = await browser.newContext();
  const memberPage = await memberContext.newPage();
  await login(memberPage, "member1", memberPassword);
  await expect(memberPage).toHaveURL(/\/change-password$/);
  await memberPage.locator("#fp-current").fill(memberPassword);
  await memberPage.locator("#fp-new").fill(memberNewPassword);
  await memberPage.locator("#fp-confirm").fill(memberNewPassword);
  await memberPage.getByRole("button", { name: "保存新密码并进入工作区" }).click();
  await expect(memberPage).toHaveURL(/\/$/);
  await memberPage.goto(`${baseURL}/settings`);
  await memberPage.locator("#prof-display").fill("成员一改");

  const row = page.getByRole("row", { name: /member1/ });
  await row.getByRole("button", { name: "停用" }).click();
  await page.getByRole("button", { name: "停用账号" }).click();
  await expect(page.getByRole("row", { name: /member1/ })).toContainText("已停用");

  await expect(memberPage.getByRole("dialog", { name: "登录已失效" })).toBeVisible({
    timeout: 5_000,
  });
  await expect(memberPage.locator("#prof-display")).toHaveValue("成员一改");

  await memberPage.locator("#session-user").fill("member1");
  await memberPage.locator("#session-secret").fill(memberNewPassword);
  await memberPage.getByRole("button", { name: "重新登录并继续" }).click();
  const expiredDialog = memberPage.getByRole("dialog", { name: "登录已失效" });
  await expect(expiredDialog.getByRole("alert")).toContainText("账号已停用");
  await expect(expiredDialog).toBeVisible();
  await memberContext.close();
});

test("AC05 唯一管理员不能停用或降级自己", async ({ page }) => {
  await login(page, "admin", adminPassword);
  await expect(page).toHaveURL(/\/$/);
  await page.goto(`${baseURL}/settings/members`);
  const adminRow = page.getByRole("row").filter({ hasText: "admin" });
  await expect(adminRow).toBeVisible();
  await expect(adminRow.getByRole("button", { name: "停用" })).toBeDisabled();

  const demote = await page.evaluate(async () => {
    const response = await fetch("/api/users/1", {
      method: "PATCH",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ baseVersion: 1, role: "member" }),
    });
    return { status: response.status, body: await response.json() };
  });
  expect(demote.status).toBe(409);
  expect(demote.body.error.code).toBe("RULE_VIOLATION");
  expect(demote.body.error.details.rule).toBe("last_admin");

  const disable = await page.evaluate(async () => {
    const response = await fetch("/api/users/1/disable", { method: "POST" });
    return { status: response.status, body: await response.json() };
  });
  expect(disable.status).toBe(409);
  expect(disable.body.error.code).toBe("RULE_VIOLATION");
  expect(disable.body.error.details.rule).toBe("self_disable");
});

test("M7.6-01 详情抽屉拖动调整进度：拖动、键盘、冲突与只读", async ({ page, browser }) => {
  await login(page, "admin", adminPassword);
  await expect(page).toHaveURL(/\/$/);
  const projectID = await page.evaluate(async () => {
    const created = await fetch("/api/projects", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        requestId: crypto.randomUUID(),
        name: "进度拖动项目",
        groupId: 1,
        ownerId: 1,
        progress: 20,
      }),
    });
    return ((await created.json()) as { id: number }).id;
  });
  const readProgress = () =>
    page.evaluate(
      async (id) =>
        ((await (await fetch(`/api/projects/${id}`)).json()) as { progress: number }).progress,
      projectID,
    );
  const patches: string[] = [];
  page.on("request", (request) => {
    if (request.method() === "PATCH") patches.push(request.postData() ?? "");
  });

  await page.goto(`${baseURL}/projects?project=${projectID}`);
  const drawer = page.getByRole("dialog", { name: "进度拖动项目" });
  const slider = drawer.getByRole("slider", { name: "整体进度" });
  await expect(slider).toHaveValue("20");

  const box = (await slider.boundingBox())!;
  const drawerBox = (await drawer.boundingBox())!;
  expect(box.width).toBeGreaterThan(drawerBox.width * 0.5);
  await page.mouse.move(box.x + box.width * 0.2, box.y + box.height / 2);
  await page.mouse.down();
  await page.mouse.move(box.x + box.width * 0.5, box.y + box.height / 2, { steps: 8 });
  await page.mouse.move(box.x + box.width * 0.7, box.y + box.height / 2, { steps: 8 });
  expect(patches).toHaveLength(0);
  const dragged = Number(await slider.inputValue());
  expect(dragged).toBeGreaterThan(65);
  expect(dragged).toBeLessThan(75);
  await page.mouse.up();
  await expect(drawer.getByText("已保存")).toBeVisible();
  expect(patches).toHaveLength(1);
  expect(await readProgress()).toBe(dragged);
  await expect(drawer.locator(".progress-panel-value")).toHaveText(`${dragged}%`);

  await slider.focus();
  await page.keyboard.press("ArrowRight");
  await page.keyboard.press("ArrowRight");
  await page.keyboard.press("ArrowRight");
  await expect.poll(readProgress).toBe(dragged + 3);
  expect(patches).toHaveLength(2);
  await page.reload();
  await expect(slider).toHaveValue(String(dragged + 3));

  await page.route(`**/api/projects/${projectID}`, async (route) => {
    if (route.request().method() !== "PATCH") return route.fallback();
    const body = route.request().postDataJSON() as { baseVersion: number };
    await route.continue({
      postData: JSON.stringify({ ...body, baseVersion: body.baseVersion - 1 }),
    });
  });
  await slider.focus();
  await page.keyboard.press("Home");
  await expect(drawer.getByRole("alert")).toContainText("刚被其他人更新");
  await expect(slider).toHaveValue(String(dragged + 3));
  expect(await readProgress()).toBe(dragged + 3);
  await page.unroute(`**/api/projects/${projectID}`);

  const viewerContext = await browser.newContext();
  const viewerPage = await viewerContext.newPage();
  await login(viewerPage, "viewer-member", memberNewPassword);
  await expect(viewerPage).toHaveURL(/\/$/);
  await viewerPage.goto(`${baseURL}/projects?project=${projectID}`);
  const viewerDrawer = viewerPage.getByRole("dialog", { name: "进度拖动项目" });
  await expect(viewerDrawer.locator(".progress-panel-value")).toHaveText(`${dragged + 3}%`);
  await expect(viewerDrawer.getByText("由负责人维护")).toBeVisible();
  await expect(viewerDrawer.getByRole("slider")).toHaveCount(0);
  await viewerContext.close();
});

test("M7.6-03 项目卡片、详情内快速加任务、改期与已完成折叠", async ({ page, browser }) => {
  await login(page, "admin", adminPassword);
  await expect(page).toHaveURL(/\/$/);
  const { projectID, today } = await page.evaluate(async () => {
    const now = ((await (await fetch("/api/bootstrap")).json()) as { today: string }).today;
    const shift = (days: number) =>
      new Date(Date.parse(now) + days * 86_400_000).toISOString().slice(0, 10);
    const created = await fetch("/api/projects", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        requestId: crypto.randomUUID(),
        name: "改版验证项目",
        groupId: 1,
        ownerId: 1,
        progress: 50,
        startDate: shift(-10),
        dueDate: shift(30),
      }),
    });
    return { projectID: ((await created.json()) as { id: number }).id, today: now };
  });

  await page.goto(`${baseURL}/projects?view=kanban&group=&quick=&q=`);
  const card = page.getByRole("button", { name: "改版验证项目", exact: true });
  await expect(card).toBeVisible();
  await expect(card.getByText("正常")).toHaveCount(0);
  await expect(card.getByText("进行中")).toHaveCount(0);
  // 进度领先时间时不显示时间底色，落后时才显示。
  await expect(card.locator(".progress-time")).toHaveCount(0);
  await expect(
    page.getByRole("button", { name: "Overdue Project", exact: true }).locator(".progress-time"),
  ).toHaveCount(1);
  await expect(
    page
      .getByRole("button", { name: "Overdue Project", exact: true })
      .getByText("已逾期", { exact: true }),
  ).toBeVisible();

  await card.click();
  const drawer = page.getByRole("dialog", { name: "改版验证项目" });
  await expect(drawer).toBeVisible();
  await expect.poll(async () => Math.round((await drawer.boundingBox())?.width ?? 0)).toBe(1000);
  await expect(drawer.getByText("暂无链接")).toHaveCount(0);

  const quickAdd = drawer.getByLabel("快速添加任务");
  await quickAdd.fill("   ");
  await quickAdd.press("Enter");
  await quickAdd.fill("快速任务");
  await quickAdd.press("Enter");
  await quickAdd.press("Enter");
  await expect(drawer.getByRole("button", { name: "快速任务", exact: true })).toHaveCount(1);
  await expect(quickAdd).toHaveValue("");
  await expect(quickAdd).toBeFocused();
  const created = await page.evaluate(async (id) => {
    const detail = (await (await fetch(`/api/projects/${id}`)).json()) as {
      tasks: { id: number; title: string; assignee: { id: number } | null; status: string }[];
    };
    return detail.tasks;
  }, projectID);
  expect(created).toHaveLength(1);
  expect(created[0]).toMatchObject({ title: "快速任务", status: "todo", assignee: { id: 1 } });

  const due = drawer.getByRole("button", { name: "修改截止日期：快速任务" });
  await expect(due).toHaveText("未排期");
  await due.click();
  const menu = page.getByRole("dialog", { name: "修改截止日期" });
  await expect(menu).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(menu).toHaveCount(0);
  await expect(drawer).toBeVisible();
  await due.click();
  await menu.getByLabel("选择其他日期").fill(addDays(today, 40));
  await menu.getByRole("button", { name: "确定" }).click();
  await expect(due).toContainText(addDays(today, 40).slice(5));

  await drawer.getByLabel("任务状态：快速任务").selectOption("doing");
  await expect(drawer.getByLabel("任务状态：快速任务")).toHaveValue("doing");
  await drawer.getByRole("checkbox", { name: "完成任务：快速任务" }).click();
  await expect(drawer.getByText("快速任务", { exact: true })).toHaveCount(0);
  await page.getByRole("button", { name: "撤销" }).click();
  await expect(drawer.getByLabel("任务状态：快速任务")).toHaveValue("doing");
  await drawer.getByRole("checkbox", { name: "完成任务：快速任务" }).click();
  const done = drawer.getByRole("button", { name: /^已完成 1/ });
  await expect(done).toHaveAttribute("aria-expanded", "false");

  // 地址指向已完成任务时自动展开并定位。
  await page.goto(`${baseURL}/projects?project=${projectID}&task=${created[0]!.id}`);
  await expect(done).toHaveAttribute("aria-expanded", "true");
  await expect(drawer.getByRole("checkbox", { name: "取消完成任务：快速任务" })).toBeChecked();

  const viewerContext = await browser.newContext();
  const viewerPage = await viewerContext.newPage();
  await login(viewerPage, "viewer-member", memberNewPassword);
  await expect(viewerPage).toHaveURL(/\/$/);
  await viewerPage.goto(`${baseURL}/projects?project=${projectID}`);
  const viewerDrawer = viewerPage.getByRole("dialog", { name: "改版验证项目" });
  await expect(viewerDrawer.getByText("只读模式")).toBeVisible();
  await expect(viewerDrawer.getByLabel("快速添加任务")).toHaveCount(0);
  await expect(viewerDrawer.getByRole("button", { name: /修改截止日期/ })).toHaveCount(0);
  await viewerContext.close();
});

test("M7.6-05 拖到 100% 联动完成状态、可拖回，详情内直接改状态", async ({ page }) => {
  await login(page, "admin", adminPassword);
  await expect(page).toHaveURL(/\/$/);
  const create = (name: string, task: string | null) =>
    page.evaluate(
      async ({ projectName, taskTitle }) => {
        const post = async (url: string, body: object) => {
          const response = await fetch(url, {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ requestId: crypto.randomUUID(), ...body }),
          });
          if (!response.ok) throw new Error(await response.text());
          return ((await response.json()) as { id: number }).id;
        };
        const id = await post("/api/projects", {
          name: projectName,
          groupId: 1,
          ownerId: 1,
          progress: 95,
        });
        if (taskTitle) await post(`/api/projects/${id}/tasks`, { title: taskTitle });
        return id;
      },
      { projectName: name, taskTitle: task },
    );
  const read = (id: number) =>
    page.evaluate(async (projectID) => {
      const detail = (await (await fetch(`/api/projects/${projectID}`)).json()) as {
        progress: number;
        status: string;
      };
      return `${detail.progress}/${detail.status}`;
    }, id);

  // 没有未完成任务：直接完成。
  const clean = await create("联动无任务项目", null);
  await page.goto(`${baseURL}/projects?project=${clean}`);
  let drawer = page.getByRole("dialog", { name: "联动无任务项目" });
  let slider = drawer.getByRole("slider", { name: "整体进度" });
  await slider.focus();
  await page.keyboard.press("End");
  await expect.poll(() => read(clean)).toBe("100/done");
  await expect(drawer.getByLabel("项目状态")).toHaveValue("done");
  // 完成后拖回：恢复为进行中。
  await expect(slider).toHaveValue("100");
  await slider.focus();
  await page.keyboard.press("ArrowLeft");
  await expect.poll(() => read(clean)).toBe("99/active");
  await expect(drawer.getByLabel("项目状态")).toHaveValue("active");

  // 有未完成任务：先确认。
  const busy = await create("联动有任务项目", "还没做完");
  await page.goto(`${baseURL}/projects?project=${busy}`);
  drawer = page.getByRole("dialog", { name: "联动有任务项目" });
  slider = drawer.getByRole("slider", { name: "整体进度" });
  const confirm = page.getByRole("dialog", { name: "标记项目完成？" });
  await slider.focus();
  await page.keyboard.press("End");
  await expect(confirm).toContainText("还有 1 个未完成任务");
  await page.keyboard.press("Escape");
  await expect(confirm).toHaveCount(0);
  await expect(drawer).toBeVisible();
  await expect(slider).toHaveValue("95");
  expect(await read(busy)).toBe("95/active");

  await slider.focus();
  await page.keyboard.press("End");
  await confirm.getByRole("button", { name: "只保存进度" }).click();
  await expect.poll(() => read(busy)).toBe("100/active");
  // 已是 100% 但未完成的项目，可以补标完成。
  await drawer.getByRole("button", { name: "标记为已完成" }).click();
  await confirm.getByRole("button", { name: "仍要标记完成" }).click();
  await expect.poll(() => read(busy)).toBe("100/done");

  await drawer.getByLabel("项目状态").selectOption("paused");
  await expect.poll(() => read(busy)).toBe("100/paused");
  await drawer.getByLabel("项目状态").selectOption("done");
  await confirm.getByRole("button", { name: "仍要标记完成" }).click();
  await expect.poll(() => read(busy)).toBe("100/done");

  // 编辑弹窗里两个字段同样联动。
  await drawer.getByRole("button", { name: "编辑" }).click();
  await expect(page.locator("#project-status")).toHaveValue("done");
  await page.locator("#project-progress").fill("80");
  await expect(page.locator("#project-status")).toHaveValue("active");
  await page.locator("#project-progress").fill("100");
  await expect(page.locator("#project-status")).toHaveValue("done");
});

test("AC03 连续 5 次错误密码后锁定，锁定期内正确密码也不能登录", async ({ browser }) => {
  const context = await browser.newContext();
  const page = await context.newPage();
  await page.goto(`${baseURL}/login`);
  await page.locator("#login-user").fill("admin");
  await page.locator("#login-secret").fill("wrong-" + "password");
  const loginButton = page.getByRole("button", { name: "登录", exact: true });
  for (let attempt = 1; attempt <= 5; attempt += 1) {
    const responsePromise = page.waitForResponse(
      (response) =>
        response.url().includes("/api/auth/login") && response.request().method() === "POST",
    );
    await loginButton.click();
    const response = await responsePromise;
    expect(response.status()).toBe(attempt === 5 ? 403 : 401);
  }
  await expect(page.getByRole("alert")).toContainText("已锁定");
  await page.reload();
  await page.locator("#login-user").fill("admin");
  await page.locator("#login-secret").fill(adminPassword);
  await page.getByRole("button", { name: "登录", exact: true }).click();
  await expect(page.getByRole("alert")).toContainText("已锁定");
  await context.close();
});
