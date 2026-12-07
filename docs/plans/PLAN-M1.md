# M1 实施计划：账号与会话

> 状态：计划 v0.2（2026-12-05：v0.1 由写代码 agent 编写；规划 agent 审查后按用户 2026-12-05 回复“按建议修复”修订 10 处，见第 9 节账本与批准 B15）。**M1-01–M1-04 已完成并跳过亲测（B17/B19/B20）；M1-05 已完成，用户跳过亲测并验收 M1（B22）；M2 详细计划待确认，未放行。**
> 对应 WORKFLOW 阶段 11（首个真实业务闭环）；能力 C02（技术设计第 9 节）。负责人：用户。
> 开发提示词：[开发提示词-M1.md](../开发提示词-M1.md)（规划 agent 2026-12-05 编写，M1-01 至 M1-05 各一节）。
> 前置：M0 已验收（M0-08 跳过亲测，V4 推迟到 M7-02，见 PLAN-M0 B14）。M1 详细计划须经用户确认，M1-01 须单独放行。
> 范围：[PRD.md](../PRD.md) v1.0 F01–F03、第 3 节、AC01–AC05；[API.md](../API.md) SYS-02/03、AUTH-01–04、USR-01–06；[数据库设计.md](../数据库设计.md) 3.1–3.4；[DESIGN.md](../../DESIGN.md) 与设计稿画板 01/02/03/13/16。
> 不包含：项目、任务、分组管理（F04 的完整页面属 M2；M1 只创建 3 个默认分组）、SSE 推送（M5）、备份（M6）、任何 P1。

## 1. 目标、范围与授权

- **目标**：完成“初始化 → 管理员建成员 → 成员登录并强制改密 → 停用后会话失效”的首个真实业务闭环，并建立可复用的会话中间件、权限基础与前端认证壳。
- **用户可观察结果**：全新部署访问任意地址进入初始化页；初始化后自动登录总览；管理员可建成员；成员首次登录必须改密；停用成员下一次操作要求重新登录；只有一名管理员时不能停用/降级自己。
- **不包含**：项目与任务业务（M2/M3）、SSE 的 `session-revoked` 推送（M5；M1 以删除会话 + 下一次请求 401 实现 AC04 的“下一次操作”）、完整备份（M6）。
- **本轮允许的操作**：只读核对；未获 M1-01 放行前不改业务代码、不新增依赖、不提交 Git。

## 2. 前置资料与现状

| 输入 | 版本 / 实际状态（2026-12-05） | 缺口 | 阻断 |
| --- | --- | --- | --- |
| M0 工程 | `internal/app` 共享 Runtime、`httpx` 中间件、`store` 迁移/事务/幂等、`domain` 日期校验、React 应用壳与 apiFetch | 无认证与会话 | 否 |
| PRD | v1.0 + CR01–CR03 | 无 | 否 |
| API | v1.0 SYS-02/03、AUTH-01–04、USR-01–06 | SYS-02/03、AUTH-01–04、USR-01–06 已实现（M1-01–M1-04） | 否 |
| 数据库 | 0001_init.sql 已含 workspace/users/sessions/groups | 无 M1 新表；若改 schema 必须新增迁移 | 否 |
| 设计 | DESIGN v1.0；画板 01/02/03/13/16 | 前端认证页尚未实现 | 否 |
| 环境 | Go 1.27.4；Bun 1.3.13；Playwright 1.65.2；Edge/Chrome | 无 | 否 |

## 3. 架构与共享契约

### 3.1 包与依赖方向

- `internal/auth`：初始化、密码哈希/校验、会话令牌与 Cookie、登录/退出/锁定、强制改密、个人显示名、bootstrap。依赖 `store`、`domain`、`httpx` 错误类型。
- `internal/members`：管理员成员列表、新建、编辑、停用/启用、重置密码、目录。依赖 `store`、`domain`。
- `internal/app`：注册 M1 路由，装配认证中间件；不写业务规则。
- `internal/httpx`：现有 Origin/安全头/错误/请求日志；会话中间件由 `auth` 提供，替换 `SessionPlaceholder` 的挂载位置。
- 前端：`src/auth/`（AuthProvider、路由守卫、登录态查询）、`src/app/pages/{Setup,Login,ChangePassword,Members,Profile}`、`src/api/` 类型与 fixture 校验。页面视觉严格按设计稿 01/02/03/13/16 与 DESIGN。

### 3.2 认证与会话规则

- 密码：`scrypt`，每账号随机 16 字节盐；存储格式 `scrypt$N$r$p$<base64 salt>$<base64 hash>`；比较使用 `subtle.ConstantTimeCompare`。M1-01 用本机基准测试确定参数，目标单次 **50–150 ms**；参数写入技术设计第 5/9 节。
- 会话：登录生成 32 字节随机令牌，Cookie `ph_sid`（HttpOnly、SameSite=Lax、Path=/；局域网 HTTP 不设 Secure）；数据库只存 SHA-256 十六进制。最后一次操作后 7 天失效；`last_seen_at` 最多每分钟更新一次；退出、停用、重置密码、改密（保留当前）时删除相应会话。
- 锁定：同一账号连续 5 次密码错误锁定 10 分钟；锁定期内正确密码也返回 `ACCOUNT_LOCKED`；错误提示统一为“用户名或密码错误”；不存在的用户名也执行一次等价哈希以避免明显时序差异。
- 初始化：管理员 `id=1`、`created_by=NULL`、`updated_by=1`（显式 id，满足自引用外键），再插 workspace（id=1）、3 个默认分组（公司项目/日常工作/其他项目，`sort_order` 1/2/3，`created_by=updated_by=1`）、管理员会话；全部在同一 `BEGIN IMMEDIATE` 事务。`requestId` 用 `store.WithIdempotencyAt`（时钟取注入的 `now`），初始化请求 `user_id=0`、`entity=workspace`。
- **初始化重放（B15 决定）**：同一 `requestId` 重发时返回 `200 {"user": Me, "replayed": true}`，**不签发会话、不下发 Cookie**；前端收到后跳转登录页并提示“初始化已完成，请登录”，用户名预填。理由：初始化接口无需登录，若重放签发会话，任何拿到 `requestId` 的人都能得到管理员会话。首次成功仍为 `201` 并自动登录。
- 中间件：公开路由 `GET /api/health`、`GET /api/bootstrap`、`POST /api/setup`、`POST /api/auth/login`；`POST /api/auth/logout` 无效会话也返回 204；`POST /api/me/password` 在强制改密状态可用；其余 `/api` 需要有效会话。
- **判断顺序（固定，测试覆盖每一种组合的优先级）**：Origin（403 `ORIGIN_REJECTED`，M0 已有）→ 数据不可用（503 `DATA_UNAVAILABLE`，M0 已有）→ 未初始化（除健康检查、bootstrap、setup 外 409 `NOT_INITIALIZED`；已初始化时 `POST /api/setup` 409 `ALREADY_INITIALIZED`）→ 会话（非公开路由无效则 401 `SESSION_INVALID`，`details.reason` 为 `missing` / `expired` / `revoked`）→ 强制改密（403 `PASSWORD_CHANGE_REQUIRED`，放行 AUTH-02、AUTH-03、SYS-02）→ 处理函数内的权限判断（403 `FORBIDDEN`）。在现有 `httpx.Chain` 中用认证中间件替换 `httpx.SessionPlaceholder` 的位置，不改动前面几层。
- 会话失效：M1 通过删除会话 + 下一次请求 401 `SESSION_INVALID` 实现 AC04；`session-revoked` SSE 事件留到 M5，届时补推送。
- **Cookie 属性**：`ph_sid=<令牌>; Path=/; HttpOnly; SameSite=Lax; Max-Age=604800`（7 天），不设 `Secure`（R17）。每次更新 `last_seen_at`（至多每分钟一次）时同时重发 Cookie 续期，保证“最后一次操作后 7 天失效”而不是“关浏览器即失效”。
- **Cookie 与会话的处置**：退出 → 删除当前会话并下发 `Max-Age=0` 清除 Cookie；本人改密 → 删除**其他**会话、**保留**当前会话与 Cookie；被管理员停用或重置密码 → 删除该成员全部会话（其浏览器中的 Cookie 在下一次请求时因查不到会话得到 401，由前端处理）。前端收到 401 弹“登录已失效”重新登录框，保留页面和未提交输入。
- **变更日志**：M1 的每个写操作都在同一事务里调用 `store.RecordChange`（技术设计 4.1）：初始化记 `workspace`（create）、`user`（create）与 3 条 `group`（create）；新建成员 `user`/create；编辑、停用、启用、重置密码、本人改显示名 `user`/update（带新版本号）；本人改密不记（不改变他人可见数据）。会话的增删与登录计数不记。为 M5 的推送与补发提供数据。
- **成员版本号**：`users.version` 只在他人可见或可编辑的字段变化时加 1：`display_name`、`role`、`disabled_at`。登录失败计数、锁定、`last_seen_at`、密码哈希与 `must_change_password` 的变化**不**加版本号，避免管理员编辑成员时出现无意义的冲突。
- **可替换的时钟**：`auth`、`members` 与认证中间件取当前时间一律通过注入的 `now func() time.Time`（生产用 `time.Now`），测试用固定或可前进的假时钟验证 10 分钟锁定、7 天过期与每分钟更新，不得在测试里真实等待。
- 所有错误使用 API.md 2.1 的错误码；`traceId`、`X-Trace-Id` 与日志沿用 M0。

