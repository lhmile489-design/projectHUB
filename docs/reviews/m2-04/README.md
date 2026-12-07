# M2-04 视觉对照证据

- `project-drawer-admin-1440.png`：管理员/负责人视角的项目详情抽屉，含关键信息、风险条、任务/进展空态、成员与操作入口。
- `project-drawer-members-1440.png`：添加成员后的成员区。

对照画板：[docs/design/screens/07-project-drawer-edit-1440.html](../../design/screens/07-project-drawer-edit-1440.html)、[08-project-drawer-readonly-1440.html](../../design/screens/08-project-drawer-readonly-1440.html)。

核对结果（2026-12-05）：

- 抽屉从右侧打开，关键信息两列、风险条、成员 pills 与画板 07 一致；管理员/负责人显示编辑、移入回收站、添加成员、移除成员、移交负责人。
- 添加成员弹窗列出启用且尚未加入的成员；移交负责人只列出其他启用成员；移除成员有确认框。
- viewer 形态由 E2E 覆盖：显示“你不是项目成员，只能查看”，不显示编辑/成员/回收站操作；直接调用写接口返回 403。
- 已知范围差异：任务与进展区为空态，M3 接入；回收站页面/恢复属于 M6；AC10 的未完成任务确认数量在 M3 任务 UI 完成后回归。

未覆盖：viewer 截图、1280/1024 截图。
