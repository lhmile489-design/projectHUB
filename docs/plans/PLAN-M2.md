# M2 实施计划：分组与项目

> 状态：计划 v0.1 已确认（2026-12-05，B23）；M2-01–M2-04 已完成并跳过亲测（B24–B27）；M2 阶段验收已确认（B27）；M3 计划 v0.1 已确认（B28）；M3-01 已完成待亲测。
> 对应 WORKFLOW 阶段 12；能力 C03。负责人：用户。
> 前置：M0、M1 已验收；[PLAN-M1.md](PLAN-M1.md) 第 10 节交接；M1 的会话中间件、当前用户、成员目录可用。
> 范围：[PRD.md](../PRD.md) v1.0 F04、F05、F06、F09（含 CR01）、F11 的列表视图；[API.md](../API.md) GRP-01–05、PRJ-01、PRJ-03–PRJ-10；[数据库设计.md](../数据库设计.md) 3.4–3.6；设计稿画板 06（项目列表）、07/08（项目详情抽屉）、09（项目弹窗）、14（分组管理）。
> 不包含：看板视图、分组/快捷视图/关键字组合筛选、侧栏计数、条件记忆（M4）；任务与进展 UI（M3）；SSE（M5）；回收站页面与恢复（M6）；总览（M4）。

## 1. 目标、范围与授权

- **目标**：完成“管理员维护分组 → 成员新建/编辑项目 → 项目列表按风险排序 → 项目详情按角色只读/可编辑 → 负责人维护成员与移交”的 M2 业务闭环。
- **用户可观察结果**：管理员可新增/重命名/排序/删除分组；成员可新建项目、编辑自己负责的项目、按风险查看项目列表；负责人/管理员可维护项目成员、移交负责人、移入回收站；非项目成员只能查看详情。
- **本轮允许的操作**：确认计划前只读核对；未获 M2-01 放行前不改业务代码、不新增依赖、不提交 Git。

## 2. 前置资料与现状

| 输入 | 版本 / 实际状态（2026-12-05） | 缺口 | 阻断 |
| --- | --- | --- | --- |
| M1 | 已验收；会话中间件、`auth.UserFromContext`、成员目录、SettingsLayout 可用 | M1 的 A5 非阻断风险未处理 | 否 |
| PRD | v1.0 + CR01–CR03 | 无 | 否 |
| API | v1.0 GRP-01–05、PRJ-01、PRJ-03–PRJ-10 | M2 实现状态 | 否 |
| 数据库 | `0001_init.sql` 已有 groups/projects/project_members/tasks | 预计无需新迁移 | 否 |
| 设计 | 画板 06/07/08/09/14、DESIGN v1.0 | 项目列表/抽屉/弹窗/分组页未实现 | 否 |
| 环境 | Go 1.27.4、Bun、Playwright Edge/Chrome | 无 | 否 |

## 3. 架构与共享契约

### 3.1 包与依赖方向

- `internal/domain`：新增权限纯函数与风险纯函数；不读写数据库。权限函数覆盖 PRD 第 3 节表格每一格；风险函数覆盖 F09/CR01。
- `internal/groups`：分组列表/新增/重命名/排序/删除；依赖 `store`、`domain`。
- `internal/projects`：项目列表、详情、新建/编辑/快捷状态、移入回收站、成员增删、负责人移交；依赖 `store`、`domain`、`members`（成员存在/启用校验）或共享只读查询。
- `internal/app`：注册 GRP/PRJ 路由，管理员/负责人权限在 handler 或 service 事务内校验；不写业务规则。
- 前端：`src/app/pages/{ProjectsPage,ProjectDetailDrawer,ProjectDialog,GroupsPage}.tsx`；`src/api/` 增加分组/项目类型与校验；沿用 M1 `AuthProvider`/`apiFetch`/SessionExpiredDialog。

### 3.2 权限与风险

- 权限矩阵以 PRD 第 3 节对象级权限表为准；纯函数返回 `{editProject, manageMembers, trashProject, editTasks, deleteTask, appendLog, deleteLog, manageGroup}` 等布尔值，服务端逐请求校验，前端只负责显隐。
- 项目角色：`admin`、`owner`、`member`、`viewer`。项目成员变更不增加项目 `version`，但写 `change_log` 让前端刷新权限/成员。
- 风险：按 F09 顺序判定（done → overdue → blocked → unscheduled → urgent → progress risk → soon → normal），显示排序按 CR01（overdue → blocked → urgent → progress risk → soon → unscheduled → normal → done；同级剩余天数少在前，无截止日期在后，再按名称）。
- 时间进度限制 0–100%；“本周”周一至周日；所有日期按服务端时区日历日计算；风险是推导值，不入库。
- 项目列表 `ProjectSummary` 由服务端统一构造；`openTaskCount` 从 tasks 表统计（M2 尚无任务 UI，测试可播种任务）。任务详情/进展在 M2 详情中返回空数组，M3 再接入。

