# M7-02 P0 全量回归与发布候选：证据

- 日期：2026-12-07
- 状态：已完成，待用户亲测；M7-03 未放行。
- 计划与逐条 AC 证据：[docs/plans/PLAN-M7.md](../../plans/PLAN-M7.md) 附录 A、附录 B。

## 交付内容

- G01–G09 全跑：typecheck、lint、format:check、check:encoding、test、build:check、e2e×2、perf、audit；另 `go test -race ./internal/...`。
- 补测：AC10 移除成员确认过滤（2 个未完成 + 1 个已完成 + 1 个未指派；移除后 3 个已指派任务标记；被移除成员 PATCH 403）；AC17 需关注/本周到期 KPI 点击后数量一致；AC28 项目说明纯文本、脚本不执行、API 往返一致；回收站 4 个契约样例（列表、空列表、彻底删除 204、同名恢复 409）。
- 三宽度截图 9 张（总览、项目列表、项目详情抽屉 × 1440/1280/1024）。
- 版本 1.0.0 构建与开发机 headless 冒烟；发布清单 P0 版。
- M6 不可逆操作独立核对：[docs/reviews/m6-a5](../m6-a5/README.md)，无阻断；补跑 `go test ./internal/projects ./internal/jobs ./internal/backup ./internal/app -count=1` → 126 passed / 4 packages。

## 门禁结果（2026-12-07）

| 门禁 | 结果 |
| --- | --- |
| `bun run typecheck` | 通过 |
| `bun run lint` | 0 errors；1 条既有 Fast Refresh warning |
| `bun run format:check` | 通过（gofumpt + Prettier） |
| `bun run check:encoding` | 457 个文本文件通过 |
| `bun run test` | Go 176 个顶层测试函数 / 294 passed / 18 packages；Vitest 6 文件 / 95 passed |
| `go test -race ./internal/...` | 294 passed / 17 packages |
| `bun run build:check` | 通过 |
| `bun run e2e` | 连续两次 **58 passed**（Edge + Chrome；3.7m / 3.9m） |
| `bun run perf` | PASS：总览 184–374 ms；写 p95 75 ms/0 错误；推送 p95 245 ms；他人变更最大 557 ms |
| `bun run audit` | govulncheck 0 漏洞；npm audit 生产依赖 high/critical/moderate/low 全 0 |
| `bun run build` | `Built ProjectHub 1.0.0`；exe 15,644,672 bytes；安装包 5,950,080 bytes |
| 本机 headless 冒烟 | health version=1.0.0、db ok；初始化→登录→新建项目；两标签均“已连接” |

产物 SHA-256：

- `ProjectHub.exe`：`6AB6A2006BAF0BDA8AD4265A511F66A30ECB3393FD7E9089EFF367ECA14021E7`
- `projecthub-setup-1.0.0-amd64.exe`：`A1ED4E5340A4D6B9BDE636331D022B63CC8991CE8CF2999D7F550D8BD6360694`

D4：用户选择“先不提交，继续构建”（B52）；未做 Git 提交、标签或推送，只用 SHA-256 追溯。

## 三宽度视觉走查

| 截图 | 结论 |
| --- | --- |
| `overview-1440.png`、`projects-list-1440.png`、`drawer-1440.png` | 正常，无溢出或遮挡 |
| `overview-1280.png`、`projects-list-1280.png`、`drawer-1280.png` | 无横向滚动；布局与 1440 一致 |
| `overview-1024.png`、`projects-list-1024.png`、`drawer-1024.png` | 无横向滚动；抽屉占 70vw，内容可读 |
| `built-two-tabs-1440.png` | 构建版 headless 服务，两个标签均显示“已连接” |

差异与处置：

- 1024 宽度下原生日期输入显示 `06/12/2026`、空值占位“日/月/年”，为浏览器 locale 行为；**已接受**，不改为自定义日期组件。
- 1024 宽度下任务负责人“抽屉成员（已不在项目）”被截断；**已接受**，完整信息在成员区与提示中可见。
- 无其他差异；E2E `M4-04` 同时断言 1440/1280/1024 无横向滚动。

## 未验证 / 已知缺口

- AC12：服务端校验有测试；任务负责人下拉“只列出启用成员”为代码核对，未单独 E2E。
- AC17：逾期任务 KPI 是任务数，链接按项目截止排序，无法用项目行数直接相等；已记部分证据。
- AC25：30 天到期清理有服务层可替换时钟测试，无 E2E 到期消失。
- AC26：部署机恢复演练待 M7-03；开发机 M6-03 演练已通过。
- AC27：G06 以开发机结果为准；部署机配置与另一台电脑加载时间按 D8 在 M7-03 记录。
- 附录 B 中 M6 核对 8 项非阻断、M1-02 A5 9 项、M7-01 3 项残余均已定状态；无 P0 阻断。
- `mygo dev` 桌面窗口未人工确认；D10 只验收无窗口模式，M7-03 实机顺带确认。
