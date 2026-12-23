# ProjectHub 局域网版（工作名）

局域网多人协作的项目与任务管理应用：一台内网电脑运行服务端，团队成员用浏览器访问，按分组查看项目状态、任务分工与 DDL 风险。

项目地址：<https://github.com/lhmile489-design/projectHUB>

> 状态（2026-12-08）：**P0 1.0.2 已上线（B56，补丁 B57/B58）**。M7-01/M7-02/M7-04 完成；M7-03 本机部署部分完成，剩余验证由用户跳过（B55），缺口见[发布清单](docs/发布清单.md)；M8 暂不启动。

## 使用与部署

- 管理员与成员操作：[docs/使用说明.md](docs/使用说明.md)
- 安装、开机自启、防火墙、升级、恢复与已知限制：[docs/发布清单.md](docs/发布清单.md)
- 本机部署默认访问：`http://127.0.0.1:8080/`；局域网访问：`http://<部署机IP>:8080/`

## 技术栈

- 后端：Go 1.27.4 + 标准库 `net/http` + `modernc.org/sqlite` + SSE
- 前端：React 19 + Vite 8 + TypeScript 6.0.3 + React Router + TanStack Query + Tailwind CSS 4 + shadcn/ui
- 桌面壳：mygo v0.11.1（WebView2）
- 包管理与脚本：Bun 1.3.13

前端页面必须严格按 [docs/design/index.html](docs/design/index.html) 设计稿与 [DESIGN.md](DESIGN.md) 实现；M1 页面按画板 01/02/03/13/16 实现。

## 目录

```text
main.go                 mygo 桌面壳与启动入口
internal/               Go 服务分包（config / httpx / app / store / domain / auth / desktop）
src/                    React 前端
contract/fixtures/      前后端共用接口样例（M0-04 起）
scripts/                编码、格式检查脚本
docs/                   需求、设计、接口、数据库与计划
docs/design/            UI 设计稿与令牌
```

## 开发命令

先安装依赖：

```powershell
go mod tidy
bun install
```

| 命令 | 作用 | 当前状态 |
| --- | --- | --- |
| `bun run dev` | `mygo dev`：启动 Vite（5173）并打开 mygo 窗口 | M0-01 已验证 |
| `bun run dev:server` | `go run . --headless`：只启动 Go HTTP 服务（8080） | M0-02 已验证 |
| `bun run dev:web` | 只启动 Vite 开发服务器 | M0-01 已验证 |
| `bun run build:web` | `tsc --noEmit` + Vite 构建到 `dist/` | M0-01 已验证 |
| `go build ./...` | 编译 Go 工程 | M0-01 已验证 |
| `bun run typecheck` | `go vet` + `tsc --noEmit` | M0-01 已验证 |
| `bun run lint` | golangci-lint + ESLint | M0-01 已验证 |
| `bun run format` | gofumpt + Prettier 格式化 | M0-01 已验证 |
| `bun run format:check` | 格式检查 | M0-01 已验证 |
| `bun run check:encoding` | UTF-8 无 BOM / 无 U+FFFD 检查 | M0-01 已验证 |
| `bun run test` | `go test ./internal/... .` + Vitest | M7-02：Go 176 个顶层测试函数 / 294 passed / 18 packages + 95 个 Vitest，全部通过 |
| `bun run e2e` | 构建前端并跑 Playwright（Edge/Chrome，独立数据目录/端口） | M7-02：连续两次 58 passed（M1–M7，含双标签、接管、备份同步与 AC28） |
| `bun run build:check` | 前端构建 + `go build -tags release` | M0-07 已验证 |
| `bun run audit` | govulncheck + npm audit（生产依赖） | M0-07：0 漏洞 |
| `bun run perf` | 规模数据 + G06 性能测量（总览、写 p95、推送 p95、他人变更可见） | M7-02：PASS；总览 184–374ms、写 p95 75ms、推送 p95 245ms、可见 max557ms |
| `bun run build` | `mygo build` 生成安装包 | 1.0.2：exe 15,635,456 bytes + NSIS 5,947,028 bytes |

前端工具建议使用 Node 26.14.0（本机已安装）。TypeScript 使用 6.0.3：mygo 模板默认 `^7`，但 typescript-eslint 8.74.0 不支持 TypeScript 7，用户已于 2026-12-04 同意降级（见 `docs/plans/PLAN-M0.md` B4）。

## HTTP 服务（M0-02）

```powershell
bun run dev:server
# 另开终端
curl.exe -s -i http://127.0.0.1:8080/api/health
```

预期：`200`，响应体 `{"status":"ok","version":"dev","db":"ok","lastBackupAt":null}`，并带 `X-Trace-Id`、CSP、`X-Content-Type-Options: nosniff`、`Referrer-Policy: same-origin`。

默认配置：端口 `8080`、监听 `0.0.0.0`、数据目录 `%AppData%\ProjectHub`、日志级别 `info`。桌面与 headless 都使用这个稳定目录；开发时可设 `DATA_DIR=./data` 指到仓库。可用环境变量 `PORT`、`HOST`、`DATA_DIR`、`LOG_LEVEL` 覆盖，也可在 `DATA_DIR/config.json` 写 `port`、`host`、`dataDir`、`logLevel`。日志写入 `DATA_DIR/logs/app-YYYY-MM-DD.log`，启动时删除 14 天前的日志；Cookie、Authorization、password、token 属性会脱敏。当前已实现健康检查、初始化/登录/退出/改密、成员与分组、项目与成员/负责人、任务与进展、总览/我的任务、实时事件 `GET /api/events`、回收站 `GET /api/trash` 与恢复/彻底删除、备份 `GET/POST /api/backups` 与下载。完整方法、字段、错误码与权限见 [docs/API.md](docs/API.md)。未初始化时未匹配的 `/api/*` 返回 409 `NOT_INITIALIZED`，已初始化但无有效会话返回 401 `SESSION_INVALID`，有会话时未匹配路由返回 JSON 404。

