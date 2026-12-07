# M3 实施计划：任务与进展

> 状态：计划 v0.1（2026-12-06，规划 agent 编写；同日按 projectaccess 方案修订），**M3-01–M3-03 均已完成并跳过亲测；M3 已由用户验收（B32）**。
> 对应 WORKFLOW 阶段 12（业务切片）；能力 C04（技术设计第 9 节）。负责人：用户。执行：写代码 agent，提示词见 [开发提示词-M3.md](../开发提示词-M3.md)。
> **开工前提**：M2-04 跳过亲测、M2 阶段验收通过（B27）；M3 计划已确认（B28）；**M3-01–M3-03 均已完成并跳过亲测；M3 已验收（B32）**。
> 范围：[PRD.md](../PRD.md) v1.0 F07、F08、F12，F09 的任务紧迫度分桶，第 3 节任务与进展权限，第 7 节任务状态流转，第 9 节相关异常；AC09（后端部分）、AC10（补全）、AC11、AC12、AC19。[API.md](../API.md) TSK-01–TSK-05、LOG-01–LOG-03、PRJ-04 的 `tasks` 与 `logs` 字段。[数据库设计.md](../数据库设计.md) 3.7、3.8、4.3。设计稿画板 07（详情抽屉任务区与进展区）、08（只读形态）、10（任务弹窗与“已不在项目中”改派）、11（我的任务）、17（删除确认、移除成员确认）。
> 不包含：总览“我今天和已逾期的任务”区块与 KPI（M4-01）；侧栏“我的任务”计数（M4-02 侧栏计数）；实时推送、冲突弹窗的覆盖 / 放弃交互、断线与“保存结果未知”核实（M5）；回收站页面（M6）；任务的变更历史（P1 F22）。

## 1. 目标、范围与授权

- **目标**：完成“项目成员在详情里建任务并指派 → 快捷改状态 / 负责人 / 截止日期 → 追加与删除进展 → 被指派者在‘我的任务’按紧迫度处理”的 M3 业务闭环，并补全 M2 留下的 AC10 与“标记完成时有未完成任务需确认”的页面验证。
- **用户可观察结果**：
  - 项目详情抽屉显示真实任务列表（未完成在前，按截止日期），项目成员可新建、编辑、删除（按权限）任务，可直接勾选完成、改负责人和截止日期；
  - 负责人下拉只列该项目的启用成员；被移出项目的负责人显示“已不在项目中”，编辑时可保持原值或改派；
  - 进展区可按“记录 / 进展 / 阻塞 / 决策”追加，倒序显示、可加载更多，管理员和仍是成员的作者可删除；
  - “我的任务”页按已逾期 / 今天到期 / 本周内 / 更晚 / 未排期分桶，可直接改状态，可切换“最近 30 天已完成”，点项目名打开详情并定位到该任务；
  - 移除有未完成任务的成员时，确认框显示任务数（AC10）。
- **本轮允许的操作**：M3-01 已放行；只实现 M3-01，不改其他任务，不新增依赖、不提交 Git。

## 2. 前置资料与现状（2026-12-06 核对）

| 输入 | 实际状态 | 缺口 | 阻断 |
| --- | --- | --- | --- |
| M2 | M2-01–M2-04 已完成并跳过亲测；M2 阶段验收通过（B27） | 无 | 否 |
| 项目详情接口 | `projects.GetDetail` 已返回成员、角色、权限、`openTaskCount`；M3-01 已填充真实 `tasks`，M3-02 已填充最近 50 条 `logs` | 无 | 否 |
| 权限函数 | `domain.ProjectPermissionsFor`、`CanDeleteTask(role, createdByCurrent)`、`CanDeleteLog(role, authorCurrent)` | **缺陷**：`CanDeleteLog("owner", true)` 返回 false，与 API LOG-03“仍是项目成员的作者本人可删自己的进展”不符（负责人也是项目成员）；M3-02 修正 | 否 |
| 数据库 | `0001_init.sql` 已有 `tasks`（含完成信息 CHECK、三个索引）与 `progress_logs`（`ix_progress_logs_project(project_id, created_at DESC)`） | 预计无需新迁移 | 否 |
| 前端 | `ProjectDetailDrawer.tsx` 已接入 `ProjectTasksSection`、`TaskDialog`、`ProjectLogsSection`；`ProjectsPage` 用组件状态打开抽屉；`/my-tasks` 仍是占位页 | 我的任务页 | 否 |
| 契约样例 | 已有 M1、M2 样例与 `given` 前置状态机制 | 需增加带项目 / 任务种子的前置状态 | 否 |
| 环境 | Go 1.27.4、Bun、Playwright Edge/Chrome | 无 | 否 |

## 3. 架构与共享契约

### 3.1 包与依赖方向