### 3.3 路由

| 方法 | 路径 | 认证 | 说明 |
| --- | --- | --- | --- |
| GET | `/api/bootstrap` | 可选 | initialized/teamName/today/weekStart/weekEnd/user |
| POST | `/api/setup` | 无 | 仅未初始化；requestId 幂等 |
| POST | `/api/auth/login` | 无 | 登录；锁定/停用语义 |
| POST | `/api/auth/logout` | 可选 | 删除当前会话；无效也 204 |
| POST | `/api/me/password` | 已登录/强制改密 | 验证原密码；删除其他会话 |
| PATCH | `/api/me` | 已登录 | baseVersion + displayName |
| GET | `/api/users?q=` | 管理员 | 成员列表 |
| POST | `/api/users` | 管理员 | 新建成员；requestId |
| PATCH | `/api/users/{id}` | 管理员 | baseVersion + displayName/role |
| POST | `/api/users/{id}/disable` | 管理员 | 自停用/最后管理员规则 |
| POST | `/api/users/{id}/enable` | 管理员 | 幂等 |
| POST | `/api/users/{id}/reset-password` | 管理员 | mustChange=true；删除会话 |
| GET | `/api/directory` | 已登录 | 含停用成员 |

### 3.4 前端认证流

- `AuthProvider` 启动调用 `/api/bootstrap`；未初始化 → `/setup`；已初始化无 user → `/login`；`mustChangePassword` → `/change-password`；否则业务壳。
- 登录成功后回到登录前地址；强制改密成功后进入总览；停用/重置/会话过期时，任何 401 `SESSION_INVALID` 触发重新登录框，保留当前页面与未提交输入；换账号登录前确认丢弃未提交输入。
- 顶栏团队名来自 bootstrap（M1 显示真实团队名，不再固定 ProjectHub）；用户菜单加入“个人设置/退出”；状态胶囊继续显示健康检查。
- 页面：01 初始化、02 登录（默认/错误/锁定）、03 强制改密、13 成员管理、16 个人设置；按 DESIGN 令牌与画板实现，不写示例数据。
- **设置页标签**：设计稿 13 / 16 号画板的设置页有“成员管理 / 分组管理 / 数据备份 / 个人设置”四个标签。M1 只显示已实现的标签：管理员看到“成员管理”“个人设置”，成员只看到“个人设置”（PRD 第 8 节）；“分组管理”“数据备份”分别在 M2、M6 实现时加入，M1 不放占位或禁用标签。标签样式、顺序与位置照设计稿。非管理员直接访问成员管理地址时跳转到个人设置。
- `contract/fixtures/` 增加 M1 接口样例（bootstrap、setup、login、users、directory 等）；前端 `types.ts` 增加对应运行时校验器，缺校验器时 Vitest 失败。

## 4. 任务清单

| 编号 | 目标与需求 | 修改范围 | 依赖 | 执行角色 | 验证与完成条件 | 状态 |
| --- | --- | --- | --- | --- | --- | --- |
| M1-01 | 初始化、默认分组、管理员、bootstrap、会话基础设施与初始化页（F01、SYS-02/03、AC01/AC02） | `internal/auth/`、`internal/app/`、`internal/domain/`、`contract/fixtures/`、`src/auth/`、`src/app/pages/Setup*` | M0 验收；M1 计划确认 | 当前会话 agent（B16） | 空库/并发初始化、默认分组、自动登录、重复初始化、幂等重放、bootstrap 字段；Go + Vitest；初始化页截图 | 已完成（跳过亲测，B17） |
| M1-02 | 登录/退出、会话中间件、锁定、登录页与重新登录框（F02、AUTH-01/02、AC03） | `internal/auth/`、`internal/app/`、`src/auth/`、`src/app/pages/Login*`、`src/api/` | M1-01 | 写代码 agent | 5 次错误锁定、大小写用户名、停用正确密码、Cookie、过期/无效 401、重新登录保留输入；Go + Playwright | 已完成（跳过亲测，B19） |
| M1-03 | 强制改密、个人显示名、个人设置页（F02、AUTH-03/04） | `internal/auth/`、`src/app/pages/{ChangePassword,Profile}*`、`src/api/` | M1-02 | 写代码 agent | 首登强制改密、原密码校验、其他会话失效当前保留、显示名版本冲突；Go + Vitest | 已完成（跳过亲测，B20） |
| M1-04 | 成员管理、目录、管理员规则与成员页（F03、USR-01–06、AC04/AC05） | `internal/members/`、`internal/app/`、`src/app/pages/Members*`、`contract/fixtures/` | M1-03 | 写代码 agent | 新建/搜索/编辑/停用/启用/重置；最后管理员、自停用、会话删除；AC04/AC05；Go + Playwright | 已完成（跳过亲测，B21） |
| M1-05 | M1 闭环验收与交接（阶段 11） | `e2e/`、README、PLAN-M1、技术设计/API 实现状态 | M1-01–M1-04 | 写代码 agent + 用户亲测 | Playwright 跑通初始化→建成员→登录改密→停用→重新登录；AC01–AC05 证据；M1 验收记录 | 已完成（用户验收，B22） |