### 3.3 路由与接口

| 方法 | 路径 | 权限 | 说明 |
| --- | --- | --- | --- |
| GET | `/api/groups` | 已登录 | GRP-01 |
| POST | `/api/groups` | 管理员 | GRP-02；`requestId` 幂等 |
| PATCH | `/api/groups/{id}` | 管理员 | GRP-03；`baseVersion` |
| PUT | `/api/groups/order` | 管理员 | GRP-04；完整 id 集合 |
| DELETE | `/api/groups/{id}?moveTo=` | 管理员 | GRP-05；迁移项目后删除 |
| GET | `/api/projects` | 已登录 | PRJ-01；风险排序 |
| GET | `/api/projects/{id}` | 已登录 | PRJ-04；详情 |
| POST | `/api/projects` | 已登录 | PRJ-03；创建者成为负责人/成员 |
| PATCH | `/api/projects/{id}` | 管理员/负责人 | PRJ-05；版本冲突与完成确认 |
| POST | `/api/projects/{id}/quick` | 管理员/负责人 | PRJ-06；本期仅 status |
| POST | `/api/projects/{id}/trash` | 管理员/负责人 | PRJ-07 |
| POST | `/api/projects/{id}/members` | 管理员/负责人 | PRJ-08 |
| DELETE | `/api/projects/{id}/members/{userId}` | 管理员/负责人 | PRJ-09；不能移除负责人 |
| POST | `/api/projects/{id}/owner` | 管理员/负责人 | PRJ-10；新负责人须为启用成员 |

PRJ-02 搜索、VIEW-01 总览、筛选/看板/侧栏计数属于 M4，不在 M2 实现。

### 3.4 数据库

- 复用 `groups`、`projects`、`project_members`、`tasks`；不改 `0001_init.sql`。
- 预计无需新增迁移。若实现中发现字段/约束缺口，必须新增版本化迁移、同步数据库设计并先获用户确认。
- 项目成员变更、分组变更、项目写操作在同一事务写 `change_log`；初始化数据中的 3 个默认分组继续使用。

## 4. 任务清单

| 编号 | 目标与需求 | 修改范围 | 依赖 | 验证与完成条件 | 状态 |
| --- | --- | --- | --- | --- | --- |
| M2-01 | 权限纯函数、分组 API 与设置·分组页（PRD F04、GRP-01–05、画板 14） | `internal/domain/`、`internal/groups/`、`internal/app/`、`src/app/pages/GroupsPage.tsx`、`SettingsLayout`、`src/api/` | M1 验收；M2 计划确认 | 权限表每格有测试；分组 CRUD/排序/删除迁移；至少保留 1 组；Go + Vitest + 页面截图 | 已完成（跳过亲测，B24） |
| M2-02 | 风险函数、PRJ-01 与项目列表（F09/CR01、画板 06） | `internal/domain/risk.go`、`internal/projects/`、`internal/app/`、`src/app/pages/ProjectsPage.tsx`、`src/api/` | M2-01 | AC13–AC16；F09 每行测试；默认风险排序、截止/进度/名称排序；Go + Vitest + Playwright | 已完成（跳过亲测，B25） |
| M2-03 | 项目新建/编辑/快捷状态与项目弹窗（PRJ-03/05/06、画板 09） | `internal/projects/`、`internal/app/`、`src/app/pages/ProjectDialog.tsx`、`AppShell` 新建入口、`src/api/` | M2-02 | AC06–AC08；`requestId` 幂等；完成确认；负责人/创建者入成员；Go + Playwright | 已完成（跳过亲测，B26） |
| M2-04 | 项目详情、成员、负责人移交与移入回收站（PRJ-04/07–10、画板 07/08） | `internal/projects/`、`internal/app/`、`src/app/pages/ProjectDetailDrawer.tsx`、`src/api/` | M2-03 | AC09/AC10；三种角色只读/可编辑；成员变更/移交；非成员只读；Go + Playwright | 已完成（跳过亲测，B27） |

- 一次只放行一个编号；每项完成更新本计划、API/技术设计实现状态和交接证据，然后停下问亲测。

## 5. 关键实现细节与测试断言

### 5.1 M2-01 权限与分组

