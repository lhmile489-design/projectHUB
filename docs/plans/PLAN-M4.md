# M4 实施计划：总览与项目视图

> 状态：**计划 v0.1 已确认**（2026-12-06 用户“确认 M4 计划 v0.1，第 7 节三项按建议”；路线调整 M4 拆为 4 项此前已确认）；第 7 节三项按建议执行。**M4-01–M4-04 均已完成并跳过亲测；应用图标已按 B38 替换；M4 已由用户验收（B39）；M5 未放行**。
> 对应 WORKFLOW 阶段 12（业务切片）；能力 C05（技术设计第 9 节）。负责人：用户。执行：写代码 agent，提示词见 [开发提示词-M4.md](../开发提示词-M4.md)。
> 前置：M3 已验收（[PLAN-M3.md](PLAN-M3.md) B32）；M4 计划已确认（B34）；M4-01 已放行（B35）。
> 范围：[PRD.md](../PRD.md) v1.0 F10 总览（含 CR02）、F11 分组看板 / 组合筛选 / 关键字搜索 / 侧栏计数 / 条件记忆、第 8 节空状态与无结果、第 10 节性能与兼容；AC17、AC18、AC27（总览首屏与保存两项）。[API.md](../API.md) VIEW-01、PRJ-01、PRJ-02。设计稿画板 04 / 04b（总览）、05 / 05b / 05c（分组看板，含 1024 收起侧栏）、06（列表，补筛选栏）、17（空状态）。[DESIGN.md](../../DESIGN.md) 第 4 节布局与断点、第 7 节快捷键。
> 不包含：实时推送与“他人变更 ≤ 5 秒可见”（M5，AC27 第三项）；冲突弹窗（M5-03）；回收站页面与侧栏“回收站”计数（M6）；P1 的状态看板、图表、日历、时间线（M8）。

## 1. 目标、范围与授权

- **目标**：完成“打开总览一眼看到风险 → 点 KPI 或侧栏进入项目页并带上对应筛选 → 在分组看板 / 列表中组合筛选与搜索 → 刷新后条件仍在”的 M4 闭环，并在 PRD 规模上限数据下证明总览首屏与保存性能达标。
- **用户可观察结果**：
  - 总览（首页）显示一句话结论、6 张 KPI、需关注项目（最多 10 条）、本周到期项目、我今天和已逾期的任务；数字与项目页实际筛选结果一致（AC17）。
  - 项目页可在“分组看板 / 列表”间切换；分组、快捷视图、关键字三者同时生效；侧栏显示各分组与快捷视图的实时计数；刷新后视图与条件保留（AC18）。
  - 顶栏全局搜索与 `/`、`N` 快捷键可用。
  - 1280 与 1024 宽度下布局按设计稿适配（1024 侧栏收起为图标栏）。
  - 规模上限数据下：总览首屏 ≤ 2 秒；保存 p95 ≤ 1 秒（AC27 前两项、G06）。
- **本轮允许的操作**：计划确认与 M4-01 放行前只读核对；不改业务代码、不新增依赖、不提交 Git。

**路线调整（已确认，2026-12-06 用户“同意拆成 4 项”）**：路线图把“分组看板 + 组合筛选 + 关键字搜索 + 侧栏计数 + 条件记忆”放在一个任务 M4-02 中，按 M2、M3 的任务粒度明显过大，单次难以独立验证。建议拆为：M4-02 筛选、搜索、条件记忆与侧栏计数（在现有列表视图上完成）；M4-03 分组看板视图；原 M4-03“适配与性能”顺延为 M4-04。M4 的目标、交付与验收不变，只是多一次停下验收的节点。路线图第 2 节任务表与第 4 节路线变更记录已同步。

## 2. 前置资料与现状（2026-12-06 核对）

| 输入 | 实际状态 | 缺口 | 阻断 |
| --- | --- | --- | --- |
| M3 | 已验收（B32）；任务、进展、我的任务、地址参数打开抽屉（`?project=&task=`）可用 | 无 | 否 |
| 项目列表 | `projects.Service.List` 返回全部未进回收站项目的 `ProjectSummary`（含 `groupId`、`owner`、`memberIds`、`openTaskCount`、`risk`）与 `today`、`weekStart`、`weekEnd`，已按 CR01 排序；`ProjectsPage` 只有列表视图，排序用组件状态，无筛选、无搜索、无条件记忆 | 筛选、搜索、看板、记忆 | 否 |
| 风险与统计函数 | `domain.CalculateRisk`、`RiskLess`、`DueThisWeek`、`IsAttention`、`IsDanger` | CR02 统计与结论函数 | 否 |
| 我的任务 | `tasks.Service.Mine(ctx, actor, view)`，分桶含 `overdue`、`today` | 无 | 否 |
| 总览页 | `/` 仍是占位页（`App.tsx` 的 `PlaceholderPage title="总览"`） | 全部 | 否 |
| 侧栏 | `AppShell` 只有主导航，无分组区、快捷视图区与计数（M0-05 按“不造假数据”刻意留空） | 计数与分区 | 否 |
| 快捷键 | `AppShell` 已有一处 `keydown` 监听（需核对现有用途） | `/`、`N` | 否 |
| 性能脚本 | `scripts/perf/main.go`（`-tags perf`）仍是 M0 骨架，不用真实 schema | M4-04 重写 | 否 |
| 门禁 | G06 标“部分接入” | M4-04 完成接入 | 否 |
| 环境 | Go 1.27.4、Bun、Playwright Edge / Chrome | 无 | 否 |

## 3. 架构与共享契约

### 3.1 包与依赖方向