- `internal/projectaccess`（新，共享访问层）：定义 `Actor`、项目存在/回收站状态检查、当前用户角色（admin / owner / member / viewer）与成员集合查询；只依赖 `store` 与 `domain`，**不导入** `projects`、`tasks` 或 `logs`。`projects` 可用 `type Actor = projectaccess.Actor` 保持现有调用方兼容。
- `internal/tasks`（新）：任务新建、表单编辑、快捷操作、删除、项目内列表、我的任务；依赖 `store`、`domain`、`projectaccess`，通过共享访问层判断权限，**不复制**一份角色计算，也不导入 `projects`。
- `internal/logs`（新）：进展追加、分页、删除；依赖 `store`、`domain`、`projectaccess`，同样不导入 `projects`。
- `internal/projects`：`GetDetail` 改为调用 `tasks` 与 `logs` 的列表函数填充 `tasks`、`logs`；角色与可访问性统一使用 `projectaccess`，不再由 `projects` 单独导出。
- `internal/domain`：新增任务紧迫度分桶函数与任务排序比较函数（纯函数）；修正 `CanDeleteLog`。
- `internal/app`：注册 TSK、LOG 路由；不写业务规则。
- 依赖方向：`domain ← projectaccess ← {projects, tasks, logs} ← app`；`projects` 可以导入 `tasks`/`logs` 组装详情，`tasks`/`logs` 不得反向导入 `projects`。
- 前端：`src/app/pages/project-detail/`（把抽屉拆成 `ProjectTasksSection.tsx`、`ProjectLogsSection.tsx`，抽屉主体保留现有成员与头部逻辑）、`src/app/pages/TaskDialog.tsx`、`src/app/pages/MyTasksPage.tsx`、`src/api/` 增加 Task / Log / MyTasks 类型与运行时校验。

### 3.2 规则

- **任务权限**（PRD 第 3 节，服务端逐请求校验）：新建、编辑、改状态、快捷操作——管理员、负责人、项目成员；删除——管理员、负责人任意任务，项目成员只能删自己创建的；非项目成员一律 `403 FORBIDDEN`，数据不变（AC09）。角色在每次请求时按当前成员关系计算，被移出的成员下一次写操作即 403。
- **进展权限**：追加——管理员、负责人、项目成员；删除——管理员任意，**仍是项目成员的作者本人**（含负责人删自己写的），负责人不能删他人写的。
- **任务字段**（PRD F07 字段表、API TSK-01）：标题 1–200 字符（按码点计数、去首尾空白）；描述 0–4000；负责人可空，非空时必须是该项目的启用成员；截止日期可空、可早于今天；优先级缺省 `medium`；状态缺省 `todo`。
- **“已不在项目中”保持原值**（API TSK-02、画板 10）：表单编辑时若请求**不包含** `assigneeId`，即使原负责人已不在项目或已停用也允许保存；一旦请求包含 `assigneeId`，新值必须是启用的项目成员或 `null`。快捷改负责人同理（新值须合规）。
- **完成信息**（AC11）：状态改为 `done` 时写 `completed_at`（当前时间）与 `completed_by`（当前用户）；改回 `todo` / `doing` 时两项清空。适用于新建、表单编辑、快捷操作。
- **版本号**：任务每次写入 `version + 1`。表单编辑带 `baseVersion` 且只写改过的字段，版本不符 `409 VERSION_CONFLICT`（`details.latest` 为 Task，`updatedBy`、`updatedAt`）；快捷操作不比较版本（PRD F13）。M3 的前端对 409 显示通用冲突提示并刷新数据，**覆盖 / 放弃的完整冲突弹窗在 M5-03 实现**。
- **项目内排序**（PRD F07）：未完成在前 → 截止日期近的在前（无截止日期排在最后）→ 创建时间早的在前 → id。服务端排序后返回。
- **紧迫度分桶**（PRD F09、API TSK-05）：已逾期（`due_date < today`）、今天到期（`= today`）、本周内（明天到本周日，周一开头）、更晚（晚于本周日）、未排期（无截止日期）。桶内：截止日期升序 → 优先级高 → 中 → 低 → 创建时间 → id。今天为周日时“本周内”为空。
- **我的任务范围**：指派给当前用户、未完成、所属项目未进回收站；`view=done30` 为最近 30 天（`completed_at >= now − 30 天`）内由任何人完成的、指派给当前用户的任务，按完成时间倒序。
- **进展**：类型缺省 `note`；内容 1–4000 字符；追加 `blocker` **不改**项目状态（PRD F08）；不可编辑；按 `created_at` 倒序，同毫秒按 `id` 倒序。
- **进展分页游标**：不透明字符串，编码 `created_at` 与 `id`；查询条件 `(created_at < ?) OR (created_at = ? AND id < ?)`，避免同一毫秒的记录被跳过或重复；详情首页 50 条，LOG-01 `limit` 1–100、缺省 50；游标无法解析时 `400 VALIDATION_FAILED`（`path == "before"`）。
- **回收站中的项目**：任务、进展的所有接口返回 `404 NOT_FOUND`（与 PRJ-04 一致）；我的任务不包含这些任务。
- **幂等**：任务新建、进展追加带 `requestId`，用 `store.WithIdempotency`（实体分别为 `task`、`log`）。
- **变更日志**：同一事务写 `change_log`——任务 create / update / delete（`entity=task`，带 `project_id` 与新版本号；删除不带版本）；进展 create / delete（`entity=log`，带 `project_id`）。快捷操作同样记录。
- **`openTaskCount` 与项目列表**：任务增删改后 PRJ-01 与 PRJ-04 的 `openTaskCount`、项目“标记完成”的 `NEEDS_CONFIRM` 计数使用同一条件（`status <> 'done'`），前端写操作成功后让项目列表与详情查询失效。

### 3.3 路由与接口