## 初始化与会话基础设施（M1-01）

全新数据目录启动后，浏览器访问任意页面都会进入 `/setup`。填写团队名、管理员用户名、显示名与密码后：

1. 在同一个 `BEGIN IMMEDIATE` 事务中创建管理员（id=1）、工作区、3 个默认分组（公司项目 / 日常工作 / 其他项目）、5 条变更日志与管理员会话；
2. 返回 `201 {"user": Me}` 并下发 `ph_sid` Cookie（`Path=/; Max-Age=604800; HttpOnly; SameSite=Lax`，局域网 HTTP 不设 `Secure`）；
3. 自动进入总览，顶栏显示团队名；刷新后仍登录。

同一 `requestId` 重发返回 `200 {"user": Me, "replayed": true}`，**不签发新会话、不下发 Cookie**；不同 `requestId` 再次初始化返回 `409 ALREADY_INITIALIZED`。`GET /api/bootstrap` 无需登录，返回 `initialized`、`teamName`、`today`、`weekStart`、`weekEnd`、`user`。

手动验证：

```powershell
$env:DATA_DIR = ".\data-m1-01"
bun run dev:server
# 另开终端
bun run dev:web
# 浏览器打开 http://localhost:5173/，应跳到 /setup
```

初始化页截图与画板 01 的 1440 / 1280 / 1024 对照保存在 `docs/reviews/m1-01/`。登录/锁定/会话失效截图保存在 `docs/reviews/m1-02/`；强制改密与个人设置截图在 `docs/reviews/m1-03/`；成员管理与弹窗截图在 `docs/reviews/m1-04/`。

## 登录、会话与锁定（M1-02）

- `POST /api/auth/login`：用户名不区分大小写；连续 4 次错误返回 `401 LOGIN_FAILED`，第 5 次返回 `403 ACCOUNT_LOCKED`、`retryAfterSeconds=600`；锁定期内正确密码也拒绝；10 分 01 秒后恢复。
- 已停用账号：错误密码返回 `401 LOGIN_FAILED`，正确密码才返回 `403 ACCOUNT_DISABLED`。
- 会话：`ph_sid` Cookie（7 天，HttpOnly、SameSite=Lax、Path=/、不设 Secure）；数据库只存 SHA-256；`last_seen_at` 最多每分钟更新并重发 Cookie；过期/伪造/停用分别返回 `401 SESSION_INVALID` 的 `expired`/`revoked`/`missing`。
- 中间件顺序：Origin → 数据不可用 → 未初始化 → 会话 → 强制改密 → 处理函数权限；公开路由为 health/bootstrap/setup/login，退出无效会话也 204。
- 前端：登录页默认/错误/锁定三态；登录成功回到原地址；顶栏用户菜单可进入“个人设置”或“退出登录”；`apiFetch` 收到 401 `SESSION_INVALID` 弹出“登录已失效”框，同账号重登保留当前页面，换账号前显示丢弃确认。
- 手动验证：全新数据目录完成初始化后，退出登录，访问 `/projects` 会跳登录；登录后回到 `/projects`。删除数据库中的会话后，在页面触发一次业务请求会显示重新登录框。

## 强制改密与个人设置（M1-03）

- 成员首次登录或被重置密码后，`mustChangePassword=true`；访问业务接口返回 `403 PASSWORD_CHANGE_REQUIRED`，只放行 bootstrap、退出与 `POST /api/me/password`。
- `POST /api/me/password`：校验原密码与新密码规则；原密码错误返回 `400 VALIDATION_FAILED`、`path=currentPassword`，不计入登录锁定；成功后 `mustChangePassword=false`、`users.version` 不变、删除其他会话并保留当前会话。
- `PATCH /api/me`：用 `baseVersion` 修改显示名；成功 `version+1` 并记 `user/update` 变更日志；过期版本返回 `409 VERSION_CONFLICT` 与 `details.latest`。
- 前端：画板 03 强制改密页、画板 16 个人设置页（M1 仅显示“个人设置”标签）；显示名保存后顶栏立即更新；密码修改后提示其他设备会话失效。
- 手动验证：在设置页修改显示名；将 `users.must_change_password` 置 1 后访问 `/settings` 会跳强制改密页，原密码错误显示字段错误，正确改密后进入总览。

## M1 闭环验收（M1-05）

- `e2e/m1-auth.spec.ts` 为每个浏览器项目自建独立 release 服务（Edge 18100 / Chrome 18101）与临时数据目录，覆盖：
  - AC01 全新部署初始化、自动登录、3 个默认分组、无示例项目；
  - AC02 已初始化访问初始化页跳登录、重复初始化 409；
  - AC03 连续 5 次错误密码锁定、锁定期内正确密码仍拒绝；
  - AC04 管理员建成员 → 成员首登强制改密 → 停用 → 成员下一次操作弹出重新登录框 → 无法再登录；
  - AC05 唯一管理员不能停用或降级自己。
