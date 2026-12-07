# M5 实施计划：实时同步与冲突

> 状态：**计划 v0.1 已确认**（2026-12-06 用户“确认 M5 计划 v0.1，第 7 节按建议”）；第 7 节各项按建议执行。**M5-01 已完成并跳过亲测；M5-02 已完成并跳过亲测（B43）；M5-03 已完成并跳过亲测；M5 已由用户验收（B44）。A5 独立审查后未通过，R1–R3 由 M7-01 修复；2026-12-07 复验通过，A5 关闭**。
> 对应 WORKFLOW 阶段 12（业务切片）；能力 C06（技术设计第 9 节）。负责人：用户。执行：写代码 agent，提示词见 [开发提示词-M5.md](../开发提示词-M5.md)。
> 前置：M4 已验收（[PLAN-M4.md](PLAN-M4.md) B39）。M5 计划确认后 M5-01 单独放行。
> 范围：[PRD.md](../PRD.md) v1.0 F13 全部、第 8 节“连接断开 / 会话失效”、第 9 节“新建请求结果不确定 / 编辑冲突 / 对象已被删除 / 跨天”；AC20–AC23、AC27 第三项（他人变更可见 ≤ 5 秒）、AC04 的即时推送部分。[API.md](../API.md) EVT-01、2.1 错误码（`VERSION_CONFLICT`、`NOT_FOUND`、`FORBIDDEN`）、全局约定“写入可靠性 / 资源与失败”。[技术设计.md](../技术设计.md) 4.3–4.5、第 10 节 G06。设计稿画板 17（全局与异常状态拼图页：冲突弹窗、保存结果未知、断线 / 重连通栏、会话失效覆盖、项目被移入回收站提示、提示条）。
> 不包含：回收站页面、恢复与 30 天清理（M6-01）；备份（M6-02）；定时清理变更日志与请求标识（随 M6 的每日任务一起做，见第 7 节）；P1 的变更历史（M8）。

## 1. 目标、范围与授权

- **目标**：完成“一人保存 → 其他在线成员 5 秒内自动看到 → 同时编辑时不静默覆盖 → 断网、权限变化、对象被删时界面给出明确反馈且不丢输入”的 M5 闭环。
- **用户可观察结果**：
  - A 新建或修改项目、任务、进展后，B 的列表、计数、详情、总览在 5 秒内自动更新，B 正在输入的表单不被打断（AC20）。
  - A、B 同时编辑同一项目或任务，后保存者看到“该项目已被 X 在 HH:mm 修改”和对方改动的字段，可选“覆盖保存”或“放弃我的修改”（AC21、AC22）。
  - 新建请求发出后断网，界面显示“保存结果未知，正在核实”，恢复后自动核实，最终只产生一条数据（AC23）。
  - 断线时顶部显示“连接已断开，正在重连”，保存按钮全部禁用；恢复后自动刷新并提示“已重新连接”。
  - 成员被停用、重置密码或在别处改密后，其打开的页面立即弹出“登录已失效”（AC04 的即时部分）。
  - 正在看的项目被他人移入回收站时，详情提示“该项目已被 X 移入回收站”后关闭，列表移除该项目。
  - 打开 8 个标签页不会因连接数上限卡死。
  - 规模数据下他人变更可见 ≤ 5 秒（AC27 第三项、G06 第三项）。
- **本轮允许的操作**：计划确认与 M5-01 放行前只读核对；不改业务代码、不新增依赖、不提交 Git。

## 2. 前置资料与现状（2026-12-06 核对）

| 输入 | 实际状态 | 缺口 | 阻断 |
| --- | --- | --- | --- |
| M4 | 已验收（B39）；总览、看板、筛选、侧栏计数、性能脚本（`scripts/perf/run.mjs` + `main.go`）可用 | 无 | 否 |
| 变更日志 | 所有写操作已在同一事务调用 `store.RecordChangeAt`（`auth/setup.go`、`auth/profile.go`、`members`、`groups`、`projects`、`tasks`、`logs`）；`change_log.seq` 为 `AUTOINCREMENT` | 无推送、无补发 | 否 |
| 会话删除 | 三处：`members.go`（停用、重置密码删该成员全部会话）、`auth/profile.go`（改密删其他会话）、`auth/session.go`（退出删当前会话） | 无推送通知 | 否 |
| HTTP 服务 | `runtime.go` 只设 `ReadHeaderTimeout: 5s`，无写超时，长连接可用；关闭时 10 秒优雅退出 | SSE 需在关闭时主动结束 | 否 |
| 前端 | `apiFetch` 已区分 `TIMEOUT`、`NETWORK_ERROR`，401 发出会话失效事件；`ProjectDialog`、`TaskDialog`、`GroupsPage`、`MembersPage`、`ProfilePage` 对 `VERSION_CONFLICT` 只做通用提示；无连接状态、无推送订阅；成员目录查询键 `["directory"]` | 全部 | 否 |
| 已知缺陷 | PRJ-05 无法用 `dueDate: null` 清空项目截止日期（M4-02 起记录未处理），与 API 全局约定“值为 `null` = 清空”不符 | 修复归属见第 7 节 | 否 |
| 门禁 | G06 已接入前两项；第三项（他人变更可见）待 M5 | M5-03 接入 | 否 |
| 环境 | Go 1.27.4、Bun、Playwright Edge / Chrome | 无 | 否 |

## 3. 架构与共享契约

### 3.1 服务端：推送中心 `internal/realtime`（新）