- 一次只放行一个编号；M1-01 未放行前不写业务代码。
- 每个任务完成即更新本计划、技术设计/API 实现状态和交接证据，然后停下问亲测。

## 5. 关键实现细节

### 5.1 M1-01

- 文件：`internal/auth/{password.go,setup.go,session.go,bootstrap.go}`、`internal/app/routes_auth.go`、`internal/domain` 的账号字段校验（若放 domain）、`contract/fixtures/{bootstrap,setup-*}.json`、前端 `src/auth/AuthProvider.tsx`、`src/app/pages/SetupPage.tsx`、路由与测试。
- 计划接口：`auth.HashPassword(password string) (string,error)`、`auth.VerifyPassword(encoded,password string) (bool,error)`、`auth.Setup(ctx, db, input, requestID) (User, error)`、`auth.CreateSession(ctx, tx, userID, userAgent) (token string,error)`、`auth.Bootstrap(ctx, db, token) (Bootstrap,error)`。
- 实际接口（2026-12-05，M1-01）：`auth.Service` 持有 `*sql.DB` 与可替换 `Now`；`Service.Setup(ctx, SetupInput, requestID, userAgent) (SetupResult, error)`（`SetupResult` 带 `User`、`Token`、`Replayed`，重放时 `Token` 为空）、`Service.Bootstrap(ctx, token) (Bootstrap, error)`、`Service.UserForToken(ctx, token) (User, error)`；`auth.CreateSession(ctx, tx, userID, userAgent, now)`；`auth.NewSessionToken`、`auth.HashToken`、`auth.SessionCookie`、`auth.ClearSessionCookie`、`auth.IsInitialized`。计划中的 `Setup`/`Bootstrap` 自由函数签名不足以同时表达“首次签发会话”和“重放不签发会话”，故改为 Service 方法并显式带 `userAgent`；差异已在本项汇报中说明。
- 初始化事务（顺序固定）：**先**查幂等键（`user_id=0`、`entity=workspace`）→ 命中则返回 `200` 已有管理员、`replayed: true`、不建会话 → 未命中再检查 workspace 是否已存在，存在则 `409 ALREADY_INITIALIZED` → 插管理员 id=1 → workspace → 3 默认分组 → 变更日志 → 会话 → 登记 requestId → 提交。两人同时初始化，后到者因 workspace 主键冲突或检查失败返回 `ALREADY_INITIALIZED`。
- 默认分组名称固定；不生成示例项目；管理员 `must_change_password=0`；成员默认 `1`。
- bootstrap：`initialized`、`teamName`、`today`、`weekStart`、`weekEnd`、`user`（Me/ null）；未登录不返回 401。
- 前端：初始化表单（团队名/用户名/显示名/密码/确认）、提交三态、错误字段、成功后自动进入总览；未初始化任何路由跳 `/setup`；已初始化访问 `/setup` 跳登录。
- 测试断言（先写、先失败；使用可替换时钟）：
  1. 空库 `POST /api/setup` → `201`，`user.role == "admin"`、`mustChangePassword == false`；`groups` 恰好 3 行，名称与 `sort_order` 为（公司项目,1）（日常工作,2）（其他项目,3）；`projects` 0 行；`change_log` 含 workspace/create、user/create 与 3 条 group/create。
  2. 响应 `Set-Cookie` 恰为 `ph_sid=<64 位十六进制>; Path=/; Max-Age=604800; HttpOnly; SameSite=Lax`，不含 `Secure`；`sessions.token_hash` 等于令牌的 SHA-256 十六进制，库里查不到令牌原文。
  3. 同一 `requestId` 重发 → `200`、`replayed == true`、无 `Set-Cookie`、管理员仍只有 1 个、`sessions` 行数不变。
  4. 不同 `requestId` 再次初始化 → `409 ALREADY_INITIALIZED`；两个 goroutine 同时初始化 → 恰好一个 `201`、一个 `409`。
  5. 初始化前 `GET /api/users` → `409 NOT_INITIALIZED`（不是 401）；`GET /api/bootstrap` → `initialized == false`、`user == null`；初始化后带 Cookie → `user` 为管理员；不带 Cookie → `user == null` 且状态 200。
  6. 密码规则：7 位或 65 位、与用户名相同（不区分大小写）→ `400 VALIDATION_FAILED` 且 `path == "password"`；用户名 `ab`、`a b`、33 位 → `path == "username"`；团队名 31 个字符 → `path == "teamName"`。
  7. `HashPassword` 输出符合 `scrypt$N$r$p$盐$哈希` 格式，同一密码两次哈希不同；`VerifyPassword` 对错误密码返回 false。基准测试记录选定参数下单次耗时（目标 50–150 ms），参数与实测写入技术设计第 5、9 节。
- **测试样例运行器扩展（本任务完成）**：M0 的运行器每个样例只发一次请求、用未建表的内存库，无法覆盖 M1 接口。扩展为：每个样例用 `t.TempDir()` 下的文件库并执行 `store.Migrate`；样例增加可选字段 `"given"`，取值 `"empty"`（缺省）、`"initialized"`（已初始化，管理员 admin / 密码见测试常量）、`"admin-session"`（已初始化且请求自动带管理员 Cookie）、`"member-session"`、`"member-must-change"`；`ignore` 支持数组元素路径（如 `items.0.createdAt`）与响应头 `Set-Cookie` 的令牌部分。M0 已有的 3 个样例保持通过。新增 `setup-201.json`、`setup-replay-200.json`、`setup-409.json`、`bootstrap-*.json`，前端为每个新响应类型补运行时校验函数。

- 实际结果（2026-12-05）：
  - 后端：`internal/auth/{password,setup,session,bootstrap,types,doc}.go` 与 `internal/app/routes_auth.go` 完成；`GET /api/bootstrap`、`POST /api/setup` 已接入；未匹配 `/api/*` 在未初始化时返回 409 `NOT_INITIALIZED`，初始化后仍为 404。
  - 事务与幂等：管理员 id=1 → workspace → 3 个默认分组 → 5 条变更日志 → 会话 → `client_requests`，全部在同一 `BEGIN IMMEDIATE` 事务；同一 `requestId` 重放返回 200、`replayed:true`、无 Cookie、无新会话；不同 `requestId` 返回 409；两个 goroutine 不同请求标识并发时恰好一个成功。
  - scrypt：N=32768、r=8、p=1、keyLen=32、salt=16；2026-12-05 本机 `go test ./internal/auth -run '^$' -bench '^BenchmarkHashPassword$' -benchtime=5x` 实测 73.2 ms/次（Intel Core Ultra 7 155H），在 50–150 ms 内。
  - 测试：新增 `internal/auth/auth_test.go`（7 个顶层测试）、`internal/app/routes_auth_test.go`（5 个顶层测试）并扩展 `internal/app/fixtures_test.go`（文件库 + 迁移、`given`、数组 ignore、Set-Cookie 令牌忽略、`$TEST_PASSWORD` 替换）；M0 3 个样例保持通过，新增 7 个 M1 样例。`bun run test` 全部通过（Go 55 个顶层测试函数；Vitest 17 项）；`go test -race ./internal/auth` 14 passed。
  - 前端：`AuthProvider`/`auth-context`、`AuthGate`、`AuthLayout`、`SetupPage`、`lib/id.ts`；`App` 路由与 `AppShell` 团队名接入；`types.ts` 增加 `Me`/`Bootstrap`/`SetupResponse` 与运行时校验；登录/改密页本项仅为跳转目标占位。
  - 视觉：在 1440×900、1280×800、1024×768 截图，与画板 01 并排核对；顶部品牌/标签、448px 卡片、字段两列、底部主按钮、错误态字段提示与焦点均符合。截图保存在 `docs/reviews/m1-01/`。
  - 浏览器闭环：全新数据目录 → 任意地址跳 `/setup` → 填写并提交 → 自动进入总览，顶栏显示填写的团队名 → 刷新仍登录 → 无有效 Cookie 访问 `/setup` 跳 `/login`；数据库核对 3 个默认分组、5 条变更日志、1 个会话。说明：已初始化且带有效 Cookie 访问 `/setup` 会经 `/login` 最终回到 `/`，不会停留在登录页；这与“已初始化访问初始化页跳登录目标”的实现意图一致，亲测时需按是否已登录区分预期。
  - E2E：`e2e/smoke.spec.ts` 因首次运行现在会进入初始化页，已改为校验真实健康检查、`/setup` 标题/字段/主按钮及 `/projects` 的守卫跳转；`bun run e2e` Edge/Chrome 2 passed。
  - 未验证：初始化重放的前端分支（真实浏览器未构造出“bootstrap 未初始化但服务端已初始化”的竞态）；登录/改密页完整交互属 M1-02/M1-03；`A5` 独立审查已执行（B18），结果见 M1-02。

