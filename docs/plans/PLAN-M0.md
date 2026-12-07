# M0 实施计划：基础工程

> 状态：计划 v0.2（2026-12-04）。**M0 已验收：M0-01 至 M0-08 均跳过亲测；M0-08 的 V4 部署机实测按用户指示推迟到 M7-02（B14）。** M0-05 的 apiFetch TDD 偏差已由用户接受（B9）。v0.1（Node/TypeScript 版，同日编写，未审核、未执行）因技术栈改为 Go + React + mygo（技术设计 TD-01）整体改写，变化见第 11 节账本。
> 对应 WORKFLOW 阶段 10（搭建基础工程）；能力 C01（技术设计第 9 节）。负责人：用户。
> 执行分工：M0-01 由当前会话 agent 按用户 2026-12-04 指示执行（B3）；M0-02 起执行者以用户当轮指示为准，仍按单项放行。提示词：M0-01 见 [开发提示词-M0-01.md](../开发提示词-M0-01.md)，M0-02 至 M0-08 见 [开发提示词-M0.md](../开发提示词-M0.md)。
> 全项目路线与当前计划入口：[PLAN-ROADMAP.md](../PLAN-ROADMAP.md)。

## 1. 目标、范围与授权

- **目标**：建立能跑、能测、能部署的空壳工程，为 M1 起的业务切片提供统一底座。完成后：浏览器访问与 mygo 窗口都能打开应用壳，页面通过真实接口取到服务健康状态；空库自动迁移出全部 P0 表；G01–G09 门禁都已接入并做过违规对照；`mygo build` 安装包能在 Windows 部署机按选定模式自启、局域网可访问（V4）。
- **关联需求**：PRD 第 10 节（可用性、安全、兼容）、第 9 节“数据文件损坏”“服务端异常”；技术设计 v2 第 2–6、10 节；API.md 第 2 节全局约定与 SYS-01；数据库设计全部表与第 6 节迁移规则；DESIGN 第 3、4 节令牌与布局。
- **包含**：任务 M0-01 至 M0-08（第 4 节）。
- **不包含**：任何业务接口与页面（初始化、登录、项目等从 M1 开始）；会话中间件只预留挂载位置；风险、统计、权限函数（M2）；SSE 推送（M5）；备份定时任务与备份页（M6，M0 只实现迁移前备份用的 `VACUUM INTO` 能力）。
- **用户批准的范围**：尚无，见第 8 节。
- **本轮允许的操作**：只改文档；未获准前不建工程、不装依赖、不下载文件、不改系统设置。

## 2. 前置资料与现状

| 输入 | 版本或实际情况（2026-12-04 核对） | 待解决缺口 | 是否阻断 |
| --- | --- | --- | --- |
| PRODUCT / PRD | PRODUCT v1.0；PRD v1.0 含 CR01–CR03 | 无 | 否 |
| 设计稿 / DESIGN | [设计稿](../design/index.html) 已审核；DESIGN v1.0；令牌源 [tokens.css](../design/tokens.css) | 字体已下载并自托管（A3/B8） | 否（已解决） |
| 技术方案 | 技术设计 v2（TD-01：Go + React + mygo 主机桌面壳）**待确认**；V1–V3 已用 Go 重验通过（`spikes/stage07-go/`） | 技术栈与门禁命令改写待确认 | **是** |
| API / 数据模型 | API.md v1.0、数据库设计 v1.0（实现位置已随 TD-01 更新，业务契约不变） | 无 | 否 |
| 现有代码 | 只有文档、`docs/demo`（参考实现）、`spikes/stage07`（Node 历史验证）、`spikes/stage07-go`（Go 验证）；**没有业务代码**；**不是 Git 仓库** | A1 | 否 |
| 运行环境 | Windows 11；Go 1.27.4（M0-07 从 1.27.3 升级）；Bun 1.3.13；mygo CLI 0.11.1；Node 26.14.0；golangci-lint 2.15.0、gofumpt 0.12.0、govulncheck v1.10.0、@playwright/test 1.65.2；本机有 Edge、Chrome；WebView2 随 Windows 11 自带 | 依赖安装与 CLI 升级授权（A2） | 是（M0-01 前） |
| Skills | `.claude/skills/`：go-service-engineering、mygo-app-scaffold、mygo-web-app、vite、tailwind-design-system、react-best-practices、composition-patterns、frontend-design-tokens、fixing-accessibility；nodejs-* 两个停用 | 实际触发情况在首次适用任务记录 | 否 |

## 3. 路线基线与阶段依赖

- 路线版本：[PLAN-ROADMAP.md](../PLAN-ROADMAP.md) v0.2（待与本计划一同审核）。
- 前序里程碑：无；依赖阶段 01–08 已确认文档与技术设计 v2（第 8 节来源基线）。
- **交给 M1 的产物**（交接时按实际结果更新）：路由与中间件装配方式、`httpx.Error` 与错误写出函数、会话中间件挂载点；`store.Open`、`store.Tx`、`store.RecordChange`、`store.WithIdempotency`、迁移目录；`domain` 的枚举、错误码、日期与校验函数；`contract/fixtures` 格式与两端校验方式；前端 `apiFetch`、`ApiError`、`queryClient`、应用壳与路由骨架、设计令牌；桌面壳启动流程；G01–G09 命令与 README 用法；发布清单初版。
- M0-02 已落地的交接接口：
  - `config.Load(env func(string) string, dataDirOverride string) (config.Config, error)`；`Config{Port int; Host string; DataDir string; LogLevel slog.Level}`；读取缺省值 → `DATA_DIR/config.json` → 环境变量。
  - `httpx.Error{Status, Code, Message, Details}`、`httpx.WriteError(w,r,err)`、`httpx.NewLogger(dir, level)`、`httpx.Health(db, version)`、`httpx.Chain` 及 `Recover`、`TraceID`、`RequestLogger`、`SecurityHeaders`、`BodyLimit`、`OriginCheck`、`SessionPlaceholder` 中间件；`MaxBodyBytes = 1 << 20`。
  - `app.Deps{Config, DB, Log, Version, DataUnavailable}`、`app.New(Deps) http.Handler`；健康检查 `GET /api/health`；未匹配 `/api/*` 的 JSON 404；`newHandler` 供同包测试注入路由。
  - `main.go` 的 `--headless` 分支与 `runHeadless()`；服务启动、10 秒优雅关闭、日志与 SQLite 文件位于 `DataDir`；`version` 变量缺省 `dev`。
  - 测试：`internal/config/config_test.go`、`internal/httpx/log_test.go`、`internal/app/app_test.go`；`bun run dev:server`。
- M0-03 已落地的交接接口：
  - `store.Open(path) (*sql.DB, error)`；DSN 含 WAL、`busy_timeout=5000`、`foreign_keys=1`、`synchronous=NORMAL`、`_txlock=immediate`。
  - `store.QuickCheck(ctx, db) error`；`store.Migrate(ctx, db, before) ([]string, error)`；`ErrChecksumMismatch`；`migrateFS` 供同包测试注入迁移文件。
  - `store.Tx(ctx, db, fn) error`；`store.RecordChange(ctx, tx, Change) (seq, error)`；`store.WithIdempotency(ctx, tx, IdemKey, create) (id, replayed, error)`；`store.BackupTo(ctx, db, path) error`。
  - `internal/store/migrations/0001_init.sql` 建 12 张表与 12 个命名索引；`.gitattributes` 固定 `*.sql` 为 LF；迁移校验和先统一换行再算 SHA-256。
  - `main` 的无窗口启动顺序：`store.Open` → `QuickCheck` → `Migrate` → HTTP；打开/检查失败时 `DataUnavailable=true`，业务 API 503、健康检查 `db=unavailable`；迁移失败退出启动。
  - 测试：`internal/store/store_test.go`（建表、索引、约束、校验和、before、回滚、事务、变更日志、幂等、备份、损坏库）。
- M0-04 已落地的交接接口：
  - `internal/domain`：`ErrorCodes`（19 个）与 `Code*` 常量；`Enums`（role/projectStatus/taskStatus/priority/logKind/riskLevel/backupKind/backupStatus）与常量；`IsCalendarDate`、`AddDays`、`DiffDays`、`WeekRange`、`TodayIn`；`Text`、`HTTPURL`。
  - `contract/error-codes.json`、`contract/enums.json`；`contract/fixtures/{health-ok,unknown-api-404,origin-rejected-403}.json`，格式含 `ignore` 字段路径。
  - `internal/app/fixtures_test.go`：同一批样例经 `app.New` 发请求并比较；`src/api/types.ts` 的 `API_ERROR_CODES`、`API_ENUMS`、`isHealthResponse`、`isApiErrorEnvelope`；`src/api/fixtures.test.ts` 的样例与漂移测试。
  - `tsconfig.json` 增加 `resolveJsonModule` / `allowSyntheticDefaultImports`，未新增依赖。
- M0-05 已落地的交接接口：
  - `src/styles/tokens.css`（从设计稿复制）、`index.css`（Tailwind 4 + shadcn 变量映射）、`fonts.css`；`public/fonts/*.woff2` 与 `OFL.txt`。
  - `src/api/client.ts`：`apiFetch<T>(path, init)`、`ApiError`（状态、code、message、details、traceId；网络 `NETWORK_ERROR`、超时 `TIMEOUT`、204 返回 undefined）；`queryClient.ts`。
  - `src/app/App.tsx`、`AppShell.tsx`、`PlaceholderPage.tsx`：路由 `/`、`/projects`、`/my-tasks`、`/trash`、`/settings`；顶栏、侧栏、健康状态胶囊；1024 收起为 60px。
  - `src/components/ui/{button,tooltip}.tsx`、`src/lib/utils.ts`、`components.json`（shadcn radix-nova，按钮与 tooltip）。
  - Go：`web_release.go`、`web_dev.go`、`httpx.Static`、`app.Deps.Web`；release 构建嵌入 `dist/`，无 dist 时返回构建提示；SPA 回落、assets 长缓存、index no-cache。
  - Vite：`@` alias、`/api` 代理到 `http://127.0.0.1:8080`；`dev:server` + `dev:web` 联调。
- M0-06 已落地的交接接口：
  - `internal/app.Start(app.StartOptions{DataDirOverride, Web, Version}) (*Runtime, error)`，`Runtime.Wait(ctx)`、`Runtime.Shutdown(ctx)`、`Runtime.URL()`；headless 与桌面共用。
  - `internal/desktop.Run(web fs.FS, version string) error`：桌面单实例锁、`OnSecondInstance`、窗口、关窗隐藏、外链系统浏览器、托盘菜单、端口占用原生对话框、`OnWillQuit` 关闭托盘/HTTP/DB。
  - `internal/desktop.LANURLs(port int, ips []net.IP) []string` 纯函数（私有地址优先、去重、跳过回环/链路本地/IPv6），测试覆盖。
  - `main.go` 只选模式；`--headless` 走 `app.Start`，桌面走 `desktop.Run`；窗口 `UseContentSize: true`，1280 内容区保持侧栏展开。
  - 开发地址判定：`mygo dev` 的 `MYGO_DEV_URL`（v0.11.1 `cmd/mygo/dev.go` 设置，`frontend.go` 使用）；否则 `Runtime.URL()`。
- M0-07 已落地的交接接口：
  - `package.json`：`test`（Go + Vitest）、`e2e`（build:web + 临时数据 + Playwright CLI）、`build:check`（build:web + `go build -tags release`）、`audit`（govulncheck + `scripts/audit-frontend.mjs` npm audit）、`perf`（`go run -tags perf ./scripts/perf`）。
  - `e2e/playwright.config.ts`：Edge/Chrome 两个 project，`PORT=18080`、`DATA_DIR=test-results/e2e-data`，release headless webServer；`e2e/smoke.spec.ts` 验证应用壳与“服务正常”。
  - `scripts/audit-frontend.mjs`：临时锁文件，`npm audit --registry=https://registry.npmjs.org --omit=dev`，high/critical > 0 失败。
  - `scripts/perf/main.go` + README：M0 规模造数骨架（默认 10,000 行），阈值与真实规模留 M4-03。
  - G04 清单骨架在第 10 节；技术设计第 10 节已更新接入状态与自身验证证据。
  - Go 1.27.4（`go.mod` `go 1.27.4`），修复 govulncheck 的 GO-2026-6859。
