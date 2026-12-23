# 接口设计契约

> 状态：已确认 v1.0（2026-12-04 用户回复“都按建议定”，阶段 08 完成）；接口均为“已设计、未实现”，实施状态在 PLAN 跟踪。
> 适用迭代：[PRD.md](PRD.md) v1.0（含 CR01–CR03）P0 范围。负责人：用户。
> 数据模型见 [数据库设计.md](数据库设计.md)；技术前提见 [技术设计.md](技术设计.md) 第 4、5 节。

## 1. 范围与权威来源

- 业务依据：[PRD.md](PRD.md) F01–F15 及第 3、7、8、9 节；页面依据：[DESIGN.md](../DESIGN.md) 与 [设计稿](design/index.html)。
- 覆盖页面：初始化、登录、强制改密、总览、项目（看板 / 列表）、项目详情抽屉、项目与任务弹窗、我的任务、回收站、设置（成员 / 分组 / 备份 / 个人）、全局连接与会话状态。P1（F16–F22）不在本版范围。
- **结构权威来源：本文**。不采用 OpenAPI：接口只有本项目的前端一个调用方，前后端同仓同版本发布，OpenAPI 生成链会多引入依赖。实施时 Go 结构体与校验、前端 TypeScript 类型都按本文编写，`contract/fixtures/` 存各接口的样例请求与响应，Go 与前端测试共同校验；代码与本文不一致时，先改本文并经确认，再改代码（实现位置随技术设计 TD-01 改为 Go + React，2026-12-04；业务契约不变）。
- 后续如改用 OpenAPI，需同步 CLAUDE.md、README 与技术设计，且不手工维护两份结构。

## 2. 全局通信约定

| 类别 | 当前结论 |
| --- | --- |
| 接口形式与版本 | REST + JSON，基础路径 `/api`，不加版本号（前后端同一构建产物发布，不存在旧客户端）。请求与响应 `Content-Type: application/json; charset=utf-8`；实时推送为 SSE（`text/event-stream`）；备份下载为文件流 |
| 身份与权限 | 登录后服务端下发 Cookie `ph_sid`（HttpOnly、SameSite=Lax），浏览器自动携带；最后一次操作后 7 天失效。权限在服务端按 PRD 第 3 节对象级权限逐请求检查；前端按钮显隐只为不误导 |
| 请求响应 | 成功：HTTP 2xx，响应体直接是资源或结果对象，**不加统一包裹**；`204` 无响应体。失败：HTTP 4xx / 5xx，响应体固定为 `{"error": {"code", "message", "details"?, "traceId"}}` |
| 跨端数据语义 | id 为正整数；日历日为 `"YYYY-MM-DD"` 字符串；时间点为带时区偏移的 ISO 8601 字符串（如 `"2026-12-04T14:32:00.000+08:00"`）；枚举用英文代码（[数据库设计 1.2 节](数据库设计.md)）；字段名用 lowerCamelCase |
| 空值与缺失 | 响应中可空字段一律出现、值为 `null`，不省略。修改类请求中：**字段缺失 = 不修改**；**值为 `null` = 清空**（仅可空字段允许）。文本先去首尾空白，只含空白视为空 |
| “今天” | 服务端时区的日历日，随 `GET /api/bootstrap`、总览、项目列表、我的任务的响应返回 `today`；前端不用浏览器本地日期计算风险与剩余天数 |
| 集合查询 | 项目列表一次返回全部未进回收站的项目（上限 500，不分页），已按 CR01 风险排序；分组、快捷视图筛选和列表的其他排序在前端只用响应字段（`risk.level`、`dueDate`、`status`、`owner`、`memberIds`、`openTaskCount` 及 `today`、`weekEnd`）做简单比较完成，风险与统计规则不在前端重复实现；关键字搜索走服务端（PRJ-02）。进展记录按时间游标分页。其余集合规模很小，不分页 |
| 写入可靠性 | 新建类请求必须带 `requestId`（UUID），重试复用同一值，服务端只处理一次。编辑弹窗保存带 `baseVersion`，只提交改过的字段，版本不符返回 `409 VERSION_CONFLICT`。快捷操作不比较版本。详见技术设计 4.3、4.4 |
| 资源与失败 | 请求体上限 1 MB；前端请求超时 10 秒。超时的新建请求进入“保存结果未知，正在核实”，恢复连接后用同一 `requestId` 重发；超时的修改请求重新获取对象后再判断。除登录锁定外不做限流（局域网 20 人） |
| 错误与诊断 | `message` 是可直接展示的中文，不含 SQL、路径、堆栈；`traceId` 同时写入服务端日志，用户反馈问题时提供；`500` 统一提示“保存失败，请稍后重试” |
| 安全 | 所有非 GET 请求校验 `Origin` 与服务地址同源，否则 `403 ORIGIN_REJECTED`；配置了 `PUBLIC_ORIGIN`（反向代理部署）时改为与该固定地址比对，不读取 `X-Forwarded-*`，且 `https` 时会话 Cookie 带 `Secure`、响应带 HSTS；只接受 JSON 请求体；响应头见技术设计第 5 节 |

### 2.1 错误码