- 连续两次 `bun run e2e` 均为 Edge/Chrome 20 passed；AC 对照见 `docs/reviews/m1-05/README.md`。
- M1 整体验收待用户确认；M2 详细计划未建立、未放行。

## 实时推送（M5-01）

- `GET /api/events`：SSE，首帧 `retry: 3000`；`change` 事件 `id=change_log.seq`，数据只含 `seq/entity/entityId/projectId/op/version/actorId/at`，不携带业务字段；每 15 秒 `: hb` 心跳。
- 断线重连带 `Last-Event-ID`：服务端按数据库补发；编号超出保留范围时发 `resync`；服务重启后仍可补发。
- `day-changed` 跨天广播；`session-revoked` 在停用 / 重置密码 / 本人改密（仅其他会话）事务提交后发送；心跳前校验会话存在与 7 天有效期。
- 每连接 256 条队列，慢客户端断开后由客户端重连补发；连接数每分钟记录。
- 前端同步、冲突与断线 UI 已在 M5-02、M5-03 实现；M5-01 只交付服务端。

## 前端实时同步（M5-02）

- 同一浏览器只保留一条 `EventSource`：`navigator.locks` 选主，`BroadcastChannel` 向其他标签页转发；不支持时退回各自连接。
- 查询失效按实体映射到实际 TanStack Query 键，200 ms 内合并；重连成功先全量失效再提示“已重新连接”。
- 顶栏状态胶囊显示“已连接 / 正在重连 / 连接已断开”；断线时显示琥珀通栏并禁用保存（`useSaveDisabled()` + 全局提交拦截），恢复后绿色通栏 2 秒。
- `session-revoked` 立即打开“登录已失效”弹窗并保留页面与输入；弹窗表单允许断线时重新登录。
- 强制改密页不建立 SSE；Vite 开发代理已验证 `/api/events` 流式直通。
- 验证：Vitest 81（含领导者选举/失效映射/连接状态）；Playwright 46（AC20 双上下文 5 秒可见、输入保留、8 标签页、断线/重连、即时会话失效）。截图见 [docs/reviews/m5-02](docs/reviews/m5-02/README.md)。

## 冲突与异常（M5-03）

- 项目/任务编辑收到 `409 VERSION_CONFLICT` 显示冲突弹窗：对方姓名、HH:mm、逐字段“旧值 → 新值”；输入保留，“覆盖保存”只提交差异字段和 `latest.version`，“放弃我的修改”采用最新值并关闭。
- 项目、任务、进展、分组、成员五处新建共用 `useIdempotentCreate`：超时/断网显示“保存结果未知，正在核实…”，连接恢复后同一 `requestId` 自动重发；项目与任务编辑超时后重新获取对象判定已保存或冲突。
- `403 FORBIDDEN`、任务 `404 NOT_FOUND`、项目移入回收站分别提示且保留输入；回收站提示 2 秒后自动关闭抽屉。
- `PATCH /api/projects/{id}` 的 `startDate` / `dueDate` 支持显式 `null` 清空（PRJ-05）；TSK-02 的 `description` / `dueDate` 同样补齐测试。
- 验证：Vitest 86；Go 162 函数 / 280、race 165/6；E2E 连续两次 50；`bun run perf` PASS（含 20 条 SSE 推送 p95 242 ms、两上下文 10 次可见 max 547 ms）；截图见 [docs/reviews/m5-03](docs/reviews/m5-03/README.md)。
## 回收站（M6-01）

- `/trash` 列出被移入项目：分组、原负责人、移入人、移入时间、剩余保留天数；全员可看，负责人或管理员可恢复，管理员可彻底删除。
- 恢复保留任务、进展与成员关系；同名时弹出改名卡片；彻底删除二次确认并级联删除。
- 定时任务每天 03:00（并在启动时）清理 30 天到期项目、7 天前变更日志 / 请求标识 / 过期会话；侧栏回收站计数实时更新。
- 验证：Go 169 函数 / 287 passed / 17 packages，race 172/7；Vitest 86；E2E 连续两次 52；截图见 [docs/reviews/m6-01](docs/reviews/m6-01/README.md)。
## 数据备份（M6-02）

- 管理员设置 · 数据备份：立即备份、自动/手动列表、类型与大小、链接下载；失败时显示最近失败原因与时间。
- 自动备份每天 03:00，启动时超过 24 小时无成功备份则补做；自动与手动合计保留最近 7 份；迁移前备份不登记、不变动。
- BAK-01–03 仅管理员；下载按 id 查文件、流式返回 `application/vnd.sqlite3`；SYS-01 `lastBackupAt` 为最近成功备份时间。
- 验证：Go 175 函数 / 293 passed / 18 packages，race 178/8；Vitest 86；E2E 连续两次 54；截图见 [docs/reviews/m6-02](docs/reviews/m6-02/README.md)。
## 恢复与推送修正（M6-03）

- `Last-Event-ID` 大于当前最大序号（数据库被备份替换导致序号回退）时服务端发一次 `resync`，打开着的页面全量刷新。
- [发布清单](docs/发布清单.md) 第 5.2 节提供可执行的停服替换恢复步骤；第 6 节记录 2026-12-06 临时目录恢复演练。
- AC26 演练：备份→下载→修改→停服→保留当前数据库文件→替换→启动；`projects_equal=true`、`detail_equal=true`，备份后的修改消失，健康检查 200；浏览器页面显示“已重新连接（数据已自动刷新）”。
- 证据：Go 176 函数 / 294 passed / 18 packages，race 294/17；Vitest 86；E2E 连续两次 54；截图 `docs/reviews/m6-03/restored-live-1440.png`。
## M7-02 P0 全量回归与发布候选