- M0-08 已落地的交接产物：
  - `scripts/build-release.mjs`：`bun run build` 带 `-tags=release`，从 `mygo.config.ts` 注入 `main.version`；健康检查 version 与配置一致。
  - `build/windows-amd64/ProjectHub.exe`（14,627,328 bytes）与 `projecthub-setup-0.1.0-amd64.exe`（5,099,360 bytes）。
  - headless 未设置 `DATA_DIR` 时缺省 `%AppData%\ProjectHub`，避免任务计划 cwd 造成数据写错位置；`DATA_DIR`/config.json 可覆盖。
  - `docs/发布清单.md` 初版（安装、无窗口任务、防火墙、重启、另一台电脑、停止/升级/恢复、未实测标记）。
  - V4 部署机实测仍待用户执行；M0 整体验收与 M1 计划需用户另行确认。

## 4. 当前任务清单

| 编号 | 目标与需求来源 | 修改范围 | 前置依赖 | 执行角色 | 验证与完成条件 | 状态 |
| --- | --- | --- | --- | --- | --- | --- |
| M0-01 | mygo 工程脚手架与工具链（技术设计第 2、3 节；G01 / G02 / G09） | 根目录工程文件、`main.go`、`internal/` 骨架、`src/`、`contract/`、`scripts/` | T0、A2 批准（A1 建议） | 当前会话 agent（B3） | 见 9.1 | 已验收（跳过亲测，B5） |
| M0-02 | Go HTTP 服务底座（技术设计 4.1、第 5–6 节；API 第 2 节、SYS-01） | `internal/config`、`internal/httpx`、`internal/app`、`main.go` 的 `--headless` 分支 | M0-01 | 当前会话 agent（B5） | 见 9.2 | 已验收（跳过亲测，B6） |
| M0-03 | 数据库与迁移（数据库设计全部表、第 4、6 节） | `internal/store/` | M0-02 | 当前会话 agent（B6） | 见 9.3 | 已验收（跳过亲测，B7） |
| M0-04 | 领域基础与契约样例（API 第 2 节；数据库设计 1.2 节） | `internal/domain/`、`contract/fixtures/`、`src/api/` 的样例测试 | M0-03 | 当前会话 agent（B7） | 见 9.4 | 已验收（跳过亲测，B8） |
| M0-05 | 前端底座（DESIGN 第 3–5 节） | `src/`、`public/fonts/`、Go 静态文件提供 | M0-04；A3、A7 | 当前会话 agent（B8） | 见 9.5 | 已验收（跳过亲测，B9） |
| M0-06 | mygo 桌面壳（技术设计第 3、6 节） | `main.go`、`internal/desktop/`、`internal/app` 启动函数 | M0-05 | 当前会话 agent（B9） | 见 9.6 | 已验收（跳过亲测，B10） |
| M0-07 | 测试与门禁接入（技术设计第 10 节） | `package.json` 脚本、`e2e/`、`scripts/`、技术设计第 10 节接入状态 | M0-02–M0-06 | 当前会话 agent（B10/B11） | 见 9.7 | 已验收（跳过亲测，B12） |
| M0-08 | 打包与部署实测 V4（技术设计第 6、7 节） | 构建配置、`README.md`、`docs/发布清单.md`、技术设计第 7 节 | M0-07；A4 | 当前会话 agent 准备；管理员步骤由用户执行或批准后执行（B12/B13） | 见 9.8 | 已验收（跳过亲测；V4 推迟 M7-02，B14） |

- 状态可用：待做、进行中、阻塞、待验证、待用户回复、已验收；自动检查通过不等于用户亲测通过。
- 按编号顺序，每轮只执行一个任务，不并行、不预改下一项。
- M0 是基础框架里程碑：验收结论只说明“底座可用”，不能写成任何业务功能已完成。

## 5. 协作与依赖

- 规划 agent 与写代码 agent 不同时修改代码。写代码 agent 只改当前放行任务的范围；需要改契约（API.md、数据库设计、DESIGN、技术设计）时停下汇报，由用户确认后规划 agent 或经授权的写代码 agent 修改。
- 共享产物：错误码与枚举（`internal/domain` + `src/api/types.ts`，同步 API.md）、迁移文件（`internal/store/migrations/`，同步数据库设计）、设计令牌（`src/styles/tokens.css` 来自 `docs/design/tokens.css`，同步 DESIGN）、接口样例（`contract/fixtures/`，同步 API.md）。
- 汇合点：M0-05 是前后端第一次联通（页面调用 SYS-01）；M0-06 是桌面壳与服务第一次合体；M0-07 汇总门禁。
- `docs/demo/`、`spikes/` 只读，不修改、不并入工程（`spikes/stage07-go` 有自己的 `go.mod`，工程根目录 `go.mod` 不包含它）。

## 6. 验证、风险与回退

| 验证项 | 前置条件与方法 | 预期结果 | 实际结果 / 证据 | 状态 |
| --- | --- | --- | --- | --- |
| 安装与锁定 | `go mod tidy`、`bun install` | 成功；生成 `go.sum`、`bun.lock`；版本与 9.1 一致 | 成功；实际版本见 9.1；`go.mod` 的 `go` 指令为 1.27.3（本机工具链版本） | 已验证（M0-01） |
| G01–G09 自身验证 | 每项放入已知违规样例运行，再移除 | 违规时退出码非 0，正常时 0；工具报错不被当作通过 | G01/G02/G03/G05/G08/G09 违规对照失败、正常通过；G07 升级 Go 1.27.4 后 govulncheck 0、npm audit 生产 0；G04 清单骨架；G06 脚本可跑、阈值 M4-03 | 部分验证（M0-07：G04/G06 部分） |
| HTTP 服务底座 | `go test ./internal/... .`；`go run . --headless` + `curl.exe`；`bun run dev` | 测试全过；健康检查、Origin、404、日志符合契约；桌面窗口仍可打开 | 15 个测试（含 7 个子测试，共 22 个通过项）；health 200 / evil Origin 403 / unknown 404；日志生成；`bun run dev` 窗口标题 ProjectHub；Ctrl+C 未自动验证 | 已验证（M0-02，Ctrl+C 待亲测） |
| 前后端联通 | 开发模式启动后浏览器访问 | 应用壳显示“服务正常”，数据来自 `/api/health` | `dev:server` + `dev:web`：应用壳显示服务正常；停服务后显示服务异常；生产 release 服务也显示同一壳 | 已验证（M0-05） |
| 前端静态服务 | `go run -tags release . --headless`；无 dist 时 `go vet` / `go test` | 应用壳、SPA 回落、缓存头；无 dist 提示 | release 通过；`/projects` 刷新 200；assets 长缓存；无 dist 返回构建提示 | 已验证（M0-05） |
| 桌面壳 | 启动程序 | 窗口显示同一应用壳；托盘可用；重复启动不再开新进程 | 窗口显示应用壳；关窗隐藏后 HTTP 仍可用；重复启动只保留 1 个进程并显示已有窗口；端口占用原生对话框出现；托盘菜单/开机启动/退出待人工 | 部分验证（M0-06，托盘人工） |
| 空库迁移 | 删除临时数据目录后启动 | 全部 P0 表、索引、约束存在 | 12 张表、12 个命名索引、`schema_migrations` 记录 `0001_init.sql`；健康检查 `db=ok` | 已验证（M0-03） |
| 迁移校验与备份 | 篡改 checksum；有待执行迁移时调用 `before`；`VACUUM INTO` 备份 | 拒绝启动 / 调用一次 / 备份完整 | 单元测试通过（checksum、before、BackupTo） | 已验证（M0-03） |
| 损坏数据库 | 删除 `-wal`/`-shm` 后写入 4 KB 随机字节并启动 | 健康 `db=unavailable`；业务 503；原文件不变 | 手动验证通过；首次因 WAL sidecar 残留得到 ok，清理后复验通过 | 已验证（M0-03，需清理 sidecar） |
| 契约样例与领域基础 | Go 测试 + Vitest；契约文件故意漂移 | 样例与契约两端一致 | Go 57 个通过项、Vitest 6 个通过；多加错误码/删校验器均使对应测试失败并还原 | 已验证（M0-04） |
| 部署机 V4 | 安装包装到部署机，按选定模式设置自启与防火墙，重启 | 重启后服务可用；同网段另一台电脑打开应用壳 | 安装包已生成；本机 exe headless 冒烟通过；部署机安装/任务计划/防火墙/重启/另一台电脑未执行 | 未验证（待用户部署机） |

| 风险 | 影响 | 处理 |
| --- | --- | --- |
| mygo 0.x 版本 API 与 skill、文档描述不一致 | 脚手架或桌面壳写法出错 | 一切以锁定版本 v0.11.1 的本机源码（`go list -m -f '{{.Dir}}' github.com/egoist/mygo`）为准；模板逐字照抄本机 `cmd/mygo/template/web` |
| mygo 构建时嵌入 `frontendDist`，Go 服务又 `go:embed` 同一产物 | 安装包里前端重复一份 | M0-06 / M0-08 实测；若 mygo 允许关闭嵌入或可从其嵌入读取则只保留一份，否则接受重复并记录 |
| TypeScript 7 与 ESLint 插件、Vitest 不兼容；Vitest、ESLint 在 Bun 下运行异常 | G01 / G02 / G03 无法通过 | M0-01 实测；工具在 Bun 下异常时改用本机 Node 26 运行该工具；TS 7 不兼容时**停下汇报**，由用户决定版本，不自行降级 |
| WebView2 运行时缺失（Windows 10 部署机） | 窗口打不开 | 发布清单写明安装 WebView2 运行时；无窗口模式不受影响 |
| NSIS 打包需联网下载工具 | M0-08 打包失败 | 开发机联网完成打包；失败时用 `mygo build -skip-installer` 出单独 exe 并记录 |
| 开机自启依赖用户登录（桌面模式） | 不满足“开机即可用” | 提供无窗口模式 + 任务计划程序；M0-08 由用户选定 |
| Playwright 无法驱动本机 Edge / Chrome | G05 无法运行 | 改为下载 Playwright 自带浏览器，需另行授权 |
| 部署机不可用或无管理员权限 | V4 无法实测 | M0-08 标为阻塞，保留本机演练结果，实测推迟到 M7-02 |

真实命令以 README 为入口；M0-01 前没有可运行命令，表中命令为计划，执行后按实际回填。

## 7. 未决问题与审核

| 问题 | 当前事实或选项 | 影响 | 是否阻断 | 需要谁确认 |
| --- | --- | --- | --- | --- |
| T0 技术设计 v2（TD-01）与门禁命令改写 | 已关闭：用户确认（B3） | M0 全部任务 | 否（已关闭） | 用户 |
| A1 是否初始化本地 Git 仓库 | 已关闭：用户批准，已 `git init`，未提交、未推送（B3） | 审查与回退 | 否（已关闭） | 用户 |
| A2 依赖与工具安装 | 已关闭：用户批准 M0-01 依赖与工具（B3）；TypeScript 改用 6.0.3（B4） | 无法建立工程 | 否（已关闭） | 用户 |
| A3 自托管字体下载 | Manrope、Inter、JetBrains Mono 的 woff2（SIL OFL 许可），只含拉丁字符，中文用系统字体 | 字体效果；不批准则只用系统字体 | 已批准（B8） | 用户 |
| A4 部署机、管理员权限与运行模式 | Windows 10/11 部署机（可以是本机）；桌面模式（登录后自启）或无窗口模式（任务计划程序开机自启）；管理员权限用于防火墙与任务计划；重启一次；同网段另一台电脑 | V4 | 部分确认（B13）：无窗口模式；管理员步骤批准；部署机由用户实测 | 用户 |
| A5 独立审查 | M0 自审；M1-02、M5、M7-01 安排独立审查（路线图） | 审查方式 | 否 | 用户 |
| A6 govulncheck 安装 | `go install golang.org/x/vuln/cmd/govulncheck@latest` | G07 | 已批准（B11） | 用户 |
| A7 shadcn/ui 初始化与组件依赖 | `bunx shadcn init` 及 M0-05 用到的组件（会从 shadcn 官方注册表下载组件源码，并安装 Radix 等依赖包） | 前端组件体系 | 已批准（B8） | 用户 |
| A8 Playwright 测试包 | 安装 `@playwright/test`；使用本机 Edge / Chrome（`channel`），不下载 Playwright 自带浏览器 | G05 | 已批准（B11） | 用户 |

- 计划获批不等于所有任务已放行。M0-01 须明确获准启动；之后每个任务须等你处理上一项的亲测选择并明确同意继续。