| 方法 | 路径 | 权限 | 说明 |
| --- | --- | --- | --- |
| POST | `/api/projects/{id}/tasks` | 管理员 / 负责人 / 项目成员 | TSK-01；`requestId` 幂等；返回 `201` Task |
| PATCH | `/api/tasks/{id}` | 同上 | TSK-02；`baseVersion` + 改过的字段 |
| POST | `/api/tasks/{id}/quick` | 同上 | TSK-03；`field` ∈ `status` / `assigneeId` / `dueDate`；不比较版本 |
| DELETE | `/api/tasks/{id}` | 管理员 / 负责人 / 创建者本人（项目成员） | TSK-04；`204` |
| GET | `/api/me/tasks?view=open\|done30` | 已登录 | TSK-05 |
| GET | `/api/projects/{id}/logs?before=&limit=` | 已登录 | LOG-01 |
| POST | `/api/projects/{id}/logs` | 管理员 / 负责人 / 项目成员 | LOG-02；`requestId` 幂等；返回 `201` Log |
| DELETE | `/api/logs/{id}` | 管理员 / 仍是项目成员的作者本人 | LOG-03；`204` |
| GET | `/api/projects/{id}` | 已登录 | PRJ-04：`tasks` 为全部任务（按 3.2 排序），`logs` 为最近 50 条与游标 |

字段与错误语义以 API.md 为准：Task 含 `assignee`（UserRef 或 null）、`assigneeInProject`、`completedAt`、`completedBy`、`createdBy`、`updatedBy`；TaskWithProject 另含 `project: {id, name, groupId}`；指派非法时 `400 VALIDATION_FAILED`，`path == "assigneeId"`，`rule` 为 `not_project_member` 或 `user_disabled`。

### 3.4 前端

- **抽屉任务区**（画板 07）：标题“任务（未完成 N · 已完成 M）”、“新建任务”按钮（有 `writeTasks` 权限才显示）；每行：完成复选框（勾选即快捷改 `done`，取消即改 `todo`，带弹簧动效、尊重减少动效）、标题（点击打开编辑弹窗）、负责人头像与名字（已停用加“（已停用）”，不在项目中标“已不在项目中”）、截止日期与剩余 / 逾期文字、优先级徽标（**中性描边，不用红黄**，DESIGN 第 5 节）、状态下拉。负责人与截止日期的就地修改用 DESIGN 第 5 节的下拉 / 日期输入组件弹出；设计稿未画出该弹层，实现后截图记录。删除入口放在编辑弹窗内（画板 10“删除任务”按钮），确认框照画板 17。
- **只读形态**（画板 08）：非项目成员看不到新建、复选框不可点、状态只显示文字、不打开编辑弹窗，任务区标“只读模式”；进展区不显示输入框。
- **任务弹窗**（画板 10）：新建与编辑共用；负责人下拉只列项目启用成员（AC12）；原负责人不在项目中时显示画板 10 右侧的提示条与“保持原值：X（已不在项目中）”选项；描述计数 0 / 4000；提交三态；错误字段就近提示并保留输入。
- **进展区**（画板 07）：类型下拉（缺省“记录”）、内容输入（计数）、“发布记录”；提示“追加‘阻塞’记录不会自动改动项目状态”；列表倒序，显示类型徽标、作者、时间、内容；底部“加载更多”（有游标时）；删除按钮按 3.2 权限显示，确认框照画板 17。内容按纯文本显示（AC28 规则）。
- **我的任务页**（画板 11）：页头“我的任务 · 指派给 X 的事项 · 按到期紧迫度分桶”；右上切换“未完成（N）/ 最近 30 天已完成（M）”；五个分桶卡片，空桶不显示；每行：复选框、标题、项目名（带分组色点，可点击）、截止日期与剩余、优先级徽标、状态下拉；最近 30 天已完成为表格（任务、所属项目、原截止日期、完成时间、优先级、状态）。全部为空时显示“暂时没有指派给你的任务”与“去项目页”（PRD 第 8 节）。
- **打开详情并定位任务**：抽屉改为由地址参数驱动：任何页面带 `?project=<id>` 打开抽屉，带 `&task=<id>` 时滚动到该任务行并高亮 1.2 秒（`--color-accent-soft` 淡出，DESIGN 3.5）；关闭抽屉移除这两个参数，返回原页面并保留其筛选与滚动位置（PRD 第 5 节跨页面上下文）。项目页现有的“点击项目名打开抽屉”同步改为该方式。
- **移除成员确认**（AC10，画板 17）：确认框写明“X 在本项目中仍有 N 个未完成任务。移除后将变为只读，这些任务仍指派给 X 并标‘已不在项目中’，可稍后改派”；N 由详情的 `tasks` 计算（`assignee.id == X` 且未完成）；N 为 0 时不显示该句。
- **项目标记完成确认**：任务存在后，在列表快捷状态或编辑弹窗把项目改为“已完成”时出现“还有 N 个未完成任务，仍要标记完成吗？”（M2 已实现逻辑，M3 用真实任务做页面回归）。
- 写操作成功后让以下查询失效：`["project", id]`、`["projects"]`、`["my-tasks", "open"]`、`["my-tasks", "done30"]`、该项目的进展分页。

### 3.5 数据库

- 复用 `tasks`、`progress_logs`、`change_log`、`client_requests`；**预计无需新增迁移**。若实现中发现缺口，必须先停下汇报，经确认后新增版本化迁移并同步数据库设计，不改 `0001_init.sql`。

## 4. 任务清单