### 5.2 M1-02

- 文件：`internal/auth/{login.go,middleware.go}`、`internal/app` 路由与中间件装配、`src/app/pages/LoginPage.tsx`、`src/auth/SessionExpiredDialog.tsx`、`src/api/client.ts` 的 401 事件、`contract/fixtures/login-*`。
- 登录：用户名 trim + lower；不存在/密码错统一 `LOGIN_FAILED`；锁定优先返回 `ACCOUNT_LOCKED` + `retryAfterSeconds`；停用仅在密码正确后 `ACCOUNT_DISABLED`；成功清零并建会话。
- 中间件：解析 `ph_sid`、SHA-256、联查 session+user、过期/停用/无效 → 401 `SESSION_INVALID`；`last_seen_at` 每分钟更新；强制改密只放行 AUTH-02/03、SYS-02；未初始化业务接口 409。
- 前端：登录页三态（默认/错误/锁定剩余时间）；登录后回跳；`apiFetch` 收到 401 发出事件，AuthProvider 显示重新登录框，保留表单；同账号重新登录后继续，换账号前确认丢弃。
- 测试断言（先写、先失败；使用可替换时钟）：
  1. 连续 4 次错误密码 → 每次 `401 LOGIN_FAILED`、`message == "用户名或密码错误"`；**第 5 次**错误 → `403 ACCOUNT_LOCKED`、`details.retryAfterSeconds == 600`。
  2. 锁定期内正确密码 → `403 ACCOUNT_LOCKED`，`retryAfterSeconds` 随时钟递减；时钟前进 10 分 01 秒后正确密码 → `200`，`failed_logins` 归零。
  3. 不存在的用户名 → `401 LOGIN_FAILED`，响应体与密码错误完全相同；`ZhangSan` 与 `zhangsan` 登录同一账号。
  4. 已停用账号：错误密码 → `401 LOGIN_FAILED`；正确密码 → `403 ACCOUNT_DISABLED`。
  5. 会话：时钟前进 6 天 23 小时后请求 → `200` 且续期（`Set-Cookie` 重发）；距上次活动 7 天零 1 分 → `401 SESSION_INVALID`、`reason == "expired"`；伪造令牌 → `reason == "revoked"` 或 `missing`（无 Cookie）；1 分钟内连续请求只更新一次 `last_seen_at`。
  6. 退出 → `204`，`Set-Cookie` 含 `Max-Age=0`，再用旧 Cookie 请求 → `401`；无效会话退出也 `204`。
  7. 判断顺序：未初始化 + 无 Cookie 访问业务接口 → `409`；已初始化 + 无 Cookie → `401`；需改密会话访问 `GET /api/users` → `403 PASSWORD_CHANGE_REQUIRED`，访问 bootstrap、`POST /api/me/password`、退出正常。
  8. 日志中不出现密码与令牌原文。
  9. 前端（Playwright）：登录页默认 / 错误 / 锁定三态与剩余时间；登录后回到原地址；在个人设置页输入显示名未提交时让会话失效，弹出重新登录框，同账号登录后输入仍在并可提交；换账号登录前出现丢弃确认。

- 实际结果（2026-12-05）：
  - 后端：`internal/auth/{login.go,middleware.go}`、`internal/auth/session.go` 扩展；`POST /api/auth/login`、`POST /api/auth/logout` 已接入；`auth.Service` 可在 `app.Deps.Auth` 注入固定时钟。
  - 登录：用户名 trim + lower；不存在用户名执行一次等价 scrypt；4 次错误为 `401 LOGIN_FAILED`，第 5 次直接 `403 ACCOUNT_LOCKED`、`retryAfterSeconds=600`；锁定期内正确密码仍锁定；10 分 01 秒后正确密码成功并清零；停用账号错误密码 `401 LOGIN_FAILED`、正确密码 `403 ACCOUNT_DISABLED`。
  - 会话：`LookupSession` 区分 `missing` / `expired` / `revoked`；`last_seen_at` 最多每分钟更新并重发 Cookie；6 天 23 小时仍有效，7 天零 1 分以上过期；伪造令牌/停用用户为 revoked；退出删除会话并下发 `Max-Age=0`，无效会话退出也 204。
  - 中间件：按 Origin → 数据不可用 → 未初始化 → 会话 → 强制改密 → 处理函数顺序；未初始化业务接口 409；已初始化无 Cookie 401；需改密会话访问 `/api/users` 403 `PASSWORD_CHANGE_REQUIRED`，bootstrap/退出正常，`/api/me/password` 不被中间件阻断（路由在 M1-03 实现，当前为 404）。
  - 前端：`LoginPage` 默认/错误/锁定三态与剩余分钟；登录成功回到 `from` 地址；顶栏用户菜单加入“个人设置/退出登录”；`apiFetch` 收到 401 `SESSION_INVALID` 派发 `app:session-expired`，`AuthProvider` 显示重新登录框；同账号重登保留当前页面，换账号前显示“切换账号”确认（取消默认焦点）。
  - 测试：新增 `internal/auth/login_test.go`、`internal/app/login_test.go`；`contract/fixtures/` 新增 login-200、login-failed-401、login-locked-403、login-disabled-403、session-invalid-401、logout-204；fixture 运行器增加 `admin-locked`、`admin-disabled`。`bun run test`：Go 71 个顶层测试函数、Vitest 24 项通过；`go test -race ./internal/auth ./internal/app` 71 passed。
  - E2E：`e2e/smoke.spec.ts` 改为每个浏览器独立数据目录/端口（18080/18081），Edge/Chrome 各跑“首次初始化页、登录回跳、换账号取消回归、登录错误/锁定”4 项，共 8 项；`bun run e2e` 8 passed。
  - 视觉：登录默认/错误/锁定与“登录已失效”框、“切换账号”确认框截图保存在 `docs/reviews/m1-02/`；与画板 02、17 对照，卡片宽度、字段、错误/锁定提示、遮罩与焦点一致。
  - 手工：退出后 `/projects` 跳登录，登录成功回到 `/projects`；会话删除后触发 401 显示重新登录框，同账号重登后对话框关闭且页面保留；换账号（测试账号 lisi）显示确认框，取消后返回重新登录框。
  - 未验证：换账号确认框的“仍然切换”成功路径已在手工验证中完成（第二账号 lisi，确认后 reload 为新账号），但自动化 E2E 仍未覆盖；真实页面未提交表单的保留由 M1-03/M1-05 验证。A5 复验已通过（阻断关闭），剩余 9 项非阻断风险见 A5 报告。
  - 过程说明：`internal/auth/login_test.go` 先写并记录编译失败（RED）后实现；`internal/app/login_test.go` 的 HTTP/中间件断言在路由接通后补齐，属部分测试先行偏差，需在亲测结论中一并确认。
  - A5 阻断修复（2026-12-05）：`SessionExpiredDialog` 的换账号确认前移到登录请求之前；输入不同用户名时只显示确认框，取消不发登录请求、不改 Cookie，并恢复原用户名；“仍然切换”才登录。新增 Playwright 回归用例，断言确认前登录请求数为 0、取消后刷新仍以原账号进入；Edge/Chrome 共 8 项通过。另手工用第二个账号验证“仍然切换”：确认后登录成功并 reload 为新账号，原页面被丢弃。

