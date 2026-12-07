# M4-01 总览视觉与验收证据

日期：2026-12-06。环境：本机 Windows，headless release 构建，临时数据目录，Chrome。

截图：

- `overview-1440.png`：总览 1440，含服务端日期与周数、结论条、6 张 KPI、需关注项目、本周到期、我今天和已逾期的任务。
- `overview-1280.png`：同一页面的 1280 宽度；6 张 KPI 与双栏布局保持，无横向滚动。
- `overview-empty-1440.png`：无项目时的“还没有任何项目”空状态与“新建项目”。

对照画板：[04-overview-1440.html](../../design/screens/04-overview-1440.html)、[04b-overview-1280.html](../../design/screens/04b-overview-1280.html)、[17-global-states.html](../../design/screens/17-global-states.html)。

核对结果：

- 页头显示服务端日期、星期、ISO 周数与周范围；右上入口进入项目视图。
- 结论条按 PRD F10 原文拼接；按 B34 决定不加设计稿的“，先看需关注”后缀。
- 6 张 KPI 顺序与画板一致：进行中项目、需关注项目、本周到期项目、逾期任务、我的未完成任务、平均进度；需关注、本周到期、我的未完成任务、逾期任务卡片可跳转，平均进度不可点击。
- 需关注项目最多 10 条，按 CR01 排序；显示风险徽标与理由、进度、分组、截止日期和负责人。
- 本周到期与“我今天和已逾期的任务”在右栏；任务可勾选完成，完成后行消失且 KPI 减少（E2E 覆盖）。
- 项目名点击使用 `?project=<id>` 打开 M3 的详情抽屉；空状态与画板 17 的文案一致。

已知差异：

- 右上入口写作“进入项目视图”；分组看板在 M4-03 才实现，届时改为“进入项目看板”。
- 平均进度副文案为“未完成项目均值”，未显示未完成项目个数（VIEW-01 契约无该字段）。
- 风险徽标使用图标 + 文字；画板部分徽标用圆点。
- 侧栏分组/快捷视图计数、顶栏全局搜索与 `/`、`N` 快捷键属于 M4-02，不在本任务截图内。
- 1024 适配与侧栏收起属于 M4-04。

自动化证据：

- `internal/domain`：KPI、四类结论、平均进度四舍五入、本周到期（周五/周日）。
- `internal/views`：固定时钟下的 12 项目样本、13 个需关注截取 10、空总览、风险等级。
- `internal/app`：`GET /api/overview` 的 200/401/409 与空数组编码。
- 契约：`given: "m4-sample"` + `overview-200.json` / `projects-list-m4-sample-200.json`；Vitest 用 `projectFilters.ts` 对拍 AC17 口径。
- E2E：连续两次 Edge/Chrome 38 passed；新增空状态与总览 KPI/跳转/抽屉/完成任务用例。

遗留：

- 视觉造数时发现既有 PRJ-05 无法通过 `dueDate: null` 清空项目截止日期（`patchProjectRequest.DueDate` 为 `*string`，null 被当作未提供）；本任务未修改，需另行确认是否修 M2 契约。