- 文件：`internal/domain/permissions.go`、`internal/groups/groups.go`、`internal/app/routes_groups.go`、`src/app/pages/GroupsPage.tsx`、`src/app/pages/SettingsLayout.tsx`、`src/api/`。
- 分组：名称 1–20 字符、不区分大小写唯一；新增排最后；重命名 `baseVersion`；排序请求必须恰好包含全部分组 id；删除时若有项目（含回收站）必须提供 `moveTo`，在同一事务迁移后删除；至少保留 1 组。
- 设置页：管理员显示“成员管理/分组管理/个人设置”，成员仍只显示“个人设置”；分组页新增、行内重命名、上下移动/排序、删除确认与迁移目标选择。
- 测试断言（先写、先失败）：
  1. 权限表每一格（管理员/负责人/项目成员/其他成员）纯函数结果与 PRD 第 3 节一致。
  2. 新增分组名称重复（大小写不同）→ `409 NAME_TAKEN`；重命名过期版本 → `409 VERSION_CONFLICT`；排序 id 集合缺失/重复 → `400 VALIDATION_FAILED`、`rule=ids_mismatch`。
  3. 删除最后一个分组 → `409 RULE_VIOLATION`、`rule=last_group`；有项目未给 `moveTo` → `rule=group_has_projects`、`details.projectCount`；提供目标分组后项目（含回收站）全部迁移、分组删除、变更日志写入。
  4. 非管理员调用分组写接口 → `403 FORBIDDEN`；分组列表按 `sort_order` 升序。
  5. 前端分组页截图与画板 14 对照；新增/重命名/排序/删除失败反馈可见。

- 实际结果（2026-12-05）：
  - 后端：`internal/domain/permissions.go` 新增 PRD 第 3 节权限矩阵与任务/进展删除判定；`internal/groups/groups.go`、`internal/app/routes_groups.go` 完成 GRP-01–05；`groups` 依赖 `store`/`domain`/`auth` 的校验类型。
  - 分组：名称 1–20 字符、大小写不敏感唯一；新增 `requestId` 幂等并排最后；重命名 `baseVersion`；排序必须恰好包含全部 id；删除含项目（含回收站）必须 `moveTo`，同事务迁移项目并删除分组；至少保留 1 组；均写变更日志。
  - 前端：`GroupsPage` 新增、行内重命名、上下移动、删除确认/迁移目标；`SettingsLayout` 管理员显示“成员管理/分组管理/个人设置”，成员仍只显示“个人设置”；非管理员访问分组页跳个人设置。
  - 测试：`internal/domain/permissions_test.go` 覆盖权限矩阵每一格与任务/进展删除边界；`internal/groups/groups_test.go`（4 个顶层测试）、`internal/app/groups_test.go`（2 个顶层测试）与 8 个契约样例；`bun run test`：Go 94 个顶层测试函数、Vitest 44 项通过；`go test ./internal/... . -count=1` 160 passed / 10 packages；`go test -race ./internal/auth ./internal/app ./internal/members ./internal/groups ./internal/domain` 128 passed。
  - 视觉：`docs/reviews/m2-01/groups-1440.png`、`group-delete-1440.png`；与画板 14 对照，标签顺序、新增分组、顺序/色标、上移下移、重命名与删除弹窗一致。**关联项目数量列暂未显示**：GRP-01 契约不含项目数，计划在 M2-02 接入 PRJ-01 后补充；本项截图与画板 14 在该列有差异。
  - 手工：新增“基础设施专项”、上移、打开删除弹窗并删除；分组顺序和列表刷新正常；最后 1 组/含项目分组的规则由 Go 测试覆盖。
  - 未验证：分组页 Playwright 用例未新增（本项验证为 Go + Vitest + 手工截图）；项目数量列待 M2-02；非管理员真实浏览器跳转仅代码/后端 403 覆盖。
  - 过程说明：`internal/groups/groups_test.go` 先写并记录编译失败（RED）后实现；`internal/app/groups_test.go` 的 HTTP 断言在路由接通后补齐，属部分测试先行偏差，需在亲测结论中一并确认。

### 5.2 M2-02 风险与项目列表

- 文件：`internal/domain/risk.go`、`internal/projects/projects.go`（列表/摘要）、`internal/app/routes_projects.go`、`src/app/pages/ProjectsPage.tsx`、`src/api/`。
- 风险按 F09 顺序判定；显示按 CR01；`ProjectSummary` 包含 `id/name/groupId/status/progress/startDate/dueDate/owner/memberIds/tags/openTaskCount/risk/updatedAt/version`；`today/weekStart/weekEnd` 由服务端返回。
- 列表：项目表格（项目、分组、状态、负责人、进度、截止、剩余、风险、未完成任务数）；默认风险排序；支持截止日期/进度/名称排序。**M2 不实现**分组/快捷视图/关键字组合筛选、侧栏计数、看板视图，留给 M4。
- 测试断言（先写、先失败）：
  1. AC13：今天 2026-10-08、阻塞且截止 2026-10-06 → `overdue`，理由含“已超过截止日期 2 天”。
  2. AC14：开始 2026-09-01、截止 2026-10-31、进度 10%、今天 2026-10-08 → 时间进度约 62%、`progress_risk`。
  3. AC15：同 AC14 但状态 paused → 不判 progress risk，结果 normal（按 F09 顺序）。
  4. AC16：今天为周日时“本周到期”只含今天到周日，周一到期不计入；时间进度边界 0/100% 与无截止日期。
  5. F09 判定表每一行至少一条表驱动测试；CR01 全等级排序与同级剩余天数/名称次序。
  6. PRJ-01 返回全部未删除项目（含 done）、按风险排序；非项目成员也能看到项目。
  7. 前端列表默认风险排序，三种排序切换后顺序正确；空列表显示空状态；截图与画板 06 对照。