2026-12-07 完成，待用户亲测；M7-03 未放行。

- G01–G09 + race + perf + audit 全绿；E2E 连续两次 58 passed（Edge/Chrome）。
- AC01–AC28 证据与规则类别表已填入 [PLAN-M7 附录 A](docs/plans/PLAN-M7.md)；补 AC10 移除成员过滤、AC17 KPI 点击、AC28 纯文本与回收站契约样例。
- 1.0.0 产物：`build/windows-amd64/ProjectHub.exe` 15,644,672 bytes；`projecthub-setup-1.0.0-amd64.exe` 5,950,080 bytes；SHA-256 见[发布清单](docs/发布清单.md)。开发机 headless 冒烟 version=1.0.0、两标签“已连接”。
- 三宽度截图与视觉走查见 [docs/reviews/m7-02](docs/reviews/m7-02/README.md)；M6 不可逆操作独立核对见 [docs/reviews/m6-a5](docs/reviews/m6-a5/README.md)（无阻断）。
- D4：用户选择“先不提交，继续构建”（B52），未做 Git 提交/标签/推送。

### 1.1.1（2026-12-23）

- 进度拖到 100% 联动为“已完成”，调低恢复为“进行中”；时间进度改用浅灰底色表示；项目详情宽屏双栏，任务单行显示。
- 只构建并部署了 Linux 云端版。

### 1.1.0（2026-12-23）

- 支持云端 HTTPS 独立部署：`PUBLIC_ORIGIN` 固定来源校验、安全 Cookie 与 HSTS、密码计算移出数据库写锁（见 [PLAN-M7.5](docs/plans/PLAN-M7.5.md)）。
- 工作台体验升级：拖动调整项目进度，总览、项目、项目详情、我的任务改版（见 [PLAN-M7.6](docs/plans/PLAN-M7.6.md)）。
- 只构建并部署了 Linux 云端版；Windows 安装包未构建。

### 1.0.3 补丁（2026-12-20）

- 端口可配置：默认 8080 被占用时，桌面端弹出“修改端口…／退出”；修改窗口实时检测端口并显示局域网新地址，保存后自动重启。托盘菜单新增“修改端口…”，随时可改。
- 端口写入 `DATA_DIR/config.json`（`SavePort` 原子写入，保留其他配置；不能解析的 `config.json` 不会被覆盖）；环境变量 `PORT` 仍然优先。
- 修改窗口只由本机临时服务提供（`127.0.0.1` 随机端口 + 一次性令牌 + Host 校验），不对局域网开放。
- 无窗口服务端口被占用时退出码 1，并提示修改 `config.json`。

### 1.0.2 补丁（2026-12-08）

- 总览“我的待办任务”改为显示所有未完成任务，按截止日期升序、未排期最后；默认展开，可折叠并记住上次状态。
- 新产物：`ProjectHub.exe` 15,635,456 bytes，`projecthub-setup-1.0.2-amd64.exe` 5,947,028 bytes；SHA-256 见[发布清单](docs/发布清单.md)。
- 本机已替换为 1.0.2，health `version=1.0.2`。

### 1.0.1 补丁（2026-12-08）

- 修复项目看板卡片进度条不显示：`.progress-fill` 原为内联 `span`，`width`/`height` 不生效；CSS 增加 `display: block`。
- E2E 增加“项目卡片进度填充宽度 > 0”断言；`bun run e2e` 58 passed（Edge/Chrome）。
- 新产物：`ProjectHub.exe` 15,631,872 bytes，`projecthub-setup-1.0.1-amd64.exe` 5,946,035 bytes；SHA-256 见[发布清单](docs/发布清单.md)。
- 本机已替换为 1.0.1，health `version=1.0.1`。

## M7-01 A5 遗留修复

2026-12-07 A5 第二轮独立复验通过（R1/R2/R3 关闭；3 项非阻断残余记入 A5 报告）。

- 晚加入的标签页会向领导者询问当前连接状态；5 秒无回复时自行建连兜底。
- 领导者接管后首次连接成功触发一次全量刷新并广播 `resync`，首次加载不额外刷新。
- `backup` 事件映射到 `["backups"]`，另一管理员的备份页随推送更新。
- 验证：Vitest 91/6；E2E 连续两次 56；Go 176/294/18、race 294/17；截图见 [docs/reviews/m7-01](docs/reviews/m7-01/README.md)。
## 应用图标

- 源文件：`docs/images/appicon.png`（1254×1254）；连通白色背景透明化、裁剪留白后生成：
  - `resources/icon.png`（1024）— mygo `bun run build` 的 Windows exe/安装包图标；
  - `public/app-icon.png`（256）— 浏览器 favicon 与顶栏/登录页品牌标记；
  - `internal/desktop/tray.png`（32）— 系统托盘图标。
- `bun run build` 已生成 1.0.0 exe（15,644,672 bytes）与安装包（5,950,080 bytes）；提取 exe 图标核对为新图标。桌面窗口与托盘的实际显示请在 `mygo dev` 或安装包中确认。

## 分组看板（M4-03）

- 项目页默认分组看板：按分组 `sort_order` 分区，分区头吸顶显示项目数、需关注、未完成任务、平均进度（排除已完成）。
- 空分区隐藏；分区内按 CR01 排序；卡片显示名称、风险、负责人、状态、进度、截止与剩余、未完成任务数。
- 视图切换写入地址 `view`；无保存条件的新用户默认看板；刷新后视图与筛选条件保持。
- 卡片点击用 `?project=` 打开详情；编辑项目状态后卡片风险与分区头统计更新。
- 1024/1280 完整适配与性能测量属于 M4-04。截图在 `docs/reviews/m4-03/`。