- **事件来源：轮询变更日志**。推送中心在有连接时每 250 ms 查询 `SELECT … FROM change_log WHERE seq > ? ORDER BY seq LIMIT 500`，把新行广播给所有连接；无连接时不查询。理由：变更日志在业务事务内写入，提交后才可见，天然保证“先提交再广播”；不需要改动任何业务服务；服务重启后从数据库继续，补发与实时推送走同一来源。延迟上限约 250 ms，远小于 5 秒要求。
- **连接与补发**：`GET /api/events`（EVT-01），经现有中间件链（Origin 不校验 GET，会话必需）。建立连接时先写 `retry: 3000`；若请求带 `Last-Event-ID`：
  - 该编号 ≥ 当前最小保留序号 − 1：按序补发其后的全部 `change` 事件，再进入实时广播；
  - 否则（已超出保留范围）：发一次 `resync`（`id` 为当前最大序号），客户端全量刷新。
  - 不带 `Last-Event-ID`：从当前最大序号开始只推新事件。
- **事件格式**：照 API EVT-01：`change`（`id` = `seq`，`data` = `{seq, entity, entityId, projectId, op, version, actorId, at}`，`at` 为 ISO 8601）、`resync`、`day-changed`（`{today}`，无 `id`）、`session-revoked`（`{reason}`，无 `id`）。每 15 秒发注释心跳 `: hb`。
- **会话失效推送**：每条连接登记 `{userID, sessionID}`。推送中心提供 `RevokeUser(userID, reason)` 与 `RevokeOtherSessions(userID, keepSessionID, reason)`：向对应连接发 `session-revoked` 后关闭。在三处会话删除**事务提交之后**调用：停用（`reason=disabled`）、重置密码（`password_reset`）、本人改密（`password_changed`，保留当前会话）。业务包通过一个小接口（如 `realtime.Revoker`）依赖推送中心，测试可注入假实现；不得在事务内调用。
- **兜底校验**：每次心跳前核对该连接的会话仍有效（存在且未过 7 天），无效则直接关闭连接（不发 `session-revoked`，客户端重连得到 401 后走会话失效流程）。这覆盖会话过期与任何遗漏的删除路径。
- **跨天**：推送中心每分钟按服务端时区计算“今天”（可替换时钟），变化时向所有连接发 `day-changed`。
- **背压与资源**：每条连接一个有缓冲的发送队列（如 256 条）；写失败或队列满时关闭该连接，客户端会带 `Last-Event-ID` 重连补发。连接上限按 PRD 规模不设硬限，但记录当前连接数到日志（每分钟一行，不含个人信息）。
- **关闭**：服务优雅退出时先通知所有连接结束，再关闭 HTTP 服务，保证 10 秒内退出。
- **保留与清理**：本里程碑不删除变更日志；`resync` 判定以表中实际最小序号为准。7 天清理随 M6 每日任务实现（第 7 节）。

### 3.2 前端：同步层

- **单连接**：同一浏览器只有一个标签页（领导者）持有 `EventSource`。用 `navigator.locks.request("ph-events", …)` 选出领导者，领导者把收到的事件经 `BroadcastChannel("ph-events")` 转发给其他标签页；领导者关闭后由下一个标签页接管。浏览器缺少上述 API 时退回每个标签页各自连接（Chrome / Edge 均支持，属兜底）。
- **查询失效映射**（200 ms 内合并后统一执行）：

  | 事件 | 让这些查询失效 |
  | --- | --- |
  | `entity` 为 `project` / `project_member` / `task` / `log` | `["projects"]`、`["overview"]`、`["project", projectId]`（`project` 时为 `entityId`）、`["my-tasks", ...]`、该项目进展分页、项目搜索结果 |
  | `entity` 为 `group` | `["groups"]`、`["projects"]`、`["overview"]` |
  | `entity` 为 `user` | `["directory"]`、`["users"]`、`["bootstrap"]`（自己时）、`["projects"]`、`["project", ...]` |
  | `entity` 为 `workspace` | `["bootstrap"]` |
  | `resync`、`day-changed`、重新连接成功 | 全部查询 |

  查询键以代码实际使用为准。M5-02 实现后的实际清单（`src/realtime/events.ts`）：
  - `project` / `project_member` / `task` / `log`：`["projects"]`、`["overview"]`、`["project", detailID]`、`["project-logs", detailID]`、`["my-tasks"]`、`["project-search"]`；`project` 时 `detailID = entityId`，其余为 `projectId`。
  - `group`：`["groups"]`、`["projects"]`、`["overview"]`。
  - `user`：`["directory"]`、`["members"]`、`["projects"]`、`["project"]`；`actorId` 为当前用户时另加 `["bootstrap"]`。
  - `workspace`：`["bootstrap"]`。
  - `resync`、`day-changed`、重连成功：全部查询。
  - 顶栏健康检查查询 `["health"]` 已移除，改由实时连接状态驱动。
- **不打断输入**：失效只影响列表与详情的数据查询；打开中的编辑弹窗保留自己的表单状态与打开时的快照，不随数据刷新重置。
- **连接状态**：`EventSource` 出错 → 全局状态“已断开”，顶部显示画板 17 的琥珀色通栏“连接已断开，正在重连…”，所有保存类按钮禁用（统一由一个连接状态上下文提供，按钮读取它）；重新连上 → 绿色通栏“已重新连接”2 秒后收起，并全量失效查询。断开时领导者用 `GET /api/bootstrap` 判断会话：`user == null` 时触发已有的会话失效流程（重新登录框）。
- **`session-revoked`**：收到后触发已有的 `SessionExpiredDialog`（保留页面与输入）。
- **顶栏状态胶囊**：由健康检查结果改为实时连接状态（“已连接 / 正在重连 / 已断开”），沿用设计稿样式与在线脉冲动效。

### 3.3 冲突与异常（PRD F13、第 9 节）