## 8. 来源基线、执行方式与批准记录

| 资料 | 路径与版本 / 核查日期 | 本次适用范围 | 已确认依据 | 后续变动影响 |
| --- | --- | --- | --- | --- |
| PRD | [PRD.md](../PRD.md) v1.0 + CR01–CR03，2026-12-04 | 第 9、10 节 | 用户 2026-12-04 确认 | 字段变化影响 M0-03 |
| DESIGN / 设计稿 | [DESIGN.md](../../DESIGN.md) v1.0、[tokens.css](../design/tokens.css) | 令牌、布局、应用壳 | 用户 2026-12-04“进阶段 06 定稿” | 令牌变化影响 M0-05 |
| 技术设计 | [技术设计.md](../技术设计.md) 技术栈 v2（TD-01） | 架构、安全、部署、门禁 | **待确认**（T0） | 影响全部任务 |
| API | [API.md](../API.md) v1.0 | 第 2 节、SYS-01 | 用户 2026-12-04“都按建议定” | 错误码变化影响 M0-02 / M0-04 |
| 数据库设计 | [数据库设计.md](../数据库设计.md) v1.0 | 全部表、迁移规则 | 同上 | 表结构变化影响 M0-03 |

- 执行方式：一个任务编号一次放行，任务内不逐工具调用请示。整阶段批准、压缩上下文、更换 agent 都不能替代下一任务放行。
- 写代码 agent 每次开工前先读：根目录 CLAUDE.md、WORKFLOW.md 第 5 节、路线图、本计划、当前任务涉及的契约章节；完成后把实际结果写入本计划第 9、11 节对应位置，然后汇报并问“这项你要亲测吗？”。
- 工作区：`E:\WebApp\projectHub\projectHub-mygo`，非 Git 仓库（A1）；无测试基线。
- 隔离空间、子 agent、外部模型：M0 不使用。工具安装：A2、A3、A6。Git 提交：即使 A1 批准，提交仍逐次由你决定。
- TDD：M0-02–M0-04 的行为代码测试先行；M0-05 接口客户端测试先行。已批准例外：M0-05 视觉部分用三视口截图对照设计稿（B8）；M0-06 桌面壳原生行为用真实窗口人工验收清单（B9）。M0-04 与 M0-05 的 TDD 过程偏差已记录并经用户接受；M0-08 部署实机演练记录已按 B13 批准。
- 风险级别：M0 全部为低到中风险，自审（A5）。

| 批准标识 | 用户明确确认的内容与范围 | 依据和时间（可核实） | 限制 / 到期条件 | 影响任务 |
| --- | --- | --- | --- | --- |
| B2 | 开发（含 M0-01 脚手架）改由用户指定的写代码 agent 执行，规划 agent 只提供提示词 | 2026-12-04 用户原话“提供第一段提示词，我会让另外一个agents进行开发” | 不等于 T0 / A1 / A2 已批准，也不等于 M0-01 已放行 | 全部 |
| B1 | 技术栈改为 mygo + Go + React，mygo 做主机桌面壳；先改文档再搭脚手架；写代码由另一个 agent 执行 | 2026-12-04 用户原话“执行代码编写任务的是另外一个agents，你先搭建mygo + go + react的脚手架先吧，然后提供提示词给我”，及选择题“主机桌面壳”“先改文档再搭” | 文档修订稿仍需用户确认（T0）；不等于 M0-01 放行 | 全部 |
| B3 | 确认 T0（技术设计 v2 与第 10 节 G01–G09 命令）；批准 A1 执行 `git init`（不推送、不自动提交）；批准 A2 安装/升级 M0-01 依赖与工具；允许使用已安装的 Node 26.14.0；明确前端开发必须严格按设计稿 | 2026-12-04 用户原话“执行M0-01 ，在开发的过程中，前端需要严格按照设计稿进行开发”，并在开工确认中选择“确认 T0”“执行 git init”“批准全部 A2”“使用 Node 26.14.0” | 仅放行 M0-01；不自动提交、不推送；M0-02 起仍需逐项放行；前端严格按设计稿的要求对 M0-05 起的页面生效，M0-01 不提前实现业务 UI | M0-01（及后续前端任务的设计约束） |
| B4 | 同意 TypeScript 从 7 降到 6.0.3，以接入 typescript-eslint/ESLint；其余技术栈不变 | 2026-12-04 用户选择“降级到 TypeScript 6.0.3（推荐）”；原报错为 `typescript-eslint does not support TS 7.0.`，其 peer 要求 `typescript >=4.8.4 <6.1.0` | 仅版本调整；G02 恢复可执行；技术设计第 2、9 节同步记录 | M0-01 及后续前端任务 |
| B5 | M0-01 跳过亲测；同意开始 M0-02 | 2026-12-05 用户选择“跳过亲测，同意 M0-02” | 仅放行 M0-02；M0-03 起仍需逐项放行；M0-01 不得改记为“亲测通过” | M0-02 |
| B6 | M0-02 跳过亲测；同意开始 M0-03 | 2026-12-05 用户原话“跳过亲测，继续 M0-03” | 仅放行 M0-03；M0-04 起仍需逐项放行；M0-02 不得改记为“亲测通过” | M0-03 |
| B7 | M0-03 跳过亲测；同意开始 M0-04 | 2026-12-05 用户原话“跳过亲测，继续 M0-04” | 仅放行 M0-04；M0-05 起仍需逐项放行；M0-03 不得改记为“亲测通过” | M0-04 |
| B8 | M0-04 跳过亲测；同意开始 M0-05；批准 A3 字体下载、A7 shadcn 初始化与组件依赖；批准 M0-05 视觉部分用三视口截图对照替代 TDD；接受 M0-04 的 TDD 过程偏差 | 2026-12-05 用户原话“跳过亲测，继续 M0-05”，并逐项选择“批准下载字体”“批准 shadcn”“批准截图对照”“接受偏差” | 仅放行 M0-05；M0-06 起仍需逐项放行；M0-04 不得改记为“亲测通过”；视觉例外仅限 M0-05 视觉部分，接口客户端仍测试先行 | M0-05 |
| B9 | M0-05 跳过亲测；接受 apiFetch 的 TDD 过程偏差；同意开始 M0-06；批准原生窗口/托盘/开机启动用真实窗口人工验收清单替代 TDD | 2026-12-05 用户原话“跳过亲测，接受偏差，继续 M0-06”，并选择“批准人工验收清单” | 仅放行 M0-06；M0-07 起仍需逐项放行；M0-05 不得改记为“亲测通过”；人工验收仅覆盖原生行为，可测纯函数仍写单元测试 | M0-06 |
| B10 | M0-06 跳过亲测；同意开始 M0-07 | 2026-12-05 用户原话“跳过亲测，继续 M0-07” | 仅放行 M0-07；M0-08 仍需单独放行；A6/A8 仍需单独批准；M0-06 不得改记为“亲测通过” | M0-07 |
| B11 | 批准 A6 安装 govulncheck；批准 A8 安装 `@playwright/test` 并使用本机 Edge/Chrome（不下载浏览器）；批准升级 Go 到 1.27.4；批准用 npm audit（官方 registry）替代 404 的 `bun audit` | 2026-12-05 用户逐项选择“批准安装（govulncheck）”“批准安装并使用本机浏览器”“升级到 Go 1.27.4”“改用 npm audit” | Go 从 1.27.3 升到 1.27.4（修复 GO-2026-6859）；npm audit 仅审计生产依赖，临时锁文件不写入仓库；仅影响 M0-07 | M0-07 |
| B12 | M0-07 跳过亲测；同意开始 M0-08 | 2026-12-05 用户原话“跳过亲测，继续 M0-08” | 仅放行 M0-08；A4 具体信息与部署实机演练例外仍需确认；M0 完成不等于 M1 可开始 | M0-08 |
| B13 | A4：无窗口模式；允许 agent 执行防火墙、任务计划与重启（执行前逐条展示）；批准部署实机演练替代 TDD；另一台机器由用户安装安装包后亲测 | 2026-12-05 用户选择“无窗口模式”“允许 agent 执行”“批准实机演练”，并说明“如果需要部署到另外一台机器，你需要给我安装包，我才能亲测” | 部署机安装与 V4 以用户实测为准；本轮提供安装包、命令和清单；管理员步骤执行前逐条确认；M0 不因构建成功而视为验收 | M0-08 |
| B14 | M0-08 跳过亲测；V4 部署机实测推迟到 M7-02；同意进入 M1 规划 | 2026-12-05 用户原话“跳过亲测，继续 M1” | M0 以 V4 未实测状态验收；V4 仍在 M7-02 前完成；M1 详细计划需用户确认后才能放行 M1-01 | M0 收尾、M1 规划 |

来源版本变化、范围不匹配、尚有未完成的另一计划时，先核对并询问，不擅自覆盖、归档或替换。

## 9. 单任务精确执行说明

### 9.1 M0-01 mygo 工程脚手架与工具链

- 目标：可安装、可检查、能打开 mygo 窗口的空工程；非目标：任何业务、HTTP 服务（M0-02）。
- 步骤与指定值：
  1. 升级 mygo CLI 到 v0.11.1，`mygo doctor` 全绿。
  2. 在仓库根目录按本机 v0.11.1 的 `cmd/mygo/template/web` **逐字照抄**模板（目录非空，不能直接 `mygo init`），名称 `ProjectHub`、标识 `com.projecthub.lan`（待你确认可改）；把模板的原生 TS 页面替换为 React 入口（`src/main.tsx` 显示占位文字“ProjectHub 脚手架”）。
  3. `go.mod`：`module projecthub`，`go 1.27.3`（由本机 `go mod tidy` 写入；技术栈仍为 Go 1.27），require mygo v0.11.1、modernc.org/sqlite v1.64.0、golang.org/x/crypto；建 `internal/{config,httpx,store,domain,auth,desktop}/doc.go` 包骨架、`contract/fixtures/README.md`、`scripts/check-encoding.mjs`。
  4. 前端：`package.json` 保留模板的 mygo 脚本，增加 React、Router、TanStack Query、Tailwind、ESLint、Prettier、Vitest 依赖；`tsconfig.json` 开启 `strict`；`vite.config.ts` 端口 5173 且 `strictPort: true`，与 `mygo.config.ts` 的 `devUrl` 一致。
  5. 根脚本（命令标识，写入 README）：`dev`（mygo dev）、`dev:web`、`build:web`、`build`（mygo build）、`typecheck`（`go vet ./internal/... .` + `tsc --noEmit`）、`lint`（golangci-lint + ESLint）、`format`、`format:check`（gofumpt -l + Prettier）、`check:encoding`。Go 显式使用 `./internal/... .`，避免 `./...` 扫到 `node_modules` 内的 Go 文件。
  6. `.gitignore`：`node_modules`、`dist`、`build`、`data`、`*.sqlite*`、`test-results`；`.editorconfig`：UTF-8、LF。
- `check:encoding` 行为：扫描仓库文本文件（排除 `node_modules`、`dist`、`build`、`docs/demo`、`spikes`），发现 BOM、非 UTF-8 或 U+FFFD 时列出文件并以退出码 1 结束。