- `internal/domain`：新增 `overview.go` 纯函数——KPI 统计、一句话结论种类与数字（CR02）、快捷视图判定（与前端规则同一定义，见 3.2）。
- `internal/views`（新）：`Overview(ctx, actor) (Overview, error)`，复用 `projects.Service.List` 的摘要与 `tasks.Service.Mine` 的分桶，不另写 SQL 统计风险；关键字搜索 `Search(ctx, q) ([]int64, error)`。
- `internal/app`：注册 `GET /api/overview`、`GET /api/projects/search`。
- 前端：`src/app/pages/OverviewPage.tsx`；`src/app/pages/projects/`（拆出 `ProjectFilters.tsx`、`ProjectsListView.tsx`、`ProjectsKanbanView.tsx`）；`src/app/projectFilters.ts`（快捷视图判定、计数、条件读写，纯函数）；`AppShell` 的分组区、快捷视图区、计数与全局搜索；`src/api/` 增加 Overview、Search 类型与运行时校验。

### 3.2 统一口径（Go 与前端必须一致，测试对拍）

前端只用 PRJ-01 响应字段做简单比较，不重算风险；Go 侧在 `internal/domain` 用同一定义计算 VIEW-01。

| 名称 | 判定（对每个未进回收站的项目） |
| --- | --- |
| 需关注 | `risk.level` ∈ {`overdue`, `blocked`, `urgent`, `slipping`, `soon`} |
| 危险 | `risk.level` ∈ {`overdue`, `blocked`, `urgent`} |
| 关注 | `risk.level` ∈ {`slipping`, `soon`} |
| 已逾期 | `risk.level == "overdue"` |
| 本周到期 | `status != "done"` 且 `today ≤ dueDate ≤ weekEnd`（不含已逾期；AC16） |
| 有未完成任务 | `openTaskCount > 0` |
| 我负责的 | `owner.id == 当前用户` |
| 我参与的 | `memberIds` 包含当前用户（负责人本身也是成员，因此包含我负责的） |
| 已完成 | `status == "done"` |
| 进行中项目（KPI） | `status == "active"` |
| 平均进度（KPI 与看板分区头，CR02） | `status != "done"` 的项目 `progress` 平均，四舍五入取整；没有则 `null`（显示“—”） |
| 逾期任务（KPI） | 未完成且 `due_date < today`、所属项目未进回收站的任务数，以及这些任务分布的项目数 |
| 我的未完成任务（KPI） | `tasks.Service.Mine(open)` 五个桶之和；其中逾期、今天到期分别计数 |

**一句话结论（PRD F10、CR02）**：

| 种类 | 条件 | 文案 |
| --- | --- | --- |
| `empty` | 没有项目 | 引导“新建项目”（画板 17 空状态） |
| `overdue` | 已逾期数 > 0 | “N 个项目里 X 个已逾期、Y 个需要马上处理”（X = 已逾期数，Y = 危险数，含 X） |
| `attention` | 无逾期但需关注数 > 0 | “N 个项目整体在跑，X 个需要盯一下，本周到期 Y 个”（X = 需关注数，Y = 本周到期数） |
| `normal` | 其余 | “N 个项目节奏正常，平均进度 X%”（平均进度为 `null` 时写“—”） |

N = 未进回收站的项目总数。文案由前端按 `conclusion` 拼接，数字全部来自服务端。

### 3.3 路由与接口