- **冲突弹窗**（画板 17“编辑项目 · 并发冲突提示”）：适用于项目编辑（PRJ-05）与任务编辑（TSK-02）。收到 `409 VERSION_CONFLICT` 后：
  - 标题“该项目（任务）已被 X 在 HH:mm 修改”（X、时间取自 `details.updatedBy`、`details.updatedAt`）；
  - 列出对方改动的字段：用打开弹窗时保存的快照与 `details.latest` 逐字段比较，显示“字段名：旧值 → 新值”；
  - 用户输入原样保留；“覆盖保存”= 以 `latest.version` 为 `baseVersion` 重新提交**同一批改过的字段**；“放弃我的修改”= 关闭弹窗并显示最新数据；
  - 覆盖保存时再次冲突，重复同一流程。
  - 成员、分组、个人设置的编辑保持现有的通用冲突提示（PRD F13 只要求项目与任务），在汇报中注明。
- **保存结果未知**（AC23，画板 17“新建项目 · 网络超时核实态”）：所有带 `requestId` 的新建（项目、任务、进展、分组、成员）收到 `TIMEOUT` / `NETWORK_ERROR` 时进入“保存结果未知，正在核实…”：保留输入、按钮显示核实中且不可再次提交；连接恢复（推送重连或健康检查成功）后**用同一 `requestId` 自动重发**：成功则提示“已保存”并关闭；收到校验或其他业务错误则按常规显示。统一做成一个可复用的钩子，五处新建共用。
- **修改请求结果未知**：`PATCH` 超时或断网后，重新获取该对象：若 `version == baseVersion + 1` 且 `updatedBy` 为自己，视为成功；若版本被他人改过，进入冲突弹窗；否则提示可重试并保留输入。快捷操作超时直接刷新数据并提示结果以最新数据为准。
- **失去权限**：保存时收到 `403 FORBIDDEN` → “你没有权限执行此操作”，表单输入保留供复制，不能保存（F13）。
- **对象已删除**：收到 `404 NOT_FOUND` → “该对象已被删除”，输入保留供复制；列表与详情随推送刷新后该对象消失。
- **项目被移入回收站**：详情抽屉打开时收到本项目的 `project/trash` 事件（或刷新得到 404 且 `details.trashedBy`）→ 抽屉内显示画板 17 的提示“该项目已被 X 移入回收站”，2 秒后关闭抽屉，列表移除；X 由 `actorId` 在 `["directory"]` 中查名字。
- **PRJ-05 清空截止日期缺陷**（第 7 节建议并入 M5-03）：`PATCH /api/projects/{id}` 请求中 `dueDate: null`、`startDate: null` 必须清空对应字段；顺带核对 TSK-02 的 `dueDate: null` 与 `description: null` 行为一致。

### 3.4 数据库

- 不需要新表或迁移；`change_log` 现有结构满足需要（`seq` 自增主键、`ix_change_log_at`）。

### 3.5 性能与验收测量（M5-03，G06 第三项）

- **端到端**：规模数据（复用 `scripts/perf` 的造数）上，Playwright 开两个浏览器上下文 A、B 都打开项目页；A 改任务状态，计时直到 B 的页面上出现新状态，重复 10 次，**每次都须 ≤ 5 秒**。
- **推送层**：20 个模拟连接（Go 或 Node 客户端，带会话 Cookie）订阅事件，混合写入 60 秒，统计“写请求返回成功 → 各连接收到对应 `change` 事件”的 p95 与最大值（参考目标：p95 ≤ 1 秒），以及补发、`resync` 正确性。
- `bun run perf` 增加这两项，不达标以退出码 1 结束；技术设计第 10 节 G06 改为“三项全部接入”。

## 4. 任务清单

| 编号 | 目标与需求 | 修改范围 | 依赖 | 验证与完成条件 | 状态 |
| --- | --- | --- | --- | --- | --- |
| M5-01 | 推送服务端：EVT-01、轮询变更日志广播、`Last-Event-ID` 补发与 `resync`、`day-changed`、`session-revoked`（三处接入）、心跳与会话兜底校验、优雅关闭 | `internal/realtime/`、`internal/app/`（路由、运行时关闭顺序）、`internal/members/`、`internal/auth/`（提交后调用撤销接口）、`contract/fixtures/`（如适用） | M4 验收；M5 计划确认 | 第 5.1 节断言；Go（含 `-race`）；手动 `curl.exe -N` 观察事件流 | 已完成（跳过亲测，B42） |
| M5-02 | 前端同步：单连接与跨标签页转发、查询失效映射与 200 ms 合并、连接状态通栏与保存按钮禁用、重连全量刷新、`session-revoked` 处理、顶栏状态胶囊（AC20） | `src/realtime/`（新）、`src/app/AppShell.tsx`、各页面保存按钮、`src/auth/`、`e2e/` | M5-01 | 第 5.2 节断言；AC20；8 个标签页不卡死；Vitest + Playwright | 已完成（跳过亲测，B43） |
| M5-03 | 冲突与异常：冲突弹窗（项目、任务）、保存结果未知与自动核实、修改结果未知、失去权限、对象已删除、项目被移入回收站提示、PRJ-05 清空截止日期缺陷；他人变更可见 ≤ 5 秒测量（AC21–AC23、AC27 第三项） | `src/app/pages/`（ProjectDialog、TaskDialog、新建类表单、详情抽屉）、`src/app/`（冲突弹窗、核实钩子）、`internal/projects/`（缺陷修复）、`scripts/perf/`、`e2e/`、技术设计第 10 节 | M5-02 | 第 5.3 节断言；AC21–AC23；`bun run perf` 三项达标；兼作 M5 阶段验收 | 已完成（跳过亲测；M5 验收 B44） |

- 一次只放行一个编号；每项完成更新本计划、API 与技术设计实现状态和交接证据，然后停下问亲测。

## 5. 关键实现细节与测试断言

服务层与 HTTP 测试先写、先运行看到因功能缺失而失败，再实现；时间相关用可替换时钟；并发相关同时跑 `go test -race`。

### 5.1 M5-01 推送服务端