## 项目筛选与搜索（M4-02）

- 项目页筛选栏支持分组下拉、快捷视图胶囊（全部/需关注/已逾期/本周到期/我负责的/我参与的）、关键字与排序；条件写入地址并保存到 `ph:projects:<userId>`，地址无条件参数时从存储恢复。
- `GET /api/projects/search?q=` 覆盖项目名、分组名、负责人、说明、标签、最近一条进展与未完成任务标题；`%`、`_`、`\` 转义后按字面匹配。
- 侧栏显示分组“需关注 / 总数”与 7 个快捷视图计数；总览为需关注数、项目为总数、我的任务为未完成数。
- 顶栏全局搜索回车跳转项目页；`/` 聚焦搜索框，`N` 打开新建项目；输入框或弹窗内不触发。
- 无结果时显示“没有符合条件的项目”与“清除筛选条件”。分组看板、默认看板视图与 1024/1280 完整适配属于 M4-03/M4-04。
- 截图在 `docs/reviews/m4-02/`。

## 总览（M4-01）

- `/` 显示服务端日期与周数、一句话结论、6 张 KPI、需关注项目（≤10）、本周到期、我的待办任务（所有未完成，按截止日期升序、未排期最后）。
- `GET /api/overview` 的 `kpis`、`conclusion` 与项目页筛选使用同一口径；`attention.items` 按 CR01 排序并截取 10 条。
- KPI 跳转：“需关注项目”→`/projects?quick=attention`，“本周到期项目”→`/projects?quick=dueThisWeek`，“逾期任务”→`/projects?view=list&sort=due`，“我的未完成任务”→`/my-tasks`。
- “我的待办任务”默认展开，可折叠并记住上次状态；可勾选完成，完成后行消失、KPI 与项目/我的任务查询失效。项目名用 `?project=` 打开详情抽屉。
- 无项目时显示“还没有任何项目”与“新建项目”；页面就绪时标记 `data-ready="overview"`（M4-04 性能测量使用）。
- 契约样例 `overview-200.json` 与 `projects-list-m4-sample-200.json` 共用 `m4-sample` 固定数据；`myTasks` 覆盖逾期、今天、以后与未排期四种排序；Vitest 用 `projectFilters.ts` 对拍 AC17。
- 截图在 `docs/reviews/m4-01/`；侧栏计数、筛选、搜索与快捷键已在 M4-02 接入；看板属于 M4-03。

## 我的任务（M3-03）

- `/my-tasks` 未完成按已逾期 / 今天到期 / 本周内 / 更晚 / 未排期分桶，空桶隐藏；可勾选完成、快捷改状态；项目名带分组色点并打开详情定位该任务。
- “最近 30 天已完成”表格显示任务、所属项目、原截止日期、完成时间、优先级与状态。
- `GET /api/me/tasks?view=open|done30` 只包含指派给当前用户、项目未进回收站的任务；done30 为最近 30 天完成、按完成时间倒序；非法 `view` 返回 400。
- 详情抽屉改为地址参数驱动：`?project=<id>` 打开，`&task=<id>` 滚动并高亮 1.2 秒；关闭移除参数，刷新后仍保持打开。
- 全部为空时显示“暂时没有指派给你的任务”与“去项目页”。
- 截图在 `docs/reviews/m3-03/`；侧栏“我的任务”计数属于 M4-02。

## 进展记录（M3-02）

- 项目详情进展区支持类型（记录/进展/阻塞/决策）、内容输入、发布、倒序列表、加载更多与删除。
- `POST /api/projects/{id}/logs` 使用 `requestId` 幂等；追加 `blocker` 不改项目状态；`GET /api/projects/{id}/logs` 使用 `created_at:id` 不透明游标，同一毫秒按 id 稳定分页；`DELETE /api/logs/{id}` 仅管理员或仍是项目成员的作者本人。
- 只读角色不显示输入框与删除按钮；内容按纯文本显示，含 `<script>` 也不执行。
- 详情 `logs` 为最近 50 条；更多由 LOG-01 加载。完整冲突交互属于 M5。
- 截图在 `docs/reviews/m3-02/`；我的任务已在 M3-03 接入。

## 任务（M3-01）

- 项目详情抽屉任务区支持新建、编辑、删除任务；任务行可勾选完成、快捷改状态/负责人/截止日期。
- `POST /api/projects/{id}/tasks` 使用 `requestId` 幂等；`PATCH /api/tasks/{id}` 带 `baseVersion`，冲突返回 `409 VERSION_CONFLICT`；`POST /api/tasks/{id}/quick` 不比较版本。
- 任务权限按项目角色：管理员/负责人/项目成员可写；项目成员只能删除自己创建的任务；非成员写接口 403。
- 指派负责人必须是项目启用成员；原负责人已移出项目时，编辑不提交 `assigneeId` 可保持原值，界面标“已不在项目中”。
- 完成信息随 `done` 写入，改回 `todo`/`doing` 清空；任务列表按未完成、截止日期、优先级、创建时间排序。
- 移除成员确认框显示该成员未完成任务数（AC10）；任务/进展的实时推送与完整冲突交互属于 M5。
- 截图在 `docs/reviews/m3-01/`；进展记录已在 M3-02 接入；我的任务已在 M3-03 接入。

## 项目详情与成员（M2-04）

- 点击项目名称打开详情抽屉；展示分组、负责人、状态、日期、剩余时间、进度、链接/标签、风险条、成员列表。
- 管理员/负责人可编辑项目、添加/移除成员、移交负责人、移入回收站；项目成员可查看并将在 M3 获得任务/进展写权限；非项目成员为 viewer，只读且写接口返回 403。
- 添加成员 `POST /api/projects/{id}/members` 只接受启用成员并忽略已有成员；移除负责人返回 `409 RULE_VIOLATION`（`remove_owner`）；被移除成员的任务指派保留。
- 移交负责人 `POST /api/projects/{id}/owner` 要求目标是启用项目成员，原负责人保留为成员；成员增删不增加项目 version，移交负责人增加 version。
- 移入回收站 `POST /api/projects/{id}/trash` 为软删除；详情返回 404 + `details.trashedBy`；回收站页面/恢复属于 M6。
- 任务/进展在详情中暂为空态，M3 接入；AC10 的未完成任务确认数量将在 M3 任务 UI 完成后回归。
- 截图在 `docs/reviews/m2-04/`；画板 07 对照。

## 项目新建与编辑（M2-03）

- 顶部“新建项目”入口打开项目弹窗；字段包括名称、分组、状态、负责人、开始/截止日期、进度、链接、标签和说明。
- `POST /api/projects` 使用 `requestId` 幂等；名称在未删除项目中不区分大小写唯一；负责人与创建者（如不同）自动成为项目成员；成功返回 ProjectDetail。
- 列表行内铅笔（管理员/负责人）打开编辑弹窗；`PATCH /api/projects/{id}` 只提交改动字段和 `baseVersion`，冲突返回 `409 VERSION_CONFLICT` 与 latest；负责人变更要求新负责人已是项目成员。
- 状态列提供快捷状态（管理员/负责人），`POST /api/projects/{id}/quick` 不比较版本；标记完成且存在未完成任务时返回 `409 NEEDS_CONFIRM`，确认后完成并进度 100。
- `GET /api/projects/{id}` 已提供详情；成员增删、负责人移交、回收站入口已在 M2-04 接入，任务/进展空数组在 M3 接入。
- 弹窗与列表截图在 `docs/reviews/m2-03/`；画板 09 对照。

## 项目列表（M2-02）

- `GET /api/projects` 返回全部未删除项目的 `ProjectSummary`：负责人、成员 id、标签、未完成任务数、F09 风险与 CR01 排序；`today/weekStart/weekEnd` 由服务端返回。
- 前端 `/projects` 替换占位页：项目表格展示分组、状态、负责人、进度、截止、剩余、风险、未完成任务；默认风险排序，可切换截止日期/进度/名称排序。
- F09 判定与 CR01 排序在 `internal/domain/risk.go`；项目看板、筛选、关键字搜索、侧栏计数和条件记忆按路线图留给 M4。
- 分组管理页已补充“关联项目（未删除）”计数；回收站项目不在 PRJ-01 中，因此暂不计入。

## 分组管理（M2-01）

- `GET /api/groups` 已登录；`POST /api/groups`、`PATCH /api/groups/{id}`、`PUT /api/groups/order`、`DELETE /api/groups/{id}?moveTo=` 仅管理员。
- 分组名 1–20 字符、不区分大小写唯一；新增排在最后；重命名使用 `baseVersion`；排序必须包含全部分组 id；删除含项目（含回收站）的分组必须指定迁移目标，至少保留 1 个分组。
- 前端设置页管理员显示“成员管理 / 分组管理 / 个人设置”；分组页支持新增、行内重命名、上下移动、删除确认与迁移目标选择。项目数量列已接入 PRJ-01 的“未删除项目”计数。
- 权限纯函数覆盖 PRD 第 3 节权限矩阵，供 M2-02/M2-04 使用。

## 成员管理（M1-04）

- `GET /api/users?q=` 管理员列表/搜索；`POST /api/users` 新建成员（`requestId` 幂等、用户名不区分大小写唯一、首次登录强制改密）；`PATCH /api/users/{id}` 用 `baseVersion` 编辑显示名/角色；停用/启用、重置密码与 `GET /api/directory`。
- 管理员规则：不能停用自己；不能停用或降级最后一名启用管理员；停用与重置密码删除该成员全部会话；目录包含已停用成员。
- 前端：管理员设置页显示“成员管理/个人设置”，成员只显示“个人设置”；成员表格支持搜索、新建、编辑、停用确认、启用与重置密码；非管理员直接访问 `/settings/members` 跳个人设置。
- 手动验证：管理员创建 `lisi`、停用后表格显示“已停用/启用账号”；当前管理员停用按钮禁用。

## 数据库与迁移（M0-03）

开发时如需把数据库放在仓库内：

```powershell
$env:DATA_DIR = ".\data"
bun run dev:server
```

`bun run dev:server` 启动时会：

1. 打开 `DATA_DIR/app.sqlite`（WAL、外键、`busy_timeout=5000`、`_txlock=immediate`）；
2. 执行 `PRAGMA quick_check`；
3. 执行 `internal/store/migrations/` 中尚未执行的迁移（当前 `0001_init.sql`，12 张表与 12 个命名索引）；已有迁移且有待执行迁移时，先 `VACUUM INTO` 备份到 `DATA_DIR/backups/pre-migrate-*.sqlite`。

迁移记录在 `schema_migrations`；已执行迁移的 checksum 不符会拒绝启动。数据库打开或 `quick_check` 失败时，服务仍启动但业务 API 返回 503 `DATA_UNAVAILABLE`，健康检查为 `degraded`/`db=unavailable`，原数据库文件不会被改写。手动验证：

```powershell
bun run dev:server
curl.exe -s -i http://127.0.0.1:8080/api/health
sqlite3 data/app.sqlite ".tables"
sqlite3 data/app.sqlite "SELECT version, name FROM schema_migrations;"
```

`*.sql` 通过 `.gitattributes` 固定为 LF；迁移文件内容先统一换行再计算 SHA-256。

## 发布与部署

```powershell
bun run build
```

产物：

- `build/windows-amd64/ProjectHub.exe`（15,635,456 bytes，约 14.9 MB，已嵌入前端；`--headless` 无窗口）
- `build/windows-amd64/projecthub-setup-1.0.2-amd64.exe`（5,947,028 bytes，NSIS，未签名）

`bun run build` 通过 `scripts/build-release.mjs` 设置 `GOFLAGS=-tags=release` 与 `MYGO_LDFLAGS=-X main.version=1.0.2`；健康检查的 `version` 与 `mygo.config.ts` 一致。
部署与验收：[发布清单](docs/发布清单.md)；日常使用：[使用说明](docs/使用说明.md)。本机 1.0.2 已安装；当前由桌面端在本机运行，第二台电脑可访问；M7-03 的 A/B 双向同步、非成员 403、停用即时失效、回收站恢复与重启场景尚未验证，详见[M7-03 记录](docs/reviews/m7-03/README.md)。

## 质量门禁（M0-07）

| 门禁 | 命令 | 状态 |
| --- | --- | --- |
| G01 类型/静态 | `bun run typecheck` | 已接入，违规对照通过 |
| G02 规范/格式 | `bun run lint`、`bun run format:check` | 已接入；ESLint 0 errors、1 个 shadcn warning |
| G03 单元/接口 | `bun run test` | 已接入；M7-02 Go 176 个顶层测试函数 / 294 passed + Vitest 95 |
| G04 关键规则清单 | PLAN-M7 附录 A | M7-02 已填满 AC01–AC28 与规则类别表；部分边界在备注列明 |
| G05 端到端 | `bun run e2e` | Edge/Chrome M1–M7 闭环已接入（M7-02 连续两次 58 passed） |
| G06 性能 | `bun run perf` | 已接入；M7-02 总览 184–374ms、写 p95 75ms/0 错误、推送 p95 245ms、可见 max 557ms；自检退出码 1 |
| G07 依赖漏洞 | `bun run audit` | Go 1.27.4 no vulnerabilities；npm audit 生产 high/critical 0 |
| G08 构建 | `bun run build:check` | 已接入 |
| G09 编码 | `bun run check:encoding` | 已接入 |

G07 首次用 Go 1.27.3 检出 GO-2026-6859（net/http），已升级 Go 1.27.4；`bun audit` 在本机 registry 返回 404，改用 `scripts/audit-frontend.mjs` 在临时目录跑官方 registry 的 `npm audit`（只审计生产依赖，不写入仓库锁文件）。

## 桌面壳与 headless（M0-06）

- 桌面模式：`bun run dev` 或运行 `ProjectHub.exe`；窗口加载 `http://127.0.0.1:<PORT>/`，`mygo dev` 下加载 Vite（`MYGO_DEV_URL`）。
- 单实例：第二次启动只恢复并聚焦已有窗口。
- 关窗隐藏到托盘；托盘菜单：打开主界面、在浏览器中打开、复制局域网地址（多个地址时子菜单）、开机启动、退出。
- 托盘退出/系统退出：先停止 HTTP 服务，再关闭数据库与日志。
- 端口占用：原生错误对话框提示端口号，并说明可能已有 ProjectHub 在运行。
- 数据目录：桌面模式与 headless 缺省都是 `%AppData%\ProjectHub`，环境变量 `DATA_DIR` 可覆盖。
- 无窗口模式：`go run . --headless`（或安装包 exe 加 `--headless`），只运行 HTTP 服务，无窗口与托盘。