| HTTP | `code` | 含义 | `details` | 前端反馈 |
| --- | --- | --- | --- | --- |
| 400 | `VALIDATION_FAILED` | 字段校验失败（含业务字段规则，如负责人不是项目成员） | `{"fields": [{"path": "dueDate", "rule": "date_before_start", "message": "截止日期不能早于开始日期"}]}` | 字段下方就近提示，焦点移到第一个错误字段（PRD 第 8 节） |
| 401 | `SESSION_INVALID` | 未登录、会话过期或已被撤销 | `{"reason": "missing" \| "expired" \| "revoked"}` | 弹出“登录已失效”重新登录框，保留页面与输入 |
| 401 | `LOGIN_FAILED` | 用户名或密码错误（不区分哪一项） | — | “用户名或密码错误” |
| 403 | `ACCOUNT_LOCKED` | 连续 5 次错误后锁定中 | `{"retryAfterSeconds": 412}` | 显示剩余时间 |
| 403 | `ACCOUNT_DISABLED` | 账号已停用 | — | “账号已停用，请联系管理员” |
| 403 | `PASSWORD_CHANGE_REQUIRED` | 须先修改密码 | — | 跳转强制改密页 |
| 403 | `FORBIDDEN` | 无此操作权限（含编辑中途被移出项目） | — | “你没有权限执行此操作”，表单输入保留供复制 |
| 403 | `ORIGIN_REJECTED` | 跨站请求 | — | 通用失败提示 |
| 403 | `SETUP_TOKEN_INVALID` | （v1.1 草案）首次初始化口令缺失或错误 | `{"field": "setupToken"}` | 初始化页口令字段下方提示“初始化口令不正确”，保留其余输入 |
| 429 | `RATE_LIMITED` | （v1.1 草案）同 IP 短时间请求登录或初始化过于频繁 | `{"retryAfterSeconds": 48}` | 提示“请求过于频繁，请约 N 秒后再试”并倒计时禁用提交；同时带 `Retry-After` 响应头 |
| 404 | `NOT_FOUND` | 对象不存在、已删除或已进回收站 | `{"entity": "project", "trashedBy"?: {…}}` | “该对象已被删除”；项目被移入回收站时详情提示“该项目已被 X 移入回收站” |
| 409 | `VERSION_CONFLICT` | 编辑期间对象已被他人修改 | `{"latest": <对象>, "updatedBy": UserRef, "updatedAt": "…"}` | 冲突提示（DESIGN 第 6 节）：前端用打开时的快照与 `latest` 比出对方改动的字段 |
| 409 | `NAME_TAKEN` | 名称重复（项目、分组、用户名） | `{"field": "name"}` | 字段提示“已有同名项目”等 |
| 409 | `NEEDS_CONFIRM` | 需要用户二次确认后再提交 | `{"reason": "open_tasks", "openTaskCount": 2}` | 确认弹窗；确认后带确认标记重提 |
| 409 | `RULE_VIOLATION` | 违反状态或数量规则 | `{"rule": "last_admin" \| "self_disable" \| "last_group" \| "remove_owner" \| "owner_not_member" \| "group_has_projects"}` | 弹窗或就近提示原因 |
| 409 | `ALREADY_INITIALIZED` | 工作区已初始化 | — | “工作区已被初始化，请登录” |
| 409 | `NOT_INITIALIZED` | 工作区未初始化时调用业务接口 | — | 跳转初始化页 |
| 413 | `PAYLOAD_TOO_LARGE` | 请求体超过 1 MB | — | 通用失败提示 |
| 500 | `INTERNAL_ERROR` | 未预期错误 | — | “保存失败，请稍后重试”，保留输入 |
| 500 | `BACKUP_FAILED` | 备份失败（唯一允许展示原因的 500） | `{"reason": "disk_full" \| "io_error"}` | 备份页显示失败原因与时间 |
| 503 | `DATA_UNAVAILABLE` | 数据文件损坏或无法读取 | — | 全页提示“数据不可用，请联系管理员” |

### 2.2 通用对象

下列对象被多个接口复用；字段均出现在响应中，可空字段值为 `null`。

**UserRef**（任何引用成员的地方）

| 字段 | 类型 | 含义 |
| --- | --- | --- |
| `id` | number | 成员 id |
| `displayName` | string | 显示名 |
| `disabled` | boolean | 已停用时界面追加“（已停用）” |

**Me**（当前登录成员）：`id`、`username`、`displayName`、`role`（`admin` / `member`）、`mustChangePassword`（boolean）、`version`。

**Risk**（风险，由服务端 `internal/domain` 按 PRD F09 计算）

| 字段 | 类型 | 含义 |
| --- | --- | --- |
| `level` | string | `done` / `overdue` / `blocked` / `unscheduled` / `urgent` / `slipping` / `soon` / `normal` |
| `reason` | string | 判定理由文案，如“已超过截止日期 2 天”“时间已过 55% 但进度只有 10%” |
| `daysLeft` | number \| null | 截止日期 − 今天（逾期为负）；无截止日期为 `null` |
| `timeProgress` | number \| null | 时间进度百分比（0–100 取整）；缺开始或截止日期为 `null` |

**ProjectSummary**（列表、看板、总览、侧栏计数用）

| 字段 | 类型 | 含义 |
| --- | --- | --- |
| `id`、`name`、`groupId`、`status`、`progress` | — | 见数据库设计 3.5 |
| `startDate`、`dueDate` | string \| null | 日历日 |
| `owner` | UserRef | 负责人 |
| `memberIds` | number[] | 项目成员 id（用于“我参与的”筛选与权限显示） |
| `tags` | string[] | 标签 |
| `openTaskCount` | number | 未完成任务数 |
| `risk` | Risk | 风险 |
| `updatedAt`、`version` | — | 最后修改时间、版本 |

**Task**

| 字段 | 类型 | 含义 |
| --- | --- | --- |
| `id`、`projectId`、`title`、`priority`、`status`、`version` | — | 见数据库设计 3.7 |
| `description` | string \| null | 描述 |
| `assignee` | UserRef \| null | 负责人；`null` 为未指派 |
| `assigneeInProject` | boolean | 负责人是否仍是项目成员；`false` 时界面标“已不在项目中”（未指派时为 `true`） |
| `dueDate` | string \| null | 截止日期 |
| `completedAt` | string \| null | 完成时间 |
| `completedBy` | UserRef \| null | 完成人 |
| `createdBy`、`updatedBy` | UserRef | 创建人、最后修改人 |
| `createdAt`、`updatedAt` | string | 时间 |

**Log**：`id`、`projectId`、`kind`、`body`、`author`（UserRef）、`createdAt`。

**Permissions**（项目详情中当前用户能做什么，供界面显隐；服务端仍逐请求校验）

| 字段 | 管理员 | 负责人 | 项目成员 | 其他成员 |
| --- | --- | --- | --- | --- |
| `editProject`（编辑、改状态、改进度） | ✓ | ✓ | — | — |
| `manageMembers`（增删成员、移交负责人） | ✓ | ✓ | — | — |
| `trashProject` | ✓ | ✓ | — | — |
| `writeTasks`（新建、编辑、改状态） | ✓ | ✓ | ✓ | — |
| `deleteAnyTask` | ✓ | ✓ | 仅自己创建的（看 `task.createdBy`） | — |
| `addLogs` | ✓ | ✓ | ✓ | — |
| `deleteAnyLog` | ✓ | — | 仅自己写的（看 `log.author`） | — |