- 产出接口：`realtime.Hub`（`New(db, clock, log)`、`ServeHTTP` 或 `Handler()`、`Run(ctx)`、`Close()`、`RevokeUser(userID int64, reason string)`、`RevokeOtherSessions(userID, keepSessionID int64, reason string)`）；业务包使用的 `realtime.Revoker` 接口。名称可调整，汇报中写明。
- 测试断言（用 `httptest.Server` + 真实 SQLite 临时库 + 带 Cookie 的流式客户端）：
  1. 未登录 `GET /api/events` → `401`（JSON 错误体）；已登录 → `200`、`Content-Type: text/event-stream`、首帧含 `retry: 3000`。
  2. 已连接客户端在另一个会话新建任务后 1 秒内收到 `event: change`，`id` 等于该变更的 `seq`，`data` 字段与 API EVT-01 一致（`entity == "task"`、`op == "create"`、`projectId` 正确、`at` 为 ISO 8601）。
  3. 广播顺序与 `seq` 严格一致；同一事务内的多条变更（如初始化）按序到达。
  4. **补发**：客户端收到 `seq` = 5 后断开，期间产生 3 条变更，带 `Last-Event-ID: 5` 重连 → 先收到 6、7、8，再收到之后的新事件，无重复无遗漏。
  5. **服务重启补发**：关闭推送中心与 HTTP 服务，期间直接写入变更日志，重启后带 `Last-Event-ID` 重连仍能补发（数据来自数据库，不依赖内存）。
  6. **resync**：手工删除变更日志中较早的行使最小序号为 100，带 `Last-Event-ID: 10` 连接 → 收到一次 `event: resync`，`id` 为当前最大序号。
  7. **session-revoked**：管理员停用成员 B → B 的连接收到 `event: session-revoked`、`data.reason == "disabled"` 后被关闭；重置密码 → `password_reset`；B 本人在另一会话改密 → 仅 B 的**其他**会话连接收到 `password_changed`，当前会话连接保持；以上调用都发生在事务提交之后（用假 `Revoker` 断言事务回滚时不调用）。
  8. **兜底**：时钟前进使会话过期后，下一次心跳时连接被关闭；直接删除会话行同样在下一次心跳关闭。
  9. **跨天**：时钟从 23:59 前进到次日 00:00 后一分钟内，所有连接收到 `day-changed`，`data.today` 为新日期。
  10. **背压**：一个不读取的慢客户端不会阻塞其他客户端接收（其他客户端 1 秒内收到事件），慢客户端连接被关闭。
  11. **关闭**：调用运行时关闭后 10 秒内退出，所有连接收到流结束。
  12. 心跳：时钟前进 15 秒发出 `: hb`。
- 手动：`go run . --headless` 后用浏览器登录拿到 Cookie，`curl.exe -N -H "Cookie: ph_sid=…" http://127.0.0.1:8080/api/events` 观察到 `retry` 与心跳；另一窗口新建任务看到 `change` 事件（汇报中不得贴出 Cookie 值）。

- 实际结果（2026-12-06）：
  - 服务端：新增 `internal/realtime` Hub：有连接时每 250 ms 轮询 `change_log`，`GET /api/events` 输出 `retry: 3000`、`change`（`id=seq`）、`resync`、`day-changed`、`session-revoked` 与 `: hb` 心跳；`Last-Event-ID` 补发与过旧 `resync` 以数据库为准，服务重启后可继续；每连接 256 条队列，满时断开慢客户端；关闭时先结束流再关 HTTP。
  - 会话失效：`members`/`auth` 增加小型 `Revoker` 接口；停用（`disabled`）、重置密码（`password_reset`）、本人改密（`password_changed`，保留当前会话）在事务提交后调用；心跳前校验会话存在、用户未停用且 `last_seen_at` 未超过 7 天，无效则静默关闭。
  - 跨天：Hub 每分钟按服务端时区计算今天，变化时广播 `day-changed`；连接数每分钟写日志（不含个人信息）。
  - 运行时：`Runtime` 创建并运行 Hub，注入 `app.Deps.Realtime` 与 auth/members 的 Revoker；关闭顺序为 Hub.Close → HTTP Shutdown → DB/日志。
  - 测试：`internal/realtime` 覆盖 12 条断言（401/头/retry、任务 change、事务内顺序、断线补发、重启补发、resync、三类 session-revoked、过期/删会话兜底、跨天、背压、关闭、心跳），另有 `members`/`auth` 假 Revoker 断言回滚不调用；`httptest.Server` + 真实 SQLite + Cookie 流式客户端。
  - 结果：`bun run test` Go 159 个顶层测试函数、Vitest 73；`go test ./internal/... . -count=1` 277 passed / 16 packages；`go test -race ./internal/realtime ./internal/app ./internal/members ./internal/auth ./internal/projects` 151 passed / 5 packages；`bun run e2e` 连续两次 Edge/Chrome 44 passed；typecheck、lint（0 errors）、format:check、check:encoding（417 文件）、build:check 通过。
  - 手动：`curl.exe -N` 观察到 `retry: 3000` 与任务创建 `change` 事件（`entity=task`、`op=create`、`projectId=1`、`actorId=1`、`at` 为 RFC3339）；汇报未输出 Cookie。心跳 15 秒未在手动窗口等待，由测试覆盖。
  - 未验证：浏览器 EventSource 行为、多标签页与断线 UI 属于 M5-02；SSE 不适合静态 JSON 契约样例，本项未新增 fixture；M5-03 冲突与异常未实现。

### 5.2 M5-02 前端同步