| 步骤 | 需要做什么 | 可观察预期 | 实际结果 / 证据 |
| --- | --- | --- | --- |
| 环境 | `mygo doctor`、`go version`、`bun --version` | 核心项全绿；记录实际版本 | `mygo doctor` 核心项全绿（Go 1.27.3、Bun 1.3.13、WebView2、makensis、gh 等）；可选 signtool/zig/zigbuild 未装，不影响 M0-01。mygo CLI 已由 0.8.3 升级到 0.11.1 |
| 安装 | `go mod tidy`、`bun install`（A2） | 成功；`go.sum`、`bun.lock` 生成；实际版本记入本节与技术设计第 9 节 | 成功。Go：mygo v0.11.1、modernc.org/sqlite v1.64.0、golang.org/x/crypto v0.59.0；前端：React 19.3.1、react-dom 19.3.1、react-router 8.5.3、@tanstack/react-query 5.108.4、Vite 8.4.1、TypeScript 6.0.3（B4 降级）、Tailwind 4.3.5、ESLint 10.16.0、typescript-eslint 8.74.0、Vitest 5.1.2、Prettier 3.10.2 |
| 构建 | `go build ./...`、`bun run build:web` | 退出码 0 | `go build ./...` 退出码 0；`bun run build:web` 成功，`dist/index.html` 0.39 kB、CSS 21.15 kB、JS 219.26 kB（gzip 68.72 kB） |
| 窗口 | `bun run dev` | mygo 窗口显示“ProjectHub 脚手架” | `mygo dev` 启动 `ProjectHub Dev`，窗口标题 `ProjectHub`；UIAutomation 读到 `PROJECTHUB`、`ProjectHub 脚手架` 和说明文字，DPI 感知窗口截图确认居中显示；验证后已停止 dev 进程 |
| 违规对照 | 分别放入 Go vet 问题、TS 类型错误、golangci-lint / ESLint 违规、格式错误、带 BOM 的文件 | 对应命令退出码非 0 并指向该文件 | Go vet：`fmt.Printf("%d", "not an int")` → `typecheck` 退出码 1；TS 类型：`const x: number = "..."` → `tsc` 退出码 2；golangci-lint：未检查 `os.Remove` 返回值与未使用函数 → `lint` 退出码 1；ESLint：`debugger` → `lint` 退出码 1；Go 格式：gofumpt 列出文件 → `format:check` 退出码 1；TS 格式：Prettier 警告 → `format:check` 退出码 1；BOM 文件 → `check:encoding` 退出码 1。违规样例均已删除 |
| 正常对照 | 移除违规样例 | 四个检查命令退出码 0 | `typecheck`、`lint`、`format:check`、`check:encoding` 全部通过；`bun run test` 无测试文件但退出码 0（Vitest 已排除 `docs/demo` 与 `spikes`）；`bun run build:web` 通过 |

### 9.2 M0-02 Go HTTP 服务底座

- 目标：可启动、可测试的 HTTP 服务与统一错误、安全、日志约定；非目标：业务接口、会话、迁移（M0-03）、静态页面（M0-05）、桌面壳与服务合体（M0-06）。
- 文件：`internal/config/config.go`、`internal/httpx/{errors.go,middleware.go,health.go,log.go}`、`internal/app/app.go`、`main.go`（解析 `--headless`）、对应 `_test.go`。
- 产出接口：
  - `config.Load(env func(string) string, dataDirOverride string) (config.Config, error)`；`Config{Port int; Host string; DataDir string; LogLevel slog.Level}`。读取顺序：缺省值 → `DATA_DIR/config.json`（可选，存在才读）→ 环境变量 `PORT`、`HOST`、`DATA_DIR`、`LOG_LEVEL`。缺省 `Port 8080`、`Host "0.0.0.0"`、`LogLevel info`；`DataDir` 缺省：`dataDirOverride` 非空用它，否则当前工作目录下 `data`（桌面模式的缺省在 M0-06 改为 `mygo.App.Path(PathUserData)`）。端口越界或配置文件损坏返回错误，不静默用缺省。
  - `httpx.Error{Status int; Code string; Message string; Details any}`（实现 `error`）；`httpx.WriteError(w, r, err)`：`*httpx.Error` 原样写出；其余错误写 `500 INTERNAL_ERROR`、`"保存失败，请稍后重试"`；响应体 `{"error":{"code","message","details"?,"traceId"}}`。`traceId` 为每个请求生成的 16 位十六进制随机串，同时写入响应头 `X-Trace-Id` 与该请求的日志。
  - `app.New(app.Deps{Config config.Config; DB *sql.DB; Log *slog.Logger; Version string}) http.Handler`：装配路由与中间件。未匹配的 `/api/*` 返回 404 `NOT_FOUND` JSON。
  - 中间件顺序：恢复（panic → 500，日志记录堆栈，响应不含细节）→ traceId → 安全响应头 → 请求体上限 1 MB（超限 413 `PAYLOAD_TOO_LARGE`）→ Origin 校验 → 会话挂载点（M1 实现，本任务只留空的扩展位置）。
  - Origin 校验：`GET`、`HEAD`、`OPTIONS` 不校验；其余方法取 `Origin`，没有则取 `Referer` 的源，二者的 `scheme://host:port` 须与本次请求的 `Host` 一致；都缺失或不一致返回 403 `ORIGIN_REJECTED`（API.md 2.1、技术设计第 5 节）。
  - 健康检查 `GET /api/health`（SYS-01）：`{"status","version","db","lastBackupAt"}`；`db` 用 `DB.PingContext`（1 秒超时）判断，成功 `"ok"`、失败或 `DB == nil` 为 `"unavailable"`，此时 `status` 为 `"degraded"`；`lastBackupAt` 本任务固定 `null`（M6 实现）；`version` 来自 `main.version` 变量（缺省 `"dev"`，M0-08 由构建注入）。
  - 日志：`httpx.NewLogger(dir string, level slog.Level) (*slog.Logger, io.Closer, error)`：`log/slog` JSON 同时写标准输出与 `dir/app-YYYY-MM-DD.log`（按服务端本地日期切分，启动时删除 14 天前的日志文件）；属性名为 `cookie`、`authorization`、`password`、`token`（不区分大小写）的值替换为 `[已隐藏]`；不记录请求体。每个请求记一行：方法、路径、状态码、耗时、traceId。
  - `main.go`：带 `--headless` 时只做“加载配置 → 打开日志 → 打开数据库（本任务用 `sql.Open("sqlite", DataDir/app.sqlite)`，M0-03 改为 `store.Open`）→ 启动 `http.Server` 监听 `Host:Port` → 收到 Ctrl+C / 终止信号后 10 秒内优雅关闭”，**不调用任何 mygo API**；不带参数时保持 M0-01 的窗口行为（桌面与服务合体在 M0-06）。
- 测试断言（先写、先运行看到失败，再实现）：
  1. `GET /api/health`（`DB` 为内存 SQLite）→ 200，`status == "ok"`、`db == "ok"`、`version` 非空、`lastBackupAt == null`。
  2. `DB` 已关闭或为 nil → 200，`status == "degraded"`、`db == "unavailable"`。
  3. 处理函数返回 `&httpx.Error{Status: 404, Code: "NOT_FOUND", Message: "该对象已被删除"}` → 响应体只含 `code`、`message`、`traceId` 三个字段且值一致，`traceId` 与响应头 `X-Trace-Id` 相同。
  4. 处理函数 panic，或返回 `errors.New("sql: database is locked")` → 500 `INTERNAL_ERROR`，`message == "保存失败，请稍后重试"`，响应体不含原始错误文本。
  5. `POST` 带 `Origin: http://evil.example` → 403 `ORIGIN_REJECTED`；带同源 `Origin` → 放行；无 `Origin` 但同源 `Referer` → 放行；二者都缺 → 403；`GET` 不校验。
  6. 请求体超过 1 MB → 413 `PAYLOAD_TOO_LARGE`；恰好 1 MB 不拒绝。
  7. 响应头含 `Content-Security-Policy`（以 `default-src 'self'` 开头，含 `frame-ancestors 'none'`）、`X-Content-Type-Options: nosniff`、`Referrer-Policy: same-origin`。
  8. 日志：`slog` 记录 `cookie`、`Authorization`、`password` 属性时输出 `[已隐藏]`；日志文件名按日期生成；15 天前的旧日志文件在启动时被删除、13 天前的保留。
  9. `config.Load`：缺省值；环境变量覆盖配置文件；`PORT=70000` 报错；损坏的 `config.json` 报错。
  10. 未匹配的 `/api/xxx` → 404 `NOT_FOUND` JSON。
- 手动验证：`go run . --headless` 后 `curl.exe -s -i http://127.0.0.1:8080/api/health` 返回 200 与上述字段；Ctrl+C 后进程正常退出；`data/logs/` 下出现当天日志文件。
- 完成条件：上述测试全部通过；`bun run typecheck`、`bun run lint`、`bun run format:check`、`bun run check:encoding`、`bun run test`、`go build ./...` 全部退出码 0。

| 验证项 | 实际结果 / 证据 |
| --- | --- |
| RED（先写测试） | 实现前 `go test ./internal/config ./internal/httpx ./internal/app` 退出码 1，报 `undefined: Load`、`NewLogger`、`Deps`、`New`、`WriteError`、`Error`、`newHandler` 等，确认测试先于实现 |
| Go 测试 | `go test ./internal/... .` 退出码 0；15 个测试（含 7 个子测试，共 22 个通过项），0 失败（config 5、httpx 2、app 8；含 health、degraded、traceId、panic/普通错误、Origin 五种、1 MB 边界、安全头、JSON 404、日志脱敏与 14 天清理） |
| 类型 / 规范 / 格式 / 编码 | `bun run typecheck`、`bun run lint`（golangci-lint 0 issues、ESLint 0 errors）、`bun run format:check`、`bun run check:encoding` 均退出码 0；编码检查 197 个文本文件 |
| 构建 | `go build ./...` 退出码 0；`bun run build:web` 成功 |
| 手动健康检查 | `go run . --headless` 后 `curl.exe -s -i http://127.0.0.1:8080/api/health` 返回 200，`{"status":"ok","version":"dev","db":"ok","lastBackupAt":null}`，含 `X-Trace-Id`、CSP、nosniff、Referrer-Policy |
| 手动跨站 | `POST /api/health` 带 `Origin: http://evil.example` 返回 403 `{"error":{"code":"ORIGIN_REJECTED",...}}` |
| 手动 404 | `GET /api/unknown` 返回 404 `{"error":{"code":"NOT_FOUND",...}}` |
| 日志 | `data/logs/app-2026-12-05.log` 生成；启动与三条请求日志均为 JSON；日志脱敏由单元测试覆盖；未记录请求体 |
| 桌面行为 | `bun run dev` 仍打开 `ProjectHub Dev`，窗口标题 `ProjectHub`，M0-01 占位页不变 |
| 优雅退出 | 代码使用 `signal.NotifyContext` + 10 秒 `Shutdown`，并在停止时写 `http server stopping/stopped`；本环境无法可靠发送 Ctrl+C，实际用 `Stop-Process` 停止并确认 8080 无监听。Ctrl+C 未验证，留给亲测 |
| 未纳入本任务 | 建表 / 迁移（M0-03）、前端页面（M0-05）、桌面壳与服务合体（M0-06）、安装包（M0-08） |
| 与计划的差异 | `--headless` 实现拆到 `headless.go`，让 `main.go` 保持桌面分支、避免两种模式混在一起；`package.json` 按技术设计第 6 节新增 `dev:server`；`go.mod` 的 `go` 指令由工具链写为 `1.27.3`；Ctrl+C 未能在本环境自动发送，改用 `Stop-Process` 验证端口释放，Ctrl+C 留给亲测 |

### 9.3 M0-03 数据库与迁移

- 目标：按数据库设计建出全部 P0 表，提供事务、变更日志、幂等工具；非目标：业务仓储。
- 文件：`internal/store/{open.go,migrate.go,tx.go,changelog.go,idempotency.go,backup.go}`、`internal/store/migrations/0001_init.sql`、测试。
- 产出接口：
  - `store.Open(path string) (*sql.DB, error)`：DSN 参数同技术设计第 2 节（含 `_txlock=immediate`）。
  - `store.Migrate(ctx, db, before func(pending []string) error) (applied []string, err error)`；已执行迁移校验和不符返回 `store.ErrChecksumMismatch`。
  - `store.Tx(ctx, db, fn func(*sql.Tx) error) error`（出错回滚并返回原错误）。
  - `store.RecordChange(ctx, tx, store.Change{Entity, EntityID, ProjectID *int64, Op, Version *int64, ActorID *int64}) (seq int64, error)`。
  - `store.WithIdempotency(ctx, tx, key store.IdemKey{RequestID string; UserID int64; Entity string}, create func() (int64, error)) (id int64, replayed bool, err error)`。
  - `store.BackupTo(ctx, db, path string) error`（`VACUUM INTO` 到临时文件后改名）。
  - 启动检查：`PRAGMA quick_check` 不为 `ok` 时服务进入不可用状态，除健康检查外的 `/api/*` 返回 503 `DATA_UNAVAILABLE`，健康检查 `db: "unavailable"`。