`role` 字段：`"admin"`、`"owner"`、`"member"`、`"viewer"`（非项目成员，DESIGN 第 6 节只读形态）。

## 3. 接口目录

| 标识 | 关联需求 / 页面 | 操作与地址 | 权限 | 契约状态 |
| --- | --- | --- | --- | --- |
| SYS-01 | 部署运维 | `GET /api/health` | 无需登录 | 已实现（M0） |
| SYS-02 | 全局启动 | `GET /api/bootstrap` | 无需登录 | 已实现（M1-01） |
| SYS-03 | F01 初始化页 | `POST /api/setup` | 无需登录，仅未初始化时 | 已实现（M1-01） |
| AUTH-01 | F02 登录页 | `POST /api/auth/login` | 无需登录 | 已实现（M1-02） |
| AUTH-02 | F02 退出 | `POST /api/auth/logout` | 已登录 | 已实现（M1-02） |
| AUTH-03 | F02 强制改密、个人设置 | `POST /api/me/password` | 已登录 | 已实现（M1-03） |
| AUTH-04 | F02 个人设置 | `PATCH /api/me` | 已登录 | 已实现（M1-03） |
| USR-01 | F03 成员管理 | `GET /api/users` | 管理员 | 已实现（M1-04） |
| USR-02 | F03 新建成员 | `POST /api/users` | 管理员 | 已实现（M1-04） |
| USR-03 | F03 编辑成员 | `PATCH /api/users/{id}` | 管理员 | 已实现（M1-04） |
| USR-04 | F03 停用 / 启用 | `POST /api/users/{id}/disable`、`POST /api/users/{id}/enable` | 管理员 | 已实现（M1-04） |
| USR-05 | F03 重置密码 | `POST /api/users/{id}/reset-password` | 管理员 | 已实现（M1-04） |
| USR-06 | F05 / F06 / F07 选人 | `GET /api/directory` | 已登录 | 已实现（M1-04） |
| GRP-01 | F04、侧栏 | `GET /api/groups` | 已登录 | 已实现（M2-01） |
| GRP-02 | F04 新增 | `POST /api/groups` | 管理员 | 已实现（M2-01） |
| GRP-03 | F04 重命名 | `PATCH /api/groups/{id}` | 管理员 | 已实现（M2-01） |
| GRP-04 | F04 排序 | `PUT /api/groups/order` | 管理员 | 已实现（M2-01） |
| GRP-05 | F04 删除 | `DELETE /api/groups/{id}?moveTo={groupId}` | 管理员 | 已实现（M2-01） |
| VIEW-01 | F10 总览 | `GET /api/overview` | 已登录 | 已实现（M4-01） |
| PRJ-01 | F11 项目页、侧栏计数 | `GET /api/projects` | 已登录 | 已实现（M2-02） |
| PRJ-02 | F11 关键字搜索 | `GET /api/projects/search?q=` | 已登录 | 已实现（M4-02） |
| PRJ-03 | F05 新建项目 | `POST /api/projects` | 已登录 | 已实现（M2-03） |
| PRJ-04 | 项目详情抽屉 | `GET /api/projects/{id}` | 已登录 | 已实现（M3-02；tasks/logs 真实） |
| PRJ-05 | F05 编辑项目（弹窗） | `PATCH /api/projects/{id}` | 管理员、负责人 | 已实现（M2-03；M5-03 修复显式 null 清空日期） |
| PRJ-06 | F05 / F13 快捷改状态 | `POST /api/projects/{id}/quick` | 管理员、负责人 | 已实现（M2-03） |
| PRJ-07 | F05 移入回收站 | `POST /api/projects/{id}/trash` | 管理员、负责人 | 已实现（M2-04；回收站页面 M6） |
| PRJ-08 | F06 添加成员 | `POST /api/projects/{id}/members` | 管理员、负责人 | 已实现（M2-04） |
| PRJ-09 | F06 移除成员 | `DELETE /api/projects/{id}/members/{userId}` | 管理员、负责人 | 已实现（M2-04） |
| PRJ-10 | F06 移交负责人 | `POST /api/projects/{id}/owner` | 管理员、负责人 | 已实现（M2-04） |
| TSK-01 | F07 新建任务 | `POST /api/projects/{id}/tasks` | 管理员、负责人、项目成员 | 已实现（M3-01） |
| TSK-02 | F07 编辑任务（弹窗） | `PATCH /api/tasks/{id}` | 同上 | 已实现（M3-01；M5-03 补齐 null 清空测试） |
| TSK-03 | F07 / F12 / F13 快捷操作 | `POST /api/tasks/{id}/quick` | 同上 | 已实现（M3-01） |
| TSK-04 | F07 删除任务 | `DELETE /api/tasks/{id}` | 管理员、负责人、创建者本人（项目成员） | 已实现（M3-01） |
| TSK-05 | F12 我的任务 | `GET /api/me/tasks?view=open\|done30` | 已登录 | 已实现（M3-03） |
| LOG-01 | F08 进展分页 | `GET /api/projects/{id}/logs?before=&limit=` | 已登录 | 已实现（M3-02） |
| LOG-02 | F08 追加进展 | `POST /api/projects/{id}/logs` | 管理员、负责人、项目成员 | 已实现（M3-02） |
| LOG-03 | F08 删除进展 | `DELETE /api/logs/{id}` | 管理员、作者本人 | 已实现（M3-02） |
| TRS-01 | F14 回收站 | `GET /api/trash` | 已登录 | 已实现（M6-01） |
| TRS-02 | F14 恢复 | `POST /api/trash/{id}/restore` | 管理员、原负责人 | 已实现（M6-01） |
| TRS-03 | F14 彻底删除 | `DELETE /api/trash/{id}` | 管理员 | 已实现（M6-01） |
| BAK-01 | F15 备份列表 | `GET /api/backups` | 管理员 | 已实现（M6-02） |
| BAK-02 | F15 立即备份 | `POST /api/backups` | 管理员 | 已实现（M6-02） |
| BAK-03 | F15 下载 | `GET /api/backups/{id}/file` | 管理员 | 已实现（M6-02） |
| EVT-01 | F13 实时推送 | `GET /api/events` | 已登录 | 已实现（M5-01） |