- 产出：`src/realtime/`（领导者选举与转发、`EventSource` 封装、失效映射与合并、连接状态上下文与 `useConnection()`）。
- 测试断言：
  1. Vitest：失效映射——给定每种事件，断言失效的查询键集合与 3.2 节表格（按实际代码查询键修订后）一致；200 ms 内 5 条事件只触发一次批量失效。
  2. Vitest：领导者选举与转发——用假的 `locks` 与 `BroadcastChannel` 验证只有一个连接、领导者释放后另一个接管、非领导者能收到事件。
  3. Vitest：连接状态——出错进入“已断开”、恢复进入“已连接”并触发全量失效；断开期间 `useConnection().canSave == false`。
  4. **AC20**（Playwright，两个浏览器上下文）：A、B 都打开项目页；A 新建任务 → B 在 5 秒内看到任务数与详情变化，不需要刷新；B 打开编辑弹窗输入一半时 A 修改另一项目，B 的输入不丢失。
  5. Playwright：同一上下文打开 8 个标签页，每个页面都能正常加载与保存（无请求挂起），服务端日志显示该浏览器只有 1 条事件连接。
  6. Playwright：停止服务端 → 页面出现“连接已断开，正在重连”通栏、保存按钮禁用；重启服务端 → 出现“已重新连接”并自动刷新数据。
  7. Playwright：管理员停用成员 B → B 的页面在 5 秒内（无需操作）弹出“登录已失效”，页面内容保留（AC04 即时部分）。
  8. Playwright：跨天（服务端可替换时钟或测试专用开关，仅测试构建可用）→ 总览与我的任务的日期相关内容刷新。若无法在不改生产代码的前提下注入时钟，改为 Go 测试覆盖并在汇报中说明。
- 视觉：画板 17 的断线 / 重连通栏、顶栏状态胶囊截图对照。
- 实际结果（2026-12-06）：
  - 同步层：`src/realtime/events.ts` 实现事件类型、连接 reducer、`canSave` 与失效映射；`createInvalidator` 按查询键去重并在 200 ms 后合并执行；`leader.ts` 用 `navigator.locks.request("ph-events")` 选主并经 `BroadcastChannel("ph-events")` 转发，缺少 API 时退回各自连接。
  - 连接与 UI：`RealtimeProvider.tsx` 持有单条 `EventSource("/api/events")`，处理 `change` / `resync` / `day-changed` / `session-revoked`、浏览器 `offline` / `online`、重连全量失效与 2 秒绿色通栏；`connection-context.ts` 提供 `useConnection()` 与 `useSaveDisabled()`；`ConnectionBanner`、AppShell 顶栏状态胶囊（已连接 / 正在重连 / 连接已断开）、`app-banner-slot` 三行网格布局；强制改密页不建立 SSE，避免首登改密被连接状态阻断。
  - 保存禁用：项目、任务、分组、成员、个人设置、改密、项目日志等保存/提交按钮统一读取 `useSaveDisabled()`；另有全局捕获阶段提交/保存按钮拦截，断开时阻止未接入按钮的写入；会话失效弹窗表单标记 `data-allow-offline`，断线时仍可重新登录。
  - 会话失效：`session-revoked` 直接派发 `SESSION_EXPIRED_EVENT`，领导者同时经 `BroadcastChannel` 转发；断线时用 `GET /api/bootstrap` 兜底判断；AC04 已按“无需操作即弹登录失效”更新，并保留未保存的显示名输入。
  - 测试：Vitest 5 文件 81 passed（失效映射、200 ms 合并、全量刷新、连接 reducer/canSave、领导者单连接/接管/转发）；Go 仍为 159 个顶层测试函数、`go test ./internal/... . -count=1` 277 passed / 16 packages（M5-02 未改 Go）；`bun run e2e` 连续两次 Edge/Chrome 46 passed；typecheck、lint（0 errors，1 条既有 Fast Refresh warning）、format:check、`check:encoding`（424 文件）、build:check 通过。
  - AC20：E2E 两上下文 A/B 均打开 M3 Loop Project；A 新建任务后 B 在 5 秒内看到；B 打开任务编辑输入一半时 A 再建任务，B 输入保持 “Half typed input”。同一上下文另开 8 个标签页，均正常加载并通过各自页面创建任务，无请求挂起。
  - 断线：E2E 用 `context.setOffline(true)` 触发离线，页面显示琥珀色通栏与“连接已断开”，任务弹窗“保存任务”为 disabled；恢复网络后显示绿色“已重新连接”，数据自动刷新。Vite 开发代理另用 `curl.exe -N http://localhost:5173/api/events` 验证 `retry: 3000` 与 `change` 事件直通，无缓冲问题。
  - 会话失效：管理员停用成员后，成员页 5 秒内无需操作弹出“登录已失效”，未保存的显示名保留；重新登录返回“账号已停用”。
  - 跨天：未在 Playwright 注入时钟；由 M5-01 的 Go Hub 时钟测试覆盖 `day-changed`。
  - 视觉：`docs/reviews/m5-02/` 下 connected / offline / reconnected / session-expired 四张 1440×900 截图；断线琥珀通栏、重连绿色通栏、顶栏红/绿状态与画板 17 一致。
  - 未验证：E2E 只验证 8 个标签页的加载与保存，没有读取服务端日志断言“该浏览器仅 1 条事件连接”；单连接语义由领导者单元测试覆盖。`mygo dev` 桌面窗口下的实际推送未人工确认，待用户亲测。M5-03 冲突与异常未实现。

### 5.3 M5-03 冲突与异常