- 实际结果（2026-12-05）：
  - 后端：`internal/domain/risk.go` 完成 F09 判定、CR01 排序、本周到期与 attention/danger 辅助函数；`internal/projects/projects.go` 完成 PRJ-01 ProjectSummary（owner/memberIds/tags/openTaskCount/risk/updatedAt/version）与风险排序；`GET /api/projects` 已接入。
  - 前端：`ProjectsPage` 替换 `/projects` 占位页，展示项目、分组、状态、负责人、进度、截止、剩余、风险、未完成任务；默认风险排序，可切换截止/进度/名称；`GroupsPage` 增加“关联项目（未删除）”计数（通过 PRJ-01 计算，回收站项目不计入）。
  - 测试：`internal/domain/risk_test.go` 覆盖 AC13–AC16、F09 每行、CR01 排序与本周到期边界；`internal/projects/projects_test.go` 覆盖摘要字段、成员、标签、openTaskCount 与风险排序；`internal/app/projects_test.go` 覆盖 HTTP 列表/401；新增 `projects-list-200` fixture 与 E2E“M2-02 项目列表按风险排序”。
  - `bun run test`：Go 100 个顶层测试函数、Vitest 45 项通过；`go test ./internal/... . -count=1` 177 passed / 11 packages；`go test -race ./internal/auth ./internal/app ./internal/members ./internal/groups ./internal/domain ./internal/projects` 145 passed；`bun run e2e` Edge/Chrome 22 passed。
  - 视觉：`docs/reviews/m2-02/projects-1440.png`；与画板 06 对照，项目表格列、风险徽标、进度/剩余/状态/负责人显示一致。分组看板/筛选/关键字/视图切换按计划留给 M4，本页未显示。
  - 手工：临时种子 5 个项目，列表按已逾期 → 进度风险 → 未排期 → 正常 → 已完成排序；分组页显示各分组未删除项目数。
  - 未验证：项目列表筛选/搜索/看板/侧栏计数（M4）；项目创建/编辑/详情（M2-03/M2-04）；分组页“关联项目”不含回收站项目；1280/1024 截图未采集。
  - 过程说明：`internal/domain/risk_test.go` 与 `internal/projects/projects_test.go` 先写并记录编译失败（RED）后实现；HTTP 测试在路由接通后补齐，属部分测试先行偏差，需在亲测结论中一并确认。

### 5.3 M2-03 项目新建与编辑

- 文件：`internal/projects/projects.go`、`internal/app/routes_projects.go`、`src/app/pages/ProjectDialog.tsx`、`src/app/AppShell.tsx`（新建项目入口）、`src/app/pages/ProjectsPage.tsx`、`src/api/`。
- 新建：`requestId` 幂等；名称在未删除项目中不区分大小写唯一；默认分组/负责人/日期/进度；负责人和创建者（若不同）都写入 `project_members`；写 `project/create` 变更日志；返回 ProjectDetail。
- 编辑：只提交改过字段 + `baseVersion`；名称唯一/日期/链接/标签校验；状态改 done 且有未完成任务时 `409 NEEDS_CONFIRM`（`openTaskCount`），带 `confirmOpenTasks` 后完成并进度 100；从 done 改回其他状态进度保持 100；负责人变更按 PRJ-05/10 规则。
- 快捷改状态：PRJ-06，不比较版本，版本 +1；done 确认规则相同。
- 测试断言（先写、先失败）：
  1. AC06 同名仅大小写不同 → `409 NAME_TAKEN`，不写第二行。
  2. AC07 `javascript:` 链接 → `400 VALIDATION_FAILED`、`path=link`，不保存。
  3. AC08 截止早于开始 → `400`、`path=dueDate`，不保存。
  4. 同一 `requestId` 重发 → 返回同一项目、只建一行；负责人/创建者均为成员（CR03）。
  5. 有未完成任务时改 done 未确认 → `409 NEEDS_CONFIRM`、`openTaskCount`；确认后 done/进度 100；改回 active 进度仍 100。
  6. 编辑过期 `baseVersion` → `409 VERSION_CONFLICT` + `latest`；快捷状态不做版本比较。
  7. 前端项目弹窗新建/编辑成功刷新列表；重复提交防抖；错误字段与输入保留；截图与画板 09 对照。