已设计不等于已实现；实施与验证状态在当前 PLAN 中跟踪。

**所有需登录接口的公共失败**（下文各接口不再重复）：`401 SESSION_INVALID`、`403 PASSWORD_CHANGE_REQUIRED`（AUTH-02、AUTH-03、SYS-02 除外）、`403 ORIGIN_REJECTED`（非 GET）、`400 VALIDATION_FAILED`（有请求体或参数时）、`409 NOT_INITIALIZED`、`413`、`500`、`503 DATA_UNAVAILABLE`。带 `{id}` 的接口对象不存在或已进回收站时返回 `404 NOT_FOUND`（回收站接口除外）。

## 4. 接口定义

### 4.1 系统与会话

#### SYS-01 健康检查

- `GET /api/health`，无需登录。部署后确认服务可用（技术设计第 6 节）。
- 成功 `200`：`{"status": "ok" | "degraded", "version": "1.0.0", "db": "ok" | "unavailable", "lastBackupAt": string | null}`。不返回任何业务数据。
- （v1.1 草案，待确认 C4）：`cloud` 模式下默认可精简为 `{"status": "ok" | "degraded", "db": "ok" | "unavailable"}` 以减少公网信息暴露（见 PRD-云端部署第 6 节 C4）。

#### SYS-02 启动信息

- `GET /api/bootstrap`，无需登录。前端启动时调用，决定进入初始化页、登录页、强制改密页还是业务页面。
- 成功 `200`：

| 字段 | 类型 | 含义 |
| --- | --- | --- |
| `initialized` | boolean | 工作区是否已初始化；`false` 时前端任何地址都跳初始化页（F01） |
| `teamName` | string \| null | 团队名称（顶栏）；未初始化为 `null` |
| `today` | string | 服务端今天 |
| `weekStart`、`weekEnd` | string | 本周周一、周日 |
| `user` | Me \| null | 当前会话成员；未登录或会话无效为 `null`（不返回 401） |
| `deploymentMode` | `"lan" \| "cloud"` | （v1.1 草案）当前部署模式；服务端配置了 `PUBLIC_ORIGIN` 为 `"cloud"`（生产须为 `https://`，`http://` 仅供本地反代测试），否则 `"lan"` |
| `setupTokenRequired` | boolean | （v1.1 草案）尚未初始化且服务端设置了 `SETUP_TOKEN` 时为 `true`，初始化完成后恒为 `false` |

#### SYS-03 首次初始化

- `POST /api/setup`，无需登录，仅在未初始化时可用（F01、AC01、AC02）。
- 请求：

| 字段 | 类型 | 必填 | 校验 | 示例 |
| --- | --- | --- | --- | --- |
| `requestId` | string | 是 | UUID | `"5f0c…"` |
| `teamName` | string | 是 | 1–30 字符 | `"研发效能与平台组"` |
| `username` | string | 是 | 3–32 位，字母、数字、`_` `.` `-` | `"zhangsan"` |
| `displayName` | string | 是 | 1–20 字符 | `"张三"` |
| `password` | string | 是 | 8–64 字符，不能与用户名相同（不区分大小写）；“两次输入一致”由前端校验 | — |
| `setupToken` | string | 条件必填 | （v1.1 草案）仅 `setupTokenRequired = true` 时必填，与服务端环境变量 `SETUP_TOKEN` 经 `SHA-256` 定长摘要后恒定时间比对；未开启时允许省略或空串 | — |

- 成功 `201`：`{"user": Me}`，并下发会话 Cookie（自动登录；HTTPS 模式下带 `Secure`）。副作用：创建工作区、默认分组“公司项目 / 日常工作 / 其他项目”、管理员账号（`mustChangePassword = false`）；不生成示例项目。
- 失败：`409 ALREADY_INITIALIZED`（含两人同时提交时的后到者）、`400 VALIDATION_FAILED`、`403 SETUP_TOKEN_INVALID`（v1.1 草案）、`429 RATE_LIMITED`（v1.1 草案）。
- 重放（2026-12-05 修订，用户 2026-12-05 回复“按建议修复”）：同一 `requestId` 重发返回 `200 {"user": Me, "replayed": true}`，**不下发会话 Cookie**；前端跳转登录页并提示“初始化已完成，请登录”。原因：本接口无需登录，重放签发会话会让任何拿到 `requestId` 的人获得管理员会话。判断顺序为先查请求标识、再查是否已初始化。

#### AUTH-01 登录

- `POST /api/auth/login`，无需登录（F02、AC03）。
- 请求：`username`（string，不区分大小写）、`password`（string）。
- 成功 `200`：`{"user": Me}`，下发 Cookie `ph_sid`（v1.1 HTTPS 模式下带 `Secure`）。`mustChangePassword = true` 时前端进入强制改密页。
- 失败：`401 LOGIN_FAILED`（用户名不存在也返回此码，不泄露账号是否存在；用户名超过 32 字符或密码超过 64 字符直接返回此码）；`403 ACCOUNT_LOCKED`（`retryAfterSeconds`；锁定期内密码正确也返回）；`403 ACCOUNT_DISABLED`（仅在密码正确时返回，避免借此探测账号）；`429 RATE_LIMITED`（v1.1 草案，同 IP 请求频率超限，早于密码校验拦截，不计入账号锁定次数）。
- 规则：密码错误计数 +1，第 5 次错误时锁定 10 分钟并返回 `ACCOUNT_LOCKED`；成功登录清零。

#### AUTH-02 退出

- `POST /api/auth/logout`，已登录。成功 `204`，删除当前会话、清除 Cookie。会话已无效时也返回 `204`。

#### AUTH-03 修改密码