- 产出：冲突弹窗组件、字段差异计算纯函数（`diffFields(snapshot, latest, fields)`）、新建核实钩子（如 `useIdempotentCreate`）、修改结果核实逻辑；PRJ-05 缺陷修复。
- 测试断言：
  1. Vitest：`diffFields` 对字符串、日期、数组（标签）、可空字段、负责人（按 id 比较、按名字显示）给出正确的“旧值 → 新值”；未变化的字段不列出。
  2. **AC21**（Playwright）：A、B 同时打开同一项目编辑弹窗；A 改截止日期并保存；B 改进度后保存 → B 看到冲突弹窗，标题含 A 的名字与时间，列出“截止日期：旧 → 新”；B 的输入保留；选“覆盖保存”后结果为 B 的进度且 A 的截止日期仍在；另起一轮选“放弃我的修改”后显示 A 的值。
  3. **AC22**（Playwright）：A 打开任务编辑弹窗；B 在列表勾选该任务完成；A 只改标题保存 → A 收到冲突弹窗，列出“状态：待办 → 已完成”；选“覆盖保存”后任务仍为已完成、标题为 A 的新标题（只提交改过的字段）。
  4. **AC23**（Playwright，用路由拦截让第一次新建请求在服务端处理后丢弃响应或断网）：新建项目 → 显示“保存结果未知，正在核实…”、输入保留 → 恢复网络后自动核实 → 提示“已保存”；数据库中只有一个该项目（同一 `requestId`）。任务、进展新建各一条同类用例（可为 Vitest 级别，汇报说明）。
  5. 修改结果未知：`PATCH` 超时后服务端实际已保存 → 前端核实为成功，不出现冲突弹窗；他人已改 → 进入冲突弹窗。
  6. 失去权限：B 正在编辑任务时被移出项目，保存 → “你没有权限执行此操作”，输入仍在。
  7. 对象已删除：B 正在编辑任务时 A 删除该任务，保存 → “该对象已被删除”，输入仍在。
  8. 项目被移入回收站：B 打开项目详情时 A 移入回收站 → B 的抽屉显示“该项目已被 A 的名字 移入回收站”，约 2 秒后关闭，列表中该项目消失。
  9. **PRJ-05 缺陷**（Go 测试先失败）：`PATCH` 带 `dueDate: null` → 截止日期被清空、风险变为“未排期”；`startDate: null` 同理；不带该字段 → 不变。TSK-02 的 `dueDate: null`、`description: null` 同样各一条断言。
  10. **他人变更可见 ≤ 5 秒**：按 3.5 节执行，端到端 10 次每次 ≤ 5 秒，推送层 p95 记录；`bun run perf` 三项全部达标。
- 视觉：画板 17 的冲突弹窗、核实态、回收站提示截图对照。
- **M5 闭环**（作为阶段验收证据）：两台浏览器走一遍“同时编辑 → 冲突 → 覆盖保存 → 断网新建 → 恢复核实 → 停用成员即时弹窗”，记录结果。
- 实际结果（2026-12-06）：
  - 冲突：新增 `src/app/conflict.ts`（`diffFields`、`classifyModification`）与 `src/app/ConflictDialog.tsx`；项目/任务编辑收到 `409 VERSION_CONFLICT` 后显示对方姓名、HH:mm、逐字段“旧值 → 新值”，保留表单；“覆盖保存”只用打开时快照与当前表单的差异字段 + `latest.version` 重提，“放弃我的修改”刷新并关闭。成员、分组、个人设置保持原通用冲突提示。
  - 保存结果未知：新增 `src/app/useIdempotentCreate.ts`，项目、任务、进展、分组、成员五处新建共用；`TIMEOUT` / `NETWORK_ERROR` 进入“保存结果未知，正在核实…”，锁定重复提交，连接为已连接时每 1.5 秒用同一 `requestId` 重试，成功后关闭并提示；输入保留。项目与任务编辑超时后重新获取对象，按 `classifyModification` 判定“已保存 / 冲突 / 可重试”。
  - 权限、删除与回收站：`403 FORBIDDEN` 显示“你没有权限执行此操作；当前输入已保留”；任务 `404` 显示“该对象已被删除”；项目被移入回收站时详情抽屉显示“该项目已被 X 移入回收站”（警示色），2 秒后自动关闭并刷新列表。
  - PRJ-05：`projects.PatchInput.StartDate/DueDate` 改为可区分“未提供”与显式 `null` 的 `OptionalString`，HTTP 路由同步；显式 null 清空并让风险变为 `unscheduled`，未提供字段保持不变。TSK-02 的 `description` / `dueDate` 已有 `OptionalString`，补测试确认显式 null 清空。
  - 测试：Vitest 新增 `conflict.test.ts` 5 条（字符串/日期/数组/可空/负责人/状态差异与修改判定），合计 **86 passed / 6 files**；Go 新增 3 条（项目服务与 HTTP 清空日期、任务清空可空字段），合计 **162 个顶层测试函数、280 passed / 16 packages**；`go test -race` **165 passed / 6 packages**；E2E 新增两条 M5-03 用例（含 AC21、AC22、AC23、未知修改、任务未知新建、权限/删除/回收站），连续两次 Edge/Chrome **50 passed**。
  - AC21：A/B 同时打开 M3 Loop Project 编辑；A 改截止日期保存，B 改进度保存 → 冲突弹窗列出“截止日期”及旧→新，B 的进度输入保留；“覆盖保存”后截止日期为 A 的值、进度为 B 的 55；另起一轮“放弃我的修改”后进度回到 A 的 12、截止日期保持 A 的值。
  - AC22：A 打开任务编辑，B 快捷标记完成，A 只改标题保存 → 冲突列出“状态：待办 → 已完成”；覆盖保存后任务保持已完成且标题为 A 的新值（只提交标题差异）。
  - AC23：项目新建首次请求经 `route.fetch()` 后丢弃响应 → “保存结果未知，正在核实…”且名称保留；解除拦截后自动用同一 `requestId` 重试，弹窗关闭，按名称查询只有 1 个项目。任务新建同流程各一条 E2E；进展/分组/成员共用同一钩子，未分别做 E2E。
  - 修改结果未知：E2E 对项目 PATCH 丢弃已处理响应 → 前端重新获取到 `version = baseVersion + 1` 且 `updatedBy` 为自己，判定成功并关闭，不出现冲突。
  - 性能（`bun run perf` 完整运行）：总览首屏 10 次最大 **291 ms**（≤2 s）；20 用户并发写 2,542 次，p95 **108 ms**、错误 0（≤1 s）；20 条 SSE 连接、1,834 次任务新建、36,597 个样本，推送 p95 **242 ms**、最大 264 ms（参考 ≤1 s）；两浏览器上下文 AC27 第三项 10 次全部 ≤ **547 ms**（≤5 s）；搜索参考最大 10 ms；`PERF PASS`。G06 自检用 2.1 秒人为延迟运行，10 次总览均 >2 s，`PERF FAIL` 且退出码 1。
  - 视觉：`docs/reviews/m5-03/` 下项目冲突弹窗、未知新建核实态、回收站提示三张 1440×900 截图；冲突弹窗含对方姓名/时间、差异行与两个处理按钮，核实态为琥珀提示并锁定提交，回收站提示为警示色。
  - 未验证：进展、分组、成员三处“保存结果未知”未分别做 E2E（共用同一钩子，项目/任务已覆盖）；项目/任务冲突再次冲突的重复流程未单独 E2E；成员/分组/个人设置仍为通用冲突提示（按计划范围）；`mygo dev` 桌面窗口与 M5 双浏览器人工闭环未由用户亲测；独立审查（A5）未执行。用户随后跳过亲测并验收 M5（B44），A5 作为遗留门禁记录。