- `0001_init.sql`：数据库设计 3.1–3.12 全部表、CHECK、外键、唯一与部分索引，逐字段对照。
- 2026-12-05 补充细则：
  - 校验和：迁移文件内容先把 CRLF 统一为 LF 再算 SHA-256；新增 `.gitattributes`（`*.sql text eol=lf`），避免 Windows 换行转换导致校验和变化、服务拒绝启动。
  - `before` 只在“数据库已有已执行迁移、且本次有待执行迁移”时调用；全新空库不备份。`main` 把它接到 `store.BackupTo(DataDir/backups/pre-migrate-YYYYMMDD-HHmmss.sqlite)`。
  - 启动顺序（替换 M0-02 的临时 `sql.Open`）：`store.Open` → `PRAGMA quick_check` → `store.Migrate` → 启动 HTTP。打开或检查失败时不迁移，`app.Deps` 增加 `DataUnavailable bool`，中间件对除 `/api/health` 外的 `/api/*` 返回 503 `DATA_UNAVAILABLE`。
  - 时间点一律 Unix 毫秒（数据库设计 1.1）；测试使用 `t.TempDir()` 下的文件库（WAL 需要文件，不用 `:memory:`）。
  - “写坏的数据库文件”测试：在临时目录写入 4 KB 随机字节命名为 `app.sqlite`，启动后断言业务路由 503、健康检查 `db: "unavailable"`，且原文件内容未被改写。
- 测试断言（先写，先失败）：空库迁移后 12 张表（含 `schema_migrations`）与设计列出的全部索引存在；重复启动不重复执行；改动已执行迁移内容返回 `ErrChecksumMismatch`；有待执行迁移时 `before` 调用一次；迁移 SQL 出错整体回滚；约束违规各一条（`workspace.id = 2`、`username_key` 重复、`progress = 101`、`due_date < start_date`、`link = 'javascript:alert(1)'`、未进回收站同 `name_key` 重复而进回收站后允许、`status='done'` 但 `completed_at` 为空、`tags` 非数组、删除项目级联删除任务 / 进展 / 成员关系）；`Tx` 内出错数据不变；`RecordChange` 序号递增；`WithIdempotency` 同键第二次 `replayed == true` 且只建一行；`BackupTo` 产物 `integrity_check == ok`；写坏的数据库文件 → 业务路由 503。

| 验证项 | 实际结果 / 证据 |
| --- | --- |
| 测试先行 | store 测试先于实现编写；因 `store` 包实现尚不存在，未单独保存 RED 输出（测试文件在实现前不可编译），本轮记录为过程差异 |
| Go 测试 | `go test ./internal/... .` 退出码 0；28 个顶层测试、16 个子测试，共 44 个通过项，0 失败 |
| 空库迁移 | 删除 `data/` 后启动：`sqlite3 data/app.sqlite` 显示 12 张表（workspace/users/sessions/groups/projects/project_members/tasks/progress_logs/change_log/client_requests/backup_runs/schema_migrations）与 12 个命名索引；`schema_migrations` 记录 `0001_init.sql` |
| 健康检查 | 迁移后 `GET /api/health` 返回 200，`{"status":"ok","db":"ok"}`；日志记录 `migrations applied` |
| 重复启动 | 单元测试 `TestMigrateIsIdempotent` 通过；第二次 `Migrate` 不重复执行、不重复记录 |
| 校验和 | 单元测试 `TestMigrateRejectsChecksumMismatch` 通过，返回 `ErrChecksumMismatch` |
| 迁移前备份 | 单元测试 `TestMigrateBeforeOnlyWhenUpgrading` 通过：全新库不调用 `before`；已有迁移 + 新待执行迁移时调用一次；`TestBackupTo` 验证 `VACUUM INTO` 产物 `integrity_check` 通过 |
| 迁移回滚 | 单元测试 `TestMigrateRollsBackFailedSQL` 通过：失败迁移不留下表或 `schema_migrations` 行 |
| 约束 | 9 个约束子测试通过：`workspace.id=2`、`username_key` 重复、`progress=101`、`due_date<start_date`、`javascript:` 链接、活动项目同名唯一 / 回收站可同名、done 任务缺完成字段、`tags` 非数组、项目级联删除 |
| 事务 / 变更日志 / 幂等 | `TestTxRollsBackOnError`、`TestRecordChangeIncrementsSequence`、`TestWithIdempotency` 通过（重复键只建一行） |
| 损坏数据库 | 单元测试 `TestQuickCheckRejectsCorruptFile` 通过；手动测试：停止服务、删除 `-wal`/`-shm`、写入 4 KB 随机字节后启动，健康检查 `degraded`/`db=unavailable`，`GET /api/unknown` 返回 503 `DATA_UNAVAILABLE`，原文件哈希不变。注意：若残留有效 WAL sidecar，SQLite 可能从 WAL 恢复并报告 ok；手动验证必须先移除 sidecar |
| 检查与构建 | `typecheck`、`lint`（golangci-lint 0、ESLint 0）、`format:check`、`check:encoding`、`go build ./...` 均通过 |
| 未纳入本任务 | 业务仓储、初始化数据、业务接口（M1+）、前端页面（M0-05）、桌面壳合体（M0-06） |
| 与计划的差异 | `schema_migrations` 同时由迁移执行器 `CREATE TABLE IF NOT EXISTS` 与 `0001_init.sql` 保证存在（后者幂等）；新增 `QuickCheck`、`migrateFS`（供测试注入迁移文件）；`DataUnavailable` 放在 `Origin` 之后、会话占位之前；Ctrl+C 仍未自动验证 |

### 9.4 M0-04 领域基础与契约样例

- 目标：后端规则的基础函数与前后端共用样例机制；非目标：风险、权限（M2）。
- 文件：`internal/domain/{enums.go,errors.go,dates.go,validate.go}`、`contract/fixtures/health.json`（首个样例）、`internal/httpx/fixtures_test.go`、`src/api/types.ts`、`src/api/fixtures.test.ts`。
- 产出接口：枚举常量与取值（与数据库设计 1.2 节逐一一致）；错误码常量（API.md 2.1 全部 19 个；前端另有 `NETWORK_ERROR`、`TIMEOUT`）；`domain.IsCalendarDate`、`AddDays`、`DiffDays(a, b)`（b − a）、`WeekRange(today) (start, end)`（周一到周日）、`TodayIn(now time.Time, loc *time.Location) string`；`domain.Text(s string, min, max int) (string, error)`（去首尾空白、按字符计数、只含空白视为空）、`domain.HTTPURL(s string, max int) error`。
- 样例格式（2026-12-05 细化）：`{ "name", "request": {"method", "path", "headers"?, "body"?}, "response": {"status", "body"}, "ignore": ["error.traceId", "version"] }`；`ignore` 列出以点号分隔的字段路径，只要求字段存在、不比对值。Go 测试 `internal/app/fixtures_test.go` 读取 `contract/fixtures/*.json`，对 `app.New`（内存或临时库）发请求，状态码相等、响应体除 `ignore` 外深度相等。前端 `src/api/types.ts` 为每个响应类型手写运行时校验函数（如 `isHealthResponse`），`src/api/fixtures.test.ts` 用 Node `fs` 读取样例，按样例名找到对应校验函数并断言通过；**没有对应校验函数的样例视为测试失败**，迫使新增接口同步补类型。
- 首批样例：`health-ok.json`、`unknown-api-404.json`、`origin-rejected-403.json`。
- 枚举与错误码防漂移：`contract/error-codes.json`（API.md 2.1 全部 19 个）与 `contract/enums.json`（数据库设计 1.2 节全部枚举）；Go 测试断言 `domain` 中的常量集合与文件完全一致，Vitest 断言 `types.ts` 中的集合与文件一致（前端额外的 `NETWORK_ERROR`、`TIMEOUT` 单独列出）。
- “按字符计数”指 Unicode 码点数（`utf8.RuneCountInString`）。
- 测试断言：`WeekRange("2026-12-06")` = `2026-11-30`～`2026-12-06`；`WeekRange("2026-12-07")` 起点 `2026-12-07`；`DiffDays("2026-12-04","2027-02-15") == 73`；`AddDays("2028-02-28",1) == "2028-02-29"`；`IsCalendarDate("2026-02-30") == false`；`HTTPURL` 拒绝 `javascript:alert(1)`、`ftp://x`，接受 `https://git.lan.internal/a`；`Text("   ",1,20)` 报错、`Text("  张三 ",1,20) == "张三"`、20 个汉字通过而 21 个报错；`TodayIn(2026-12-04T16:30Z, Asia/Shanghai) == "2026-12-05"`。

| 验证项 | 实际结果 / 证据 |
| --- | --- |
| TDD 过程 | **偏差**：领域函数与契约文件先落地，测试随后补写，未记录 RED；M0-04 没有获批 TDD 例外。代码已由测试覆盖，但该过程不符合“测试先行”，已如实记录，后续任务恢复先写失败测试 |
| Go 测试 | `go test ./internal/... .` 退出码 0；38 个顶层测试、19 个子测试，共 57 个通过项，0 失败；其中 domain 日期/校验/契约一致性测试通过 |
| 日期 | `WeekRange("2026-12-06")` = `2026-11-30`–`2026-12-06`；`WeekRange("2026-12-07")` 起点 `2026-12-07`；`DiffDays` 73；`AddDays("2028-02-28",1)="2028-02-29"`；`IsCalendarDate("2026-02-30")==false`；`TodayIn` 跨日正确 |
| 校验 | `Text("   ",1,20)` 报错；`Text("  张三 ",1,20)=="张三"`；20 个汉字通过、21 个失败；`HTTPURL` 拒绝 `javascript:alert(1)`/`ftp://x`，接受 `https://git.lan.internal/a` |
| 契约防漂移 | `contract/error-codes.json` 19 个错误码、`contract/enums.json` 8 组枚举；Go 测试与 Vitest 均与契约文件比对。故意多加 `BOGUS_CODE` 时 Go `TestErrorCodesMatchContract` 与 Vitest 均失败；故意删掉 `unknown-api-404` 的校验器时 Vitest 失败；均已还原 |
| 样例 | `health-ok.json`、`unknown-api-404.json`、`origin-rejected-403.json`；Go `internal/app/fixtures_test.go` 通过 `app.New` 发请求并按 `ignore` 比较；Vitest 读取同一批样例，无校验器即失败 |
| 前端 | `src/api/types.ts` 提供错误码/枚举常量、健康响应与错误响应运行时校验；Vitest 6 个测试通过（3 个样例 + 存在性 + 错误码/枚举漂移） |
| 检查与构建 | `typecheck`、`lint`（golangci-lint 0、ESLint 0）、`format:check`、`check:encoding`、`go build ./...`、`bun run build:web` 均通过 |
| 与计划的差异 | 为导入 JSON 契约，`tsconfig.json` 增加 `resolveJsonModule` 与 `allowSyntheticDefaultImports`；未新增依赖。`domain.Enums` 用 map 暴露 8 组枚举供漂移测试；`WeekRange`/`DiffDays`/`AddDays` 返回 `(值, error)` |
| 未纳入本任务 | 风险、权限、统计（M2）；前端页面（M0-05）；业务接口 |

### 9.5 M0-05 前端底座

- 目标：按 DESIGN 搭好应用壳与接口客户端，由 Go 服务提供；非目标：业务页面内容。
- 文件：`src/{main.tsx,app/*,api/client.ts,styles/tokens.css,styles/index.css}`、`public/fonts/*`、`components.json`、Go 侧 `internal/httpx/static.go`（`go:embed` 构建产物，非 `/api` 路径回落 `index.html`）。
- 指定值：`tokens.css` 从 `docs/design/tokens.css` 复制并在 Tailwind 4 `@theme` 映射，组件只引用令牌；Vite 开发服务器 `/api` 代理到 `http://127.0.0.1:8080`；字体按 A3 结果自托管或用系统字体。
- 产出接口：`apiFetch<T>(path, init?: RequestInit & { timeoutMs?: number }): Promise<T>`，非 2xx 抛 `ApiError{status, code, message, details?, traceId?}`，网络失败 `NETWORK_ERROR`，超时（缺省 10 秒）`TIMEOUT`，`204` 返回 `undefined`；`queryClient`；路由骨架 `/`、`/projects`、`/my-tasks`、`/trash`、`/settings`。
- 测试断言（接口客户端，先写）：上述四种情况各一条。
- 视觉验证（例外，待批准）：1440×900、1280×800、1024×768 截图对照设计稿 04 / 04b / 05c 的顶栏高 56、侧栏 236 / 收起 60、内容区内边距；Tab 焦点环可见；应用壳显示真实健康状态。
- 2026-12-05 补充细则：
  - **严格按设计稿（B3），但不造假数据**：顶栏与侧栏的尺寸、颜色、字体、间距、悬停与按压效果照设计稿 04 / 04b / 05c 和 `docs/design/design-system.css` 实现。侧栏只放主导航（总览、项目、我的任务、回收站、设置），顺序与图标照设计稿；分组区与快捷视图区及各计数在 M2 / M4 加入；顶栏的团队名在 M1 由启动信息接口提供（本任务显示“ProjectHub”）；全局搜索、新建项目按钮、用户菜单分别在 M4、M2、M1 加入；顶栏右侧的状态胶囊沿用设计稿“已连接”的样式，内容为健康检查结果（“服务正常” / “服务异常”），M5 再换成实时连接状态。占位页只显示设计稿的页面标题行，不写说明文字或示例数据。
  - **Go 提供前端**：mygo v0.11.1 没有读取其内嵌前端的公开接口（只有 `mygo.SetFrontend`），因此 Go 服务自己嵌入。根目录 `package main` 增加两个文件：`web_release.go`（`//go:build release`，`//go:embed all:dist`）与 `web_dev.go`（`//go:build !release`，存在 `dist/` 时用 `os.DirFS("dist")`，否则返回 `nil`）；`app.Deps` 增加 `Web fs.FS`，为 `nil` 时非 `/api` 路径返回一页纯文本提示“前端尚未构建，请运行 bun run build:web”。这样全新克隆后不构建前端也能 `go vet`、`go test`。非 `/api` 的 GET 找不到文件时回落 `index.html`；带哈希的静态资源设长缓存，`index.html` 设 `no-cache`。
  - 开发：新增脚本 `dev:server`（`go run . --headless`）；浏览器开发时同时运行 `dev:server` 与 `dev:web`，Vite 把 `/api` 代理到 8080。