- 实际结果（2026-12-05）：
  - 后端：新增 `internal/projects/project_write.go`。`POST /api/projects` 完成默认值、名称唯一（未删除项目、忽略大小写）、`requestId` 幂等、负责人/创建者入成员、`project/create` 变更日志；`PATCH /api/projects/{id}` 完成部分字段更新、`baseVersion` 冲突、名称/日期/链接/标签校验、负责人必须是项目成员、状态改 done 的 `NEEDS_CONFIRM`；`POST /api/projects/{id}/quick` 完成快捷状态与同一确认规则；`GET /api/projects/{id}` 返回 ProjectDetail 基础结构（members/tasks/logs，M2 tasks/logs 为空，M2-04 扩展成员操作）。
  - 前端：`ProjectDialog` 支持新建与编辑，字段为名称、分组、状态、负责人、开始/截止日期、进度、链接、标签、说明；顶部“新建项目”入口打开弹窗；列表行内铅笔按管理员/负责人显示；状态列改为快捷状态选择；完成确认使用应用内确认框；错误字段保留输入并显示服务端/客户端校验信息。
  - 契约：新增 `project-detail-200`、`project-update-200`、`project-create-409` fixture；前端 `ProjectDetail`/`ProjectPermissions`/`ProjectMember` 运行时校验。
  - 测试：`internal/projects/project_write_test.go` 覆盖 AC06–AC08、幂等、负责人/创建者成员、版本冲突、done 确认、快捷状态、负责人非成员；`internal/app/project_write_test.go` 覆盖 HTTP 201/400/409、幂等、done 确认与快捷状态；`internal/app/projects_test.go` 的 detail fixture 使用项目成员种子；E2E“M2-03 新建、校验、编辑与快捷状态”覆盖页面闭环。
  - `bun run test`：Go 106 个顶层测试函数、Vitest 48 项通过；`go test ./internal/... . -count=1` 186 passed / 11 packages；`go test -race ./internal/auth ./internal/app ./internal/members ./internal/groups ./internal/domain ./internal/projects` 154 passed；`bun run e2e` Edge/Chrome 24 passed。
  - 视觉：`docs/reviews/m2-03/project-dialog-1440.png`（画板 09 字段与弹窗结构）、`projects-created-1440.png`、`projects-quick-status-1440.png`。项目表格行内编辑按钮与快捷状态为 M2-03 功能入口，画板 06 原表格无此控件，属必要交互差异。
  - 手工：全新数据目录初始化 → 顶部新建项目 → 创建成功列表刷新 → 编辑名称/进度 → 快捷状态选择；重复名称、`javascript:` 链接、截止早于开始均被拦截；E2E 覆盖同样路径。
  - 未验证：项目详情抽屉/成员增删/负责人移交/移入回收站（M2-04）；任务与进展为空数组，M3 接入；快速状态 done 的未完成任务确认已用 Go 测试播种任务验证，页面暂无任务 UI 可手工触发；1280/1024 截图未采集。
  - 过程说明：`internal/projects/project_write_test.go` 与 `internal/app/project_write_test.go` 在服务/路由实现后补齐；服务测试先于 HTTP 路由，属于部分测试先行偏差，需在亲测结论中确认。

### 5.4 M2-04 项目详情、成员与移交

- 文件：`internal/projects/projects.go`、`internal/app/routes_projects.go`、`src/app/pages/ProjectDetailDrawer.tsx`、`src/app/pages/ProjectsPage.tsx`、`src/api/`。
- 详情：ProjectSummary + description/link/members/tasks/logs/role/permissions/审计；M2 tasks/logs 返回空数组（M3 接入）；回收站项目返回 404 + `trashedBy`。
- 成员：添加 1–20 个启用成员；已是成员忽略；移除成员不能移除负责人，未完成任务保留指派；负责人移交必须为启用项目成员，原负责人保留为成员；成员变化写变更日志但不增加项目 version。
- 权限：管理员/负责人可编辑、管理成员、移入回收站；项目成员可编辑任务/追加进展（M3 接入）；其他成员 viewer 只读；非项目成员直接调用写接口 `403 FORBIDDEN`。
- 移入回收站：管理员/负责人；项目及任务/进展从列表/统计消失；M2 只实现动作与 404 语义，回收站页面/恢复 M6。
- 测试断言（先写、先失败）：
  1. AC09：非项目成员打开详情只读；直接调用写接口 403，数据不变。
  2. AC10：成员 C 有 2 个未完成任务，负责人移除 C → 确认所需数量可由详情计算；移除后 C 失去编辑权限，任务仍指派给 C 且 `assigneeInProject=false`（Task API M3 补）。
  3. 移除负责人 → `409 RULE_VIOLATION`、`rule=remove_owner`；添加已停用成员 → 400；负责人移交非项目成员 → `409 owner_not_member`。
  4. 负责人移交后原负责人仍在成员列表；成员增删写 change_log 且项目 version 不变。
  5. 回收站项目详情 404 + `details.trashedBy`；前端关闭抽屉并提示。
  6. 三种角色抽屉（管理员/负责人、项目成员、其他成员）按 DESIGN 第 6 节显示/隐藏操作；截图与画板 07/08 对照。