- `POST /api/me/password`，已登录（含须改密状态）。用于强制改密页和个人设置（F02）。
- 请求：`currentPassword`（string，必填）、`newPassword`（string，必填，规则同 SYS-03，且不能与当前密码相同）。
- 成功 `204`：`mustChangePassword` 置为 `false`；删除该成员**其他**全部会话，当前会话保留。
- 失败：`400 VALIDATION_FAILED`（`path: "currentPassword"`，`rule: "incorrect"` 表示原密码错误；原密码错误不计入登录锁定次数）。

#### AUTH-04 修改个人显示名

- `PATCH /api/me`，已登录。请求：`baseVersion`（number）、`displayName`（1–20 字符）。成功 `200`：`{"user": Me}`。失败：`409 VERSION_CONFLICT`（如管理员同时改了此人显示名）。

### 4.2 成员管理（仅管理员，F03）

非管理员调用本节接口一律 `403 FORBIDDEN`。

#### USR-01 成员列表

- `GET /api/users?q=`；`q` 可选，按显示名或用户名包含匹配，不区分大小写。
- 成功 `200`：`{"items": [{"id", "username", "displayName", "role", "disabled", "disabledAt", "createdAt", "version"}]}`，按创建时间升序。

#### USR-02 新建成员

- 请求：`requestId`、`username`、`displayName`、`role`（默认 `member`）、`initialPassword`（规则同 SYS-03）。
- 成功 `201`：成员对象（同 USR-01 单项）。新成员 `mustChangePassword = true`（S3）。
- 失败：`409 NAME_TAKEN`（`field: "username"`，不区分大小写）。

#### USR-03 编辑成员

- `PATCH /api/users/{id}`；请求：`baseVersion`，可选 `displayName`、`role`。
- 失败：`409 RULE_VIOLATION`（`last_admin`：降级最后一名启用的管理员）；`409 VERSION_CONFLICT`。
- 角色变化立即生效：被降级者的下一次请求按成员权限判断。

#### USR-04 停用 / 启用

- `POST /api/users/{id}/disable`、`POST /api/users/{id}/enable`，无请求体。成功 `200`：成员对象。
- 停用：删除其全部会话，并推送 `session-revoked`（EVT-01），其下一次操作弹出重新登录框且无法登录（AC04）；负责的项目和任务不变。
- 失败：`409 RULE_VIOLATION`（`self_disable`、`last_admin`）。对已停用者再停用、已启用者再启用：幂等，返回 `200`。

#### USR-05 重置密码

- `POST /api/users/{id}/reset-password`；请求：`newPassword`（规则同 SYS-03）。成功 `204`。
- 副作用：`mustChangePassword = true`；删除其全部会话并推送 `session-revoked`（F02、F03）。管理员重置自己的密码同样适用。

#### USR-06 成员目录（选人用）

- `GET /api/directory`，任何已登录成员。项目成员多选、负责人移交、任务负责人下拉的数据源。
- 成功 `200`：`{"items": [UserRef]}`，含已停用成员（用于显示历史归属）；选人控件只列 `disabled = false` 的成员，任务负责人下拉进一步只列该项目成员（AC12）。

### 4.3 分组（F04）

#### GRP-01 分组列表

- `GET /api/groups`，已登录。成功 `200`：`{"items": [{"id", "name", "sortOrder", "version"}]}`，按 `sortOrder` 升序。分组的项目数与需关注数由前端从 PRJ-01 结果计算（与侧栏、看板同源）。

#### GRP-02 新增分组

- 请求：`requestId`、`name`（1–20 字符）。成功 `201`：分组对象，排在最后。失败：`409 NAME_TAKEN`。

#### GRP-03 重命名

- `PATCH /api/groups/{id}`；请求：`baseVersion`、`name`。成功 `200`。重命名对所有项目立即生效（项目引用分组 id）。失败：`409 NAME_TAKEN`、`409 VERSION_CONFLICT`。

#### GRP-04 调整顺序

- `PUT /api/groups/order`；请求：`{"ids": [3, 1, 2]}`，必须恰好包含全部分组 id 各一次。成功 `200`：分组列表。不比较版本（整体替换顺序，后提交者生效）。失败：`400 VALIDATION_FAILED`（id 集合不完整，`rule: "ids_mismatch"`）。

#### GRP-05 删除分组

- `DELETE /api/groups/{id}?moveTo={groupId}`。分组下有项目（含回收站中的）时 `moveTo` 必填，且不能等于被删分组。
- 成功 `204`：在一个事务里把项目迁入目标分组后删除分组。
- 失败：`409 RULE_VIOLATION`（`last_group`：至少保留 1 个分组；`group_has_projects`：有项目但未提供 `moveTo`，`details.projectCount` 给出数量）；`404`（`moveTo` 分组不存在）。

### 4.4 总览与项目（F05、F06、F09–F11）

#### VIEW-01 总览

- `GET /api/overview`，已登录（F10、AC17）。全部数字由服务端 `internal/domain` 与 PRJ-01 使用同一套函数计算，保证与项目页筛选结果一致。
- 成功 `200`：

| 字段 | 类型 | 含义 |
| --- | --- | --- |
| `today`、`weekStart`、`weekEnd` | string | 日期上下文 |
| `kpis.totalProjects` | number | 未进回收站的项目数 |
| `kpis.activeProjects` | number | 状态为进行中的项目数 |
| `kpis.blockedProjects` | number | 状态为阻塞的项目数（KPI 卡副文案） |
| `kpis.attentionProjects` | number | 需关注 = 已逾期 + 阻塞 + 紧急 + 进度风险 + 临近 |
| `kpis.dangerProjects`、`kpis.watchProjects` | number | 其中危险（前三类）与关注（后两类） |
| `kpis.dueThisWeekProjects` | number | 本周到期（未完成且截止日期在今天到本周日之间） |
| `kpis.overdueTasks`、`kpis.overdueTaskProjects` | number | 逾期任务数及分布的项目数 |
| `kpis.myOpenTasks`、`kpis.myOverdueTasks`、`kpis.myDueTodayTasks` | number | 我的未完成任务及其中逾期、今天到期 |
| `kpis.avgProgress` | number \| null | 状态不是已完成的项目进度平均，四舍五入；无此类项目为 `null`（显示“—”） |
| `conclusion` | object | `{"kind": "overdue" \| "attention" \| "normal" \| "empty", "total", "overdue", "danger", "attention", "dueThisWeek", "avgProgress"}`；文案由前端按 PRD F10 与 CR02 拼接 |
| `attention.items` | ProjectSummary[] | 需关注项目按 CR01 风险排序，最多 10 条 |
| `attention.total` | number | 需关注总数（大于 10 时显示“查看全部”） |
| `dueThisWeek` | ProjectSummary[] | 本周到期项目，风险排序 |
| `myTasks` | TaskWithProject[] | 我所有未完成任务，按截止日期升序、未排期最后（同 TSK-05 排序；见 F10） |