| 编号 | 目标与需求 | 修改范围 | 依赖 | 验证与完成条件 | 状态 |
| --- | --- | --- | --- | --- | --- |
| M3-01 | 任务：TSK-01–TSK-04、详情抽屉任务区、任务弹窗、AC10 移除确认补全（F07、AC09 后端、AC10、AC11、AC12，画板 07 / 08 / 10 / 17） | `internal/projectaccess/`、`internal/tasks/`、`internal/projects/`（GetDetail 组装）、`internal/domain/`（任务排序）、`internal/app/`、`src/app/pages/project-detail/`、`TaskDialog.tsx`、`ProjectDetailDrawer.tsx`、`src/api/`、`contract/fixtures/`、`e2e/` | M2 验收；M3 计划确认 | 第 5.1 节断言；Go + Vitest + Playwright；截图对照画板 07 / 08 / 10 | 已完成（跳过亲测，B30） |
| M3-02 | 进展记录：LOG-01–LOG-03、详情进展区、`CanDeleteLog` 修正（F08，画板 07 / 17） | `internal/logs/`、`internal/domain/permissions.go`、`internal/projects/`（GetDetail）、`internal/app/`、`src/app/pages/project-detail/ProjectLogsSection.tsx`、`src/api/`、`contract/fixtures/`、`e2e/` | M3-01 | 第 5.2 节断言；Go + Vitest + Playwright；截图对照画板 07 | 已完成（跳过亲测，B31） |
| M3-03 | 我的任务：TSK-05、我的任务页、地址参数打开详情并定位任务（F12、AC19，画板 11） | `internal/tasks/`、`internal/domain/`（分桶）、`internal/app/`、`src/app/pages/MyTasksPage.tsx`、`ProjectsPage.tsx`（改为地址参数打开抽屉）、`ProjectDetailDrawer.tsx`、`src/app/App.tsx`、`src/api/`、`contract/fixtures/`、`e2e/` | M3-02 | 第 5.3 节断言；AC19；Go + Vitest + Playwright；截图对照画板 11 | 已完成（跳过亲测，B32） |

- M3 不设单独的闭环任务：M3-03 的端到端用例覆盖“建任务并指派 → 被指派者在我的任务处理 → 进展记录”，并作为 M3 阶段验收证据。
- 一次只放行一个编号；每项完成更新本计划、API 与技术设计实现状态和交接证据，然后停下问亲测。

## 5. 关键实现细节与测试断言

所有断言先写、先运行看到因功能缺失而失败，再实现；时间相关用可替换时钟。测试数据用虚构成员与项目，不用真实姓名之外的个人信息。

### 5.1 M3-01 任务

- 文件：`internal/projectaccess/`（共享访问层）、`internal/tasks/{tasks.go,tasks_test.go}`、`internal/app/{routes_tasks.go,tasks_test.go}`、`internal/projects/project_write.go`（GetDetail 调用 tasks 填充 tasks）、`internal/domain/tasks.go`（排序比较）、前端见 3.4。
- 产出接口（名称可在实现时微调，汇报中写明）：`tasks.Service.Create(ctx, actor, projectID, input, requestID) (Task, error)`、`Update(ctx, actor, taskID, baseVersion, patch) (Task, error)`、`Quick(ctx, actor, taskID, field, value) (Task, error)`、`Delete(ctx, actor, taskID) error`、`ListForProject(ctx, q, projectID) ([]Task, error)`；`domain.TaskLess(a, b TaskSortKey) bool`。
- 测试断言：
  1. 项目成员新建任务 → `201`，缺省 `priority == "medium"`、`status == "todo"`、`assignee == null`、`createdBy` 为当前用户；写 task/create 变更日志；项目 `openTaskCount` 加 1；同一 `requestId` 重发返回同一任务且只建一行。
  2. **AC09（后端）**：非项目成员 `POST /api/projects/{id}/tasks`、`PATCH`、`quick`、`DELETE` → 均 `403 FORBIDDEN`，任务表与变更日志无变化。
  3. **AC12**：指派给非项目成员 → `400`、`path == "assigneeId"`、`rule == "not_project_member"`；指派给已停用的项目成员 → `rule == "user_disabled"`；指派给启用项目成员成功。
  4. **AC11**：改为 `done`（表单、快捷两种方式各一条）→ `completedAt` 为当前时钟时间、`completedBy` 为当前用户；改回 `todo` → 两项为 `null`；数据库 CHECK 约束始终满足。
  5. 原负责人已被移出项目：`PATCH` 只改标题（不含 `assigneeId`）→ `200`，负责人保持原值、`assigneeInProject == false`；`PATCH` 含 `assigneeId` 为该人 → `400 not_project_member`。
  6. 表单编辑过期 `baseVersion` → `409 VERSION_CONFLICT`，`details.latest` 为最新 Task，数据未被覆盖；快捷改状态不比较版本、`version + 1`。**AC22 前置**：他人先快捷勾选完成，再用旧版本只改标题 → `409`，状态仍为 `done`。
  7. 删除：项目成员删自己创建的 → `204`；删他人创建的 → `403`；负责人、管理员可删任意 → `204`；删除写 task/delete 变更日志；`openTaskCount` 同步。
  8. 项目进回收站后，任务各接口 → `404 NOT_FOUND`。
  9. 详情 `tasks` 排序：构造未完成有截止（远 / 近）、未完成无截止、已完成各若干，顺序符合 3.2 节。
  10. 字段校验：标题空白 / 201 字符、描述 4001 字符、非法日期、非法优先级 / 状态 → `400`，`path` 对应字段。
  11. **AC10**（E2E）：成员 C 有 2 个未完成任务，负责人移除 C → 确认框显示“仍有 2 个未完成任务”；确认后 C 打开详情为只读，这两个任务仍指派给 C 并显示“已不在项目中”。
  12. E2E：在抽屉新建任务并指派 → 列表出现；勾选完成 → 行变为完成态；改负责人、改截止日期；编辑弹窗改标题；删除确认；项目有未完成任务时把项目标记完成出现确认框；非项目成员看到只读任务区。