| 验证项 | 实际结果 / 证据 |
| --- | --- |
| TDD 过程 | **偏差**：`src/api/client.ts` 先实现、`client.test.ts` 后补写，未记录 RED；M0-05 只批准了“视觉部分截图替代 TDD”，接口客户端仍要求测试先行。代码已有 5 个测试覆盖，但过程不符合要求，待用户决定是否接受 |
| Go 测试 | `go test ./internal/... .` 退出码 0；41 个顶层测试、19 个子测试，共 60 个通过项，0 失败；新增 `httpx.Static` 与 app 静态路由测试 |
| Vitest | 11 个测试通过：5 个 `apiFetch`（2xx、错误信封、网络失败、超时、204）+ 6 个契约测试 |
| 前端壳 | 1440×900：顶栏 56、侧栏 236、内容内边距 24；1280×800 同宽侧栏；1024×768 侧栏 60、文字标签隐藏；三档 `scrollWidth === innerWidth`，无横向滚动 |
| 字体 | 已下载并自托管 `inter-latin.woff2`、`manrope-latin.woff2`、`jetbrains-mono-latin.woff2` 与 `OFL.txt`；浏览器 `document.fonts.check` 三者均为 true；标题 Manrope 20/28、正文 Inter |
| 导航与焦点 | 五项主导航（总览/项目/我的任务/回收站/设置）；1024 下悬停显示深色 tooltip；Tab 聚焦时 3px 主色焦点环可见；`prefers-reduced-motion` 下停用脉冲、导航过渡与 tooltip 动画 |
| 状态胶囊 | 服务正常：绿色 `服务正常` + 脉冲点；停止 Go 服务并刷新：`服务异常` 红色静态点；`aria-live="polite"` |
| 开发联调 | 同时运行 `dev:server` + `dev:web`，浏览器 `http://localhost:5173` 通过 Vite 代理取得真实健康状态；控制台除 favicon 已补齐外无错误 |
| Go 提供前端 | `web_release.go`（`//go:build release`，`//go:embed all:dist`）与 `web_dev.go`（`!release`，存在 `dist/` 时 `os.DirFS("dist")`，否则 nil）；`go build -tags release ./...` 通过；`go run -tags release . --headless` 打开 `/` 与 `/projects` 均为应用壳，`/assets/*.css` 带长缓存，`/projects` 刷新不 404 |
| 未构建前端 | 临时移走 `dist/` 后 `go vet ./internal/... .`、`go test ./internal/... .` 通过；`go run . --headless` 的 `/` 返回纯文本“前端尚未构建，请运行 bun run build:web” |
| 构建产物 | `bun run build:web` 成功：JS 386.64 kB（gzip 124.21 kB）、CSS 47.25 kB（gzip 9.87 kB）；`dist/fonts` 与 `favicon.svg` 已生成 |
| 检查 | `typecheck`、`format:check`、`check:encoding`（237 个文本文件）、`go build ./...`、`go build -tags release ./...` 通过；`lint` 0 errors，1 个 shadcn `button.tsx` 的 react-refresh warning |
| 视觉截图 | 1440 / 1280 / 1024 与 1024 tooltip、生产 1440 截图已生成并对照设计稿 04 / 04b / 05c；截图保存在 `.mygo/evidence/m0-05/`（忽略目录，不入 Git） |
| 与计划的差异 | 为通过 shadcn init 的 alias 校验，`tsconfig.json` 增加 `paths` 并移除被 TS 6 弃用的 `baseUrl`；Vite 增加 `@` alias 与 `/api` 代理；shadcn 预设曾引入 Geist/`cn`/`shadcn`，已移除并改用标准 `clsx` + `tailwind-merge`；未使用 `Tabs` 等未安装组件 |
| 未纳入本任务 | 业务页面、项目/任务数据、M1 启动信息、M5 实时状态、桌面壳合体（M0-06） |

### 9.6 M0-06 mygo 桌面壳

- 目标：部署机上的桌面体验；非目标：任何 `mygo.Bind` 绑定（页面与浏览器访问完全一致）。
- 文件：`main.go`、`internal/desktop/{desktop.go,tray.go}`。
- 行为：`main` 第一步 `mygo.App.RequestSingleInstanceLock()`，第二实例激活已有窗口后退出；启动 HTTP 服务（失败如端口占用则弹出原生提示并退出）；`mygo.NewWindow(URL: "http://127.0.0.1:<PORT>/", BackgroundColor 与 `--color-canvas` 一致, StateKey "main", Hidden: mygo.App.WasOpenedAtLogin())`；关窗 `PreventDefault` 并隐藏；托盘菜单：打开主界面、在浏览器中打开、复制局域网地址、开机启动（勾选状态读 `App.OpenAtLogin()`，切换调 `SetOpenAtLogin`，失败回滚并提示）、退出（置退出标志后 `App.Quit`，优雅关闭 HTTP 服务与数据库）；窗口内 `target="_blank"` 链接交给系统浏览器。
- 所有 mygo API 用法以 v0.11.1 本机源码为准：`docs/app.md`、`windows.md`、`menus.md`（托盘在“Tray icons”一节），中文版在 `docs-zh/`；原生提示框用 `mygo.Dialog`（源码 `dialog.go`）。
- 2026-12-05 补充细则：
  - 无窗口与桌面两种模式共用同一套启动代码（配置 → 日志 → 数据库检查与迁移 → HTTP 服务），抽到 `internal/app` 的启动函数里，`main` 只负责选模式；不得复制两份启动流程。
  - 桌面模式的数据目录缺省为 `mygo.App.Path(mygo.PathUserData)`；配置文件与环境变量仍可覆盖。
  - 窗口地址：正式运行加载 `http://127.0.0.1:<PORT>/`；在 `mygo dev` 下应加载 Vite 开发服务器（`/`，即 `devUrl`）以便热更新。如何判断当前是否在 `mygo dev` 下，查 v0.11.1 源码后实现，并在汇报中写明依据。
  - “复制局域网地址”：取本机非回环 IPv4 地址（优先私有网段），生成 `http://<IP>:<PORT>/`；多个地址时在子菜单中列出。地址计算写成可测试的纯函数，配单元测试。
  - 端口被占用：用 `mygo.Dialog` 弹出错误提示（写明端口号与“可能已有一个 ProjectHub 在运行”），然后退出，不留僵尸进程。
- 验证（例外：原生行为人工验收清单）：重复启动只激活已有窗口；关窗后托盘仍在且浏览器可访问；托盘退出后端口释放；开机启动开关与系统“启动应用”列表一致；`--headless` 模式不出现窗口与托盘。

| 验证项 | 实际结果 / 证据 |
| --- | --- |
| TDD 例外 | B9 已批准：窗口、托盘、开机启动用真实窗口人工验收清单替代 TDD；局域网地址纯函数仍写单元测试 |
| Go 测试 | `go test ./internal/... .` 退出码 0；43 个顶层测试、19 个子测试，共 62 个通过项，0 失败；`internal/desktop` 新增 `LANURLs` 测试 |
| 共享启动 | `internal/app.Start` 统一配置 → 日志 → DB → quick_check → 迁移 → HTTP；`--headless` 与桌面模式共用；`Runtime.Wait/Shutdown` 负责 10 秒优雅关闭 |
| 桌面数据目录 | 桌面模式缺省 `mygo.App.Path(mygo.PathUserData)`（dev 实测为 `%AppData%\ProjectHub Dev`，ad-hoc exe 为 `%AppData%\projecthub-desktop`）；环境变量 `DATA_DIR` 仍可覆盖 |
| dev 窗口地址 | `mygo dev` 设置 `MYGO_DEV_URL`（v0.11.1 `cmd/mygo/dev.go:199`，`frontend.go:43-46` 使用）；桌面代码读取该环境变量加载 Vite，否则加载 `http://127.0.0.1:<PORT>/` |
| 窗口 | `bun run dev` 打开 `ProjectHub Dev`，标题 `ProjectHub`，应用壳与“服务正常”可见；`UseContentSize: true` 使 1280 内容区保持侧栏 236 展开（此前 1280 窗口因边框触发 1024 收起断点）；窗口截图确认 |
| 关窗 | 发送 `WM_CLOSE` 后窗口隐藏（`MainWindowTitle` 为空），进程仍在，`http://127.0.0.1:8080/api/health` 仍返回 200；托盘图标存在性留给人工 |
| 单实例 | 从 `.mygo/dev/.../ProjectHub Dev.exe` 再次启动：仍只有 1 个 `ProjectHub Dev` 进程，已有窗口恢复/显示/聚焦 |
| 端口占用 | headless 占住 8080 后启动桌面 exe：出现 `ProjectHub` 原生错误对话框，UI Automation 读到消息含“端口可能已被占用，可能已有一个 ProjectHub 在运行”和 `listen 0.0.0.0:8080` |
| `--headless` | `go run . --headless` 健康 200；进程 `projecthub` 无窗口标题；无托盘（人工确认项） |
| 托盘 | 启动未报错（`NewTray` 成功）；菜单“打开主界面 / 浏览器打开 / 复制局域网地址（多地址子菜单）/ 开机启动 / 退出”已实现。**托盘图标可见性、点击菜单、开机启动真实开关与系统列表、托盘退出端口释放未自动化，留给人工清单** |
| 局域网地址 | `LANURLs` 单测通过：私有地址优先、跳过回环/链路本地/IPv6、去重；多地址生成子菜单 |
| 检查 | `typecheck`、`lint`（0 errors、1 个 shadcn warning）、`format:check`、`check:encoding`、`go build ./...`、`go build -tags release ./...` 通过；Vitest 11 |
| 与计划的差异 | 单实例锁只在桌面模式获取（headless 不取），否则 headless 占端口时桌面会被静默拦截，无法显示端口占用对话框；启动错误对话框在没有主窗口时创建一个隐藏的 `about:blank` 窗口作为 parent；`UseContentSize` 修正 1280 侧栏误收起；新增 `log.Printf` 启动/退出诊断 |
| 未纳入本任务 | 托盘/开机启动的完整人工交互、M0-07 门禁、M0-08 安装包与 V4 |

### 9.7 M0-07 测试与门禁接入