“本周到期”是否包含已逾期项目：不包含（已逾期在需关注中体现；AC16 只计今天到本周日）。

#### PRJ-01 项目列表

- `GET /api/projects`，已登录（F11、侧栏计数）。
- 成功 `200`：`{"today", "weekStart", "weekEnd", "items": ProjectSummary[]}`，包含全部未进回收站的项目（含已完成），已按 CR01 风险排序。
- 分组筛选、快捷视图（需关注 / 已逾期 / 本周到期 / 有未完成任务 / 我负责的 / 我参与的 / 已完成）、列表排序（截止日期、进度、名称）、看板分区统计（CR02）和侧栏计数都在前端对 `items` 计算；分区平均进度只统计 `status` 不是 `done` 的项目（CR02），与 VIEW-01 的口径一致，由 `contract/fixtures` 中同一份样例在 Go 与前端测试里对拍。关键字过滤与 PRJ-02 结果取交集。

#### PRJ-02 关键字搜索

- `GET /api/projects/search?q=`；`q` 去空白后 1–100 字符。
- 范围（F11）：项目名、分组名、负责人显示名、说明、标签、最近一条进展、未完成任务标题；不区分大小写（中文无大小写）。
- 成功 `200`：`{"ids": [12, 7]}`，只返回匹配的项目 id，前端与当前列表取交集。
- 前端在输入停顿 250ms 后调用；`q` 为空时不调用。

#### PRJ-03 新建项目

- `POST /api/projects`，任何已登录成员（F05、S4）。
- 请求：

| 字段 | 类型 | 必填 / 缺省 | 校验 | 示例 |
| --- | --- | --- | --- | --- |
| `requestId` | string | 必填 | UUID | — |
| `name` | string | 必填 | 1–100 字符；未进回收站的项目中不区分大小写唯一 | `"灰度发布平台上线"` |
| `groupId` | number | 必填 | 已存在的分组 | `1` |
| `status` | string | 缺省 `active` | 项目状态枚举；为 `done` 时进度置 100 | `"active"` |
| `ownerId` | number | 缺省为当前用户 | 启用状态成员 | `4` |
| `startDate` | string \| null | 缺省今天 | 日历日 | `"2026-11-01"` |
| `dueDate` | string \| null | 缺省今天 + 14 天 | 日历日；不早于 `startDate` | `"2026-12-31"` |
| `progress` | number | 缺省 0 | 0–100 整数 | `10` |
| `description` | string \| null | 缺省 `null` | 0–4000 字符 | — |
| `link` | string \| null | 缺省 `null` | 0–500 字符，`http://` 或 `https://` 开头（AC07） | `"https://docs.lan.internal/platform/canary-v1"` |
| `tags` | string[] | 缺省 `[]` | 最多 20 个，每个 1–20 字符，去重 | `["平台", "CI/CD"]` |

- 前端表单默认值由前端按 F05 填好再提交（默认分组为当前筛选分组或第一个分组）；服务端缺省值只作兜底。
- 成功 `201`：ProjectDetail（见 PRJ-04）。副作用：负责人与创建者（如不同）都加入项目成员（PRD CR03）；推送 `project` 创建事件。
- 失败：`409 NAME_TAKEN`（AC06）；`400 VALIDATION_FAILED`（`link` 协议、日期先后 AC08、负责人已停用）。同一 `requestId` 重发返回已创建的项目（AC23）。

#### PRJ-04 项目详情

- `GET /api/projects/{id}`，任何已登录成员（非项目成员只读）。
- 成功 `200`（ProjectDetail）：ProjectSummary 全部字段，加：

| 字段 | 类型 | 含义 |
| --- | --- | --- |
| `description`、`link` | string \| null | 说明、链接 |
| `members` | `[{"user": UserRef, "isOwner": boolean}]` | 项目成员，负责人在首位 |
| `tasks` | Task[] | 全部任务，按 F07 排序：未完成在前 → 截止日期近的在前（无截止日期在后）→ 创建时间 |
| `logs` | `{"items": Log[], "nextCursor": string \| null}` | 最近 50 条进展，倒序；更多用 LOG-01 |
| `role` | string | `admin` / `owner` / `member` / `viewer` |
| `permissions` | Permissions | 见 2.2 |
| `createdAt`、`createdBy`、`updatedBy` | — | 审计信息 |

- 项目在回收站中：`404 NOT_FOUND`，`details.trashedBy` 为移入人，前端提示“该项目已被 X 移入回收站”并关闭详情（F13）。

#### PRJ-05 编辑项目（弹窗保存）

- `PATCH /api/projects/{id}`，管理员或负责人（F05、AC21）。
- 请求：`baseVersion`（必填），加**只包含用户改过的字段**：`name`、`groupId`、`status`、`ownerId`、`startDate`、`dueDate`、`progress`、`description`、`link`、`tags`，校验同 PRJ-03；可选 `confirmOpenTasks: true`。`startDate` / `dueDate` 显式传 `null` 表示清空，缺省表示不修改。
- `ownerId` 变化即移交负责人（设计稿 09 号画板编辑态有负责人字段），规则与 PRJ-10 相同：新负责人必须是该项目的启用成员，原负责人保留为项目成员；违反时 `409 RULE_VIOLATION`（`owner_not_member`）。
- 成功 `200`：ProjectDetail。
- 状态改为 `done` 且有未完成任务、未带 `confirmOpenTasks`：`409 NEEDS_CONFIRM`（`openTaskCount`），确认后重提；完成时 `progress` 置 100。从 `done` 改回其他状态时进度不变。
- 失败：`409 VERSION_CONFLICT`（`latest` 为 ProjectDetail）；“覆盖保存”= 以 `latest.version` 为 `baseVersion` 重提同一批字段；`409 NAME_TAKEN`；`403 FORBIDDEN`。
- 冲突判定以版本号为准：版本不符即冲突，即使改的字段不同（PRD F13）。