- 视觉：画板 07 任务区、画板 08 只读任务区、画板 10 新建 / 编辑弹窗与“已不在项目中”提示，1440 截图并排对照，列出差异（含就地修改弹层这一设计稿未画出的部分）。

- 实际结果（2026-12-06）：
  - 共享访问层：新增 `internal/projectaccess`，提供 `Actor`、项目存在/回收站检查、角色计算、成员集合与启用用户检查；`projects` 使用 `Actor` 别名和 `Role`，`tasks` 只依赖 `projectaccess`，依赖方向保持 `domain ← projectaccess ← {projects, tasks} ← app`。
  - 任务后端：新增 `internal/tasks`（TSK-01–TSK-04 服务、`ListForProject`、`domain.TaskLess` 排序）与 `internal/app/routes_tasks.go`；`projects.GetDetail` 填充真实 `tasks`；任务新建幂等、表单版本冲突、快捷字段、完成信息、删除权限、回收站 404、指派校验与“已不在项目中保持原值”均已实现。
  - 前端：`ProjectTasksSection`、`TaskDialog`、`ProjectDetailDrawer` 任务区接入；任务行支持完成勾选、状态/负责人/截止日期快捷修改、编辑弹窗与删除确认；只读角色无新建/复选框/编辑；移除成员确认显示该成员未完成任务数（AC10）。
  - 契约：新增 `task-create-201` fixture 与 `Task` 类型校验；`GET /api/projects/{id}` 的 `tasks` 从空数组改为真实任务。
  - 测试：`internal/tasks/tasks_test.go` 覆盖创建默认值/幂等、AC09 后端 403、AC11 完成信息、AC12 指派校验、AC10 移除后保持指派、版本冲突、删除权限、回收站 404、排序、字段校验与快捷字段；`internal/app/tasks_test.go` 覆盖 HTTP 创建/编辑/快捷/删除/幂等/权限/404；`internal/domain/tasks_test.go` 覆盖排序。
  - `bun run test`：Go 119 个顶层测试函数、Vitest 51 项通过；`go test ./internal/... . -count=1` 206 passed / 13 packages；`go test -race ./internal/auth ./internal/app ./internal/members ./internal/groups ./internal/domain ./internal/projects ./internal/tasks ./internal/projectaccess` 174 passed；`bun run e2e` Edge/Chrome 28 passed。
  - 视觉：`docs/reviews/m3-01/project-tasks-1440.png`、`task-dialog-1440.png`；对照画板 07 / 10。任务行就地负责人/截止日期控件设计稿未画出，按 DESIGN 第 5 节组件实现。
  - 手工：创建项目 → 详情新建任务并指派 → 勾选完成/取消 → 就地改负责人/截止日期 → 编辑标题 → 删除 → 移除成员确认显示任务数；E2E 覆盖。
  - 未验证：进展区仍为空态（M3-02）；我的任务页仍占位（M3-03）；任务编辑的完整冲突覆盖/放弃交互属于 M5-03；1280/1024 截图未采集。
  - 过程说明：服务层与 HTTP 测试先写并记录失败（RED）后实现；E2E 在 UI 完成后补齐；符合提示词对 E2E 的例外说明。

### 5.2 M3-02 进展

- 文件：`internal/logs/{logs.go,logs_test.go}`、`internal/app/{routes_logs.go,logs_test.go}`、`internal/domain/permissions.go`（修正）与其测试、`internal/projects/project_write.go`（GetDetail 填充 logs 首页）、前端 `ProjectLogsSection.tsx`。
- 产出接口：`logs.Service.Append(ctx, actor, projectID, kind, body, requestID) (Log, error)`、`List(ctx, actor, projectID, before string, limit int) (Page, error)`、`Delete(ctx, actor, logID) error`。
- 测试断言：
  1. 项目成员追加 → `201`，缺省 `kind == "note"`；`blocker` 追加后项目 `status` 与 `version` 都不变；写 log/create 变更日志；同一 `requestId` 只建一条。
  2. 非项目成员追加 → `403`；内容空白或 4001 字符 → `400`、`path == "body"`；非法 `kind` → `400`。
  3. 分页：构造 120 条（含至少 3 条同一毫秒），按 `limit=50` 翻页 3 次，合计 120 条、无重复无遗漏、严格倒序；最后一页 `nextCursor == null`；`limit=0`、`limit=101` → `400`；乱码游标 → `400`、`path == "before"`。
  4. 详情 `logs.items` 为最近 50 条且与 LOG-01 第一页一致。
  5. 删除：管理员删任意 → `204`；作者本人（项目成员）删自己 → `204`；**负责人删自己写的 → `204`**；负责人删他人写的 → `403`；作者被移出项目后删自己写的 → `403`；删除写 log/delete 变更日志。
  6. `domain.CanDeleteLog` 表驱动测试覆盖上述每种组合（修正 `owner` 作者本人的缺陷）。
  7. 回收站项目的进展接口 → `404`。
  8. E2E：选择“阻塞”类型发布 → 列表顶部出现且项目状态未变；超过 50 条时“加载更多”加载下一页；作者删除自己的记录；非项目成员看不到输入框与删除按钮；内容含 `<script>` 时按原样显示为文字。
- 视觉：画板 07 进展区 1440 截图对照。