### 5.3 M1-03

- 文件：`internal/auth/{password.go,profile.go}`、`src/app/pages/{ChangePasswordPage,ProfilePage}.tsx`、`src/api/` 类型/fixtures。
- 强制改密：`mustChangePassword` 时业务接口 403 `PASSWORD_CHANGE_REQUIRED`；AUTH-03 验证原密码、新密码规则、不能与当前相同；更新哈希/版本/标志，删除其他会话保留当前；当前 Cookie 继续有效。
- 个人设置：显示名 `baseVersion` 冲突 409；改密后其他设备失效；页面显示成功/错误，不暴露密码。
- 测试断言（先写、先失败）：成员首登后业务接口 `403 PASSWORD_CHANGE_REQUIRED`；原密码错误 → `400 VALIDATION_FAILED`、`path == "currentPassword"`、`rule == "incorrect"`，且 `failed_logins` 不变；新密码与当前相同 → `400`（`path == "newPassword"`）；改密成功 → `204`、`mustChangePassword` 变 false、同账号另一会话下一次请求 `401`、当前会话 `200`、`users.version` 不变；`PATCH /api/me` 用过期 `baseVersion` → `409 VERSION_CONFLICT` 且 `details.latest.displayName` 为最新值；改显示名 → `version + 1` 且记一条 user/update 变更日志；日志无密码。

- 实际结果（2026-12-05）：
  - 后端：`internal/auth/profile.go` 新增 `ChangePassword`、`UpdateDisplayName`、`VersionConflictError`；`POST /api/me/password`、`PATCH /api/me` 已接入。
  - 改密：原密码错误返回 `400 VALIDATION_FAILED`、`path=currentPassword`、`rule=incorrect`，不增加 `failed_logins`；新密码与当前相同返回 `path=newPassword`、`rule=same_as_current`；与用户名相同返回 `rule=same_as_username`。成功 204、`must_change_password=0`、`users.version` 不变，删除其他会话、当前会话保留。
  - 显示名：`baseVersion` 匹配时 `version+1`、记录一条 `user/update` 变更日志并返回 Me；过期版本返回 409 `VERSION_CONFLICT`、`details.latest` 为最新用户；空/超长显示名返回 400。
  - 中间件：需改密会话访问业务接口 403 `PASSWORD_CHANGE_REQUIRED`，`POST /api/me/password` 放行；改密后同一会话继续可用，其他会话下一次请求 401。
  - 前端：`ChangePasswordPage`（画板 03）与 `ProfilePage`（画板 16，M1 仅显示“个人设置”标签）完成；强制改密成功进入总览；个人设置可改显示名（顶栏立即更新）和密码（其他会话失效提示）；`ChangePasswordRoute` 对非强制改密用户跳总览。
  - 测试：新增 `internal/auth/profile_test.go`（3 个顶层测试）、`internal/app/profile_test.go`（3 个顶层测试）与 4 个契约样例；`bun run test`：Go 77 个顶层测试函数、Vitest 28 项通过；`go test ./internal/... . -count=1` 122 passed / 8 packages；`go test -race ./internal/auth ./internal/app` 81 passed。
  - 视觉：`docs/reviews/m1-03/change-password-1440.png`、`profile-1440.png`；与画板 03、16 对照，卡片、字段、提示、按钮位置一致。
  - 手工：设置显示名后顶栏立即更新；设置页改密成功提示其他设备会话失效；设置 must_change=1 后访问 `/settings` 跳强制改密页；错误原密码显示字段错误；正确改密后进入总览；设置页改密成功后仍停留设置页。
  - 未验证：真实成员首次登录强制改密与管理员重置密码后的流程需要 M1-04/M1-05；个人设置页输入保留/会话失效组合属 M1-05；仅做 1440 视觉截图，未做 1280/1024 截图。
  - 过程说明：`internal/auth/profile_test.go` 先写并记录编译失败（RED）后实现；`internal/app/profile_test.go` 的 HTTP 断言在路由接通后补齐，属部分测试先行偏差，需在亲测结论中一并确认。

### 5.4 M1-04

- 文件：`internal/members/{members.go,handlers.go}`、`src/app/pages/MembersPage.tsx`、`contract/fixtures/users-*`。
- 列表/搜索按创建时间升序；新建 `requestId` 幂等、`mustChangePassword=1`、用户名不区分大小写唯一；编辑 baseVersion + role/displayName；最后管理员/自停用规则；停用/重置删除全部会话；目录含停用成员。
- 前端：表格、搜索、创建/编辑弹窗、停用确认、重置密码、角色/状态徽标；无权限隐藏并保留后端校验；成功/错误反馈按 DESIGN。
- 测试断言（先写、先失败）：非管理员调用 USR-01–05 → `403 FORBIDDEN`；新建成员 `ZhangSan` 后再建 `zhangsan` → `409 NAME_TAKEN`、`details.field == "username"`；同 `requestId` 重发返回同一成员且只建一行；新成员 `mustChangePassword == true`；唯一管理员停用自己 → `409 RULE_VIOLATION`、`rule == "self_disable"`；唯一管理员把自己降为成员 → `rule == "last_admin"`（AC05）；两名管理员同时互相降级 → 恰好一个成功、另一个 `last_admin`；停用成员 → 其全部会话删除、其下一次请求 `401`（AC04）、重复停用 `200` 幂等；重置密码 → `204`、对方会话全部删除、`mustChangePassword == true`；编辑、停用、启用、重置各记一条 user/update 变更日志且版本号规则符合第 3.2 节；`GET /api/directory` 对成员可用且含已停用者（`disabled == true`）；搜索 `q` 匹配显示名与用户名、不区分大小写。