托盘图标可见性、菜单点击、开机启动真实开关与系统“启动应用”列表、托盘退出后的端口释放需要真实窗口人工验收；本轮已自动验证窗口、关窗隐藏、单实例、端口占用对话框与 headless。

## 前端底座（M0-05）

- 应用壳：顶栏 56px、侧栏 236px（1024 宽起收起为 60px）、内容内边距 24px；颜色/字体/圆角/动效来自 `src/styles/tokens.css`（复制自 `docs/design/tokens.css`）。
- 字体：`public/fonts/` 自托管 Inter、Manrope、JetBrains Mono（SIL OFL，许可见 `public/fonts/OFL.txt`）。
- 组件：shadcn/ui（Radix）`Button`、`Tooltip`；`components.json` 使用 `radix-nova` 风格。
- 路由：`/setup` 为真实初始化页；`/login`、`/change-password` 目前是后续任务的跳转目标；`/`、`/projects`、`/my-tasks`、`/trash`、`/settings` 仍为标题占位页。顶栏团队名来自 `GET /api/bootstrap`，状态胶囊来自真实 `GET /api/health`。
- 接口客户端：`src/api/client.ts` 的 `apiFetch`（10 秒超时、`ApiError`、网络 `NETWORK_ERROR`、超时 `TIMEOUT`、204 返回 `undefined`）。
- 开发联调：