- 实际结果（2026-12-05）：
  - 后端：新增 `internal/projects/project_members.go` 与 `internal/app/routes_project_members.go`。`POST /api/projects/{id}/members` 添加 1–20 名启用成员、忽略已有成员、写 `project_member/create` 日志且不增加项目 version；`DELETE /api/projects/{id}/members/{userId}` 拒绝移除负责人（`remove_owner`）、被移除者的任务指派保留；`POST /api/projects/{id}/owner` 要求目标是启用项目成员，原负责人保留成员，项目 version +1；`POST /api/projects/{id}/trash` 软删除并写 `project/trash`，详情返回 `404 NOT_FOUND` + `details.entity=project` + `trashedBy`。
  - 详情：`GET /api/projects/{id}` 返回 members（负责人首位）、role/permissions、审计；tasks/logs 按计划为空数组（M3 接入）。非项目成员 GET 为 viewer，写接口 `403 FORBIDDEN`；项目成员可读，管理员/负责人可管理。
  - 前端：新增 `ProjectDetailDrawer`，项目名可打开抽屉；展示关键信息、风险条、任务/进展空态、成员 pills；管理员/负责人显示编辑、移入回收站、添加成员、移除成员、移交负责人；项目成员和 viewer 按权限隐藏操作；回收站确认后关闭抽屉并刷新列表；viewer 显示“你不是项目成员，只能查看”。
  - 契约修正：PRJ-06 快捷状态请求改为文档约定的 `{"field":"status","value":"..."}`（M2-03 曾用 `{"status":"..."}`），前后端与测试已同步。
  - 测试：`internal/projects/project_members_test.go` 覆盖添加/重复忽略/成员日志/移除负责人/移除成员/移交/回收站/trashedBy；`internal/app/project_members_test.go` 覆盖 HTTP 成员、移除、移交、回收站 404 详情、非成员写 403；E2E“M2-04 项目详情、成员、移交与只读权限”覆盖管理员/负责人/viewer 三种形态与回收站入口。
  - `bun run test`：Go 110 个顶层测试函数、Vitest 50 项通过；`go test ./internal/... . -count=1` 192 passed / 11 packages；`go test -race ./internal/auth ./internal/app ./internal/members ./internal/groups ./internal/domain ./internal/projects` 160 passed；`bun run e2e` Edge/Chrome 26 passed。
  - 视觉：`docs/reviews/m2-04/project-drawer-admin-1440.png`、`project-drawer-members-1440.png`；对照画板 07。viewer 形态由 E2E 覆盖，未单独截图。
  - 手工：创建项目 → 打开详情 → 添加李四 → 移交负责人；列表负责人更新；抽屉成员/权限刷新；E2E 覆盖移除、回收站与 viewer 只读。
  - 未验证：AC10 的“确认弹窗显示未完成任务数”需要任务 UI，M2 任务/进展为空数组，完整 AC10 在 M3 回归；回收站页面/恢复/彻底删除属于 M6；成员变化不增加项目 version 已由测试确认；1280/1024 截图未采集。
  - 过程说明：`project_members_test.go` 先写并记录编译失败（RED）后实现；HTTP 与 E2E 在实现后补齐，属于部分测试先行偏差，需在亲测结论中确认。

## 6. 验证、风险与回退

| 验证 | 方法 | 预期 |
| --- | --- | --- |
| Go 测试 | `go test ./internal/... .`，真实 SQLite 临时库 | 权限/风险/分组/项目规则通过 |
| 前端 | Vitest 类型/fixtures/纯函数；页面构建 | 通过 |
| E2E | Playwright Edge/Chrome；M2 新建/编辑/详情/成员/AC06–AC10 | 通过 |
| 门禁 | `typecheck`、`lint`、`format:check`、`check:encoding`、`test`、`build:check` | 通过；warning 如实记录 |
| 手工 | 分组维护、新建/编辑项目、详情三种角色、成员增删/移交、移入回收站 | 记录实际结果与截图 |