- 实际结果（2026-12-06）：
  - 权限修正：`domain.CanDeleteLog` 允许负责人删除自己写的进展，仍不能删他人；表驱动测试覆盖。
  - 后端：新增 `internal/logs`（LOG-01 分页/LOG-02 追加/LOG-03 删除）与 `internal/app/routes_logs.go`；不透明游标编码 `created_at:id`，同一毫秒按 id 稳定分页；追加 `blocker` 不改项目状态；追加幂等；删除写 `log/delete` 变更日志；`projects.GetDetail` 填充最近 50 条 `logs`。
  - 前端：新增 `ProjectLogsSection`；类型下拉、内容输入、字符计数、发布、倒序列表、加载更多、删除确认；只读角色无输入框/删除按钮；内容按纯文本显示。
  - 测试：`internal/logs/logs_test.go` 覆盖默认类型/幂等/blocker 不改项目、校验、120 条三页游标、删除权限（含负责人删自己/不能删他人/被移除作者）、回收站 404；`internal/app/logs_test.go` 覆盖 HTTP 追加/列表/详情/删除/游标/limit 校验；`internal/domain/permissions_test.go` 覆盖修正后的 `CanDeleteLog`。
  - `bun run test`：Go 125 个顶层测试函数、Vitest 52 项通过；`go test ./internal/... . -count=1` 213 passed / 14 packages；`go test -race ./internal/auth ./internal/app ./internal/members ./internal/groups ./internal/domain ./internal/projects ./internal/tasks ./internal/logs ./internal/projectaccess` 181 passed；`bun run e2e` Edge/Chrome 30 passed。
  - 视觉：`docs/reviews/m3-02/project-logs-1440.png`；对照画板 07 进展区。进展输入、类型、提示、倒序卡片与删除入口已展示。
  - 手工：追加阻塞进展 → 项目状态保持进行中 → 删除自己的记录；E2E 覆盖追加/删除/viewer 只读。
  - 未验证：加载更多 50 条边界由服务测试覆盖，未用页面播种 51 条做 E2E；完整冲突交互 M5-03；1280/1024 截图未采集。
  - 过程说明：服务层与 HTTP 测试先写并记录失败（RED）后实现；E2E 在 UI 完成后补齐。

### 5.3 M3-03 我的任务

- 文件：`internal/tasks/mytasks.go` 与测试、`internal/domain/tasks.go`（分桶函数）、`internal/app/routes_tasks.go`、前端 `MyTasksPage.tsx`、`App.tsx`（替换占位路由）、`ProjectsPage.tsx` 与 `ProjectDetailDrawer.tsx`（地址参数打开与定位）。
- 产出接口：`domain.TaskBucket(dueDate *string, today, weekEnd string) string`（返回 `overdue` / `today` / `thisWeek` / `later` / `unscheduled`）；`tasks.Service.Mine(ctx, actor, view string) (MyTasks, error)`。
- 测试断言：
  1. **AC19**：今天 2026-12-04（周五），A 有逾期（12-02）、今天（12-04）、本周内（12-06）、更晚（12-15）、未排期各 1 个 → 分别落入五个桶；同桶内截止日期相同时按优先级高 → 中 → 低。
  2. 今天为周日（2026-12-06）时 `thisWeek` 为空，周一（12-07）到期的进入 `later`。
  3. 不包含：指派给他人的、已完成的、所属项目在回收站中的任务。
  4. `view=done30`：完成于 29 天前的包含、31 天前的不包含，按完成时间倒序；`view` 为其他值 → `400`。
  5. 未登录 → `401`。
  6. E2E：成员在“我的任务”勾选完成 → 该行移出未完成并出现在“最近 30 天已完成”；改状态下拉生效；点项目名 → 打开详情抽屉、滚动并高亮该任务；关闭抽屉回到“我的任务”且位置不变；在项目页点项目名同样通过地址参数打开抽屉，刷新页面后抽屉仍打开。
  7. 全部为空时显示“暂时没有指派给你的任务”与“去项目页”。
  8. **M3 闭环**（E2E，独立临时数据目录）：管理员建项目并加成员 A → A 在详情建任务并指派给自己、截止今天 → A 在“我的任务”的“今天到期”看到 → 追加一条“进展”记录 → 勾选完成 → 项目列表 `openTaskCount` 减 1。
- 视觉：画板 11（未完成分桶、最近 30 天已完成、空状态）1440 截图对照。