## 6. 验证、风险与回退

| 验证 | 方法 | 预期 |
| --- | --- | --- |
| Go 测试 | `go test ./internal/... .`；`go test -race ./internal/realtime ./internal/app ./internal/members ./internal/auth ./internal/projects` | 第 5 节断言通过、无数据竞争 |
| 前端 | Vitest：失效映射、领导者选举、连接状态、`diffFields`、核实钩子 | 通过 |
| E2E | `bun run e2e`（Edge / Chrome）连续两次一致；M1–M4 既有用例无回归 | 通过 |
| 性能 | `bun run perf`（M5-03） | G06 三项全部达标 |
| 门禁 | `typecheck`、`lint`、`format:check`、`check:encoding`、`test`、`build:check` | 通过；警告如实记录 |
| 视觉 | 画板 17 相关区块截图对照 | 列出一致项与差异 |

风险与回退：

- **E2E 不稳定**：推送是异步的，用例一律等待页面上的可观察结果（带超时），不用固定休眠；连续两次结果一致才算通过。
- **浏览器连接数上限**：靠单连接领导者模式规避；若兜底模式被触发，在汇报中说明。
- **撤销通知时机**：必须在事务提交之后调用，否则回滚后用户仍被踢下线；用假实现测试锁定。
- **轮询开销**：仅有连接时轮询，每次按主键范围查询，开销可忽略；M5-03 规模测量中记录 CPU 与查询耗时。
- **开发代理**：Vite 开发服务器代理 `/api/events` 时须不缓冲流；如有问题在 M5-02 记录并调整代理配置（不影响正式运行，正式运行由 Go 直接提供）。
- **桌面窗口**：mygo 窗口与浏览器同为一个“浏览器”实例中的页面，领导者模式同样适用；M5-02 在 `mygo dev` 下做一次人工确认。
- 不新增依赖；不改 schema；不提交 Git。

## 7. 未决问题与审核

| 问题 | 当前事实 / 选项 | 影响 | 阻断 | 谁确认 |
| --- | --- | --- | --- | --- |
| M5 计划 | 已确认（2026-12-06 用户“确认 M5 计划 v0.1，第 7 节按建议”） | M5 全部 | 否（已关闭） | 用户 |
| 事件来源 | 已决（按建议）：推送中心轮询变更日志（3.1 节），不改动业务写入路径 | M5-01 实现方式 | 否（已关闭） | 2026-12-06 用户“确认 M5 计划 v0.1，第 7 节按建议” |
| PRJ-05 清空截止日期缺陷的归属 | 已决（按建议）：并入 M5-03，先写失败测试再修复，并核对 TSK-02 的可空字段 | 项目编辑正确性 | 否（已关闭） | 2026-12-06 用户“确认 M5 计划 v0.1，第 7 节按建议” |
| 冲突弹窗的适用范围 | 已决（按建议）：只用于项目编辑与任务编辑；成员、分组、个人设置保持通用冲突提示 | 范围 | 否（已关闭） | 2026-12-06 用户“确认 M5 计划 v0.1，第 7 节按建议” |
| 变更日志与请求标识的 7 天清理 | 已决（按建议）：随 M6 的每日任务实现；M5 不删除变更日志，`resync` 以实际最小序号判定 | 数据库体积 | 否（已关闭） | 2026-12-06 用户“确认 M5 计划 v0.1，第 7 节按建议” |
| 独立审查（A5） | 已决（按建议）：M5-03 完成后由规划 agent 按“产物 + 契约 + 证据”核对推送、撤销时机、冲突与核实逻辑；核对通过前不把 M5 记为验收 | 审查方式 | 否（2026-12-07 复验通过，已关闭） | 2026-12-06 用户“确认 M5 计划 v0.1，第 7 节按建议” |

## 8. 来源基线、执行方式与批准记录

| 资料 | 版本 / 核查日期 | 本次范围 | 已确认依据 |
| --- | --- | --- | --- |
| PRD | v1.0 + CR01–CR03 | F13、第 8 / 9 节相关行、AC04、AC20–AC23、AC27 | 用户确认 |
| API | v1.0（含 M1–M4 实现状态），2026-12-06 | EVT-01、2.1、全局约定 | 用户确认 |
| 技术设计 | 4.3–4.5、第 5 节、第 10 节 G06 | 推送、冲突、幂等、性能 | 用户确认 |
| 数据库 | v1.0 + `0001_init.sql` | 3.9 `change_log`、3.3 `sessions` | 用户确认 |
| DESIGN / 设计稿 | v1.0；画板 17 | 冲突、核实、断线、会话失效、回收站提示 | 用户确认；B3 严格按设计稿 |
| M4 | 已验收（B39） | 查询键、性能脚本、总览与看板 | PLAN-M4 |