风险与回退：
- 项目/任务版本冲突：编辑只写改过字段，`baseVersion` 不符返回 latest；覆盖保存以 latest.version 重提。
- 分组删除迁移：同一事务迁移含回收站项目后删除；测试真并发/事务回滚。
- 任务表在 M2 尚无 UI：`openTaskCount`/完成确认需用测试播种任务验证；M3 接入任务 UI 后回归。
- 项目列表筛选/看板/侧栏计数属于 M4；M2 不提前实现，避免范围膨胀。
- 若发现 schema 缺口，新增迁移并同步数据库设计，先获用户确认。
- 不新增依赖；不修改 `0001_init.sql`；不提交 Git。

## 7. 未决问题与审核

| 问题 | 当前事实 / 选项 | 影响 | 阻断 | 谁确认 |
| --- | --- | --- | --- | --- |
| M2 计划 | 本文件 v0.1 | M2 全部 | 是 | 用户 |
| M2-04 亲测 / M2 阶段验收 | 已确认：M2-04 跳过亲测，M2 验收通过（B27） | M2 收尾 | 否 | 用户 |
| 项目列表筛选/看板 | 明确留给 M4（路线图 M4-02） | M2 列表范围 | 否 | 用户确认本计划 |
| 任务/进展在详情中的空态 | M2 返回空数组，M3 接入 | 详情展示 | 否 | 用户确认本计划 |
| 权限函数边界 | 以 PRD 第 3 节表格为准；M2 覆盖项目/成员/分组，任务/进展函数先落纯函数、M3 接入 | 实现范围 | 否 | 用户确认本计划 |

## 8. 来源基线、执行方式与批准记录

| 资料 | 版本 / 核查日期 | 本次范围 | 已确认依据 |
| --- | --- | --- | --- |
| PRD | v1.0 + CR01–CR03，2026-12-04 | F04/F05/F06/F09、F11 列表 | 用户确认 |
| API | v1.0，2026-12-04 | GRP-01–05、PRJ-01、PRJ-03–10 | 用户确认 |
| 数据库 | v1.0 + 0001_init.sql | groups/projects/project_members/tasks | 用户确认 |
| DESIGN | v1.0 | 画板 06/07/08/09/14、DESIGN 第 6 节 | 用户确认 |
| M1 | 已验收，2026-12-05 | 会话/成员目录/SettingsLayout | PLAN-M1 B22 |

| 批准标识 | 内容 | 依据 | 限制 | 影响 |
| --- | --- | --- | --- | --- |
| B22 | M1 验收；继续 M2 | 2026-12-05 用户“跳过亲测，验收 M1，继续 M2” | M2 计划仍需确认；M2-01 未放行 | M1、M2 |
| B23 | 确认 M2 计划 v0.1；放行 M2-01 | 2026-12-05 用户“确认 M2 计划，放行 M2-01” | 仅 M2-01；M2-02 起仍需逐项放行 | M2-01 |
| B24 | M2-01 跳过亲测；放行 M2-02 | 2026-12-05 用户“跳过亲测，继续 M2-02” | 仅 M2-02；M2-03 起仍需逐项放行 | M2-01、M2-02 |
| B25 | M2-02 跳过亲测；放行 M2-03 | 2026-12-05 用户“跳过亲测，继续 M2-03” | 仅 M2-03；M2-04 起仍需逐项放行 | M2-02、M2-03 |
| B26 | M2-03 跳过亲测；放行 M2-04 | 2026-12-05 用户“跳过亲测，继续 M2-04” | 仅 M2-04；M2 收尾验收需另确认 | M2-03、M2-04 |
| B27 | M2-04 跳过亲测；M2 阶段验收 | 2026-12-06 用户“同意修订，M2-04 跳过亲测并验收 M2，确认 M3 计划” | M2 阶段验收；不自动放行 M3-01 | M2-04、M2 |
| B28 | 确认 M3 计划 v0.1 | 2026-12-06 用户“同意修订，M2-04 跳过亲测并验收 M2，确认 M3 计划” | 仅计划确认；M3-01 仍需单独放行 | M3 计划 |

- 执行方式：一次只执行一个编号；每项完成落盘、汇报、问亲测、等待。行为代码测试先行；视觉按 DESIGN 截图对照（沿用 M0-05 例外）。

## 9. 恢复入口与账本

- 当前阶段：阶段 12 M2 已验收；M2-01–M2-04 均跳过亲测；M3 计划 v0.1 已确认（B28），M3-01 已完成待亲测。
- 当前任务：等待用户单独放行 M3-01。
- 改动文件：本计划与 M1 验收状态同步；无业务代码。
- 需要用户批准：M3-01 放行。