```powershell
bun run dev:server   # Go API + 迁移，8080
bun run dev:web      # Vite，5173，/api 代理到 8080
```

浏览器打开 `http://localhost:5173`。生产验证：

```powershell
bun run build:web
go run -tags release . --headless
# 浏览器打开 http://127.0.0.1:8080/
```

Go 服务在 `release` 构建中嵌入 `dist/`；无 `dist/` 时访问首页会显示“前端尚未构建，请运行 bun run build:web”，且 `go vet` / `go test` 仍可通过。`/projects` 刷新回落 `index.html`；`/assets/*` 长缓存，`index.html` 为 `no-cache`。

## 领域基础与契约样例（M0-04）

- `internal/domain/errors.go`：API 2.1 的 19 个错误码。
- `internal/domain/enums.go`：角色、项目/任务状态、优先级、进展类型、风险等级、备份类型/结果。
- `internal/domain/dates.go`：日历日、`AddDays`、`DiffDays`、`WeekRange`、`TodayIn`。
- `internal/domain/validate.go`：`Text`（去首尾空白、按码点计数）、`HTTPURL`（仅 http/https）。
- `contract/error-codes.json`、`contract/enums.json`：Go 与前端共用的错误码/枚举基线。
- `contract/fixtures/`：`health-ok`、`unknown-api-404`、`origin-rejected-403`；Go `internal/app/fixtures_test.go` 与 Vitest `src/api/fixtures.test.ts` 读取同一批样例，`ignore` 路径只要求字段存在。
- `src/api/types.ts`：前端错误码/枚举常量、`HealthResponse`、`ApiErrorEnvelope` 与运行时校验函数。