| 方法 | 路径 | 权限 | 说明 |
| --- | --- | --- | --- |
| GET | `/api/overview` | 已登录 | VIEW-01；字段见 API.md：`today`、`weekStart`、`weekEnd`、`kpis.*`、`conclusion`、`attention.items`（≤ 10，CR01 排序）、`attention.total`、`dueThisWeek`、`myTasks`（我的逾期 + 今天到期任务，TaskWithProject） |
| GET | `/api/projects/search?q=` | 已登录 | PRJ-02；`q` 去空白后 1–100 字符，否则 `400 VALIDATION_FAILED`（`path == "q"`）；范围：项目名、分组名、负责人显示名、说明、标签、最近一条进展、未完成任务标题；不区分大小写；`LIKE` 参数化并转义 `%`、`_`、`\`；返回 `{"ids": [...]}`，不含回收站项目 |
| GET | `/api/projects` | 已登录 | PRJ-01，不改 |

### 3.4 前端

- **总览页**（画板 04 / 04b）：页头“总览”与服务端日期（`today`、ISO 周数、`weekStart`–`weekEnd`，周数在前端由 `today` 计算）；结论条（种类徽标 + 文案 + “筛选需关注项目 (N)”链接）；6 张 KPI 卡；左栏需关注项目（≤ 10 条，`attention.total > 10` 时显示“查看全部”）；右栏本周到期、我今天和已逾期的任务（复选框直接完成，链接“查看全部我的任务 (N)”）。项目名点击用 M3 的地址参数打开详情抽屉（`?project=`）。空数据显示画板 17 的“还没有任何项目”空状态与“新建项目”。
- **KPI 点击映射**（PRD F10“点击 KPI 跳到项目页并应用对应筛选”，以设计稿画板 04 的链接为准）：

  | KPI | 跳转 |
  | --- | --- |
  | 进行中项目 | `/projects`（不带快捷视图；见第 7 节未决问题） |
  | 需关注项目 | `/projects?quick=attention` |
  | 本周到期项目 | `/projects?quick=dueThisWeek` |
  | 逾期任务 | `/projects?view=list&sort=due`（无对应快捷视图；见第 7 节） |
  | 我的未完成任务 | `/my-tasks` |
  | 平均进度 | 不可点击 |

- **筛选条件模型**：地址参数是唯一来源——`view`（`kanban` / `list`，缺省 `kanban`）、`group`（分组 id 或空）、`quick`（`attention` / `overdue` / `dueThisWeek` / `hasOpenTasks` / `mine` / `participating` / `done` 或空）、`q`（关键字）、`sort`（列表视图：`risk` / `due` / `progress` / `name`，缺省 `risk`）。条件变化时写入地址并保存到 `localStorage`（键含当前用户 id，如 `ph:projects:<userId>`）；进入 `/projects` 且地址没有任何条件参数时，从 `localStorage` 恢复（AC18“刷新后保留”）。`project` / `task` 参数（详情抽屉）不参与保存。
- **三者同时生效**：结果 = 分组过滤 ∩ 快捷视图过滤 ∩ 关键字结果（PRJ-02 返回的 id 集合）；关键字输入停顿 250 ms 后请求，空关键字不请求。
- **筛选栏**（画板 05 / 06）：分组下拉“分组：全部 (N)”、快捷视图胶囊（全部、需关注、已逾期、本周到期、我负责的、我参与的，带计数）、关键字输入框“筛选名称、负责人、标签、进展…”、视图切换“分组看板 / 列表”。计数基于“分组过滤后”的项目集合，不受快捷视图自身影响。无结果时显示画板 17 的“没有符合条件的项目”与“清除筛选”（PRD 第 8 节）。
- **分组看板**（画板 05 / 05b / 05c）：按分组 `sort_order` 分区，分区头吸顶，显示“N 个项目 · 需关注 X · 未完成任务 Y · 平均进度 Z%”（统计范围为当前筛选结果中该分组的项目；平均进度按 CR02）；卡片：名称、风险徽标、负责人、状态、进度条、截止日期与剩余、未完成任务数；分区内按 CR01 排序；当前筛选结果中没有项目的分组不显示。卡片点击打开详情抽屉。
- **列表视图**：沿用 M2 列表，接入同一筛选栏，排序写入地址参数。
- **侧栏**（画板 04 / 05）：主导航“总览”带需关注数（危险色胶囊）、“项目”带总数；“分组”区每组显示“需关注 / 总数”，点击进入 `/projects?group=<id>`；“快捷视图”区 7 项（需关注、已逾期、本周到期、有未完成任务、我负责的、我参与的、已完成）带计数，点击进入 `/projects?quick=<key>`；“我的任务”带我的未完成任务数；“回收站”计数在 M6 加入，本里程碑不显示。侧栏数据来自 `["projects"]` 与 `["overview"]` 查询，写操作后随这两个查询失效而更新。1024 宽度下侧栏收起为 60 px 图标栏，只保留主导航图标，悬停气泡显示“项目 · 需关注 N”等（画板 05c）。
- **全局搜索与快捷键**（DESIGN 第 7 节）：顶栏搜索框回车跳转 `/projects?q=<关键字>`（保留当前视图）；`/` 聚焦搜索框，`N` 打开新建项目弹窗，`Esc` 关闭浮层；焦点在输入框、文本域或弹窗内时不触发 `/` 与 `N`。核对 `AppShell` 现有的 `keydown` 监听，合并而不是另加一套。
- **适配**（DESIGN 第 4 节）：≥ 1440 宽松、1280–1439 主设计尺寸、1024–1279 侧栏收起且详情抽屉宽度改为视口 70%；不出现横向滚动；长项目名单行省略并有 `title`。

### 3.5 数据库

- 不需要新表或迁移。关键字搜索沿用数据库设计 4.1 的 `LIKE` 方案；若 M4-04 规模测试显示搜索超出预算，先停下汇报，再评估 FTS5（需新增迁移，须确认）。

### 3.6 性能测量（M4-04，G06）

- **数据**：重写 `scripts/perf`，使用真实迁移与服务层写入 PRD 上限数据：20 名成员、500 个项目（含 10 个回收站、约 1/7 已完成、分布在 3 个分组）、10,000 个任务、50,000 条进展；数据库放在系统临时目录，结束后删除。
- **总览首屏 ≤ 2 秒**：Playwright（Edge）登录后打开 `/`，从导航开始到页面上 `data-ready="overview"` 标记出现（结论条、KPI、三个列表都已渲染）的时间，连续 10 次，记录每次与最大值，**每次都须 ≤ 2 秒**。
- **保存 p95 ≤ 1 秒**：20 个并发虚拟用户各自登录，在 60 秒内循环执行“改任务状态（TSK-03）/ 编辑任务（TSK-02）/ 追加进展（LOG-02）/ 读总览（VIEW-01）”，统计写操作从发出请求到收到成功响应的耗时 p95（≤ 1 秒）与错误率（须为 0）。
- **输出**：命令 `bun run perf` 打印各项数值与是否通过，任何一项不达标以退出码 1 结束；结果写入技术设计第 10 节 G06 与本计划。
- 他人变更可见 ≤ 5 秒在 M5 测量。

## 4. 任务清单（按已确认的路线调整）

| 编号 | 目标与需求 | 修改范围 | 依赖 | 验证与完成条件 | 状态 |
| --- | --- | --- | --- | --- | --- |
| M4-01 | 总览：VIEW-01、总览页、KPI 跳转、一句话结论（F10、CR02、AC17，画板 04 / 04b） | `internal/domain/overview.go`、`internal/views/`、`internal/app/`、`src/app/pages/OverviewPage.tsx`、`App.tsx`、`src/api/`、`contract/fixtures/`、`e2e/` | M3 验收；M4 计划确认 | 第 5.1 节断言；Go + Vitest + Playwright；截图对照画板 04 | 已完成（跳过亲测，B36） |
| M4-02 | 筛选、搜索、条件记忆与侧栏计数（F11 的筛选部分、PRJ-02、AC18，画板 04 / 06 侧栏与筛选栏） | `internal/views/`（Search）、`internal/app/`、`src/app/projectFilters.ts`、`src/app/pages/projects/ProjectFilters.tsx`、`ProjectsPage.tsx`、`AppShell.tsx`、`src/api/`、`contract/fixtures/`、`e2e/` | M4-01 | 第 5.2 节断言；AC18（列表视图下）；Go + Vitest + Playwright | 已完成（跳过亲测，B37） |
| M4-03 | 分组看板视图（F11 看板、CR02 分区头，画板 05） | `src/app/pages/projects/ProjectsKanbanView.tsx`、`ProjectsPage.tsx`、`e2e/` | M4-02 | 第 5.3 节断言；AC18（看板视图下）；Vitest + Playwright；截图对照画板 05 | 已完成（跳过亲测，B38） |
| M4-04 | 适配与性能（DESIGN 第 4 节、PRD 第 10 节、AC27 前两项、G06） | `src/` 布局样式与侧栏收起、`scripts/perf/`、`e2e/perf/`、技术设计第 10 节 | M4-03 | 第 5.4 节断言；1440 / 1280 / 1024 截图对照画板 04 / 04b / 05 / 05b / 05c；`bun run perf` 全部达标；兼作 M4 阶段验收 | 已完成（跳过亲测，B39） |

- 一次只放行一个编号；每项完成更新本计划、API 与技术设计实现状态和交接证据，然后停下问亲测。

## 5. 关键实现细节与测试断言

所有服务层与 HTTP 测试先写、先运行看到因功能缺失而失败，再实现；时间相关用可替换时钟；测试数据用虚构成员与项目。

### 5.1 M4-01 总览

- 产出接口：`domain.ComputeOverview(items []ProjectSummaryLite, myTasks MyTaskCounts, overdueTasks, overdueTaskProjects int, today, weekEnd string) OverviewNumbers`（名称可调整，须为纯函数）；`views.Service.Overview(ctx, actor) (Overview, error)`。
- 测试断言：
  1. **统一口径**：对一个覆盖全部风险等级与状态的种子数据集（至少 12 个项目，包含回收站项目），`kpis` 每个数字等于按 3.2 节定义手工计算的期望值；回收站项目不计入任何数字。
  2. **结论种类**：构造四种数据集分别得到 `empty`、`overdue`、`attention`、`normal`；`overdue` 时 `danger ≥ overdue` 且等于危险数；`normal` 时无项目未完成则 `avgProgress == null`。
  3. **平均进度**（CR02）：已完成项目不参与；四舍五入（如 42.5 → 43）。
  4. **需关注列表**：13 个需关注项目时 `attention.items` 长度 10、`attention.total == 13`，顺序符合 CR01。
  5. **本周到期**：今天周五 2026-12-04 时含截止 12-04、12-06 的未完成项目，不含 12-03（已逾期）、12-07、已完成项目；今天周日 12-06 时只含当天到期的（AC16）。
  6. **我的任务区块**：只含当前用户的逾期与今天到期任务，与 `GET /api/me/tasks` 的 `overdue`、`today` 两桶完全一致。
  7. **AC17 一致性（对拍）**：新增契约前置状态 `given: "m4-sample"`（固定种子数据），`overview-200.json` 与 `projects-list-m4-sample-200.json` 在同一前置状态下生成；Vitest 用 `projectFilters.ts` 对后者计算需关注、已逾期、本周到期、危险数、平均进度，断言与前者的 `kpis`、`conclusion` 完全相等。
  8. 未登录 → `401`；未初始化 → `409 NOT_INITIALIZED`。
  9. E2E：总览显示结论文案与 6 张 KPI；点击“需关注项目”KPI 到项目页且结果条数等于 KPI 数字（M4-02 实现筛选前，本条在 M4-02 补跑；M4-01 先验证跳转地址正确）；在“我今天和已逾期的任务”勾选完成后该行消失、KPI 同步减少；点击项目名打开详情抽屉；无项目时显示空状态与“新建项目”。
- 视觉：画板 04（1440）截图对照，列出差异。

- 实际结果（2026-12-06）：
  - 后端：新增 `domain.ComputeOverview` 纯函数（KPI、四类结论、平均进度四舍五入、本周到期、逾期任务计数），`views.Service.Overview` 复用 `projects.List`、`tasks.Mine` 与新增的 `tasks.CountOverdue`；`GET /api/overview` 返回 `today`、`weekStart`、`weekEnd`、`kpis`、`conclusion`、`attention`、`dueThisWeek`、`myTasks`，未登录 401、未初始化 409。
  - 契约：fixture runner 支持可选 `now` 固定时钟与 `*` 忽略路径；新增 `given: "m4-sample"` 固定数据集（12 个非回收站项目覆盖全部风险等级 + 1 个回收站项目、7 个任务），生成 `overview-200.json` 与 `projects-list-m4-sample-200.json`，时间字段用固定时钟后忽略本地时区格式。
  - 前端：`OverviewPage` 替换 `/` 占位页，含服务端日期/ISO 周数、结论条、6 张 KPI、需关注项目（≤10）、本周到期、我今天和已逾期的任务（勾选完成）、KPI 跳转、`?project=` 打开详情、空状态与 `data-ready="overview"`；`projectFilters.ts` 实现统一口径并在 Vitest 中对拍两份 fixture。
  - 测试：`internal/domain` 覆盖 KPI、四类结论、四舍五入、周五/周日边界；`internal/views` 覆盖 12 项目样本、13 个需关注截取 10、空总览、风险等级；`internal/app` 覆盖 200/401/409；Vitest 覆盖 Overview/ProjectSummary 运行时校验与 AC17 对拍；E2E 新增“M4-01 空库总览”与“M4-01 总览 KPI、跳转、抽屉与完成任务”。
  - 结果：`bun run test` Go 142 个顶层测试函数、Vitest 62；`go test ./internal/... . -count=1` 243 passed / 15 packages；`go test -race` 168 passed / 5 packages；`bun run e2e` 最终代码连续两次 Edge/Chrome 38 passed；typecheck、lint（0 errors）、format:check、check:encoding（398 文件）、build:check 通过；Vite 单 chunk 535.29 KB 非阻断警告。
  - 视觉：`docs/reviews/m4-01/overview-1440.png`、`overview-1280.png`、`overview-empty-1440.png`；对照画板 04 / 04b / 17。已确认差异：结论文案不含“先看需关注”（B34）；右上入口为“进入项目视图”（看板在 M4-03）；平均进度副文案未显示未完成项目个数（VIEW-01 无该字段）；风险徽标为图标 + 文字（DESIGN）。
  - 过程说明：domain、service、HTTP 测试先写并记录失败（RED）后实现；`projectFilters` 先写 Vitest；E2E 在 UI 完成后补齐。首次视觉复跑发现“未排期”项目被创建接口默认补上截止日期，改用临时库置空后重拍；另发现既有 PRJ-05 无法通过 `dueDate: null` 清空截止日期（`patchProjectRequest.DueDate` 为 `*string`，null 被当作未提供），本任务未改，需另行确认是否修 M2 契约。
  - 未验证：1024 适配、侧栏计数、全局搜索与快捷键属于 M4-02/M4-04；AC17 的“KPI 点击后条数等于数字”需 M4-02 筛选落地后补跑。

### 5.2 M4-02 筛选、搜索、条件记忆与侧栏计数

- 产出接口：`views.Service.Search(ctx, q string) ([]int64, error)`；前端 `projectFilters.ts` 导出 `matchesQuick(item, key, ctx)`、`countQuick(items, ctx)`、`applyFilters(items, filters, searchIds)`、`readFilters(params, storage, userId)`、`writeFilters(...)`。
- 测试断言：
  1. 搜索范围（Go，各一条）：命中项目名、分组名、负责人显示名、说明、标签、**最近一条**进展（第二新的进展含关键字时不命中）、未完成任务标题（已完成任务标题不命中）；英文大小写不敏感；`%`、`_` 按字面匹配；回收站项目不返回；`q` 空白或 101 字符 → `400`、`path == "q"`。
  2. `projectFilters.ts` 表驱动测试：3.2 节每个快捷视图各一组正反例；三类条件同时生效取交集；计数不受快捷视图自身影响。
  3. 条件读写：地址有参数时以地址为准；地址无参数时从 `localStorage` 恢复；不同用户的保存互不影响；`project` / `task` 参数不被保存。
  4. 侧栏计数：给定 PRJ-01 样例，各分组“需关注 / 总数”与 7 个快捷视图计数正确（Vitest）。
  5. **AC18**（E2E，列表视图）：选分组 + 快捷视图“需关注” + 关键字，结果只含三者都满足的项目；侧栏计数正确；刷新页面后三项条件与结果保持；“清除筛选”恢复全部；无结果时显示“没有符合条件的项目”。
  6. E2E：顶栏搜索回车跳到项目页并带上关键字；`/` 聚焦搜索框、`N` 打开新建项目弹窗，在输入框内按这两个键不触发；侧栏点击分组 / 快捷视图进入对应筛选；M4-01 第 9 条中“KPI 数字等于筛选结果条数”在此补跑。

- 实际结果（2026-12-06）：
  - 后端：新增 `views.Service.Search` 与 `GET /api/projects/search`；范围覆盖项目名、分组名、负责人显示名、说明、标签、最近一条进展、未完成任务标题；英文大小写不敏感，`%`、`_`、`\` 转义后按字面匹配；回收站排除；`q` 去空白后 1–100 字符，否则 400（`path=q`）。
  - 前端：`projectFilters.ts` 扩展 `matchesQuick`、`countQuick`、`countGroups`、`applyFilters`、`readFilters`、`writeFilters`；新增 `ProjectFilters` 组件；`ProjectsPage` 以地址参数为唯一来源，关键字 250ms 防抖请求 PRJ-02，支持清除筛选与无结果状态；`AppShell` 增加顶栏全局搜索、`/` 聚焦、`N` 新建，以及分组区与 7 个快捷视图计数（数据来自 `["projects"]` 与 `["overview"]` 缓存）。
  - 条件记忆：键为 `ph:projects:<userId>`；地址有参数时以地址为准；地址无条件参数时从存储恢复；`project` / `task` 不保存。侧栏计数基于分组过滤后的集合，不受快捷视图与关键字影响。
  - 契约：新增 `projects-search-200.json` 与 `projects-search-400.json`（`m4-sample`）。
  - 测试：Go 覆盖搜索范围 7 项、最近一条进展、已完成任务标题、大小写、`%`/`_` 字面、回收站、400/401；Vitest 覆盖 7 个快捷视图、三类条件交集、计数、条件读写与用户隔离；E2E 覆盖 AC18、侧栏点击、顶栏搜索、`/`/`N` 与 M4-01 KPI 条数对拍。
  - 结果：`bun run test` Go 145 个顶层测试函数、Vitest 70；`go test ./internal/... . -count=1` 263 passed / 15 packages；`go test -race` 186 passed / 5 packages；`bun run e2e` 最终代码连续两次 Edge/Chrome 40 passed；typecheck、lint（0 errors）、format:check、check:encoding（406 文件）、build:check 通过；Vite 单 chunk 546.62 KB 非阻断警告。
  - 视觉：`docs/reviews/m4-02/projects-filters-1440.png`、`projects-filtered-1440.png`、`projects-no-result-1440.png`、`projects-filters-1280.png`。已知差异：看板按钮在 M4-03 前禁用；默认视图暂为列表，M4-03 恢复看板默认；1280 宽度下项目表右侧列需横向滚动，留给 M4-04。
  - 过程说明：搜索服务与 HTTP 测试先写并记录失败（RED）；`projectFilters` 先写 Vitest；E2E 在 UI 完成后补齐。首次 E2E 因登录后立即跳转与关键字防抖未等待而失败，改为等待登录完成与 `q` 写入地址后连续两次通过。
  - 未验证：分组看板（M4-03）、1024/1280 完整适配（M4-04）；既有 PRJ-05 无法通过 `dueDate: null` 清空截止日期的问题仍未处理。

### 5.3 M4-03 分组看板

- 测试断言：
  1. Vitest：分区按分组 `sort_order`；分区头四个数字按当前筛选结果计算，平均进度排除已完成（CR02）；空分区不显示；分区内顺序符合 CR01。
  2. **AC18**（E2E，看板视图）：同 5.2 第 5 条，在看板视图下重复，切换视图时条件保留，刷新后视图本身也保留。
  3. E2E：卡片点击打开详情抽屉，关闭后滚动位置与条件不变；在详情中改项目状态后看板卡片与分区头更新。
  4. 默认视图为看板（无保存条件的新用户进入项目页时）。
- 视觉：画板 05（1440）截图对照；吸顶分区头、卡片悬停效果与长名称省略逐项列出。

- 实际结果（2026-12-06）：
  - 前端：`projectFilters.ts` 新增 `groupIntoKanban`（按分组 `sortOrder` 分区、空分区隐藏、分区内 CR01 排序）与 `compareRisk`；新增 `ProjectsKanbanView`（吸顶分区头、需关注/未完成任务/平均进度、卡片）；`ProjectsPage` 接入视图切换，`view` 写入地址，默认视图改为看板；列表排序仅在列表视图显示。
  - 默认与保留：无保存条件的新用户进入项目页为看板；侧栏分组/快捷视图与顶栏“新建项目”保留当前 `view`/`sort`（以及项目页现有筛选），不再重置为默认。
  - 交互：卡片点击用 `?project=` 打开详情抽屉；关闭后条件与滚动位置保持；编辑项目状态后卡片风险徽标与分区头统计随查询失效更新。
  - 测试：Vitest 增加分区顺序、空分区隐藏、CR01 排序与分区头统计；E2E 增加默认看板、AC18 看板视图、视图切换与刷新保持、卡片抽屉、状态编辑后分区头更新；既有列表用例显式带 `view=list`。
  - 结果：`bun run test` Go 145 个顶层测试函数、Vitest 73；`go test ./internal/... . -count=1` 263 passed / 15 packages；`go test -race` 186 passed / 5 packages；`bun run e2e` 最终代码连续两次 Edge/Chrome 42 passed；typecheck、lint（0 errors）、format:check、check:encoding（409 文件）、build:check 通过；Vite 单 chunk 553.39 KB 非阻断警告。
  - 视觉：`docs/reviews/m4-03/kanban-1440.png`、`kanban-filtered-1440.png`、`kanban-1280.png`；对照画板 05 / 05b。分区头、卡片信息层级、空分区隐藏与筛选后统计一致；1280 为三列卡片。
  - 过程说明：`groupIntoKanban` 先写 Vitest；视觉复跑发现“未显式带 view 的过滤条件会把视图回退为列表”的默认值缺陷，已修正为默认看板；顶栏新建项目会重置视图，已改为保留当前条件。E2E 状态编辑用 `M3 Loop Project`（M2-02 播种的 Unscheduled Project 缺少 owner 成员关系，属测试数据问题，不是产品缺陷）。
  - 未验证：1024 适配与侧栏收起、性能测量属于 M4-04；M4 阶段验收未确认；既有 PRJ-05 无法通过 `dueDate: null` 清空截止日期的问题仍未处理。

### 5.4 M4-04 适配与性能

- 适配断言（E2E + 截图）：在 1440×900、1280×800、1024×768 三种视口打开总览、项目看板、项目列表、我的任务、详情抽屉，`document.documentElement.scrollWidth <= clientWidth`（无横向滚动）；1024 下侧栏宽 60 px、悬停气泡出现、抽屉宽为视口 70%；三种视口截图分别对照画板 04 / 04b / 05 / 05b / 05c，列出差异。M2、M3 未采集的 1280 / 1024 截图（项目列表、详情抽屉、我的任务）一并补齐。
- 性能断言：按 3.6 节执行，总览首屏 10 次全部 ≤ 2 秒；保存 p95 ≤ 1 秒且错误率 0；搜索在规模数据下单次 ≤ 200 ms（作为参考值记录，超出时停下汇报而不是自行改方案）。
- 门禁：`bun run perf` 不达标时退出码 1；技术设计第 10 节 G06 改为“已接入（AC27 第三项待 M5）”，并补门禁自身验证（人为加入延迟让其失败一次，再移除）。
- **M4 闭环**：在规模数据库上手动走一遍“总览 → 点需关注 KPI → 看板 → 叠加关键字 → 刷新保留 → 打开详情 → 关闭回原位置”，记录结果，作为 M4 阶段验收证据。

- 实际结果（2026-12-06）：
  - 适配：1024–1279 宽度侧栏为 60 px 图标栏（分组/快捷视图区块隐藏，主导航与次级导航图标保留，悬停气泡显示“总览 · 需关注 N / 项目 · N 个 / 我的任务 · N 项未完成”）；详情抽屉宽度 70vw。列表在 ≤1280 隐藏“剩余”，≤1100 隐藏“分组/进度”，表格改为 `table-layout: fixed; width: 100%; min-width: 0`；三视口下总览、看板、列表、我的任务、抽屉的 `scrollWidth - clientWidth` 均为 0。
  - 性能：重写 `scripts/perf` 为 Go 服务层造数 + Node/Edge 测量；20 名成员、500 个项目（10 个回收站、72 个已完成、3 个分组）、10,000 个任务、50,000 条进展；造数约 29 秒。总览首屏 10 次为 424/375/357/313/307/747/297/305/292/291 ms（最大 747 ms）；20 个虚拟用户 60 秒完成 2,763 次写，p95 101 ms、错误 0；关键字搜索 avg 5 ms / max 7 ms；M4 闭环（总览 → 需关注 KPI → 看板 → 关键字 → 刷新 → 抽屉 → 关闭）通过。门禁自检在测量中人为加入 2.1 秒延迟，输出 `PERF FAIL` 且退出码 1。
  - 图标：源文件 `docs/images/appicon.png`（1254×1254）；对连通白色背景做透明处理、裁剪留白后生成 `resources/icon.png`（1024）、`public/app-icon.png`（256，favicon 与品牌标记）、`internal/desktop/tray.png`（32）；Windows 可执行文件图标由 mygo 从 `resources/icon.png` 生成。`bun run build` 成功生成 14.8 MB exe 与 5.6 MB 安装包，提取 exe 图标核对为新图标。
  - 结果：`bun run test` Go 145 个顶层测试函数、Vitest 73；`go test ./internal/... . -count=1` 263 passed / 15 packages；`go test -race` 186 passed / 5 packages；`bun run e2e` 最终代码连续两次 Edge/Chrome 44 passed；typecheck、lint（0 errors）、format:check、check:encoding（409 文件）、build:check 通过；Vite 单 chunk 553.77 KB 非阻断警告。
  - 视觉：`docs/reviews/m4-04/` 共 15 张截图（1440/1280/1024 × 总览/看板/列表/我的任务/抽屉）；1280 列表隐藏“剩余”，1024 列表进一步隐藏“分组/进度”，看板 1024 为三列；1024 侧栏 60 px、抽屉 717 px（70%）。
  - 过程说明：性能首轮出现 5.77% 错误，定位为播种任务状态与分配取模重合导致 admin 无未完成任务，修正后 0 错误；列表在 1280/1024 的内部横向溢出通过 `min-width` 覆盖与固定布局解决；抽屉截图等待 400 ms 动画结束后重拍；图标透明化用连通区洪水填充，避免把内部白色方块挖空。
  - 未验证：M4 阶段验收未确认；桌面窗口/托盘图标的实际显示需用户在 `mygo dev` 或安装包中确认（exe 图标已提取核对，托盘 PNG 已嵌入）；V4 部署机实测仍推迟到 M7-02。

## 6. 验证、风险与回退

| 验证 | 方法 | 预期 |
| --- | --- | --- |
| Go 测试 | `go test ./internal/... .`；`go test -race` 覆盖 `views`、`projects`、`tasks`、`app`、`domain` | 第 5 节断言通过 |
| 前端 | Vitest：`projectFilters.ts`、看板分区计算、新类型运行时校验、AC17 对拍 | 通过 |
| E2E | `bun run e2e`（Edge / Chrome）连续两次一致；M1–M3 既有用例无回归 | 通过 |
| 性能 | `bun run perf`（M4-04） | G06 两项达标 |
| 门禁 | `typecheck`、`lint`、`format:check`、`check:encoding`、`test`、`build:check` | 通过；警告如实记录 |
| 视觉 | 画板 04 / 04b / 05 / 05b / 05c / 06 / 17 截图对照 | 列出一致项与差异 |

风险与回退：

- **口径不一致**：总览数字由 Go 计算、项目页筛选由前端计算，靠 5.1 第 7 条对拍保证；任何一边改规则必须同时改另一边与 3.2 节表格。
- **筛选条件来源混乱**：只以地址参数为准，`localStorage` 只在地址无条件时恢复；不在组件状态里另存一份。
- **侧栏请求过多**：侧栏复用 `["projects"]`、`["overview"]` 缓存，不为计数另发请求。
- **项目页改造回归**：M4-02、M4-03 改动项目页后跑 M2、M3 的全部 E2E。
- **规模数据性能**：若总览或保存不达标，先用测量数据定位瓶颈并汇报；不得为过检查而降低阈值或缩小数据量（技术设计第 10 节）。
- 不新增依赖；预计无 schema 变化；不提交 Git。

## 7. 未决问题与审核

| 问题 | 当前事实 / 选项 | 影响 | 阻断 | 谁确认 |
| --- | --- | --- | --- | --- |
| 路线调整 | 已确认：M4 拆为 M4-01–M4-04（2026-12-06 用户“同意拆成 4 项”） | M4 任务结构 | 否（已关闭） | 用户 |
| M4 计划其余内容 | 已确认（2026-12-06 用户“确认 M4 计划 v0.1，第 7 节三项按建议”） | M4 全部 | 否（已关闭） | 用户 |
| “进行中项目”“逾期任务”两张 KPI 的跳转 | 已决（按建议，即设计稿画板 04）：进行中 → `/projects` 不带快捷视图；逾期任务 → `/projects?view=list&sort=due`；不新增快捷视图、不改 PRD；AC17 不对这两张 KPI 做“数字 = 筛选条数”比对 | AC17 范围 | 否（已关闭） | 2026-12-06 用户“确认 M4 计划 v0.1，第 7 节三项按建议” |
| 结论文案后缀 | 已决（按建议）：使用 PRD F10 原文，不加设计稿画板 04 的“，先看需关注”后缀；截图对照时记为已确认差异 | 文案 | 否（已关闭） | 2026-12-06 用户“确认 M4 计划 v0.1，第 7 节三项按建议” |
| 看板中空分组 | 已决（按建议）：当前筛选结果中没有项目的分组不显示 | 看板展示 | 否（已关闭） | 2026-12-06 用户“确认 M4 计划 v0.1，第 7 节三项按建议” |
| FTS5 | 规模测试超预算时才评估，需新增迁移 | 搜索性能 | 否 | 用户（届时） |

## 8. 来源基线、执行方式与批准记录

| 资料 | 版本 / 核查日期 | 本次范围 | 已确认依据 |
| --- | --- | --- | --- |
| PRD | v1.0 + CR01–CR03 | F10、F11、第 8 / 10 节、AC16–AC18、AC27 | 用户确认 |
| API | v1.0（含 M1–M3 实现状态），2026-12-06 | VIEW-01、PRJ-01、PRJ-02 | 用户确认 |
| 数据库 | v1.0 + `0001_init.sql` | 4.1 查询与索引 | 用户确认 |
| DESIGN / 设计稿 | v1.0；画板 04 / 04b / 05 / 05b / 05c / 06 / 17 | 总览、看板、筛选、侧栏、适配、空状态、快捷键 | 用户确认；B3 严格按设计稿 |
| 技术设计 | 第 10 节 G06（M4-04 已接入） | 性能门禁 | 用户确认 |
| M3 | 已验收（B32） | 任务、进展、我的任务、地址参数抽屉 | PLAN-M3 |

| 批准标识 | 内容 | 依据 | 限制 | 影响 |
| --- | --- | --- | --- | --- |
| B33 | M4 拆为 M4-01–M4-04 | 2026-12-06 用户“同意拆成 4 项” | 不等于 M4 计划确认，也不等于 M4-01 放行 | M4 任务结构 |
| B34 | 确认 M4 计划 v0.1；第 7 节三项按建议 | 2026-12-06 用户“确认 M4 计划 v0.1，第 7 节三项按建议” | 不等于 M4-01 放行 | M4 全部 |
| B35 | 放行 M4-01 | 2026-12-06 用户选择“放行 M4-01（推荐）”（原始消息“执行任务”，经确认后放行） | 仅 M4-01；M4-02 起仍需逐项放行 | M4-01 |
| B36 | M4-01 跳过亲测；放行 M4-02 | 2026-12-06 用户“跳过亲测，继续 M4-02” | 仅 M4-02；M4-03 起仍需逐项放行 | M4-01、M4-02 |
| B37 | M4-02 跳过亲测；放行 M4-03 | 2026-12-06 用户“跳过亲测，继续 M4-03” | 仅 M4-03；M4-04 起仍需逐项放行 | M4-02、M4-03 |
| B38 | M4-03 跳过亲测；放行 M4-04；同时授权替换应用图标（应用内与系统托盘） | 2026-12-06 用户“跳过亲测，继续 M4-04，然后应用图标我也存放在了 docs/images…” | M4-04 与图标资产替换；M5 起仍需另行确认 | M4-03、M4-04、图标 |
| B39 | M4-04 跳过亲测；M4 阶段验收 | 2026-12-06 用户“跳过亲测，验收 M4” | M4 验收；不自动建立或放行 M5 | M4、M5 开工前提 |

- 执行方式：一次只执行一个编号；每项完成落盘、汇报、问亲测、等待。服务层与 HTTP 测试先写并看到失败；视觉按截图对照（沿用 M0-05 例外）；E2E 可在实现后补齐但须说明。

## 9. 恢复入口与账本

- 当前阶段：阶段 12；M4 已验收（B39）；M4-01–M4-04 均完成并跳过亲测；应用图标已替换（B38）。
- 当前任务：无（M4 完成）；M5 详细计划尚未建立，M5-01 未放行。
- 需要用户批准：M5 详细计划与 M5-01 放行。

| 时间 | 任务与状态 | 文件 / 交接 | 实际验证 | 亲测 | 下一任务 |
| --- | --- | --- | --- | --- | --- |
| 2026-12-06 | 用户确认 M4 计划 v0.1 与第 7 节三项建议；M4-01 未放行 | 本文件第 7、8、9 节；路线图、提示词、CLAUDE.md | 文档自查 | 不适用 | M4-01，待用户放行 |
| 2026-12-06 | 用户同意 M4 拆为 4 项；路线图任务表与变更记录同步 | 路线图第 2、4 节；本文件第 1、4、7、8 节 | 文档自查 | 不适用 | M4-01，未放行（待计划确认） |
| 2026-12-06 | M4 计划 v0.1 完成，待确认 | 本文件、`docs/开发提示词-M4.md`、路线图、CLAUDE.md | 文档自查；对照 PLAN-M3 第 10 节交接与实际代码（`projects.go` List、`mytasks.go` Mine、`App.tsx` 总览占位、`AppShell.tsx` 侧栏、`scripts/perf/main.go`） | 不适用 | M4-01，未放行 |
| 2026-12-06 | M4-01 放行并完成：VIEW-01、总览页、KPI 跳转、一句话结论、AC17 对拍；状态“待用户回复（待亲测）” | 第 5.1 实际结果；截图 `docs/reviews/m4-01/` | Go 142 个顶层测试函数、Vitest 62、Go 245 passed/15 packages、race 168、`bun run e2e` 连续两次 38 passed；视觉 1440/1280/空状态 | 待用户回复 | M4-02，未放行 |

| 2026-12-06 | M4-02 放行并完成：PRJ-02 搜索、筛选栏、条件记忆、侧栏计数、全局搜索与快捷键；状态“待用户回复（待亲测）” | 第 5.2 实际结果；截图 `docs/reviews/m4-02/` | Go 145 个顶层测试函数、Vitest 70、Go 263 passed/15 packages、race 186、`bun run e2e` 连续两次 40 passed；视觉 1440/1280/筛选/无结果 | 待用户回复 | M4-03，未放行 |
| 2026-12-06 | M4-03 放行并完成：分组看板、默认看板、视图切换与条件保留、卡片抽屉与分区头更新；状态“待用户回复（待亲测）” | 第 5.3 实际结果；截图 `docs/reviews/m4-03/` | Go 145 个顶层测试函数、Vitest 73、Go 263 passed/15 packages、race 186、`bun run e2e` 连续两次 42 passed；视觉 1440/1280/筛选 | 待用户回复 | M4-04，未放行 |
| 2026-12-06 | M4-04 放行并完成：三视口适配、规模性能 G06、门禁自检、M4 闭环；应用图标替换（B38）；用户跳过亲测并验收 M4（B39） | 第 5.4 实际结果；截图 `docs/reviews/m4-04/`；`scripts/perf/`；图标资产 | Go 145/Vitest 73、Go 263/15、race 186、E2E 连续两次 44；perf 总览 max 747ms、写 p95 101ms/0 错误、搜索 max 7ms；自检退出码 1；build 14.8MB exe + 5.6MB 安装包 | 跳过亲测（B39） | M4 已验收；M5 详细计划待建立，M5-01 未放行 |
## 10. 交给 M5 的产物（完成时更新）

- `views.Service.Overview` / `Search` 与 VIEW-01、PRJ-02 路由；`domain` 的总览统计与结论函数。
- 总览页、分组看板、筛选栏、侧栏计数、条件记忆与快捷键；`projectFilters.ts` 统一口径。
- M5 推送到达后需要失效的查询键清单：`["projects"]`、`["overview"]`、`["project", id]`、`["my-tasks", ...]`、搜索结果。
- `scripts/perf` 规模数据与测量脚本（M5 在此基础上测“他人变更可见 ≤ 5 秒”）。
- M4 契约样例（含 `m4-sample` 前置状态）、E2E 用例与 AC17、AC18、AC27 前两项证据。