- 实际结果（2026-12-05）：
  - 后端：新增 `internal/members/members.go` 与 `internal/app/routes_members.go`；`GET /api/users`、`POST /api/users`、`PATCH /api/users/{id}`、停用/启用、重置密码、`GET /api/directory` 已接入；`members` 服务依赖 `store`、`domain`、`auth`（复用密码哈希与 UUID 校验）。
  - 成员规则：用户名 trim + lower 唯一（`NAME_TAKEN`、`field=username`）；新建 `requestId` 幂等、`must_change_password=1`；编辑用 `baseVersion`，版本冲突返回 409 `details.latest`；停用/启用、重置密码、目录均按 API；最后管理员降级/停用返回 `RULE_VIOLATION`，自停用返回 `self_disable`；停用与重置删除该成员全部会话；目录含已停用成员。
  - 变更日志：新建、编辑、停用、启用、重置各记 `user` 变更日志；密码/停用标志变化不增加 `users.version`，停用/启用/编辑按规则加 1。
  - 前端：`SettingsLayout` 管理员显示“成员管理/个人设置”，成员只显示“个人设置”；`MembersPage` 表格、搜索、新建/编辑/停用确认/重置密码弹窗；非管理员直接访问 `/settings/members` 跳 `/settings`；当前管理员不能停用自己。
  - 测试：新增 `internal/members/members_test.go`（6 个顶层测试）、`internal/app/members_test.go`（3 个顶层测试）与 8 个契约样例；`bun run test`：Go 86 个顶层测试函数、Vitest 36 项通过；`go test ./internal/... . -count=1` 139 passed / 9 packages；`go test -race ./internal/auth ./internal/app ./internal/members` 98 passed；`bun run e2e` Edge/Chrome 10 passed（新增“管理员创建并停用成员”用例）。
  - 视觉：`docs/reviews/m1-04/members-1440.png`、`member-create-1440.png`、`member-disable-1440.png`；与画板 13 对照，表格列、搜索、角色/状态徽标、操作按钮与弹窗基本一致。
  - 手工：管理员创建 lisi、停用 lisi，表格显示“已停用/启用账号”；当前管理员停用按钮禁用；目录接口返回启用/停用成员。
  - 未验证：编辑成员、重置密码、启用账号的浏览器人工操作未逐项点击（Go/HTTP 测试覆盖）；非管理员真实浏览器跳转仅代码与后端 403 覆盖；未做 1280/1024 截图。
  - 过程说明：`internal/members/members_test.go` 先写并记录编译失败（RED）后实现；`internal/app/members_test.go` 的 HTTP 断言在路由接通后补齐，属部分测试先行偏差，需在亲测结论中一并确认。

### 5.5 M1-05

- `e2e/m1-auth.spec.ts`：全新临时数据目录 → 初始化 → 自动登录/默认分组 → 管理员建成员 → 成员登录 → 强制改密 → 管理员停用 → 成员下一次操作重新登录 → 无法再登录；另测 AC05。
- 使用独立 `DATA_DIR`/端口，不接触真实数据；更新 README 运行/验证命令、技术设计/API 实现状态、PLAN-M1 证据；M1 完成不等于 M2 放行。

- 实际结果（2026-12-05）：
  - `e2e/m1-auth.spec.ts` 为每个浏览器项目自建独立 Go 服务（Edge 18100、Chrome 18101）和 `test-results/m1-auth-<project>/` 数据目录；构建 release 二进制后启动，测试结束清理。未接触真实 `data/` 或 `%AppData%` 数据。
  - AC01：全新部署访问任意地址跳 `/setup`；提交后自动登录总览；SQLite 校验 3 个默认分组为（公司项目、日常工作、其他项目），`projects` 为 0。
  - AC02：已初始化无 Cookie 访问 `/setup` 跳 `/login`；不同 `requestId` 再次初始化返回 409 `ALREADY_INITIALIZED`。
  - AC03：连续 4 次错误密码 401，第 5 次 403 `ACCOUNT_LOCKED` 并显示锁定；刷新后正确密码仍被锁定。
  - AC04：管理员创建 member1 → 成员登录被强制改密 → 改密进入总览 → 管理员停用 → 成员在个人设置保存显示名收到 401，页面保留输入并弹出“登录已失效” → 用正确新密码重登返回 `ACCOUNT_DISABLED`，无法进入。
  - AC05：唯一管理员停用按钮禁用；直接 PATCH 降级返回 409 `last_admin`，直接停用返回 409 `self_disable`。
  - 稳定性：连续两次 `bun run e2e` 均为 Edge/Chrome 20 passed（5 个 M1-05 AC 用例 + 5 个既有用例，每浏览器）。
  - 全量门禁：`bun run typecheck`、`bun run lint`（0 errors，1 个既有 shadcn warning）、`bun run format:check`、`bun run check:encoding`（313 文件）、`bun run test`（Go 86 个顶层测试函数 + Vitest 36）、`go test ./internal/... . -count=1` 139 passed、race 98 passed、`bun run build:check` 通过。
  - 证据记录：本文件第 10 节、`README.md`、`docs/API.md`、`docs/技术设计.md`；M1-05 的 AC 对照见 `docs/reviews/m1-05/README.md`。

## 6. 验证、风险与回退

| 验证 | 方法 | 预期 |
| --- | --- | --- |
| Go 测试 | `go test ./internal/... .`，真实 SQLite 临时库 | 全部通过；新增 M1 规则测试 |
| 前端 | Vitest：apiFetch、auth 类型/fixtures、AuthProvider | 全部通过 |
| E2E | Playwright Edge/Chrome；M1 闭环 | AC01–AC05 通过 |
| 门禁 | `typecheck`、`lint`、`format:check`、`check:encoding`、`test`、`build:check` | 通过；warning 如实记录 |
| 手工 | 初始化、登录、锁定、强制改密、成员停用/重置、会话失效 | 记录实际结果与截图 |

风险与回退：
- scrypt 参数导致登录慢：M1-01 基准测试后调整 N/r/p，目标 50–150 ms；不得为速度牺牲安全。
- 初始化并发/幂等：唯一 workspace + 事务 + client_requests；冲突返回 ALREADY_INITIALIZED；测试真并发。
- 会话失效语义：M1 无 SSE，停用/重置后下一次请求 401；M5 补 `session-revoked`，计划中如实标注。
- 前端重登录保留输入：AuthProvider 与表单状态分离；换账号前确认；E2E 覆盖。
- Cookie 在 HTTP 局域网不设 Secure（已接受风险 R17）；不引入 HTTPS 依赖。
- 若数据库 schema 需要改动，必须新增迁移并同步数据库设计，不修改 0001。

## 7. 未决问题与审核

| 问题 | 当前事实 / 选项 | 影响 | 阻断 | 谁确认 |
| --- | --- | --- | --- | --- |
| M1 详细计划 | 本文件 v0.2，用户已确认（B16） | M1 全部 | 否（已关闭） | 用户 |
| M1-01 放行 | 已放行（B16）；实现完成，待用户亲测 | 首项 | 否（待亲测） | 用户 |
| scrypt 参数 | 已定：N=32768/r=8/p=1，实测 73.2 ms/次，在 50–150 ms 内 | 登录性能/安全 | 否（已实现） | 用户验收 |
| 初始化重放 | 已决（B15）：重放返回用户、不签发会话、前端转登录页；API.md SYS-03 已同步 | M1-01 | 否（已关闭） | 用户 2026-12-05 回复“按建议修复” |
| 独立审查 | A5 首轮发现 1 个阻断问题（换账号确认时序）；已修复并新增回归 E2E，A5 复验确认阻断关闭；另有 9 项非阻断风险/缺口；M1-02 可进入用户亲测，亲测前不标为已验收，不建议放行 M1-03。完整报告：[A5-review.md](../reviews/m1-02/A5-review.md) | 审查方式 | 否（阻断已关闭） | 用户/规划 agent |
| 会话失效即时推送 | M1 删除会话 + 下一次 401；M5 加 SSE `session-revoked` | AC04 表现 | 否 | 用户 |
| V4 部署实测 | M0-08 推迟 M7-02（B14） | 发布 | 否（已接受） | 用户 |