契约漂移测试会故意多加错误码或删掉样例校验器来确认两端会失败；正常状态：

```powershell
bun run test
```

预期：Go 测试与 95 个 Vitest 测试全部通过。

## 文档入口

- [CLAUDE.md](CLAUDE.md)：项目约束与文档索引
- [WORKFLOW.md](WORKFLOW.md)：开发阶段、审核与完成标准
- [PRODUCT.md](PRODUCT.md)：产品定位与边界
- [docs/PRD.md](docs/PRD.md)：当前迭代需求
- [docs/技术设计.md](docs/技术设计.md)：技术栈、架构、安全与质量门禁
- [docs/API.md](docs/API.md)：接口契约
- [docs/数据库设计.md](docs/数据库设计.md)：数据模型与迁移
- [DESIGN.md](DESIGN.md)：全局 UI 设计契约
- [docs/PLAN-ROADMAP.md](docs/PLAN-ROADMAP.md)：里程碑路线
- [docs/发布清单.md](docs/发布清单.md)：部署、验证、升级、恢复与已知限制
- [docs/使用说明.md](docs/使用说明.md)：管理员、成员与常见问题
- [docs/plans/PLAN-M0.md](docs/plans/PLAN-M0.md)：M0 已完成计划与验证记录
- [docs/plans/PLAN-M1.md](docs/plans/PLAN-M1.md)：M1 账号与会话计划（已验收）
- [docs/plans/PLAN-M2.md](docs/plans/PLAN-M2.md)：M2 分组与项目计划（已验收）
- [docs/plans/PLAN-M3.md](docs/plans/PLAN-M3.md)：M3 任务与进展计划（已验收，B32）
- [docs/plans/PLAN-M4.md](docs/plans/PLAN-M4.md)：M4 总览与项目视图计划（已验收，B39）
- [docs/plans/PLAN-M5.md](docs/plans/PLAN-M5.md)：M5 实时同步与冲突计划（已验收，B44；A5 于 2026-12-07 复验通过）
- [docs/plans/PLAN-M6.md](docs/plans/PLAN-M6.md)：M6 回收站与备份计划（已验收，B48）
- [docs/plans/PLAN-M7.md](docs/plans/PLAN-M7.md)：M7 P0 发布计划（M7-01、M7-02 已完成；M7-03 部分完成、跳过剩余验证；M7-04 已完成，P0 上线已确认；M8 暂不启动）

## 当前限制

- HTTP 服务已有健康检查、bootstrap、初始化、登录、退出、会话中间件、改密、个人显示名、成员管理与目录、分组管理、项目列表、项目新建/编辑/快捷状态、详情/成员/移交/回收站入口、任务 CRUD/快捷操作、我的任务分桶与地址参数抽屉、总览 KPI 与结论、项目筛选/搜索/侧栏计数、分组看板、三视口适配与 G06 性能测量。M1–M7 端到端闭环已自动化（含实时同步、冲突、回收站、备份与双标签接管）。
- 数据库已有 P0 表结构与初始化数据；前端有认证壳、初始化页、登录页、重新登录框、强制改密页、个人设置页、成员管理页、分组管理页、带筛选/搜索与分组看板的项目页、总览与三视口适配、我的任务页和总览页。
- 领域层已有日期/校验/枚举、项目风险、权限矩阵与任务紧迫度分桶；统计与总览指标从 M4 开始。
- 托盘/桌面窗口未单独人工验收（D10 只验收无窗口模式）；S4U 开机自启已注册并手动启动验证，真实重启未验证（M7-03/B55）。
- G04 已在 M7-02 填满附录 A（AC01–AC28 与规则类别表，部分边界在备注列明）；G06 三项均已接入；G07 覆盖 Go 与生产前端依赖。
- 已按用户 2026-12-07 指示提交并上传到 GitHub；后续改动仍需单独确认。