| 时间 | 任务与状态 | 文件/交接 | 实际验证 | 亲测 | 下一任务 |
| --- | --- | --- | --- | --- | --- |
| 2026-12-05 | M2 计划 v0.1 完成，待确认 | 本文件、路线图、CLAUDE、README | 文档自查 | 不适用 | M2-01，未放行 |
| 2026-12-05 | 用户确认 M2 计划 v0.1；M2-01 放行 | 本计划 B23 | 用户原话“确认 M2 计划，放行 M2-01” | 不适用 | M2-01，进行中 |
| 2026-12-05 | M2-01 完成：权限矩阵、分组 API/页面；状态“待用户回复（待亲测）” | 第 5.1 实际结果；截图 `docs/reviews/m2-01/` | `bun run typecheck`、lint、format、encoding、`bun run test`（Go 94 个顶层测试函数 + Vitest 44）、Go 160 passed/10 packages、race 128、`bun run build:check`；手工新增/排序/删除分组 | 待用户回复 | M2-02，未放行 |
| 2026-12-05 | M2-01 用户跳过亲测；M2-02 放行并完成：风险函数、PRJ-01、项目列表；状态“待用户回复（待亲测）” | 第 5.2 实际结果；截图 `docs/reviews/m2-02/` | Go 100 个顶层测试函数、Vitest 45、Go 177 passed/11 packages、race 145、`bun run e2e` 22 passed；手工种子项目风险排序 | 待用户回复 | M2-03，未放行 |
| 2026-12-05 | M2-02 用户跳过亲测；M2-03 放行并完成：新建/编辑/快捷状态、项目弹窗；状态“待用户回复（待亲测）” | 第 5.3 实际结果；截图 `docs/reviews/m2-03/` | Go 106 个顶层测试函数、Vitest 48、Go 186 passed/11 packages、race 154、`bun run e2e` 24 passed；手工新建/编辑/快捷状态 | 待用户回复 | M2-04，未放行 |
| 2026-12-05 | M2-03 用户跳过亲测；M2-04 放行并完成：详情/成员/移交/回收站入口；状态“待用户回复（待亲测）” | 第 5.4 实际结果；截图 `docs/reviews/m2-04/` | Go 110 个顶层测试函数、Vitest 50、Go 192 passed/11 packages、race 160、`bun run e2e` 26 passed；手工详情/添加/移交 | 待用户回复 | M2 阶段验收，未确认；M3 未放行 |
| 2026-12-06 | M2-04 用户跳过亲测，M2 验收通过；M3 计划 v0.1 确认（B27、B28） | 本计划第 8 节；PLAN-M3 修订为 projectaccess 方案 | 用户原话；M2 既有验证证据 | 跳过亲测 | M3-01，未放行 |

## 10. 交给 M3 的产物（完成时更新）

- 已交接（M2-01）：`domain.ProjectPermissions`/`ProjectPermissionsFor`/`CanDeleteTask`/`CanDeleteLog`；`groups.Service` 与 GRP-01–05；`GroupsPage`、SettingsLayout 分组标签。
- 已交接（M2-02）：`domain.CalculateRisk`/`RiskLess`/`DueThisWeek`/`IsAttention`/`IsDanger`；`projects.Service.List` 与 `GET /api/projects`；`ProjectsPage`；项目列表 fixture 与 E2E 风险排序。
- 已交接（M2-03）：`projects.Create/Update/QuickStatus/GetDetail`；`POST /api/projects`、`PATCH /api/projects/{id}`、`POST /api/projects/{id}/quick`、`GET /api/projects/{id}`；`ProjectDialog`、顶部新建入口、行内编辑与快捷状态；project detail/update/create-409 fixtures 与 E2E 新建/校验/编辑/快捷状态。
- 已交接（M2-04）：`projects.AddMembers/RemoveMember/TransferOwner/Trash` 与 `TrashedError`；PRJ-07–10 路由；`ProjectDetailDrawer`；成员/回收站 fixtures 与 E2E 三种角色形态。M3 接手任务/进展空数组和 AC10 的未完成任务确认。
- M3 计划已确认（B28）；M3-01 尚未放行。
- 权限纯函数、风险函数与 ProjectSummary/ProjectDetail 构造。
- groups/projects 服务与 GRP-01–05、PRJ-01、PRJ-03–10 路由。
- 分组管理页、项目列表、项目弹窗、项目详情抽屉与成员管理。
- M2 契约样例、E2E 用例与 AC06–AC10、AC13–AC16 证据。
- 当前实现状态写回 API.md 与技术设计第 9 节；M2 验收记录在本计划。