#### PRJ-06 项目快捷改状态

- `POST /api/projects/{id}/quick`，管理员或负责人（F13 快捷操作）。
- 请求：`{"field": "status", "value": "blocked", "confirmOpenTasks"?: true}`。本期快捷字段只有 `status`。
- 不比较版本，直接作用于最新数据；版本 +1。`done` 的确认规则同 PRJ-05。成功 `200`：ProjectSummary。

#### PRJ-07 移入回收站

- `POST /api/projects/{id}/trash`，管理员或负责人（F05）。无请求体。成功 `204`。
- 副作用：项目及其任务、进展从所有列表、统计和我的任务中消失；推送 `trash` 事件，正在看此项目的人收到提示。已在回收站：`404`。

#### PRJ-08 添加项目成员

- `POST /api/projects/{id}/members`；请求：`{"userIds": [3, 5]}`，1–20 个，均为启用成员。已是成员的忽略。成功 `200`：`{"members": [...]}`（同 PRJ-04）。

#### PRJ-09 移除项目成员

- `DELETE /api/projects/{id}/members/{userId}`。成功 `204`。
- 不能移除负责人：`409 RULE_VIOLATION`（`remove_owner`）。被移除者在该项目的未完成任务保持指派，`assigneeInProject = false`（AC10）。确认弹窗中的未完成任务数由前端从详情数据计算，不需要服务端二次确认。
- 被移除者正在编辑时，其下一次写请求返回 `403 FORBIDDEN`（F13）。

#### PRJ-10 移交负责人

- `POST /api/projects/{id}/owner`；请求：`{"userId": 5}`，必须是该项目的启用成员。成功 `200`：ProjectDetail；原负责人保留为项目成员（F06）。
- 失败：`409 RULE_VIOLATION`（`owner_not_member`）；`400`（目标已停用）。

### 4.5 任务（F07、F12）

#### TSK-01 新建任务

- `POST /api/projects/{id}/tasks`，管理员、负责人、项目成员（AC09：非成员直接调用返回 `403 FORBIDDEN`，数据不变）。
- 请求：

| 字段 | 类型 | 必填 / 缺省 | 校验 |
| --- | --- | --- | --- |
| `requestId` | string | 必填 | UUID |
| `title` | string | 必填 | 1–200 字符 |
| `description` | string \| null | 缺省 `null` | 0–4000 字符 |
| `assigneeId` | number \| null | 缺省 `null`（未指派） | 该项目的启用成员（AC12） |
| `dueDate` | string \| null | 缺省 `null` | 日历日，可早于今天 |
| `priority` | string | 缺省 `medium` | `high` / `medium` / `low` |
| `status` | string | 缺省 `todo` | `todo` / `doing` / `done`；为 `done` 时记录完成时间与完成人 |

- 成功 `201`：Task。失败：`400 VALIDATION_FAILED`（`path: "assigneeId"`，`rule: "not_project_member"` 或 `"user_disabled"`，对应 PRD 第 9 节“指派给已移出项目或已停用的成员”）。

#### TSK-02 编辑任务（弹窗保存）

- `PATCH /api/tasks/{id}`；请求：`baseVersion`，加只包含改过的字段：`title`、`description`、`assigneeId`、`dueDate`、`priority`、`status`，校验同 TSK-01。`description` / `assigneeId` / `dueDate` 显式传 `null` 表示清空，缺省表示不修改。
- 例外：`assigneeId` 未修改时，即使原负责人已不在项目中也允许保存（设计稿 10 号画板“保持原值”）。
- 成功 `200`：Task。失败：`409 VERSION_CONFLICT`（`latest` 为 Task；AC22：他人勾选完成后，只改了标题的保存也会冲突，不会把状态静默改回）。

#### TSK-03 任务快捷操作

- `POST /api/tasks/{id}/quick`；请求：`{"field": "status" | "assigneeId" | "dueDate", "value": …}`，`value` 校验同 TSK-01（`assigneeId`、`dueDate` 可为 `null`）。
- 不比较版本；版本 +1。改为 `done` 记录完成时间与完成人，改回 `todo` / `doing` 清空（AC11）。成功 `200`：Task。
- 用于任务行勾选、状态下拉、负责人与截止日期就地修改，以及我的任务页改状态（F12）。

#### TSK-04 删除任务

- `DELETE /api/tasks/{id}`。管理员、负责人可删任何任务；项目成员只能删自己创建的（PRD 第 3 节）。成功 `204`，不可恢复（F07）。

#### TSK-05 我的任务

- `GET /api/me/tasks?view=open`（默认）或 `view=done30`（F12、AC19）。
- 每项为 TaskWithProject：Task 全部字段，加 `project: {"id", "name", "groupId"}`。只含指派给当前用户、所属项目未进回收站的任务。
- `view=open` 成功 `200`：`{"today", "weekEnd", "buckets": {"overdue": [], "today": [], "thisWeek": [], "later": [], "unscheduled": []}}`；分桶按 PRD F09（本周内 = 明天到本周日），桶内按截止日期升序、同日按优先级（高 → 低）、再按创建时间。
- `view=done30` 成功 `200`：`{"items": []}`，最近 30 天内完成的任务，按完成时间倒序。

### 4.6 进展记录（F08）

#### LOG-01 进展分页

- `GET /api/projects/{id}/logs?before={cursor}&limit=50`；`limit` 1–100，缺省 50。成功 `200`：`{"items": Log[], "nextCursor": string | null}`，按时间倒序；游标为不透明字符串。

#### LOG-02 追加进展