- 目标：G01–G09 都能用一条命令运行，并证明会拦住违规。
- 文件：`package.json` 脚本 `test`（`go test ./...` + `vitest run`）、`e2e`、`build:check`（`bun run build:web` + `go build ./...`）、`audit`（govulncheck + `bun audit`）、`perf`；`e2e/playwright.config.ts`（`channel: "msedge"`，Chrome 备用；启动 `go run . --headless` 并等健康检查）、`e2e/smoke.spec.ts`；`scripts/perf/`（规模造数骨架，复用 `spikes/stage07-go/v1` 的造数思路，测量逻辑在 M4-03 补全）；技术设计第 10 节接入状态与“门禁自身验证”表。
- 断言：冒烟用例打开首页，应用壳可见且显示“服务正常”。
- 2026-12-05 补充细则：Go 测试范围沿用 M0-01 的 `./internal/... .`（`node_modules` 中含 Go 文件）；`build:check` 用 `go build -tags release ./...` 校验正式构建；Playwright 冒烟前先执行 `bun run build:web`，再以 `go run -tags release . --headless` 启动并轮询健康检查就绪；依赖 A6、A8（B11 已批准）。
- 门禁自身验证：G03 放必然失败的 Go 测试与 Vitest 测试各一条；G05 把冒烟断言改错；G07 验证命令能运行并能解析结果（不人为制造漏洞，如实标注）；G08 放一个 Go 编译错误；G06 在 M0 只验证脚本能跑，阈值判定留到 M4-03（标注“部分接入”）。

| 门禁 | 违规对照（实际） | 正常对照（实际） | 状态 |
| --- | --- | --- | --- |
| G01 类型 / 静态 | 临时 `src/gate-type-error.ts` 的 `string` 赋给 `number`：`bun run typecheck` 退出码 2 | 删除后 `typecheck` 通过 | 已接入 |
| G02 规范 / 格式 | `src/gate-lint-error.ts` 的 `debugger`：`bun run lint` 退出码 1；此前 M0-01 的 golangci-lint、gofumpt、Prettier 违规也失败 | 删除后 `lint` 0 errors（1 个 shadcn warning）、`format:check` 通过 | 已接入 |
| G03 单元 / 接口 | 临时 `TestGateFail` 失败（Go 退出码 1）；临时 Vitest `expect(1).toBe(2)` 失败（Vitest 退出码 1） | `bun run test`：Go 43 顶层 / 62 通过项 + Vitest 11 通过 | 已接入 |
| G04 关键规则清单 | 无命令；M0 无业务规则 | PLAN 新增 G04 清单骨架，M1 起逐条填充 | 部分接入（清单入口） |
| G05 端到端 | 把冒烟断言改为“服务异常”：Edge 与 Chrome 两个项目均失败，退出码 1 | 恢复后 `bun run e2e`：Edge/Chrome 各 1 条通过 | 部分接入（冒烟；AC20–AC22 在 M5） |
| G06 性能 | 无阈值；M0 只验证脚本可跑 | `bun run perf`：10,000 行插入 42.7 ms、查询 0 ms；真实规模/阈值留 M4-03 | 部分接入 |
| G07 依赖漏洞 | 首次 `govulncheck` 用 Go 1.27.3 检出 GO-2026-6859（net/http，修复 1.27.4）；升级 Go 1.27.4 后 `No vulnerabilities found` | `npm audit` 生产依赖 high=0、critical=0、moderate=0、low=0（临时锁文件，不写入仓库） | 已接入（生产依赖） |
| G08 构建 | 临时 `internal/domain/gate_broken.go` 语法错误：`bun run build:check` 退出码 1 | 删除后 `bun run build:check` 通过（`bun run build:web` + `go build -tags release ./...`） | 已接入 |
| G09 文本编码 | 临时 BOM 文件：`bun run check:encoding` 退出码 1 | 删除后 `check:encoding` 通过（247 个文本文件） | 已接入 |

- 2026-12-05 执行说明：`bun audit` 在本机 registry 返回 404，按 B11 改用 `npm audit --registry=https://registry.npmjs.org --omit=dev`，由 `scripts/audit-frontend.mjs` 在临时目录生成锁文件并审计生产依赖；`bun run audit` = govulncheck + npm audit。
- `e2e` 使用显式 `node node_modules/@playwright/test/cli.js test --config=e2e/playwright.config.ts`，避免 Bun 对 `playwright` 命令的解析歧义；e2e 使用 `PORT=18080`、`DATA_DIR=test-results/e2e-data`，不接触桌面数据目录。
- Go 从 1.27.3 升到 1.27.4，`go.mod` 为 `go 1.27.4`；修复 GO-2026-6859。
- G06 只验证脚本可运行，阈值与真实规模留到 M4-03；G07 只覆盖生产依赖，`npm audit` 0 漏洞不代表开发依赖也 0。
- 未纳入：AC01–AC28 全量回归、G04 业务规则清单内容、V4 部署。

### 9.8 M0-08 打包与部署实测（V4）

- 目标：验证“部署机只装安装包”的发布方式与选定的自启模式。
- 文件：`mygo.config.ts`（版本号唯一来源）、`README.md`“运行与部署”节、`docs/发布清单.md` 初版（安装、WebView2 运行时、数据目录、端口、防火墙、自启模式、验证、停止与升级、数据备份位置）、技术设计第 7 节 V4 行。
- 步骤：开发机 `bun run build` 出安装包 → 部署机（A4）安装 → 按选定模式设置自启（桌面模式：托盘开关；无窗口模式：任务计划程序“系统启动时”、不管是否登录、失败每 1 分钟重启最多 3 次，参数 `--headless`）→ 防火墙入站规则（仅专用网络、端口 8080）→ 重启 → 另一台电脑浏览器访问。管理员命令由你执行或经你批准后执行。
- 完成条件：重启后服务按选定模式可用；同网段另一台电脑能打开应用壳并显示“服务正常”；安装包无法生成时按第 6 节备选执行并如实记录。
- 2026-12-05 补充细则：`bun run build` 须带 `release` 构建标签（`mygo build` 会合并 `GOFLAGS` 中的 `-tags`，见 v0.11.1 `docs/cli.md`）；健康检查返回的 `version` 必须等于 `mygo.config.ts` 的 `version`（优先查 v0.11.1 是否提供读取应用版本的接口，否则用 `-ldflags -X main.version=`），并在汇报中写明做法；mygo 自身也会嵌入 `frontendDist`，与 Go 服务的嵌入重复一份，实测安装包大小后如实记录，不为去重改动 mygo 约定。

| 验证项 | 实际结果 / 证据 |
| --- | --- |
| 构建 | `bun run build` 退出码 0；`ProjectHub.exe` 14,627,328 bytes、`projecthub-setup-0.1.0-amd64.exe` 5,099,360 bytes；mygo 构建执行了前端构建与 NSIS 安装包 |
| 版本一致性 | `scripts/build-release.mjs` 从 `mygo.config.ts` 读取 `0.1.0`，设置 `GOFLAGS=-tags=release` 与 `MYGO_LDFLAGS=-X main.version=0.1.0`；构建出的 exe `--headless` 健康检查返回 `version: "0.1.0"` |
| 本机 exe 冒烟 | 构建 exe 以 headless、临时 `DATA_DIR`、端口 18081 启动：`/api/health` 200/`db=ok`/`version=0.1.0`；`/` 200 text/html；CSS asset 200 |
| 数据目录 | 桌面模式保持 `App.Path(PathUserData)`；headless 在未设置 `DATA_DIR` 时也改为 `%AppData%\ProjectHub`，避免任务计划以 System32 为 cwd 时写错位置；`DATA_DIR`/config.json 仍可覆盖 |
| 发布清单 | `docs/发布清单.md` 已写初版：构建产物、安装、无窗口任务计划、防火墙、重启、另一台电脑验证、停止/升级/恢复与未实测标记 |
| V4 部署 | **未执行**：部署机安装、任务计划、防火墙、重启、同网段另一台电脑访问均待用户实测（B13）；当前仅完成开发机构建与本机 exe 冒烟 |
| 未验证/风险 | 安装向导实际路径与权限、任务计划账户、防火墙规则、重启后自启、另一台电脑访问、WebView2（桌面模式）未验证；安装包未签名；V4 未通过前 M0 不能整体验收 |
| 与计划的差异 | `bun run build` 改为 `scripts/build-release.mjs`，统一 release tag 与版本 ldflags；headless 数据目录缺省改为 `%AppData%\ProjectHub`；安装与 V4 由用户在部署机执行 |

## 10. 审查、质量门禁与异常记录

统一完成标准和调试流程引用根目录 WORKFLOW；门禁阈值与例外只维护在技术设计，实际命令以 README 为准。M0-07 完成前，G01–G09 尚未全部接入，此前任务只能引用已接入的检查。

| 任务 / 切片 | 产物与范围基线 | 自查 / 独立审查及实际执行者 | 发现与严重性 | 修复和验证证据 | 轮次 | 用户需确认事项 | 状态 |
| --- | --- | --- | --- | --- | --- | --- | --- |
| M0-01 | 第 8 节基线 | 自查（同一会话，非独立审查）；用户亲测待定 | TypeScript 7 与 typescript-eslint 8.74 不兼容（Important）；已按用户决定降级 6.0.3 | 四项检查正常通过；违规样例分别失败；窗口打开并确认占位文字 | 1 | 是否亲测 M0-01 | 待用户回复 |
| M0-02 | 第 8 节基线 | 自查（同一会话，非独立审查）；用户亲测待定 | 无阻断问题；Ctrl+C 未自动验证；`go run` 手动用构建后的 exe 与 `go run` 各验证一次健康检查 | 15 个测试（含 7 个子测试，共 22 个通过项）；四项检查与构建通过；health/Origin/404/日志手动验证 | 1 | 已跳过亲测 | 已验收（跳过亲测，B6） |
| M0-03 | 第 8 节基线 | 自查（同一会话，非独立审查）；用户亲测待定 | 无阻断问题；首次损坏库手动验证因 WAL sidecar 残留得到 ok，清理 `-wal`/`-shm` 后通过；Ctrl+C 仍未自动验证 | 28 个顶层测试 / 44 个通过项；12 表 12 索引；损坏库 503；checksum/before/backup 测试通过 | 1 | 已跳过亲测 | 已验收（跳过亲测，B7） |
| M0-04 | 第 8 节基线 | 自查（同一会话，非独立审查）；用户亲测待定 | **TDD 偏差**：领域/契约实现先于测试，未记录 RED；无功能阻断 | Go 38 顶层 / 57 通过项；Vitest 6；样例与契约漂移对照通过 | 1 | 已跳过亲测 | 已验收（跳过亲测，B8） |
| M0-05 | 第 8 节基线 | 自查（同一会话，非独立审查）；用户亲测待定 | **TDD 偏差**：apiFetch 实现先于测试；视觉例外已批准；shadcn button 有 1 个 warning | Go 41 顶层 / 60 通过项；Vitest 11；三视口截图与设计稿一致；release 静态服务通过 | 1 | 已跳过亲测；接受 apiFetch 偏差 | 已验收（跳过亲测，B9） |
| M0-06 | 第 8 节基线 | 自查（同一会话，非独立审查）；原生行为人工清单待用户 | 单实例锁仅桌面模式；启动错误对话框需要隐藏 parent；1280 窗口曾误触发 1024 断点，已用 `UseContentSize` 修正；托盘交互未自动化 | Go 43 顶层 / 62 通过项；Vitest 11；窗口/关窗/单实例/端口对话框/headless 已验；托盘人工待测 | 1 | 已跳过亲测 | 已验收（跳过亲测，B10） |
| M0-07 | 第 8 节基线 | 自查（同一会话，非独立审查）；用户亲测待定 | G07 首次检出 Go 1.27.3 的 GO-2026-6859，已按 B11 升级 1.27.4；bun audit 404，已改用 npm audit；G06/G04 部分接入 | G01/G02/G03/G05/G08/G09 违规+正常对照；G07 0 漏洞；e2e Edge/Chrome 通过；Go 43/62 + Vitest 11 | 1 | 是否亲测 M0-07 | 待用户回复 |
| M0-08 | 第 8 节基线 | 自查（同一会话，非独立审查）；V4 待用户部署机 | 构建/安装包/本机 exe 冒烟完成；部署机安装与局域网访问未执行 | exe 13.9 MB、安装包 4.9 MB；headless version=0.1.0；发布清单初版 | 1 | V4 部署机亲测 | 待用户回复（部分完成） |

### G04 关键规则用例清单（M0-07 建立入口）

M0 尚无业务规则；下表是后续任务必须逐条补齐的清单骨架。每条规则至少一条测试，测试名或数据表行号在对应任务验收时回填。