## 8. 来源基线、执行方式与批准记录

| 资料 | 版本 / 核查日期 | 本次范围 | 已确认依据 |
| --- | --- | --- | --- |
| PRD | v1.0 + CR01–CR03，2026-12-04 | F01–F03、第 3 节、AC01–AC05 | 用户确认 |
| API | v1.0，2026-12-04 | SYS-02/03、AUTH-01–04、USR-01–06 | 用户确认 |
| 数据库 | v1.0 + 0001_init.sql，2026-12-05 | workspace/users/sessions/groups | 用户确认 |
| DESIGN | v1.0，2026-12-04 | 画板 01/02/03/13/16、令牌与布局 | 用户确认 |
| M0 计划 | v0.2，M0 已验收；V4 推迟 M7-02 | 共享 Runtime/httpx/store/domain/前端壳 | B14 |

| 批准标识 | 内容 | 依据 | 限制 | 影响 |
| --- | --- | --- | --- | --- |
| B14 | M0 验收；V4 推迟 M7-02；进入 M1 规划 | 2026-12-05 用户“跳过亲测，继续 M1” | 仅进入规划；M1-01 未放行 | M1 |
| B15 | 接受规划 agent 对 v0.1 的 10 条审查意见；初始化重放改为“返回用户、不签发会话、转登录页” | 用户 2026-12-05 回复“按建议修复”（2026-12-05） | 不等于 M1 计划确认，也不等于 M1-01 放行 | M1-01–M1-04 |
| B16 | 确认 M1 计划 v0.2；放行 M1-01 | 2026-12-05 用户选择“确认计划，放行 M1-01” | 仅 M1-01；M1-02 起仍需逐项放行；A5 独立审查未授权 | M1-01 |
| B17 | M1-01 跳过亲测并接受测试后置的过程偏差；放行 M1-02 | 2026-12-05 用户“跳过亲测，接受偏差，继续 M1-02” | 仅 M1-02；M1-03 起仍需逐项放行 | M1-01、M1-02 |
| B18 | 同意 A5：M1-02 完成后由规划 agent 独立核对会话与安全实现及证据 | 2026-12-05 用户选择“同意 A5 独立审查（推荐）” | 只报告问题，不修复、不放行 M1-03；核对通过前 M1-02 不标为已验收 | M1-02 |
| A5 | 独立审查 M1-02 会话与安全实现及证据 | 2026-12-05 task-reviewer 审查（用户指示“先做 A5 独立审查”） | 只报告问题；发现 1 个阻断问题与 9 项非阻断风险；未修改代码、未放行 M1-03 | M1-02 |
| B19 | M1-02 跳过亲测；放行 M1-03 | 2026-12-05 用户“跳过亲测，继续 M1-03” | 仅 M1-03；M1-04 起仍需逐项放行；A5 剩余 9 项非阻断风险未处理 | M1-02、M1-03 |
| B20 | M1-03 跳过亲测；放行 M1-04 | 2026-12-05 用户“跳过亲测，继续 M1-04” | 仅 M1-04；M1-05 仍需单独放行；A5 剩余 9 项非阻断风险未处理 | M1-03、M1-04 |
| B21 | M1-04 跳过亲测；放行 M1-05 | 2026-12-05 用户“跳过亲测，继续 M1-05” | 仅 M1-05；M1 整体验收仍需用户确认；A5 剩余 9 项非阻断风险未处理 | M1-04、M1-05 |
| B22 | M1-05 跳过亲测；验收 M1；继续 M2 | 2026-12-05 用户“跳过亲测，验收 M1，继续 M2” | M1 验收通过；M2 详细计划仍需建立/确认后才能放行首项；A5 剩余 9 项非阻断风险未处理 | M1、M2 |

- 执行方式：一次只执行一个编号；每项完成落盘、汇报、问亲测、等待。TDD：M1-01–M1-04 行为代码测试先行；视觉部分按 DESIGN 截图对照（沿用 M0-05 已批准的视觉例外）；M1-05 E2E 为闭环验收。

## 9. 恢复入口与账本

- 当前阶段：阶段 11 完成，M1 已由用户验收（B22）；M2 详细计划待建立/确认，未放行。
- 当前任务：M2 规划与计划确认；不得开始 M2 实施。
- 改动文件（累计到 M1-04）：`internal/auth/{password,setup,session,bootstrap,login,middleware,profile,types,doc}.go`、`internal/members/members.go`、`internal/app/{app.go,routes_auth.go,routes_members.go,fixtures_test.go,routes_auth_test.go,login_test.go,profile_test.go,members_test.go}`、`internal/store/{changelog.go,idempotency.go}`、`contract/fixtures/`、`src/auth/`、`src/app/pages/{SetupPage,LoginPage,ChangePasswordPage,ProfilePage,SettingsLayout,MembersPage}.tsx`、`src/app/{App,AppShell}.tsx`、`src/api/{client.ts,client.test.ts,types.ts,fixtures.test.ts}`、`src/lib/id.ts`、`src/styles/index.css`、`e2e/{playwright.config.ts,smoke.spec.ts,m1-auth.spec.ts,node-shims.d.ts}`、`scripts/prepare-e2e.mjs`、`docs/reviews/m1-01/`、`docs/reviews/m1-02/`、`docs/reviews/m1-03/`、`docs/reviews/m1-04/`、`docs/reviews/m1-05/`、README、API、技术设计、本计划。
- 需要用户批准：M2 详细计划与首项放行；A5 剩余非阻断风险仍由用户决定后续处理。