- `POST /api/projects/{id}/logs`；请求：`requestId`、`kind`（缺省 `note`）、`body`（1–4000 字符）。成功 `201`：Log。
- 追加 `blocker` 类型不修改项目状态（F08）。

#### LOG-03 删除进展

- `DELETE /api/logs/{id}`；管理员，或**仍是该项目成员**的作者本人（负责人不能删他人的进展；作者被移出项目后不能再删，PRD 第 3 节）。成功 `204`。

### 4.7 回收站（F14）

#### TRS-01 回收站列表

- `GET /api/trash`，任何已登录成员（只读可见）。
- 成功 `200`：`{"items": [{"id", "name", "group": {"id", "name"}, "owner": UserRef, "trashedBy": UserRef, "trashedAt", "purgeOn": "YYYY-MM-DD", "daysLeft": number, "canRestore": boolean, "canPurge": boolean}]}`，按移入时间倒序。`daysLeft` = `purgeOn` − 今天。

#### TRS-02 恢复

- `POST /api/trash/{id}/restore`，管理员或该项目负责人。请求：可选 `newName`（规则同项目名）。
- 成功 `200`：ProjectDetail；项目、任务、进展、成员恢复原样（AC24）。
- 失败：`409 NAME_TAKEN`（已有同名项目且未提供 `newName`，或 `newName` 也重名），前端弹出改名框；`404`（不在回收站中）。

#### TRS-03 彻底删除

- `DELETE /api/trash/{id}`，仅管理员。成功 `204`，连同任务、进展、成员关系永久删除。30 天到期由服务端每日任务执行同样操作（AC25）。

### 4.8 备份（F15，仅管理员）

#### BAK-01 备份列表

- `GET /api/backups`。成功 `200`：`{"items": [{"id", "kind": "auto" | "manual", "fileName", "sizeBytes", "createdAt"}], "lastFailure": {"at", "reason"} | null}`。`lastFailure` 只在最近一次备份为失败时出现（设计稿 15 号画板）。

#### BAK-02 立即备份

- `POST /api/backups`，无请求体。同步执行，成功 `201`：新备份项；超出保留份数时删除最旧的备份文件。
- 保留规则：自动与手动备份合计保留最近 7 份（PRD CR03），超出时删除最旧的文件。
- 失败：`500 BACKUP_FAILED`，`message` 为可展示原因（如“磁盘空间不足”，不含路径），同时写入备份记录。已有备份进行中时等待其完成后再执行，不并发备份。

#### BAK-03 下载

- `GET /api/backups/{id}/file`。成功 `200`，`Content-Type: application/vnd.sqlite3`，`Content-Disposition: attachment; filename="projecthub-manual-20261204-142008.sqlite"`。只按 id 查找，不接受文件路径参数。文件已被清理：`404`。

### 4.9 实时推送（F13）

#### EVT-01 事件流

- `GET /api/events`，已登录；浏览器用 EventSource 连接，自动重连时带 `Last-Event-ID`（技术设计 4.5，V2 已验证）。
- 连接建立时先发 `retry: 3000`；每 15 秒发注释心跳 `: hb`。会话失效时服务端发 `session-revoked` 后断开；未登录连接直接返回 `401`。

| 事件名 | `id` | `data` | 客户端处理 |
| --- | --- | --- | --- |
| `change` | 变更序号 | `{"seq", "entity", "entityId", "projectId", "op", "version", "actorId", "at"}`；`entity` 与 `op` 取值见数据库设计 3.9 | 按对象类型让相关查询失效后重新获取；200ms 内合并；`actorId` 为自己时可跳过已在本地更新的对象 |
| `resync` | 当前最新序号 | `{}` | `Last-Event-ID` 超出 7 天保留范围，或大于当前最大序号（数据库被备份替换）：全量刷新 |
| `day-changed` | — | `{"today": "2026-12-05"}` | 服务端日期变化：刷新全部日期相关数据（PRD 第 9 节“跨天”） |
| `session-revoked` | — | `{"reason": "disabled" \| "password_reset" \| "password_changed"}` | 弹出“登录已失效”重新登录框 |

- 推送不携带业务字段，客户端始终通过查询接口获取数据，权限与数据形状只维护一份。
- 一个浏览器只由一个标签页持有连接，再转发给其他标签页（技术设计 4.5）。

## 5. Mock、联调与验证

- 前端 mock 与服务端测试都使用 `contract/fixtures/` 中按本文编写的样例，不另写一套字段定义。
- 每个接口至少验证：成功、字段校验、未登录、越权、对象不存在；写接口另验证冲突或重复请求（G04 关键规则清单）。
- AC20–AC23 用 Playwright 多浏览器上下文 + 真实服务端与 SQLite 验证，不用 mock 验收。
- 契约变化时同步本文、Go 结构体与校验、前端类型、`contract/fixtures`、测试与受影响页面；本项目只有一个前端调用方，不设兼容窗口。

## 6. 未决问题与完成条件

| 问题 | 影响范围 | 当前选项 | 是否阻断 | 确认结论 |
| --- | --- | --- | --- | --- |
| 冲突提示“对方改了哪些字段”的数据来源（自 DESIGN / 技术设计移交） | PRJ-05、TSK-02 的 409 响应 | 前端用打开弹窗时的快照与 `details.latest` 逐字段比较，后端不存字段级旧值 | 否（已关闭） | 2026-12-04 用户回复“都按建议定” |
| 备份保留 7 份是否含手动备份 | BAK-02 清理规则 | 自动与手动合计保留最近 7 份，写入 PRD CR03 | 否（已关闭） | 2026-12-04 用户回复“都按建议定” |
| 接口结构权威来源用 API.md 而非 OpenAPI | 实施方式 | 采用 API.md，理由见第 1 节 | 否（已关闭） | 2026-12-04 用户回复“都按建议定” |
| 新建项目时负责人不是创建者，创建者是否自动成为项目成员 | PRJ-03 | 是，写入 PRD CR03 | 否（已关闭） | 2026-12-04 用户回复“都按建议定” |

完成条件：当前切片页面、业务、权限、接口和数据模型一致，关键正常与异常样例明确，前后端已核对；不表示代码已实现。