| 规则组 | 来源 | 目标测试/任务 | 状态 |
| --- | --- | --- | --- |
| F09 风险判定表每一行 | PRD F09 | M2-02 | 未开始 |
| CR01 风险显示排序 | PRD CR01 / DESIGN | M2-02 | 未开始 |
| CR02 总览与分区口径 | PRD CR02 | M4-01、M4-02 | 未开始 |
| 第 3 节权限表每一格 | PRD 第 3 节 | M2-01 | 未开始 |
| 第 7 节状态流转 | PRD 第 7 节 | M2、M3 | 未开始 |
| 第 9 节异常与结果未知 | PRD 第 9 节 | M1–M6 | 未开始 |
| AC01–AC28 可自动化条目 | PRD 第 11 节 | M1–M7 | 未开始 |

G04 在 M0-07 只算“清单入口已建立”，不声称已覆盖任何业务规则。

## 11. 恢复入口与轻量执行账本

### 下次会话先读

- 当前阶段：阶段 11（M1 规划）；M0 已验收（M0-08 跳过亲测，V4 推迟 M7-02，B14）；M1 详细计划待用户确认，M1-01 未放行。
- 当前任务：无；先完成 M1 详细计划并等待用户确认与 M1-01 放行。
- 改动文件（M0-08）：`scripts/build-release.mjs`、`package.json`、`headless.go`（headless 数据目录）、`build/windows-amd64/ProjectHub.exe`、`build/windows-amd64/projecthub-setup-0.1.0-amd64.exe`、`README.md`、`docs/发布清单.md`、技术设计第 6/7/9 节、本文件；M0-01–M0-07 的文件仍在，尚未提交。
- 最近验证：M0-08 构建成功（exe 13.9 MB、安装包 4.9 MB）；本机 exe headless 冒烟 `version=0.1.0`、health 200、静态页 200；部署机安装/任务/防火墙/重启/另一台电脑未执行。M0-07 门禁证据仍有效。
- 需要用户批准：M1 详细计划与 M1-01 放行；V4 在 M7-02 前完成。
- 未验证或不在 M0 范围：V4 部署机安装/任务/防火墙/重启/另一台电脑（推迟 M7-02）、托盘/开机启动人工交互、G04/G06 内容、Ctrl+C、安装包签名。

| 时间 | 任务与状态变化 | 文件 / 交接产物 | 实际验证与证据 | 亲测状态与用户反馈 | 候选下一任务与放行依据 |
| --- | --- | --- | --- | --- | --- |
| 2026-12-04 | 计划草案 v0.1（Node 版）完成，待审核 | `docs/PLAN-ROADMAP.md`、本文件 | 文档自查 | 不适用 | M0-01，未放行 |
| 2026-12-04 | M0-01 执行者改为写代码 agent（B2）；交付首段提示词 | `docs/开发提示词-M0-01.md` | 文档自查 | 不适用 | M0-01，待写代码 agent 确认 T0 / A1 / A2 |
| 2026-12-04 | 用户改技术栈为 mygo + Go + React（B1）；v0.1 未执行即作废，改写为 v0.2；技术设计改 v2；Go 重验 V1–V3 | 技术设计、路线图、本文件、CLAUDE.md、API.md / 数据库设计（实现位置）、`spikes/stage07-go/`、`.claude/skills/` | V1（Go）14/14、V2（Go）5/5、V3（Go）8/8 通过 | 不适用 | M0-01（规划 agent 执行），未放行 |
| 2026-12-04 | M0-01 完成，待亲测：mygo 脚手架、React 占位页、工具链与四项检查；TypeScript 7→6.0.3（B4）；mygo 窗口已打开 | `go.mod`、`go.sum`、`main.go`、`mygo.config.ts`、`package.json`、`bun.lock`、`index.html`、`vite.config.ts`、`vitest.config.ts`、`tsconfig.json`、`src/`、`internal/`、`contract/fixtures/README.md`、`scripts/`、`eslint.config.js`、`.prettierrc.json`、`.prettierignore`、`.editorconfig`、`.gitignore`、`resources/`、`.agents/`；文档同步 `PLAN-M0.md`、`技术设计.md`、`PLAN-ROADMAP.md`、`CLAUDE.md`、`README.md` | `go build ./...` 0；`bun run build:web` 成功；typecheck/lint/format:check/check:encoding 正常通过；六类违规对照分别失败；窗口标题与占位文字确认 | 待用户亲测 | M0-02，未放行 |
| 2026-12-05 | M0-01 由用户选择“跳过亲测”，M0-02 放行 | 本文件 B5 | 用户明确选择“跳过亲测，同意 M0-02” | 跳过亲测（不写成亲测通过） | M0-02，进行中 |
| 2026-12-05 | M0-02 完成，待亲测：配置、HTTP 中间件与错误、健康检查、日志、`--headless`、`dev:server`；新增 15 个测试 | `internal/config/`、`internal/httpx/`、`internal/app/`、`main.go`、`headless.go`、`package.json`、`README.md`；文档同步 PLAN-M0、技术设计、路线图、CLAUDE | 15 个测试（22 个通过项）通过；四项检查与构建通过；health 200、evil Origin 403、unknown 404、日志生成；`bun run dev` 窗口仍开；Ctrl+C 未自动验证 | 待用户亲测 | M0-03，未放行 |
| 2026-12-05 | M0-02 由用户选择“跳过亲测”，M0-03 放行 | 本文件 B6 | 用户原话“跳过亲测，继续 M0-03” | 跳过亲测（不写成亲测通过） | M0-03，进行中 |
| 2026-12-05 | M0-03 完成，待亲测：SQLite 打开、quick_check、嵌入式迁移、12 表 12 索引、事务/变更日志/幂等/备份、DataUnavailable、损坏库 503；新增 store 测试 | `internal/store/`、`internal/store/migrations/0001_init.sql`、`internal/httpx/health.go`、`internal/httpx/middleware.go`、`internal/app/app.go` + test、`headless.go`、`.gitattributes`；文档同步 PLAN-M0、技术设计、路线图、CLAUDE、README、数据库设计状态 | 28 个顶层测试 / 44 个通过项；空库 12 表 12 索引；health db ok；损坏库（清理 sidecar）503 且文件不变；checksum/before/backup 测试通过 | 待用户亲测 | M0-04，未放行 |
| 2026-12-05 | M0-03 由用户选择“跳过亲测”，M0-04 放行 | 本文件 B7 | 用户原话“跳过亲测，继续 M0-04” | 跳过亲测（不写成亲测通过） | M0-04，进行中 |
| 2026-12-05 | M0-04 完成，待亲测：领域枚举/错误码/日期/校验、契约 JSON、3 个 fixtures、Go/Vitest 两端校验与漂移测试；存在 TDD 过程偏差 | `internal/domain/`、`internal/app/fixtures_test.go`、`contract/`、`src/api/`、`tsconfig.json`；文档同步 PLAN-M0、技术设计、路线图、CLAUDE、README | Go 38 顶层 / 57 通过项；Vitest 6；契约多码/缺校验器对照失败后还原；各检查与构建通过 | 待用户亲测 | M0-05，未放行 |
| 2026-12-05 | M0-04 由用户选择“跳过亲测”，并接受其 TDD 偏差；M0-05 放行；批准 A3 字体、A7 shadcn、视觉截图例外 | 本文件 B8 | 用户逐项选择“批准下载字体”“批准 shadcn”“批准截图对照”“接受偏差” | 跳过亲测（不写成亲测通过） | M0-05，进行中 |
| 2026-12-05 | M0-05 完成，待亲测：应用壳、路由、健康状态、字体、shadcn、apiFetch、Go 静态服务；存在 apiFetch TDD 偏差 | `src/`、`public/`、`components.json`、`internal/httpx/static.go`、`internal/app/app.go`、`headless.go`、`web_*.go`、Vite/TS/package 配置；文档同步 | Go 41 顶层 / 60 通过项；Vitest 11；三视口截图；dev/prod 联调；release 构建与无 dist 提示通过；lint 1 warning | 待用户亲测 | M0-06，未放行 |
| 2026-12-05 | M0-05 由用户选择“跳过亲测”，接受 apiFetch TDD 偏差；M0-06 放行；批准原生窗口人工验收清单 | 本文件 B9 | 用户原话“跳过亲测，接受偏差，继续 M0-06”，并选择“批准人工验收清单” | 跳过亲测（不写成亲测通过） | M0-06，进行中 |
| 2026-12-05 | M0-06 完成，待亲测：共享启动 Runtime、桌面壳、单实例、关窗隐藏、端口对话框、托盘菜单、局域网地址函数、headless；托盘交互待人工 | `internal/app/runtime.go`、`internal/desktop/`、`main.go`、`headless.go`；文档同步 | Go 43 顶层 / 62 通过项；Vitest 11；窗口/关窗/单实例/端口对话框/headless 已验；托盘/开机启动/退出待人工 | 待用户亲测 | M0-07，未放行 |
| 2026-12-05 | M0-06 由用户选择“跳过亲测”，M0-07 放行；A6/A8 待批准 | 本文件 B10 | 用户原话“跳过亲测，继续 M0-07” | 跳过亲测（不写成亲测通过） | M0-07，进行中 |
| 2026-12-05 | 批准 A6/A8；Go 升级 1.27.4；bun audit 404 改用 npm audit；M0-07 门禁接入完成，待亲测 | `e2e/`、`scripts/`、`package.json`、`go.mod`、技术设计第 10 节；文档同步 | G01–G03/G05/G08/G09 违规+正常；G07 0 漏洞；e2e 2 passed；Go 43/62 + Vitest 11 | 待用户亲测 | M0-08，未放行 |
| 2026-12-05 | M0-07 由用户选择“跳过亲测”，M0-08 放行；A4 无窗口模式、管理员步骤与实机演练例外批准 | 本文件 B12/B13 | 用户原话“跳过亲测，继续 M0-08”；选择“无窗口模式”“允许 agent 执行”“批准实机演练”，并要求提供安装包 | 跳过亲测（不写成亲测通过） | M0-08，进行中 |
| 2026-12-05 | M0-08 构建完成，V4 待部署机：安装包 exe 13.9 MB、setup 4.9 MB；本机 headless version=0.1.0；headless 数据目录改为 AppData | `scripts/build-release.mjs`、`headless.go`、`build/`、`docs/发布清单.md`、README；文档同步 | 构建 0；本机 exe health 200/version 0.1.0/静态页 200；部署机安装与另一台电脑未执行 | 待用户部署机实测 | M0 整体验收，未放行 |
| 2026-12-05 | 用户跳过 M0-08 亲测；V4 推迟 M7-02；M0 验收；进入 M1 规划 | 本文件 B14 | 用户原话“跳过亲测，继续 M1” | 跳过亲测（V4 未实测） | M1 规划，M1-01 未放行 |

## 12. 阶段交接

```text
已完成内容与文件：M0-01 脚手架/工具链、M0-02 HTTP 底座、M0-03 数据库与迁移、M0-04 领域/契约样例、M0-05 前端底座与静态服务、M0-06 桌面壳/headless、M0-07 门禁、M0-08 安装包与发布清单。实际文件见第 3 节与 git status。
本轮结果：M0 已按用户指示验收；M0-08 构建与本机 exe 冒烟完成，V4 部署机实测推迟到 M7-02（B14）。
实际验证与证据：Go 43 顶层/62 通过项；Vitest 11；e2e Edge/Chrome 2 passed；G01/G02/G03/G05/G07/G08/G09 违规+正常对照；G07 Go 1.27.4 无漏洞、npm 生产依赖 0；exe 13.9 MB、setup 4.9 MB；本机 exe version=0.1.0/health 200/静态页 200。
未验证项、未决问题与风险：V4 推迟 M7-02；托盘/开机启动人工交互；G04 业务规则清单内容；G06 真实规模阈值；G07 开发依赖；Ctrl+C；安装包未签名；局域网 HTTP 明文。
独立审查与质量门禁状态：自审，无独立审查；G01/G02/G03/G05/G07/G08/G09 已接入，G04/G06 部分接入；1 个 shadcn warning。
是否要亲测、可操作步骤与预期或验收证据：是。安装 build/windows-amd64/projecthub-setup-0.1.0-amd64.exe，按 docs/发布清单.md 建无窗口任务、防火墙、重启，另一台电脑打开 http://<部署机IP>:8080/，应显示应用壳与“服务正常”，health version=0.1.0。
候选下一任务、当前放行状态及需要确认的事项：M0 已验收；M1 详细计划待用户确认，M1-01 未放行；V4 在 M7-02 前完成。
```

完成条件：M0-01 至 M0-08 均已验收（或 M0-08 经用户同意推迟到 M7-02），G01–G09 接入状态如实记录，交给 M1 的产物在第 3 节更新为实际结果。
