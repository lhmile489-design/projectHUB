# M7-01 A5 遗留修复：交付证据

日期：2026-12-07
任务：M7-01（B49 放行）
状态：已完成；用户跳过亲测（B50）；A5 第二轮复验通过（2026-12-07）；M7-02 未放行。

## 交付内容

- `src/realtime/status.ts`：`FollowerStatus`（跟随者直接广播 `status-query`、接收领导者状态、5 秒无回复自行建连）与 `TakeoverRefresh`、`leaderOpenActions`、`leaderStart`（接管刷新决策与回退连接复用）。
- `src/realtime/RealtimeProvider.tsx`：晚加入跟随者状态握手；领导者回复当前状态；仅在观察到旧领导者状态后的接管首次 `onopen` 全量失效并广播 `resync`；首次加载不额外刷新；回退已建连的标签页接管时复用现有 `EventSource` 并立即进入已连接；领导者忽略旧领导者迟到的 `status`；断线/重连保持原行为。
- `src/realtime/events.ts`：`backup` → `["backups"]` 失效映射。
- `src/realtime/realtime.test.ts`：晚加入、5 秒回退、接管只刷新一次、backup 映射测试。
- `e2e/m1-auth.spec.ts`：同上下文双标签、接管、断线/重连、另一管理员备份页同步用例。

## 验证

| 项目 | 结果 |
| --- | --- |
| Vitest | 6 文件 91 passed |
| Go | 未改服务端；176 个顶层测试函数；294 passed / 18 packages |
| Go race | 294 passed / 17 packages |
| E2E | 连续两次 Edge/Chrome 56 passed |
| 门禁 | typecheck、lint（0 errors，1 条既有 warning）、format:check、encoding（451 文件）、build:check 通过 |
| 截图 | `two-tabs-1440.png`：第二标签显示“已连接”、新建项目可用 |

E2E 覆盖：第二标签 10 秒内已连接，可新建项目并在第二个标签新建任务保存；另一用户任务变更在两个标签 5 秒内出现；断网两标签均显示断开，恢复后重新连接；关闭首标签后第二标签保持连接并能接收后续变更；另一管理员立即备份后备份页 5 秒内出现新行。

## 未验证与差异

- R1–R3 的正式复验由规划 agent 执行；复验通过前 M7-02 不得放行。
- 未改服务端、未改 EVT-01 契约。
- 首次实现漏掉“初始跟随者没有 onRole(false)”路径，E2E 暴露后增加启动探测；接管全量刷新最初会在首次加载/改密后触发 bootstrap 重新拉取，已收窄为“观察到旧领导者状态后的接管”才刷新。
- A5 复验第一轮发现“5 秒回退自行建连后再接管会卡在 connecting”，已通过 `sourceOpen`/`leaderStart` 复用现有连接并立即进入已连接；同时补了接管刷新决策的单测，E2E 增加第二个标签新建任务。
- 旧领导者状态在 5 秒内没有回复时，跟随者自行建连作为兜底；这是 R1 约定的降级路径。

## A5 复验

2026-12-07 第二轮独立复验通过：R1/R2/R3 关闭；3 项非阻断残余见 `docs/reviews/m5-a5/A5-review.md`。M7-02 仍需用户另行放行。
