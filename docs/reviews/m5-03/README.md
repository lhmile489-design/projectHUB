# M5-03 冲突与异常：交付证据

日期：2026-12-06
任务：M5-03 冲突与异常（B43 放行）
状态：已完成，用户跳过亲测并验收 M5（B44）；独立审查（A5）未执行，记录为遗留门禁。

## 交付内容

- `src/app/conflict.ts`：`diffFields`（字符串、日期、数组、可空、负责人按 id 比较/按名字显示、状态标签）与 `classifyModification`（已保存/冲突/可重试）。
- `src/app/ConflictDialog.tsx`：画板 17 并发冲突弹窗，显示对方姓名、HH:mm、字段差异与“放弃我的修改 / 覆盖保存”；覆盖保存只用差异字段和 `latest.version`。
- `ProjectDialog.tsx` / `TaskDialog.tsx`：接入冲突弹窗、编辑超时核实、权限/删除/回收站提示；项目覆盖保存保留他人未改字段，任务覆盖只提交改过的字段（AC21/AC22）。
- `src/app/useIdempotentCreate.ts`：项目、任务、进展、分组、成员五处新建共用；超时/断网进入“保存结果未知，正在核实…”，连接恢复后每 1.5 秒用同一 `requestId` 重试，输入保留。
- `ProjectDetailDrawer.tsx`：项目被移入回收站时显示“该项目已被 X 移入回收站”，2 秒后自动关闭并刷新。
- `internal/projects/project_write.go`、`internal/app/routes_projects.go`：`startDate` / `dueDate` 改用可区分缺省与显式 null 的 `OptionalString`；TSK-02 的 null 清空补测试。
- `e2e/m1-auth.spec.ts`：新增 M5-03 冲突/异常用例与修改超时/任务未知新建用例。
- `scripts/perf/run.mjs`：新增 20 连接推送 p95 与两浏览器上下文 AC27 第三项测量。

## 验证

| 项目 | 结果 |
| --- | --- |
| Vitest | 6 文件 86 passed（含 `conflict.test.ts` 5 条） |
| Go | 162 个顶层测试函数；`go test ./internal/... . -count=1` 280 passed / 16 packages |
| Go race | 165 passed / 6 packages |
| E2E | `bun run e2e` 连续两次 Edge/Chrome 50 passed |
| 性能 | `bun run perf` PASS：总览 max 291ms、写 p95 108ms/0 错误、20 连接推送 p95 242ms/max 264ms、可见 10 次 max 547ms、搜索 max 10ms |
| G06 自检 | 2.1 秒人为延迟下总览 10 次均 >2s，`PERF FAIL`，退出码 1 |
| 门禁 | typecheck、lint（0 errors，1 条既有 Fast Refresh warning）、format:check、encoding 429 文件、build:check 通过 |
| 截图 | `project-conflict-1440.png`、`unknown-create-1440.png`、`trashed-drawer-1440.png` |

## AC 证据

- AC21：A 改截止日期、B 改进度 → 冲突列出“截止日期：旧 → 新”；覆盖后保留 A 的截止日期和 B 的进度；放弃后采用最新值。
- AC22：A 只改标题、B 快捷标记完成 → 冲突列出“状态：待办 → 已完成”；覆盖后任务保持已完成且标题为新值。
- AC23：项目新建响应丢弃 → “保存结果未知，正在核实…”；恢复后同一 `requestId` 自动重试，按名称只有 1 个项目；任务新建同类 E2E。
- 未知修改：项目 PATCH 响应丢弃后重新获取到 `version=baseVersion+1` 且 `updatedBy` 为自己 → 判定已保存，不出现冲突。
- 权限/删除/回收站：E2E 覆盖移除成员后保存提示无权限、任务被他人删除提示已删除、项目移入回收站提示后 2 秒关闭抽屉。

## 未验证与差异

- 进展、分组、成员三处未知新建未分别做 E2E，共用同一钩子；项目与任务已覆盖。
- 冲突弹窗再次冲突的重复流程未单独 E2E。
- 成员、分组、个人设置仍使用通用 `VERSION_CONFLICT` 提示（计划范围）。
- 跨天由 Go Hub 测试覆盖，未在 Playwright 注入时钟。
- `mygo dev` 桌面窗口与 M5 双浏览器人工闭环待用户亲测。
- 独立审查（A5）未执行；用户已指示验收 M5，A5 作为遗留门禁记录。
