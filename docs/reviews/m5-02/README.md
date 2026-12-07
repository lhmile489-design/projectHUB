# M5-02 前端同步：交付证据

日期：2026-12-06
任务：M5-02 前端同步（B42 放行）
状态：已完成，用户跳过亲测（B43）；M5 已验收（B44）。

## 交付内容

- `src/realtime/events.ts`：事件类型、连接 reducer、`canSave`、实体到 TanStack Query 键的失效映射、200 ms 合并失效器。
- `src/realtime/leader.ts`：`navigator.locks.request("ph-events")` 领导者选举与 `BroadcastChannel("ph-events")` 转发；缺少 API 时退回各自连接。
- `src/realtime/RealtimeProvider.tsx`、`connection-context.ts`、`ConnectionBanner.tsx`：单条 `EventSource`、重连全量刷新、断线/重连通栏、保存禁用、`session-revoked` 与会话兜底。
- `src/app/AppShell.tsx`：顶栏状态胶囊改为实时状态，顶栏新建与快捷键 N 受连接状态约束；三行网格承载通栏。
- 保存按钮接入：ProjectDialog、TaskDialog、GroupsPage、MembersPage、ProfilePage、ChangePasswordPage、ProjectLogsSection；另有全局捕获阶段提交拦截，覆盖未接入按钮。
- `src/auth/SessionExpiredDialog.tsx`：表单标记 `data-allow-offline`，断线时仍能重新登录。
- `e2e/m1-auth.spec.ts`：新增 M5-02 用例；AC04 改为停用后无需操作即弹“登录已失效”，并保留未保存显示名。

## 验证

| 项目 | 结果 |
| --- | --- |
| Vitest | 5 文件 81 passed（失效映射、200 ms 合并、全量刷新、连接 reducer/canSave、领导者单连接/接管/转发） |
| Go | 159 个顶层测试函数；`go test ./internal/... . -count=1` 277 passed / 16 packages（本项未改 Go） |
| E2E | `bun run e2e` 连续两次 Edge/Chrome 46 passed |
| 门禁 | typecheck、lint（0 errors，1 条既有 Fast Refresh warning）、format:check、check:encoding（424 文件）、build:check 通过 |
| Vite 代理 | `curl.exe -N http://localhost:5173/api/events` 收到 `retry: 3000` 与 `change`，无缓冲 |
| 截图 | 本目录 connected / offline / reconnected / session-expired，1440×900 |

E2E 覆盖：两浏览器上下文 A/B，A 新建任务 B 在 5 秒内可见；B 编辑输入一半时 A 再写入，B 输入保持；同上下文 8 个标签页均加载并各自创建任务；离线出现琥珀通栏、任务保存按钮 disabled，恢复后绿色通栏且数据刷新；停用成员后 5 秒内无需操作弹出登录失效，未保存输入保留。

## 与计划的差异与未验证

- 断线模拟最终使用 Playwright `context.setOffline(true)`（触发浏览器 offline 事件），而非停止服务端进程；两者都走同一连接状态路径，真实断网已由 offline/online 监听覆盖。停止服务端的手动路径可在亲测时用 mygo/浏览器验证。
- 8 标签页用例验证了加载与保存，未读取服务端日志断言“仅 1 条事件连接”；单连接语义由领导者单元测试覆盖。
- 跨天未注入 Playwright 时钟，由 M5-01 Go Hub 测试覆盖 `day-changed`。
- `mygo dev` 桌面窗口下的实际推送未人工确认，待亲测。
- M5-03 冲突与异常未实现。
