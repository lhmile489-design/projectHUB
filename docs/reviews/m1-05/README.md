# M1-05 闭环验收证据

- 用例：`e2e/m1-auth.spec.ts`
- 运行：`bun run e2e`
- 隔离：每个浏览器项目自建 release 服务（Edge 18100 / Chrome 18101）与 `test-results/m1-auth-<project>/` 数据目录；测试结束清理，不接触真实数据。
- 稳定性：2026-12-05 连续两次 `bun run e2e` 均为 20 passed（每浏览器 5 个 M1-05 AC 用例 + 5 个既有用例）。

## AC 对照

| 验收 | 用例 | 实际结果 |
| --- | --- | --- |
| AC01 | 全新部署初始化并自动登录，生成 3 个默认分组且没有示例项目 | 任意地址跳 `/setup`；提交后进入总览；SQLite 校验分组为公司项目/日常工作/其他项目，`projects=0` |
| AC02 | 已初始化访问初始化页跳登录，重复初始化返回 409 | 无 Cookie 访问 `/setup` 跳 `/login`；不同 `requestId` 初始化返回 409 `ALREADY_INITIALIZED` |
| AC03 | 连续 5 次错误密码后锁定，锁定期内正确密码也不能登录 | 前 4 次 401，第 5 次 403 `ACCOUNT_LOCKED`；刷新后正确密码仍提示锁定 |
| AC04 | 管理员建成员、成员首登改密、停用后会话失效且无法再登录 | 成员首次登录进入强制改密；改密后进入总览；管理员停用后，成员保存显示名收到 401，页面保留输入并弹“登录已失效”；正确新密码重登返回 `ACCOUNT_DISABLED` |
| AC05 | 唯一管理员不能停用或降级自己 | 当前管理员停用按钮禁用；PATCH 降级返回 409 `last_admin`；POST 停用返回 409 `self_disable` |

## 全量门禁

- `bun run typecheck`、`bun run lint`（0 errors，1 个既有 shadcn warning）、`bun run format:check`、`bun run check:encoding`（313 文件）
- `bun run test`：Go 86 个顶层测试函数、Vitest 36 项通过
- `go test ./internal/... . -count=1`：139 passed / 9 packages
- `go test -race ./internal/auth ./internal/app ./internal/members`：98 passed
- `bun run build:check`：通过

## 未验证/限制

- 停用/重置后的 `session-revoked` SSE 推送属 M5；M1 用删除会话 + 下一次请求 401 实现。
- A5 首轮列出的 9 项非阻断风险仍未处理。
- 真实部署机安装与另一台电脑访问（V4）推迟到 M7-02。
