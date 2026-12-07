# A5 独立审查：M1-02 登录与会话

- 审查方式：task-reviewer 独立审查（用户 2026-12-05 授权，B18）
- 审查范围：PLAN-M1 v0.2 第 3.2、5.2、6、8 节；API.md 2.1、AUTH-01/02；数据库设计 3.2/3.3；技术设计第 5 节；实际代码、fixtures、前端与 E2E
- 审查约束：只报告问题，不修改源码、不提交、不放行 M1-03

## 首轮结论

发现 1 个阻断问题：

- `src/auth/SessionExpiredDialog.tsx` 在调用 `/api/auth/login` 成功后才显示换账号确认；点击“取消”不能撤销已经创建的新会话和已下发的 Cookie，刷新后会以新账号进入。违反“换账号登录前确认丢弃未提交输入”。

非阻断风险/缺口共 9 项：

1. `user_agent` 未按数据库设计截断到 300 字符。
2. 会话过期边界使用 `>`，恰好 7 天整仍有效；数据库设计按严格大于应过期。
3. 退出请求失败时前端仍清空本地登录态，服务端会话可能仍有效。
4. 登录事务在 scrypt 期间持有 `BEGIN IMMEDIATE` 写锁约 70 ms。
5. `SessionExpiredDialog` 缺少焦点陷阱，Tab 可进入背景页面。
6. 登录页“管理员重置密码可立即恢复”与 M1-04 重置密码规格尚未对齐。
7. `login-locked-403` fixture 依赖真实时钟，慢机器上可能得到 599 秒。
8. 登录/初始化未强制检查 `Content-Type: application/json`。
9. 锁定态仍显示必填星号，与画板 02 锁定态有细微差异。

测试证据缺口：中间件优先级组合未完整覆盖；断言 9 的 E2E 未覆盖个人设置输入保留；倒计时剩余时间、续期 Cookie 属性、停用会话失效等只有部分或间接断言；时序侧信道未量化。

## 修复

- 换账号确认前移到登录请求之前：输入用户名与原账号不同时只显示确认框，不调用登录；取消不发送请求、不改 Cookie，并恢复原用户名；“仍然切换”才登录，成功后才 reload 到 `/`。
- 新增 Playwright 回归：断言确认前 `/api/auth/login` 请求数为 0；取消后刷新仍以原账号进入；Edge/Chrome 均覆盖。
- 手工用第二账号验证“仍然切换”：确认后登录成功并 reload 为新账号，原页面被丢弃。

## 复验结论

阻断已关闭，未发现新的阻断问题。M1-02 可进入用户亲测；亲测完成前不标为已验收，M1-03 仍不放行。

复验实际运行：

- `bun run e2e` 连续两次：Edge/Chrome 各 4 项，均 8 passed。
- `bun run test`：Go 全部包通过，Vitest 24 passed。
- `go test ./internal/... . -count=1`：112 passed / 8 packages。
- `go test -race ./internal/auth ./internal/app`：71 passed。
- `bun run typecheck`、`bun run lint`（0 errors，1 个既有 shadcn warning）、`bun run format:check`、`bun run check:encoding`（284 文件）、`bun run build:check`：通过。

## 复验边界与剩余风险

- 新增 E2E 用合成 `app:session-expired` 事件和无效第二账号，覆盖“确认前不登录”的核心回归；真实 401 → 对话框 → 有效第二账号的“仍然切换”成功路径仍需 M1-04/M1-05 或人工亲测覆盖。
- 首轮 9 项非阻断风险本轮未修改，按用户“只修阻断问题”的范围保留。
