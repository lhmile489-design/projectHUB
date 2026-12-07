import { expect, test } from "@playwright/test";

test.describe.configure({ mode: "serial" });

test("first-run setup page loads with the real health status", async ({ page, request }) => {
  const health = await request.get("/api/health");
  expect(health.status()).toBe(200);
  const body = (await health.json()) as { status: string; db: string };
  expect(body.status).toBe("ok");
  expect(body.db).toBe("ok");

  await page.goto("/");
  await expect(page).toHaveURL(/\/setup$/);
  await expect(page.getByRole("heading", { name: "初始化团队工作区" })).toBeVisible();
  await expect(page.locator("#init-team")).toBeVisible();
  await expect(page.locator("#init-user")).toBeVisible();
  await expect(page.locator("#init-secret")).toBeVisible();
  await expect(page.getByRole("button", { name: "完成初始化并进入总览" })).toBeVisible();
});

test("login succeeds and returns to the original page", async ({ page, request }) => {
  const origin = test.info().project.use.baseURL as string;
  const setup = await request.post("/api/setup", {
    headers: { Origin: origin },
    data: {
      requestId: "eeeeeeee-eeee-4eee-8eee-eeeeeeeeeeee",
      teamName: "E2E 团队",
      username: "e2eadmin",
      displayName: "E2E 管理员",
      password: "e2e-" + "password-123",
    },
  });
  expect([200, 201]).toContain(setup.status());

  await page.goto("/projects");
  await expect(page).toHaveURL(/\/login$/);
  await page.locator("#login-user").fill("e2eadmin");
  await page.locator("#login-secret").fill("e2e-" + "password-123");
  await page.getByRole("button", { name: "登录", exact: true }).click();
  await expect(page).toHaveURL(/\/projects$/);
  await expect(page.getByRole("heading", { name: "项目" })).toBeVisible();
});

test("switch-account confirmation does not change the session before confirmation", async ({
  page,
}) => {
  await page.goto("/login");
  await page.locator("#login-user").fill("e2eadmin");
  await page.locator("#login-secret").fill("e2e-" + "password-123");
  await page.getByRole("button", { name: "登录", exact: true }).click();
  await expect(page).toHaveURL(/\/$/);

  await page.evaluate(() => {
    window.dispatchEvent(new CustomEvent("app:session-expired", { detail: { reason: "revoked" } }));
  });
  await expect(page.getByRole("dialog", { name: "登录已失效" })).toBeVisible();

  let loginCalls = 0;
  page.on("request", (request) => {
    if (request.url().includes("/api/auth/login")) {
      loginCalls += 1;
    }
  });
  await page.locator("#session-user").fill("other-user");
  await page.locator("#session-secret").fill("other-" + "password");
  await page.getByRole("button", { name: "重新登录并继续" }).click();
  await expect(page.getByRole("dialog", { name: "切换账号" })).toBeVisible();
  expect(loginCalls).toBe(0);

  await page.getByRole("button", { name: "取消" }).click();
  await expect(page.getByRole("dialog", { name: "登录已失效" })).toBeVisible();
  await expect(page.locator("#session-user")).toHaveValue("e2eadmin");

  await page.reload();
  await expect(page).toHaveURL(/\/$/);
  await expect(page.getByRole("button", { name: "当前用户菜单：E2E 管理员" })).toBeVisible();
});

test("admin can create and disable a member", async ({ page }) => {
  await page.goto("/login");
  await page.locator("#login-user").fill("e2eadmin");
  await page.locator("#login-secret").fill("e2e-" + "password-123");
  await page.getByRole("button", { name: "登录", exact: true }).click();
  await expect(page).toHaveURL(/\/$/);

  await page.goto("/settings/members");
  await expect(page.getByRole("heading", { name: "设置" })).toBeVisible();
  await page.getByRole("button", { name: "新建成员" }).click();
  await page.locator("#nm-user").fill("e2emember");
  await page.locator("#nm-name").fill("E2E 成员");
  await page.locator("#nm-secret").fill("e2e-" + "member-123");
  await page.getByRole("button", { name: "创建账号" }).click();
  const row = page.getByRole("row", { name: /e2emember/ });
  await expect(row).toBeVisible();
  await row.getByRole("button", { name: "停用" }).click();
  await page.getByRole("button", { name: "停用账号" }).click();
  await expect(page.getByRole("row", { name: /e2emember/ })).toContainText("已停用");
});

test("login page shows error and locked states", async ({ page }) => {
  await page.goto("/login");
  await expect(page.getByRole("heading", { name: "成员登录" })).toBeVisible();
  await page.locator("#login-user").fill("e2eadmin");
  await page.locator("#login-secret").fill("wrong-" + "password");

  const login = page.getByRole("button", { name: "登录", exact: true });
  for (let attempt = 1; attempt <= 5; attempt += 1) {
    const responsePromise = page.waitForResponse(
      (response) =>
        response.url().includes("/api/auth/login") && response.request().method() === "POST",
    );
    await login.click();
    const response = await responsePromise;
    expect(response.status()).toBe(attempt === 5 ? 403 : 401);
  }
  await expect(page.getByRole("alert")).toContainText("已锁定");
  await expect(page.getByRole("button", { name: /已锁定/ })).toBeDisabled();
});