- 实际结果（2026-12-06）：
  - 后端：`domain.TaskBucket` 覆盖五个桶与“今天是周日”的边界；新增 `internal/tasks/mytasks.go`（TSK-05）：`view=open` 按服务端 today/weekEnd 分桶，桶内按截止日期 → 优先级 → 创建时间排序；`view=done30` 取 `completed_at >= now − 30 天`，按完成时间倒序；不包含指派他人、已完成（open）和回收站项目中的任务；`Task` 增加项目名/分组内部字段，复用现有任务查询。
  - 路由：`GET /api/me/tasks?view=open|done30`；缺省 `open`；非法 view 返回 `400 VALIDATION_FAILED`（`path=view`）；未登录 401。
  - 前端：`MyTasksPage` 替换占位页；未完成五桶（空桶隐藏）、最近 30 天已完成表格、空状态与“去项目页”；支持勾选完成与状态快捷修改；项目名带分组色点；被移出项目成员的任务显示只读，管理员仍按权限矩阵可写。
  - 抽屉：新增 `ProjectDetailRoute` 挂在 `AppShell`，任意页面 `?project=<id>` 打开详情、`&task=<id>` 滚动并高亮该任务 1.2 秒（尊重减少动效）；关闭移除这两个参数并保留原页面状态；项目页点击项目名改为地址参数，刷新后抽屉仍打开。
  - 测试：`internal/domain` 覆盖分桶表；`internal/tasks` 覆盖 AC19 五桶、同桶优先级排序、周日边界、范围排除、done30 的 29/30/31 天边界与倒序、非法 view；`internal/app` 覆盖 HTTP 200/400/401；Vitest 覆盖 TaskWithProject 与 MyTasks 响应校验；E2E 新增“M3-03 我的任务分桶、完成切换与地址参数抽屉”和“M3 闭环”两个用例。
  - 结果：`bun run test` Go 132 个顶层测试函数、Vitest 55；`go test ./internal/... . -count=1` 228 passed / 14 packages；`go test -race` 196 passed / 9 packages；`bun run e2e` 连续两次 Edge/Chrome 34 passed；typecheck、lint（0 errors）、format:check、check:encoding（383 文件）、build:check 通过；Vite 单 chunk 520.88 KB 非阻断警告。
  - 视觉：`docs/reviews/m3-03/my-tasks-1440.png`、`my-tasks-done30-1440.png`、`my-tasks-focus-1440.png`、`my-tasks-empty-1440.png`；对照画板 11。当前日期为周日，截图中“本周内”为空桶隐藏，属预期。
  - 过程说明：服务层与 HTTP 测试先写并记录失败（RED）后实现；E2E 在 UI 完成后补齐。首次稳定性复跑发现完成勾选用 `check()` 与“行立即消失”存在竞态，改为 `click()` 后连续两次通过；其余既有 E2E 无回归。
  - 未验证：1280/1024 截图未采集；侧栏“我的任务”计数属于 M4-02；实时同步与完整冲突交互属于 M5。

## 6. 验证、风险与回退

| 验证 | 方法 | 预期 |
| --- | --- | --- |
| Go 测试 | `go test ./internal/... .`，真实 SQLite 临时库，可替换时钟 | 第 5 节断言全部通过；`go test -race` 覆盖 `tasks`、`logs`、`projects`、`app` |
| 前端 | Vitest：新类型运行时校验、每个新样例有校验函数、分桶与排序展示逻辑 | 通过 |
| E2E | `bun run e2e`（Edge / Chrome） | M3 新用例与既有用例全部通过，连续两次结果一致 |
| 门禁 | `typecheck`、`lint`、`format:check`、`check:encoding`、`test`、`build:check` | 通过；警告如实记录 |
| 视觉 | 画板 07 / 08 / 10 / 11 / 17 截图对照 | 列出一致项与差异 |

风险与回退：

- **抽屉文件过大**：先把任务区、进展区拆成独立组件再加功能，避免单文件继续膨胀；拆分不改变现有行为，以 M2 的 E2E 回归证明。
- **角色计算重复**：`tasks`、`logs` 必须复用 `internal/projectaccess` 的角色与可访问性函数；不得各写一份，也不得反向导入 `projects`。
- **冲突交互**：M3 只给通用冲突提示并刷新；完整覆盖 / 放弃在 M5-03，计划与汇报中如实标注。
- **AC19 依赖服务端“今天”**：测试一律注入时钟，不依赖运行当天的日期。
- **地址参数改造影响项目页**：M3-03 改造后跑 M2 的全部 E2E 回归。
- **预计无 schema 变化**；如需迁移，先停下确认。不新增依赖；不提交 Git。

## 7. 未决问题与审核

| 问题 | 当前事实 / 选项 | 影响 | 阻断 | 谁确认 |
| --- | --- | --- | --- | --- |
| M2-04 亲测与 M2 阶段验收 | 用户 2026-12-06 跳过亲测并验收 M2（B27） | M3 开工 | 否 | 用户 |
| M3 计划 | 本文件 v0.1，projectaccess 方案已修订 | M3 全部 | 否（B28 已确认） | 用户 |
| M2 遗留的“部分测试先行偏差” | M2-01–M2-04 均记录 HTTP / E2E 测试在实现后补齐；M2 验收时已接受 | M3 执行纪律 | 否 | M3 提示词要求 HTTP 测试也先写 |
| `CanDeleteLog` 负责人删自己的进展 | 现实现返回 false，与 API LOG-03 不符；M3-02 按 API 修正 | 进展删除权限 | 否（按已确认的 API 执行） | — |
| 任务就地修改弹层的样式 | 设计稿画板 07 未画出改负责人 / 截止日期的弹层；按 DESIGN 第 5 节下拉与日期组件实现并截图 | 视觉一致性 | 否 | 用户在亲测时确认 |
| 1280 / 1024 截图 | M2 各项均未采集 | 适配证据 | 否 | 建议 M4-03 适配任务统一补齐 |

## 8. 来源基线、执行方式与批准记录

| 资料 | 版本 / 核查日期 | 本次范围 | 已确认依据 |
| --- | --- | --- | --- |
| PRD | v1.0 + CR01–CR03 | F07、F08、F12、F09 分桶、第 3 / 7 / 8 / 9 节相关行、AC09–AC12、AC19 | 用户确认 |
| API | v1.0（含 M1、M2 实现状态标注），2026-12-06 核对 | TSK-01–05、LOG-01–03、PRJ-04 | 用户确认 |
| 数据库 | v1.0 + `0001_init.sql` | 3.7、3.8、4.3 | 用户确认 |
| DESIGN / 设计稿 | v1.0；画板 07 / 08 / 10 / 11 / 17 | 任务区、进展区、任务弹窗、我的任务、确认框 | 用户确认；B3 严格按设计稿 |
| M2 | M2-01–M2-04 跳过亲测（B24–B27），M2 已验收（B27） | 项目详情、权限、风险、成员 | PLAN-M2 |

