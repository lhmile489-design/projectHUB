# A5 独立审查：M5 实时同步与冲突（补做）

- 审查方式：规划 agent 按“产物 + 契约 + 证据”核对（PLAN-M5 第 7 节 B40 约定；PLAN-M6 第 7 节约定在 M7-01 前补做）。规划 agent 未参与 M5 编码。
- 审查日期：2026-12-06。审查对象为当前工作区代码（含 M6 改动），Git 无提交，无法按提交固定版本。
- 审查范围：PLAN-M5 第 3.1–3.3 节；API.md EVT-01、PRJ-05 / TSK-02 的 409；技术设计 4.3–4.5；`internal/realtime/hub.go`、`internal/app/routes_events.go`、`internal/app/app.go`、`internal/auth/profile.go`、`internal/members/members.go`、`internal/httpx/middleware.go`（`statusWriter`）、`internal/store/migrations/0001_init.sql`（`change_log`）、`src/realtime/*`、`src/app/conflict.ts`、`src/app/useIdempotentCreate.ts`、各新建入口的 `requestId`、`e2e/m1-auth.spec.ts` 的多标签用例。
- 审查约束：只报告问题，不修改源码；临时探测用例用完即删。

## 结论

**未通过：1 个阻断，2 个一般，3 个提示。** 阻断项须在 M7 全量回归前修复并复验。

## 问题

### R1 阻断：同一浏览器的第二个标签页卡在“正在重连”，保存全部被禁

- 现象（已实测）：临时 Playwright 探测（Chrome，同一浏览器上下文）。第一个标签页初始化后显示“已连接”；再打开第二个标签页进入 `/projects`，6 秒后第一个仍是“已连接”，第二个是“正在重连”；第二个标签页的“新建项目”按钮持续禁用（Playwright 等待 30 秒仍不可点击）。
- 根因：`src/realtime/RealtimeProvider.tsx` 中，跟随标签页只有在收到领导者广播的 `status` 消息时才会进入 `connected`；领导者只在自身 `onopen` / `onerror` 时广播一次状态。领导者早已连上之后才打开的标签页，没有任何途径拿到当前状态，于是一直停在初始的 `idle`，界面显示为 `connecting`，`canSave` 为假。
- 影响：
  - 用户在同一浏览器里打开第二个页面，例如在新标签页打开项目，就不能保存任何内容。顶栏一直显示“正在重连”，用户会以为服务出了问题。
  - `useIdempotentCreate` 只在 `connected` 时自动重发，所以“保存结果未知”的核实在跟随标签页里永远不会触发。
- 为何没测出：E2E 的 8 标签用例（`e2e/m1-auth.spec.ts`）只在各标签页里直接调用 `fetch`，没有检查顶栏状态和保存按钮；AC20–AC22 使用不同的浏览器上下文，每个上下文都是领导者。Vitest 只测了 `LeaderElection` 的消息转发，没有测跟随者的初始状态。
- 修复要求：
  - 跟随者加入时能拿到领导者的当前连接状态，例如跟随者广播一次“询问”，领导者回复当前状态。
  - 补 Vitest 用例：跟随者晚于领导者连接加入，也能进入 `connected`。
  - 补 E2E 用例：同一上下文打开第二个标签页，10 秒内显示“已连接”，可以保存；能看到另一用户的改动；断网后显示断开，恢复后显示重新连接。

### R2 一般：领导者交接期间可能漏事件

- 现象（代码核对）：领导者标签页关闭后，下一个标签页成为领导者，新建 `EventSource` 时没有 `Last-Event-ID`，服务端从当前最大序号开始推送。旧连接断开到新连接建立之间产生的变更不会补发。新领导者 `onopen` 时 `hadDisconnect` 为假，也不会全量刷新。
- 影响：空窗通常只有几十毫秒，但空窗内他人的改动不会显示，直到下一次相关变更或窗口重新聚焦。
- 修复建议：成为领导者并连接成功后，触发一次全量失效（与 `resync` 相同）。这样不需要改 EVT-01 契约。

### R3 一般（M6 范围，顺带发现）：`backup` 变更事件没有前端失效映射

- 现象（代码核对）：`internal/backup/backup.go` 写入 `backup/create` 变更日志，但 `src/realtime/events.ts` 的 `queryKeysForEvent` 没有 `backup` 分支。
- 影响：
  - 一名管理员立即备份后，另一名管理员打开着的备份页不会更新。
  - 凌晨 03:00 自动备份后，打开着的备份页也不会更新。
  - 页面要等窗口重新聚焦时才会重新获取数据。
- 修复建议：`backup` 映射到 `["backups"]`，并补对应的 Vitest 用例。

### R4 提示：建连补发期间持有推送中心锁写网络

- `catchUpLocked` 在持有 `h.mu` 的情况下逐条写网络，每条写入的超时为 5 秒。客户端建连时如果很慢，会在这段时间阻塞广播、撤销和心跳。
- 局域网 20 人规模下风险低，P0 不修，记为已知限制。若以后要修，可以先在锁内读出需要补发的行，再在锁外写出。

