# M6-01 回收站：交付证据

日期：2026-12-06
任务：M6-01 回收站（B45 放行）
状态：已完成，用户跳过亲测（B45）；M6 已验收（B48）。

## 交付内容

- `internal/projects/trash.go`：TRS-01 列表、TRS-02 恢复（事务、同名检查、可选改名、`project/restore`）、TRS-03 彻底删除（`project/purge`）、30 天到期 `PurgeExpired`。
- `internal/jobs/`：`Scheduler` 每天 03:00、启动执行一次、同日不重复、同一时刻不并发；`Cleaner` 清理到期回收站与 7 天前 `change_log` / `client_requests` / `sessions`。
- `internal/app/routes_trash.go`、`internal/app/runtime.go`：三个 TRS 接口、错误映射、调度器启动与优雅停止。
- `src/app/pages/TrashPage.tsx`、`src/app/App.tsx`、`src/app/AppShell.tsx`、`src/realtime/events.ts`、`src/api/types.ts`：回收站页、侧栏计数、`["trash"]` 查询失效、会员/管理员视角。
- `e2e/m1-auth.spec.ts`：M6-01 端到端用例（恢复、同名改名、彻底删除、成员视角、跨浏览器同步）。

## 验证

| 项目 | 结果 |
| --- | --- |
| Go | 169 个顶层测试函数；287 passed / 17 packages |
| Go race | 172 passed / 7 packages |
| Vitest | 6 文件 86 passed（本项无新增前端纯逻辑测试） |
| E2E | 连续两次 Edge/Chrome 52 passed |
| 门禁 | typecheck、lint（0 errors，1 条既有 warning）、format:check、encoding（439 文件）、build:check 通过 |
| 截图 | `trash-1440.png`（管理员回收站列表与侧栏计数）、`rename-conflict-1440.png`（同名恢复卡片） |

## 断言覆盖

- TRS-01：普通成员可查看；`canRestore` 仅管理员/原负责人；`canPurge` 仅管理员；按移入时间倒序。
- 剩余天数：移入 2026-12-01 → `purgeOn=2026-12-31`、`daysLeft=25` 等边界由 Go 测试使用可替换时钟覆盖。
- AC24：恢复后任务、进展、成员与恢复前一致，版本 +1，写 `project/restore`。
- 同名恢复：不带 `newName` 或仍重名返回 `409 NAME_TAKEN`；改名后成功；E2E 覆盖改名卡片。
- 权限：非负责人恢复、非管理员彻底删除均 403；不在回收站返回 404。
- AC25：时钟 2026-12-31 03:00 清理 2026-12-01 移入项目、保留 2026-12-02 项目，`project/purge.actor_id` 为空。
- 7 天清理：变更日志、请求标识、`last_seen_at` 早于 7 天的会话删除，近期保留。
- 调度：02:59 不执行、03:00 执行一次、同日不重复、并发调用不重入。
- E2E：负责人恢复项目并保留任务/进展；同名改名；管理员彻底删除并返回 404；成员视角无操作提示；另一浏览器 5 秒内看到回收站变化。

## 未验证与差异

- 30 天到期由 Go 时钟测试覆盖，未等待真实 30 天；E2E 未覆盖到期清理。
- 未新增回收站契约 fixture。
- `mygo dev` 桌面窗口未人工确认。
- M6-02 备份、M6-03 恢复演练未实现；M6 未验收。