| 批准标识 | 内容 | 依据 | 限制 | 影响 |
| --- | --- | --- | --- | --- |
| B27 | M2-04 跳过亲测；M2 阶段验收 | 2026-12-06 用户“同意修订，M2-04 跳过亲测并验收 M2，确认 M3 计划” | M2 验收；不自动放行 M3-01 | M2、M3 开工前提 |
| B28 | 确认 M3 计划 v0.1（projectaccess 方案） | 2026-12-06 用户“同意修订，M2-04 跳过亲测并验收 M2，确认 M3 计划” | 仅计划确认；M3-01 仍需单独放行 | M3 计划 |
| B29 | 放行 M3-01 | 2026-12-06 用户“放行 M3-01” | 仅 M3-01；M3-02 起仍需逐项放行 | M3-01 |
| B30 | M3-01 跳过亲测；放行 M3-02 | 2026-12-06 用户“跳过亲测，继续 M3-02” | 仅 M3-02；M3-03 起仍需逐项放行 | M3-01、M3-02 |
| B31 | M3-02 跳过亲测；放行 M3-03 | 2026-12-06 用户“跳过亲测，继续 M3-03” | 仅 M3-03；M4 起仍需另行确认 | M3-02、M3-03 |
| B32 | M3-03 跳过亲测；M3 阶段验收 | 2026-12-06 用户“跳过亲测，验收 M3” | M3 验收；不自动建立或放行 M4-01 | M3、M4 开工前提 |

- 执行方式：一次只执行一个编号；每项完成落盘、汇报、问亲测、等待。行为代码（含 HTTP 接口测试）先写测试并看到失败；视觉按截图对照（沿用 M0-05 例外）；端到端用例可在实现后补齐，但须在汇报中说明。

## 9. 恢复入口与账本

- 当前阶段：阶段 12；M3 已验收（B32）；M3-01–M3-03 均完成并跳过亲测。
- 当前任务：无（M3 完成）；M4 详细计划尚未建立，M4-01 未放行。
- 验收结论（B32）：M3-01–M3-03 完成；AC09（后端）、AC10、AC11、AC12、AC19 与 M3 闭环证据见第 5 节；用户 2026-12-06 跳过亲测并验收 M3。
- 需要用户批准：M4 详细计划（PLAN-M4）与 M4-01 放行。

| 时间 | 任务与状态 | 文件 / 交接 | 实际验证 | 亲测 | 下一任务 |
| --- | --- | --- | --- | --- | --- |
| 2026-12-06 | M3 计划 v0.1 完成并按 projectaccess 方案修订，用户确认（B28）；M2 验收通过（B27） | 本文件、`docs/开发提示词-M3.md`、路线图、CLAUDE.md | 文档自查；对照 PLAN-M2 第 10 节交接与实际代码（`project_write.go` GetDetail、`permissions.go`、`0001_init.sql`、`ProjectsPage.tsx` 抽屉打开方式） | 不适用 | M3-01，未放行 |
| 2026-12-06 | 用户放行 M3-01（B29）；M3-01 完成：任务服务/路由/详情任务区/任务弹窗/AC10；状态“待用户回复（待亲测）” | 第 5.1 实际结果；截图 `docs/reviews/m3-01/` | Go 119 个顶层测试函数、Vitest 51、Go 206 passed/13 packages、race 174、`bun run e2e` 28 passed；手工任务闭环 | 待用户回复 | M3-02，未放行 |
| 2026-12-06 | M3-01 用户跳过亲测；M3-02 放行并完成：进展服务/路由/详情进展区/CanDeleteLog；状态“待用户回复（待亲测）” | 第 5.2 实际结果；截图 `docs/reviews/m3-02/` | Go 125 个顶层测试函数、Vitest 52、Go 213 passed/14 packages、race 181、`bun run e2e` 30 passed | 待用户回复 | M3-03，未放行 |
| 2026-12-06 | M3-02 用户跳过亲测；M3-03 放行并完成：我的任务分桶/已完成切换/地址参数抽屉/定位高亮；用户跳过亲测并验收 M3（B32） | 第 5.3 实际结果；截图 `docs/reviews/m3-03/` | Go 132 个顶层测试函数、Vitest 55、Go 228 passed/14 packages、race 196、`bun run e2e` 最终代码连续两次 34 passed；视觉 4 张 1440 截图 | 跳过亲测（B32） | M4 详细计划待建立，M4-01 未放行 |

## 10. 交给 M4 的产物（M3 验收后）

- 任务与进展服务及路由（TSK-01–05、LOG-01–03）；`domain` 的任务排序与紧迫度分桶函数。
- 详情抽屉任务区、进展区、任务弹窗、我的任务页；地址参数打开详情的方式（M4 总览与看板复用）。
- M4-01 总览“我今天和已逾期的任务”与“逾期任务数”KPI 直接复用 `tasks.Service.Mine` 与同一逾期判定。
- M3 契约样例、E2E 用例与 AC09（后端）、AC10、AC11、AC12、AC19 证据。
- 当前实现状态写回 API.md 与技术设计第 9 节；M3 验收记录在本计划。