| 批准标识 | 内容 | 依据 | 限制 | 影响 |
| --- | --- | --- | --- | --- |
| B40 | 确认 M5 计划 v0.1；第 7 节按建议（含 A5 独立审查由规划 agent 执行） | 2026-12-06 用户“确认 M5 计划 v0.1，第 7 节按建议” | 不等于 M5-01 放行 | M5 全部 |
| B41 | 放行 M5-01 | 2026-12-06 用户选择“放行 M5-01（推荐）”（原始消息“执行开发任务”，经确认后放行） | 仅 M5-01；M5-02 起仍需逐项放行 | M5-01 |
| B42 | M5-01 跳过亲测；放行 M5-02 | 2026-12-06 用户“跳过亲测，继续 M5-02” | 仅 M5-02；M5-03 起仍需逐项放行 | M5-01、M5-02 |
| B43 | M5-02 跳过亲测；放行 M5-03 | 2026-12-06 用户“跳过亲测，继续 M5-03” | 仅 M5-03；M5 验收与 M6 需另行确认 | M5-02、M5-03 |
| B44 | M5-03 跳过亲测；验收 M5 | 2026-12-06 用户“跳过亲测，验收 M5” | A5 独立审查未执行，作为遗留门禁；不包含 M6 放行 | M5 全部 |

- 执行方式：一次只执行一个编号；每项完成落盘、汇报、问亲测、等待。服务层与 HTTP 测试先写并看到失败；视觉按截图对照（沿用 M0-05 例外）；E2E 可在实现后补齐但须说明。

## 9. 恢复入口与账本

- 当前阶段：阶段 12；M4 已验收（B39）；M5 计划 v0.1 已确认（B40）；M5-01 已完成并跳过亲测；M5-02 已完成并跳过亲测（B43）；M5-03 已完成并跳过亲测；**M5 已验收（B44）**。
- 当前任务：无；M5 已验收。
- 待决事项：A5 已关闭。2026-12-06 补做未通过（R1 阻断、R2/R3 一般、R4–R6 提示）；R1–R3 由 M7-01 修复，2026-12-07 第二轮复验通过（报告 [A5-review.md](../reviews/m5-a5/A5-review.md)）；R4–R6 与非阻断残留在 M7-02 的遗留风险清单处理。

| 时间 | 任务与状态 | 文件 / 交接 | 实际验证 | 亲测 | 下一任务 |
| --- | --- | --- | --- | --- | --- |
| 2026-12-06 | M5 计划 v0.1 完成，待确认 | 本文件、`docs/开发提示词-M5.md`、路线图、CLAUDE.md | 文档自查；对照 PLAN-M4 第 10 节交接与实际代码（`store.RecordChangeAt` 调用点、三处会话删除、`runtime.go` 超时设置、`apiFetch` 错误码、各页面 `VERSION_CONFLICT` 处理、`change_log` 结构） | 不适用 | M5-01，未放行 |
| 2026-12-06 | 用户确认 M5 计划 v0.1，第 7 节按建议（含 A5 独立审查）；M5-01 未放行 | 本文件第 7、8、9 节；提示词、路线图、CLAUDE.md | 文档自查 | 不适用 | M5-01，待用户放行 |

| 2026-12-06 | M5-01 放行并完成：EVT-01 推送中心、补发/resync、session-revoked、day-changed、心跳兜底与关闭；状态“跳过亲测” | 第 5.1 实际结果；`internal/realtime/`；手动 curl 证据 | Go 159 个顶层测试函数、Vitest 73、Go 277 passed/16 packages、race 151/5、E2E 连续两次 44 passed；curl 收到 retry 与 task change | 跳过亲测（B42） | M5-02，已放行 |
| 2026-12-06 | M5-02 前端同步完成；用户跳过亲测并放行 M5-03 | 第 5.2 实际结果；`src/realtime/`、`src/app/AppShell.tsx`、保存按钮、`e2e/m1-auth.spec.ts`、`docs/reviews/m5-02/` | Vitest 81、Go 277/16、E2E 连续两次 46、encoding 424、build:check；AC20/8 标签页/断线/重连/即时会话失效通过；Vite 代理 SSE 直通 | 跳过亲测（B43） | M5-03，已放行 |
| 2026-12-06 | M5-03 冲突与异常完成；用户跳过亲测并验收 M5 | 第 5.3 实际结果；`src/app/conflict.ts`、`ConflictDialog`、`useIdempotentCreate`、项目/任务弹窗、`internal/projects/`、`e2e/m1-auth.spec.ts`、`scripts/perf/run.mjs`、`docs/reviews/m5-03/` | Vitest 86/6、Go 162 函数/280、race 165/6、E2E 连续两次 50、encoding 429、perf PASS（总览 max291ms、写 p95 108ms、推送 p95 242ms、可见 max547ms）、G06 自检退出码 1 | 跳过亲测（B44）；A5 未执行 | M5 已验收；M6 未放行 |
| 2026-12-07 | A5 复验通过（M7-01 修复 R1–R3） | `docs/reviews/m5-a5/A5-review.md`“复验结论”；M7-01 证据 | Vitest 91/6、E2E 两次 56、race 294/17；R1/R2/R3 关闭；3 项非阻断残余 | 不适用 | M7-02 未放行 |

## 10. 交给 M6 的产物（完成时更新）

- `realtime.Hub` 与 EVT-01；`Revoker` 接口与三处接入点；变更日志的实际保留现状（M6 每日任务补 7 天清理）。
- 前端同步层（领导者选举、失效映射、连接状态、`useConnection().canSave`、`useSaveDisabled()`、全局离线保存拦截）、`conflict.ts` / `ConflictDialog`、`useIdempotentCreate`、项目/任务差异字段覆盖保存；M6 的回收站恢复 / 彻底删除、备份等写操作直接复用。
- `project/restore`、`project/purge` 事件在 3.2 节失效映射中的处理（M6 产生这两类事件时核对）。
- `scripts/perf` 的推送测量；M5 契约样例、E2E 用例与 AC20–AC23、AC27 第三项证据。