### R5 提示：修改结果核实的边界

- `classifyModification` 遇到“我的保存已成功、之后又被他人修改”时，判为冲突而不是成功。此时选覆盖保存，只会重新提交我改过的字段，结果可以接受。
- P0 不修，只记录。

### R6 提示：变更日志被清空后多一次全量刷新

- 7 天内没有任何写入时，每日清理会清空 `change_log`。之后 `MAX(seq)` 为 0，带旧 `Last-Event-ID` 重连的客户端会收到一次 `resync`，触发全量刷新。
- `seq` 是 `AUTOINCREMENT`，不会复用序号，不会造成数据错误。不修。

## 已核对通过

- **会话撤销时机**：停用（`members.go:422`）、重置密码（`members.go:480`）、本人改密（`profile.go:91`）都在事务返回之后调用；`app.go:52`、`app.go:60` 只在推送中心存在时注入，避免空指针。
- **先提交后广播**：
  - `change_log.seq` 为 `INTEGER PRIMARY KEY AUTOINCREMENT`。
  - SQLite 同一时刻只有一个写事务，序号顺序等于提交顺序。
  - 推送中心轮询的是已提交的行。
- **补发与 `resync`**：
  - 编号低于最小保留序号时发 `resync`；编号超前（数据库恢复后）时发 `resync`，即 M6-03 的修正。
  - 补发后用每个连接自己的游标去重，避免补发与实时广播重复。
- **背压与关闭**：
  - 发送队列满时关闭连接，客户端重连后补发。
  - 每次写出设 5 秒写超时；`statusWriter` 实现了 `Flush` 与 `Unwrap`。
  - 心跳时核对会话是否有效，服务关闭时先关闭所有推送连接。
- **幂等新建**：
  - 项目、任务、进展、分组、成员、初始化都用 `useRef` 保存 `requestId`，自动重发时复用同一个标识。
  - 服务端在同一事务内写入 `client_requests`。
- **冲突字段比较**：以打开弹窗时的快照对比 `latest`，逐字段比较。

## 实际运行

- `go test ./internal/realtime/... ./internal/members/... ./internal/auth/...`：45 项通过（3 个包）。
- `bunx vitest run src/realtime src/app`：3 个文件、27 项通过。
- 临时探测：`e2e/_tmp-a5.spec.ts` + `e2e/_tmp-a5.config.ts`，Chrome，端口 18190，临时数据目录 `test-results/a5-probe`。输出为 `A5-PROBE first=已连接 second=正在重连`，第二个标签页的“新建项目”按钮持续禁用。探测文件、构建产物与临时数据目录已删除。

## 处理

- R1、R2、R3 并入 M7 的首个任务修复并复验（见 [PLAN-M7.md](../../plans/PLAN-M7.md)）。复验通过后，本报告补“复验结论”，PLAN-M5 的 A5 状态再改为关闭。
- R4–R6 记入发布清单的已知限制，或只在本报告中记录，不修。

## 复验结论（2026-12-07，第二轮）

**结论：通过。** R1、R2、R3 均关闭；第一轮阻断项已修复。M7-02 仍由用户另行放行，本复验不判定。

- R1：通过。`sourceOpen` 与 `leaderStart(sourceOpen)` 让“5 秒回退已建连、随后接管”的标签页复用已打开的 `EventSource`，`onRole(true)` 直接调用 `handleLeaderReady()` 进入 connected；`sourceOpen` 在 open/error/offline/role-false/cleanup 路径一致。`bunx vitest run src/realtime/realtime.test.ts` 13 passed。
- R2：通过（有残余验证缺口）。`leaderOpenActions` 被 provider 实际使用；单测验证 refresh/broadcast 只消费一次；E2E 覆盖关闭旧领导者后的接管。缺口：仍无 provider 级集成测试，且 E2E 的接管后变更在显示 connected 之后创建，删除 provider 的 broadcast/refresh 分支现有 E2E 仍会绿。
- R3：通过。`backup` → `["backups"]`，单测、`BackupsPage` 查询键与两名管理员 E2E 一致。
- 新 E2E 步骤通过：第二个标签页确实打开新建项目、点击“新建任务”、填写 `#task-title`、保存并断言任务出现；保存按钮受连接状态约束。
- 服务端与契约未改：`find internal -newermt 2026-12-07` 为空；EVT-01 未变；`go.mod`/`go.sum` 未改。
- 回归：Vitest 6 文件 91 passed；全量 E2E 连续两次 Edge/Chrome 56 passed；race 294/17（主 agent 记录）。

### 非阻断残余

1. 跟随者回退后若遭遇 offline/online，非领导者不会自行重建连接，只能等领导者的状态广播；同浏览器双标签由领导者覆盖，跨浏览器本机断网场景仍可能停在断开。属于旧行为，记入已知限制。
2. 回退后接管且此前从未收到旧领导者状态时，`observedLeaderStatus` 为假，接管只发 status 而不广播 resync；触发条件很窄，可能漏交接窗口内变更。记入已知限制。
3. R2 的 provider 级测试缺口，留待 M7-02 回归补强或接受。