| 时间 | 任务与状态 | 文件/交接 | 实际验证 | 亲测 | 下一任务 |
| --- | --- | --- | --- | --- | --- |
| 2026-12-05 | M1 计划 v0.1 完成，待审核 | 本文件、路线图、CLAUDE、README | 文档自查 | 不适用 | M1-01，未放行 |
| 2026-12-05 | 规划 agent 审查 v0.1 并按 B15 修订为 v0.2：初始化重放与事务顺序、变更日志、测试样例运行器扩展、可替换时钟、中间件判断顺序、成员版本号规则、Cookie 有效期与处置、设置页标签、测试断言具体化、独立审查建议 | 本文件、API.md SYS-03、技术设计第 5 节、数据库设计 3.2 | 文档自查；对照 M0 实际代码（`app.go` 中间件链、`fixtures_test.go`、`0001_init.sql`） | 不适用 | M1-01，未放行（待 B16） |
| 2026-12-05 | M1-01 完成：初始化事务/默认分组/管理员/bootstrap/会话基础设施/初始化页；状态“待用户回复（待亲测）” | 见第 9 节改动文件；接口与交接见第 5.1、10 节 | `bun run typecheck`、`bun run lint`（0 errors，1 个既有 shadcn warning）、`bun run format:check`、`bun run check:encoding`、`bun run test`（Go 55 个顶层测试函数 + Vitest 17）、`bun run build:check`；`bun run e2e` Edge/Chrome 2 passed；scrypt 73.2 ms/次；浏览器闭环与 1440/1280/1024 截图 | 待用户回复 | M1-02，未放行 |
| 2026-12-05 | M1-01 用户跳过亲测并接受 TDD 过程偏差；M1-02 放行 | 本计划 B17 | 用户原话“跳过亲测，接受偏差，继续 M1-02” | 跳过亲测 | M1-02，进行中 |
| 2026-12-05 | M1-02 完成：登录/退出、会话中间件、锁定、登录页与重新登录框；状态“待用户回复（待亲测；A5 待执行）” | 见第 5.2 实际结果与第 10 节；截图在 `docs/reviews/m1-02/` | `bun run typecheck`、`bun run lint`（0 errors，1 个既有 shadcn warning）、`bun run format:check`、`bun run check:encoding`、`bun run test`（Go 71 个顶层测试函数 + Vitest 24）、`go test -race ./internal/auth ./internal/app` 71 passed、`bun run build:check`、`bun run e2e` Edge/Chrome 4 passed；scrypt 64.7–73.2 ms/次；登录/锁定/会话失效/切换账号截图 | 待用户回复；A5 待执行 | M1-03，未放行 |
| 2026-12-05 | A5 独立审查完成：1 个阻断问题（换账号确认时序）+ 9 项非阻断风险；M1-02 暂不验收 | A5 报告（task-reviewer）；本计划第 8 节 | 独立重跑 `go test ./internal/... .` 112 passed、`bun run test` 24、race 71、typecheck、lint、format、encoding、build、e2e 4 passed；未修改源码 | 不适用 | M1-02 修复阻断问题后复验；M1-03 未放行 |
| 2026-12-05 | A5 阻断修复：换账号确认前移到登录请求之前；取消不发请求/不改 Cookie；新增回归 E2E；等待 A5 复验 | `src/auth/SessionExpiredDialog.tsx`、`e2e/smoke.spec.ts` | typecheck/lint/format/encoding/test/build 通过；`bun run e2e` Edge/Chrome 8 passed；未修改非阻断项 | 不适用 | A5 复验；M1-03 未放行 |
| 2026-12-05 | A5 复验通过：阻断关闭；M1-02 可进入用户亲测 | A5 复验报告；`src/auth/SessionExpiredDialog.tsx`、`e2e/smoke.spec.ts` | 独立复验连续两次 `bun run e2e` 8 passed；Go 112 passed/8 packages、Vitest 24、race 71、typecheck/lint/format/encoding/build 通过；确认取消路径不发送登录请求、不改 Cookie，确认后才登录 | 待用户亲测 | M1-02 亲测；M1-03 未放行 |
| 2026-12-05 | M1-02 用户跳过亲测；M1-03 放行 | 本计划 B19 | 用户原话“跳过亲测，继续 M1-03” | 跳过亲测 | M1-03，进行中 |
| 2026-12-05 | M1-03 完成：强制改密、显示名、个人设置页；状态“待用户回复（待亲测）” | 见第 5.3 实际结果与第 10 节；截图 `docs/reviews/m1-03/` | `bun run typecheck`、`bun run lint`（0 errors，1 个既有 shadcn warning）、`bun run format:check`、`bun run check:encoding`、`bun run test`（Go 77 个顶层测试函数 + Vitest 28）、`go test ./internal/... . -count=1` 122 passed、race 81 passed、`bun run build:check`、`bun run e2e` 8 passed；手工强制改密/显示名/改密验证 | 待用户回复 | M1-04，未放行 |
| 2026-12-05 | M1-03 用户跳过亲测；M1-04 放行 | 本计划 B20 | 用户原话“跳过亲测，继续 M1-04” | 跳过亲测 | M1-04，进行中 |
| 2026-12-05 | M1-04 完成：成员管理、目录、管理员规则与成员页；状态“待用户回复（待亲测）” | 见第 5.4 实际结果与第 10 节；截图 `docs/reviews/m1-04/` | `bun run typecheck`、`bun run lint`（0 errors，1 个既有 shadcn warning）、`bun run format:check`、`bun run check:encoding`、`bun run test`（Go 86 个顶层测试函数 + Vitest 36）、`go test ./internal/... . -count=1` 139 passed、race 98 passed、`bun run build:check`、`bun run e2e` 10 passed；手工创建/停用成员 | 待用户回复 | M1-05，未放行 |
| 2026-12-05 | M1-04 用户跳过亲测；M1-05 放行 | 本计划 B21 | 用户原话“跳过亲测，继续 M1-05” | 跳过亲测 | M1-05，进行中 |
| 2026-12-05 | M1-05 完成：AC01–AC05 自动化闭环、交接文档；状态“待用户回复（待验收）” | `e2e/m1-auth.spec.ts`、README、API、技术设计、本计划；证据 `docs/reviews/m1-05/README.md` | 连续两次 `bun run e2e` 20 passed；Go 86 个顶层测试函数、Vitest 36、Go 139 passed/9 packages、race 98、typecheck/lint/format/encoding/build 通过 | 待用户验收 | M2 未放行 |
| 2026-12-05 | M1-05 用户跳过亲测并验收 M1；M2 继续规划 | 本计划 B22；`docs/reviews/m1-05/README.md` | 用户原话“跳过亲测，验收 M1，继续 M2” | 跳过亲测；M1 验收 | M2 计划待确认，未放行 |

## 10. 交给 M2 的产物（M1 完成时更新）

- 已交接（M1-01）：`auth.Service`（`Setup`/`Bootstrap`/`UserForToken`）、`auth.HashPassword`/`VerifyPassword`、`auth.CreateSession`/`NewSessionToken`/`HashToken`、`auth.SessionCookie`/`ClearSessionCookie`、`auth.IsInitialized`；`GET /api/bootstrap`、`POST /api/setup`；`AuthProvider`/`useAuth`、`SetupRoute`/`LoginRoute`/`ChangePasswordRoute`/`RequireAuth`、`SetupPage`；fixture `given` 状态与 `$TEST_PASSWORD`/`$TEST_NEW_PASSWORD` 替换。
- 已交接（M1-02）：`auth.Service.Login`/`Logout`/`LookupSession`/`TouchSession`、`auth.Middleware`、`auth.WithUser`/`UserFromContext`/`WithSession`/`SessionFromContext`；`POST /api/auth/login`、`POST /api/auth/logout`；`LoginPage`、`SessionExpiredDialog`、`apiFetch` 的 `SESSION_EXPIRED_EVENT`、顶栏用户菜单。
- 已交接（M1-03）：`auth.Service.ChangePassword`/`UpdateDisplayName`/`VersionConflictError`；`POST /api/me/password`、`PATCH /api/me`；`ChangePasswordPage`、`ProfilePage`、`ChangePasswordRoute`。
- 已交接（M1-04）：`members.Service`（`List`/`Create`/`Update`/`SetDisabled`/`ResetPassword`/`Directory`）、USR-01–06 路由；`SettingsLayout`、`MembersPage`。
- 已交接（M1-05）：`e2e/m1-auth.spec.ts`（每浏览器独立服务/数据目录，AC01–AC05）；AC 对照 `docs/reviews/m1-05/README.md`；连续两次 `bun run e2e` 20 passed。
- M1 验收状态：2026-12-05 用户跳过亲测并验收 M1（B22）；M2 详细计划未建立、未放行。
