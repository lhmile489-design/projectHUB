# M7.5 实施计划：单团队云端独立部署与公网安全基线（v1.1.0）

> 状态：**v0.3 + B61（2026-12-22，见第 0 节）**。M7.5-01 完成（跳过亲测）；M7.5-02 代码加固取消；M7.5-03 已部署上线，待亲测，恢复演练未做。第 3–5 节保留 v0.2 草案内容作参考，与第 0 节不一致时以第 0 节为准。
> 对应 WORKFLOW 第 4 节已上线后的增量升级（阶段 01–09 已完成草案起草，待确认后进入逐项实施与发布）。执行仍严格遵守 `CLAUDE.md` 单项放行、先写测试再实现、完成汇报问亲测再等待。
> 前置：M7 P0 v1.0.0 已上线确认（[PLAN-M7.md](PLAN-M7.md) B56）；M8（P1 功能）暂不启动，与本里程碑互相独立。
> 范围：
> - [PRODUCT.md](../../PRODUCT.md) v1.1 草案（单团队双部署模式定位）。
> - [PRD-云端部署.md](../PRD-云端部署.md) v0.1 草案（CR04，F25–F28，AC29–AC35）。
> - [DESIGN.md](../../DESIGN.md) v1.1 云端草案与静态设计稿 [20-cloud-auth-states-1440.html](../design/screens/20-cloud-auth-states-1440.html)。
> - [技术设计.md](../技术设计.md) 第 12 节（v1.1 云端公网安全架构、V5/V6）与第 10 节质量门禁 G01–G09。
> - [API.md](../API.md) v1.1 增量（`SYS-01`/`SYS-02`/`SYS-03`/`AUTH-01` 及错误码 `SETUP_TOKEN_INVALID`、`RATE_LIMITED`）。
>
> 不包含：多租户 / 多团队 SaaS、自助注册与邀请链接、邮件通知与邮箱找回密码、文件附件上传、移动端适配、桌面壳连远程云端、M8 P1 功能（F16–F22）。

## 0. v0.3 执行路线（2026-12-22 用户确认，B60）

部署目标改为：一台已装宝塔面板的 Linux 云服务器（已运行其他公司站点，不得影响），访问地址 `https://<部署域名>:8486`；宝塔 Nginx 终结 TLS，反向代理到只监听 `127.0.0.1` 的 ProjectHub；云端从空库开始。仓库公开，本文不记录服务器 IP、域名和密钥路径。

v0.2 草案按 Caddy/Docker 设计，且漏掉“登录在数据库全局写锁内计算密码哈希”这一阻断项（两个匿名脚本即可让全员无法保存和登录），因此改为三步：

| 编号 | 内容 | 状态 |
| --- | --- | --- |
| M7.5-01 | 阻断项：`PUBLIC_ORIGIN` 固定来源校验（不信任任何 `X-Forwarded-*`）；HTTPS 时会话 Cookie 带 `Secure`、响应带 HSTS（不带 `includeSubDomains`，不新增 `COOKIE_SECURE` 开关）；登录与改密的 scrypt 移出写事务并限制并发 2–4 | 完成，跳过亲测（B61） |
| M7.5-02 | 上线前加固：按 IP 限流（原 C2）、首次初始化口令（原 C1）、账号锁定与用户名枚举策略、服务重启后实时连接自动重连、项目/任务/进展/回收站接口越权检查、cloud 模式健康接口字段（原 C4） | 取消（B61） |
| M7.5-03 | Linux 构建、宝塔 Nginx 反向代理与进程守护、部署到 8486、初始化、冒烟与恢复演练 | 已部署，待亲测；恢复演练未做 |

M7.5-01 独立复核（2026-12-22）：无阻断、无重大问题。已顺带修复 3 项小问题（改密期间账号停用或会话删除仍改密成功；登录超长输入直接拒绝；错误的 `PUBLIC_ORIGIN` 启动即报错）。遗留：
- 哈希等待队列无上限，由 M7.5-02 的按 IP 限流覆盖，对外开放前必须完成。
- 桌面模式若配置了 `PUBLIC_ORIGIN`，本机窗口写请求会被拒（云端是无界面模式，不受影响），M7.5-03 拆分服务端时处理。

原 C3 改为“宝塔 Nginx + systemd 或宝塔进程守护”（M7.5-03 时定）；原 C5 已决：空库。

### 0.1 B61 简化（2026-12-22）

用户说明“公司内部使用，不超过 5 人，不用那么细致”，随后确认“部署”：取消 M7.5-02 代码加固，记 M7.5-01 跳过亲测，只保留不改代码的措施（HTTPS、只监听本机、Nginx 对登录与初始化限流、对外开放前先建管理员、程序自带每日备份）。

已接受的风险：
- 连续输错密码会让账号锁定 10 分钟，他人可借此故意锁号。
- 服务重启后，已打开的页面需手动刷新。
- 未做账号间对象越权专项排查。

### 0.2 云端部署记录（2026-12-22）

- 构建：先 `bun run build:web`，再 `GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -tags release -trimpath -ldflags "-s -w -X main.version=<版本>" -o <输出> .`，本次版本 1.0.3（含未提交改动）。
- 服务器：专用账户 `projecthub`；程序与数据在 `/opt/projecthub/`（`data` 目录权限 700）；环境变量在 `/etc/projecthub.env`（`PORT=8787`、`HOST=127.0.0.1`、`DATA_DIR`、`TZ=Asia/Shanghai`、`PUBLIC_ORIGIN`）；systemd 服务 `projecthub`，开机自启。
- 反向代理：独立 Nginx vhost 文件（不在宝塔面板站点列表内），8486 端口 TLS；`/api/auth/login`、`/api/setup` 按 IP 限流每分钟 10 次、突发 5（同一公司出口 IP 共享额度）；`proxy_buffering off`。
- 证书：certbot 自动续期，部署钩子重载 Nginx；续期尚未实际发生过。
- 实测：健康接口版本 1.0.3、HSTS、80 跳转 HTTPS、错误账号 401、异源写请求 403、重复初始化 409、未登录访问实时接口 401、限流返回 429、8787 只监听本机、外网证书校验通过、首个自动备份已生成；`nginx -t` 通过，原有站点返回码与部署前一致。
- 未验证：登录后的业务写入、两台电脑实时同步、服务器重启后自启、恢复演练、版本升级步骤。
- 未做：`deploy/cloud/` 模板、无 mygo 依赖的独立服务端与 `build:linux` 脚本、云端界面文案。
- 备份与数据在同一块磁盘，需定期从备份页下载到别处。

## 1. 目标、范围与授权

- **目标**：在不破坏现有 Windows 局域网部署（100% 向下兼容、数据库零 schema 迁移）的前提下，补齐公网 HTTPS 反向代理兼容、安全 Cookie 与 HSTS、按真实 IP 限流与首次初始化口令保护、部署模式界面提示、以及 Linux 无 GUI 单文件服务端与云端部署模板，最终在团队自有 Linux 云服务器绑定域名 HTTPS 完成上线验证。
- **用户可观察结果**：
  - 在 Linux 云服务器通过 `https://<域名>` 访问，浏览器显示有效 HTTPS 证书，所有写请求正常通过，跨站伪造 Origin 被 `403 ORIGIN_REJECTED` 拦截。
  - 会话 Cookie `ph_sid` 均带 `HttpOnly; SameSite=Lax; Secure`，响应头带 `Strict-Transport-Security`。
  - 首次公网启动且配置 `SETUP_TOKEN` 时，初始化页展示必填“部署初始化口令”，错口令返回 `403 SETUP_TOKEN_INVALID` 并在字段下方就近报错；初始化完成后口令框不再出现。
  - 登录接口同 IP 高频请求触发 `429 RATE_LIMITED` 与 `Retry-After`，登录页展示琥珀色倒计时提示并保留用户名；非受信任来源伪造 `X-Forwarded-For` 无法绕过限流。
  - `cloud` 模式顶栏环境标签显示“云端”、认证页显示“HTTPS 加密传输 · 私有云独立部署”；未配置 `PUBLIC_ORIGIN` 时局域网模式文案与行为与 v1.0.0 完全一致。
  - 在 Windows 开发机可执行 `bun run build:linux` 交叉编译出零 `mygo`/cgo 依赖的 Linux 单文件 `projecthub-server`，配合 `deploy/cloud/` 模板（`systemd + Caddy` 或 `Docker Compose + Caddy`）部署上线。
- **本轮允许的操作**：本计划与各权威文档草案待用户审核；未获用户确认及明确放行 `M7.5-01` 前，只允许文档与静态设计稿修正，不改业务代码、不新增第三方依赖、不提交 Git。

## 2. 前置资料与代码现状核对（2026-12-07）

| 检查项 | 现状核实（v1.0.0 代码与文档） | 公网缺口 / 改造点 | 阻断 |
| --- | --- | --- | --- |
| 同源校验 | `internal/httpx/middleware.go:146-155`（`sameOrigin`）以 `r.TLS != nil` 拼 scheme 并比对 `r.Host` | 挂 HTTPS 反代后后端收到 HTTP（`r.TLS == nil`），所有写请求均失败返回 `403 ORIGIN_REJECTED` | 否（M7.5-01 改造） |
| Cookie 与 HSTS | `internal/auth/session.go`（`SessionCookie`/`ClearSessionCookie`）、`internal/auth/middleware.go:96`（滑动续期）、`internal/app/routes_auth.go:92,108,228` 均未设 `Secure: true`；`SecurityHeaders` 无 HSTS | 公网 HTTPS 下需统一按 `cfg.CookieSecure()` 设置 `Secure` 并输出 HSTS | 否（M7.5-01 改造） |
| 限流与初始化保护 | `internal/auth/login.go` 仅按账号 5 次锁定 10 分钟（每次 scrypt ~70 ms）；`POST /api/setup` 无口令校验 | 需在 scrypt 前加按真实 IP 限流，并在未初始化且设 `SETUP_TOKEN` 时强制恒定时间校验 | 否（M7.5-02 改造） |
| SSE 反向代理兼容 | `internal/realtime/hub.go:144` 已输出 `X-Accel-Buffering: no` 与 15s 心跳 | 反代模板需显式配置 Caddy `flush_interval -1` 或 Nginx `proxy_buffering off` + `proxy_read_timeout 3600s` | 否（M7.5-04 落盘） |
| 数据库 Schema | `internal/store/migrations/0001_init.sql`（12 表 12 索引） | **零改动、零新迁移**；现有 `app.sqlite` 可直接平移上云 | 无 |
| Linux 构建入口 | 根目录 `main.go` 无条件 import `internal/desktop`（依赖 `mygo`）；`web_release.go` 用 `//go:embed all:dist` | 拆分为 `main_desktop.go`（`//go:build !server`）与 `main_server.go`（`//go:build server`），复用根目录 `web_release.go` | 否（M7.5-04 改造） |
| 前端局域网硬编码 | `src/app/AppShell.tsx:340`（“局域网”）、`src/auth/AuthLayout.tsx:13,31`（“ProjectHub 局域网版 / 内网本地部署 · 数据不出局域网”） | 由 `bootstrap.deploymentMode` 与 `setupTokenRequired` 驱动；补 `SetupPage.tsx` 口令框与 `LoginPage.tsx` 429 倒计时态 | 否（M7.5-03 改造） |
| 外部依赖 | Go 标准库已提供 `net/netip`、`crypto/subtle`、`net/http/httputil` | **不新增任何 Go 或 npm 第三方依赖** | 无 |

## 3. 方案与共享约定

### 3.1 M7.5-01 配置与 HTTPS 反代安全底座

- `internal/config`：
  - 新增配置项与对应环境变量：`PUBLIC_ORIGIN`（`publicOrigin`，默认空）、`TRUSTED_PROXIES`（`trustedProxies`，默认空）、`COOKIE_SECURE`（`cookieSecure`，默认 `"auto"`）、`SETUP_TOKEN`（**仅读环境变量**，`fileConfig` 不声明该字段；因 `config.json` 已启用 `decoder.DisallowUnknownFields()`，若误写入 `"setupToken"` 将直接报错拒绝启动）、`LOGIN_RATE_LIMIT_PER_MIN`（默认 20，按 C2 确认值）、`SETUP_RATE_LIMIT_PER_10MIN`（默认 10，按 C2 确认值）。
  - 启动 fail-fast 校验与规范化：
    - `PUBLIC_ORIGIN` 非空时必须是 `http://` 或 `https://` + 主机（可选端口），拒绝带用户信息、路径、查询串、片段或尾部斜杠；解析后统一将协议与主机名规范化为小写并剔除默认端口（`http` 剔除 `:80`，`https` 剔除 `:443`）。其中 `http://` 仅供本地无证书反代集成测试，生产云端部署必须使用 `https://`。
    - `TRUSTED_PROXIES` 每项须能被 `netip.ParsePrefix` 或 `netip.ParseAddr` 解析；否则报错。
    - `COOKIE_SECURE` 仅接受 `auto|true|false`；**当 `PUBLIC_ORIGIN` 为 `https://` 且显式配置 `COOKIE_SECURE=false` 时，直接启动报错退出**（禁止 HTTPS 部署签发无 `Secure` 属性的会话 Cookie）。
    - `LOGIN_RATE_LIMIT_PER_MIN` 与 `SETUP_RATE_LIMIT_PER_10MIN` **均必须 `>= 1`**（`0` 或负数启动直接报错退出，不留关闭限流的暗门；测试需高阈值时显式设置大整数或注入可替换时钟）。
  - 派生辅助方法：
    - `DeploymentMode() string`：`PUBLIC_ORIGIN != ""` 返回 `"cloud"`，否则 `"lan"`。
    - `PublicHTTPS() bool`：`PUBLIC_ORIGIN` 以 `https://` 开头时为 `true`。
    - `CookieSecure() bool`：`COOKIE_SECURE=true` 或 `PublicHTTPS()` 为 `true` 时返回 `true`，其余返回 `false`。
  - 日志脱敏：确保 `SETUP_TOKEN` 值与关键字 `setupToken` 不会出现在 `slog` 输出中。
- `internal/httpx`：
  - `OriginCheck(publicOrigin string)`：当 `publicOrigin != ""` 时，非 GET/HEAD/OPTIONS 请求的 `Origin`（缺失时解析 `Referer` 源）执行相同规范化（协议与主机名小写，复用 `normalizeHost` 剔除 `:80`/`:443`），再与已规范化的 `publicOrigin` 精确相等比对，不匹配返回 `403 ORIGIN_REJECTED`；为空时保持 v1.0.0 局域网同源校验不变。
  - `SecurityHeaders(publicHTTPS bool)`：HSTS 由对外是否为 HTTPS 独立判定（`publicHTTPS == true` 或当前请求直连 `r.TLS != nil`，不跟随 `COOKIE_SECURE` 开关），满足时附加 `Strict-Transport-Security: max-age=31536000; includeSubDomains`。
- `internal/auth` 与 `internal/app`：
  - `SessionCookie`、`ClearSessionCookie` 接收 `secure bool`（来自 `cfg.CookieSecure()`），覆盖登录、初始化自动登录、会话滑动续期、退出清除全部 4 处 Cookie 写入。
  - `GET /api/health`（`SYS-01`）：按 C4 确认结果决定 `cloud` 模式下是否仅返回 `status` 与 `db`（`lan` 模式不变）。

### 3.2 M7.5-02 真实 IP 限流、初始化口令与契约

- `internal/httpx/clientip.go`：实现受信任代理感知的 `ClientIP(r *http.Request, trusted []netip.Prefix) string`；非受信任 `RemoteAddr` 严格忽略 `X-Forwarded-For`；受信任时从右向左剥离受信任代理 IP，取首个非受信任合法 IP。
- `internal/httpx/ratelimit.go`：纯标准库**精确滑动时间窗口**限流器（`sync.Mutex` 保护，每个 IP 保存窗口内请求时间戳切片，查询前剔除早于 `now - window` 的时间戳，彻底消除固定窗口边界 2 倍突发）。超限时返回 `429` + `Retry-After` 头 + 错误码 `RATE_LIMITED` + `{"retryAfterSeconds": N}`（精确按 `ceil((oldest + window - now).Seconds())` 计算，下限 1 秒）。最大跟踪 IP 数上限为 `10,000`：新 IP 到来且桶数已满时，先全量清扫已无有效时间戳的过期空桶；若清扫后仍满，**严禁淘汰仍在活跃窗口内的桶**，改为 **fail-closed 直接返回 `429 RATE_LIMITED`**（保守 `Retry-After` 取当前全表最早过期剩余秒数、下限 1 秒，并限频记录告警日志），防止高基数随机 IP 冲刷活跃限流记录绕过保护。
- `internal/domain/errors.go` 与 `contract/`：新增错误码常量 `SETUP_TOKEN_INVALID` 与 `RATE_LIMITED`；更新 `contract/errors.json`（如存在）及 `contract/fixtures/`（补 `bootstrap-cloud-setup`、`error-setup-token-invalid`、`error-rate-limited` 样例并由 Go 与 Vitest 双端校验）。
- `internal/app/routes_auth.go`：
  - `POST /api/auth/login`：在解码/执行 `scrypt` 之前执行按真实 IP 限流（不消耗账号错误计数）。
  - `POST /api/setup`：先执行按真实 IP 限流；若工作区未初始化且 `cfg.SetupToken != ""`，先对 `cfg.SetupToken` 与请求体 `setupToken` 各自计算 `sha256.Sum256`（恒为 32 字节定长），再使用 `subtle.ConstantTimeCompare(a[:], b[:]) == 1` 比对（彻底消除不同长度输入引起的提前返回时序差异），不匹配返回 `403 SETUP_TOKEN_INVALID`；已初始化时保持既有 `409 ALREADY_INITIALIZED` 与幂等重放规则。
  - `GET /api/bootstrap`：响应追加 `deploymentMode`（`"lan" | "cloud"`）与 `setupTokenRequired`（`!initialized && cfg.SetupToken != ""`）。

### 3.3 M7.5-03 前端云端模式适配与异常提示

- 严格对照 [DESIGN.md](../../DESIGN.md) v1.1 草案与静态设计稿 [20-cloud-auth-states-1440.html](../design/screens/20-cloud-auth-states-1440.html)，全部样式走 `tokens.css`（零裸值、卡片/列表项左侧不加装饰竖条）。
- `src/api/types.ts`：`API_ERROR_CODES` 新增 `SETUP_TOKEN_INVALID`、`RATE_LIMITED`；`Bootstrap` 增加 `deploymentMode: "lan" | "cloud"` 与 `setupTokenRequired: boolean`；`SetupRequest` 增加可选 `setupToken?: string`。
- `src/app/AppShell.tsx`：顶栏环境标签由 `bootstrap.deploymentMode` 渲染（`"cloud"` → `云端`，`"lan"` → `局域网`）。
- `src/auth/AuthLayout.tsx`：默认标题改为 `ProjectHub`；信任文案同时结合 `deploymentMode` 与页面当前协议切换：
  - `deploymentMode === "cloud"` 且当前为 HTTPS（`window.location.protocol === "https:"`）→ `HTTPS 加密传输 · 私有云独立部署`；
  - `deploymentMode === "cloud"` 且当前为 HTTP（仅本地模拟测试或反代误配）→ `私有云独立部署（未启用 HTTPS）`，避免在明文 HTTP 下虚假宣称加密传输；
  - `deploymentMode === "lan"` → `内网本地部署 · 数据不出局域网`。
- `src/app/pages/SetupPage.tsx`：当 `bootstrap.setupTokenRequired` 为 `true` 时，在表单顶部渲染必填密码输入框“部署初始化口令”；提交携带 `setupToken`；收到 `403 SETUP_TOKEN_INVALID` 时在口令字段下方就近报错并保留其他表单项；收到 `429 RATE_LIMITED` 时展示冷却倒计时提示条。
- `src/app/pages/LoginPage.tsx`：收到 `429 RATE_LIMITED`（读 `details.retryAfterSeconds` 或 `Retry-After`）时显示琥珀色警示条与逐秒倒计时，冷却期间禁用提交、保留用户名并清空密码，倒计时归零自动恢复；与原有账号锁定（`ACCOUNT_LOCKED`）清晰区分。
- 视觉验收：在 1440、1280、1024 三个宽度对云端初始化页、口令报错态、登录 `429` 态与云端总览顶栏截图并存入 `docs/reviews/m7.5-03/`。

### 3.4 M7.5-04 Linux 纯服务端构建、云端部署模板与 V5 验证

- 构建标签拆分（不破坏 Windows 现有 `mygo build` 与 `go run . --headless`）：
  - `main_desktop.go`（`//go:build !server`）：保留现有 `main()`、`internal/desktop` 与托盘/窗口启动逻辑。
  - `main_server.go`（`//go:build server`）：仅包含 `main()`，固定以无窗口服务端模式运行 `runHeadless()`，零 `mygo` 引用。
  - 共享逻辑（`runHeadless()`、`version`、`webFS`）保留在无标签文件 `main_common.go` 与 `web_release.go` 中。
- 构建脚本：新增 `scripts/build-linux.mjs` 并在 `package.json` 注册 `build:linux`（先 `bun run build:web`，再以 `CGO_ENABLED=0 GOOS=linux GOARCH=amd64` 和可选 `arm64` 构建 `build/linux-<arch>/projecthub-server` 并输出文件大小与 SHA-256）；版本号按 C6 升至 `1.1.0`。
- 云端部署模板（`deploy/cloud/`）：
  - `Caddyfile.example`（自动 HTTPS、`reverse_proxy 127.0.0.1:8080 { flush_interval -1 }`）。
  - `nginx.conf.example`（HTTPS 模板、`proxy_buffering off`、`proxy_http_version 1.1`、`proxy_read_timeout 3600s`、`X-Forwarded-For`）。
  - `projecthub.service`（`systemd` 单元：非 root 专用用户 `projecthub`、`EnvironmentFile=/etc/projecthub/env`、`Restart=on-failure`、`NoNewPrivileges=true`、`ProtectSystem=strict`、`ReadWritePaths=/var/lib/projecthub`）。
  - `env.example`（不含真实密码/口令占位示例；包含 `TZ=<团队所在时区>` 示例项如 `Asia/Shanghai`，注释要求部署者按实际团队所在时区选定，与 [PRD.md](../PRD.md) 日期口径一致）。
  - `Dockerfile` 与 `docker-compose.yml`（多阶段纯静态构建 + 内置 `tzdata` + Caddy 容器 + 持久化卷，`TZ` 通过 `.env` 或 compose 变量由部署者指定）。
- 发布清单与全量回归：
  - 更新 `docs/发布清单.md`，新增“Linux 云服务器部署、防火墙与恢复”章节（保留原 Windows 局域网章节完整不删）。
  - 执行 **V5 验证**：Windows 开发机交叉编译 `linux/amd64` 二进制、确认 `go list -tags="release,server" -deps .` 不含 `github.com/egoist/mygo`、Go 本地 `httptest.NewTLSServer` + `httputil.ReverseProxy` 跑通反代 HTTPS 全链路（登录、写项目、跨站 403、Cookie `Secure`、HSTS、真实 IP 限流、SSE 经反代实时推送）。
  - 执行 G01–G09 全量回归与 Windows `bun run build:check`，确认 P0（AC01–AC28）零退化。

### 3.5 M7.5-05 云服务器实机部署（V6）与上线交接

- 由用户在自有 Linux 云服务器执行命令，agent 提供命令、读取用户贴回的输出并记录实测结果（agent 不接触真实密码、SSH 私钥或真实 `SETUP_TOKEN`）：
  1. 域名 DNS `A`/`AAAA` 解析核对与防火墙检查（云安全组 + `ufw`/`firewalld` 仅放行 `22`、`80`、`443`，确认公网无法连 `8080`）。
  2. 按 C3 所选首选方式（推荐 `systemd + Caddy`）上传二进制与配置、设置环境变量（必须使用 `PUBLIC_ORIGIN=https://<域名>`、按团队所在时区设置 `TZ`、首次初始化时设置一次性 `SETUP_TOKEN`）并启动服务。
  3. 按 C5 决定执行首次初始化（验证错口令被拒、正确口令成功、随后移除 `SETUP_TOKEN` 并重启）或迁移现有局域网 `app.sqlite` 上云。
  4. **V6 实机冒烟**（两台不同网络设备，如办公电脑 + 手机热点电脑）：
     - 打开 `https://<域名>` 确认浏览器 HTTPS 绿锁、顶栏显示“云端”、认证页显示“HTTPS 加密传输 · 私有云独立部署”、`ph_sid` 含 `Secure` 且响应含 HSTS。
     - 登录、新建项目/任务/进展，验证两台设备 5 秒内 SSE 双向实时同步。
     - 下载手动备份并在测试/演练项目上完成一次停服替换恢复演练。
  5. 更新 `docs/发布清单.md` 实测记录、`docs/技术设计.md` V5/V6 结果、`docs/使用说明.md`（补充云端访问与运维说明）与 `README.md`（增加云端构建与部署入口），由用户确认 v1.1.0 云端版上线。

## 4. 任务清单（v0.2，已被第 0 节取代）

| 编号 | 目标与需求 | 修改范围 | 依赖 | 验证与完成条件 | 状态 |
| --- | --- | --- | --- | --- | --- |
| M7.5-01 | 配置扩展、HTTPS 反代同源校验、4 处 Cookie `Secure`、独立 HSTS、`/api/health` 云端字段策略（F25） | `internal/config/`、`internal/httpx/`、`internal/auth/`、`internal/app/` 及对应 `*_test.go` | M7；本计划确认且 **C2、C4** 确认 | 第 5.1 节断言全绿；G01–G03、G08、G09 通过 | 待确认、未放行 |
| M7.5-02 | 受信任代理真实 IP 提取、滑动窗口限流（满载 fail-closed）、`SETUP_TOKEN` 定长摘要校验、`SYS-02`/`SYS-03`/`AUTH-01` 与契约样例（F26） | `internal/httpx/`、`internal/domain/`、`internal/app/`、`contract/fixtures/` 及 Go/Vitest 测试 | M7.5-01；**C1** 确认 | 第 5.2 节断言全绿；契约双端校验通过；G01–G03、G08、G09 通过 | 未放行 |
| M7.5-03 | 前端部署模式标识（区分 HTTPS / 非 HTTPS）、初始化口令输入框与登录 429 倒计时态（F27） | `src/api/types.ts`、`src/app/AppShell.tsx`、`src/auth/AuthLayout.tsx`、`src/app/pages/SetupPage.tsx`、`src/app/pages/LoginPage.tsx`、`e2e/`、`docs/reviews/m7.5-03/` | M7.5-02 | 第 5.3 节断言与 E2E 全绿；三宽度截图对照画板 20 无溢出；G01–G03、G05、G08、G09 通过 | 未放行 |
| M7.5-04 | Linux 构建标签拆分、`bun run build:linux`、`deploy/cloud/` 模板、发布清单 Linux 章节与本地反代验证 V5（F28） | `main_*.go`、`scripts/build-linux.mjs`、`package.json`、`mygo.config.ts`（版本按 C6）、`deploy/cloud/`、`docs/发布清单.md`、反代集成测试 | M7.5-03；**C3、C6** 确认 | 第 5.4 节断言与 V5 通过；G01–G09 全绿；Windows 构建不退化 | 未放行 |
| M7.5-05 | Linux 云服务器实机部署（V6）、域名 HTTPS 冒烟、异地 SSE 同步、备份恢复演练与上线交接（F25–F28） | `docs/发布清单.md`（V6 实测记录）、`docs/技术设计.md`（V5/V6 表）、`docs/使用说明.md`、`README.md`、路线图、`CLAUDE.md` | M7.5-04；云服务器与域名就绪（**C3、C5** 确认） | 第 5.5 节逐条实测通过；用户确认 v1.1.0 上线 | 未放行 |

## 5. 关键实现细节与测试断言

行为代码默认测试先行（TDD）：先编写因缺失能力而失败的测试并观察失败，再做最小实现使测试通过，随后跑全量回归。

### 5.1 M7.5-01 配置、同源校验、Cookie Secure 与 HSTS

1. Go 单测（`internal/config`）：
   - `PUBLIC_ORIGIN` 非法格式（带路径 `https://a.com/x`、尾部斜杠 `https://a.com/`、非法协议 `ftp://a.com`、带用户信息）启动返回明确错误；大小写与默认端口（`HTTPS://Hub.Example.com:443`、`HTTP://Localhost:80`）自动规范化为 `https://hub.example.com`、`http://localhost`。
   - `TRUSTED_PROXIES` 含非法 CIDR 时启动报错；单 IP（`127.0.0.1`）与 CIDR（`10.0.0.0/8`、`::1/128`）均正常解析。
   - `COOKIE_SECURE` 与 HTTPS 冲突校验：`PUBLIC_ORIGIN=https://hub.example.com` 且 `COOKIE_SECURE=false` 时启动报错退出；`COOKIE_SECURE=auto` 时 `https://` 得出 `CookieSecure()==true`、`PUBLIC_ORIGIN=""` 得出 `false`。
   - 限流阈值校验：`LOGIN_RATE_LIMIT_PER_MIN` 或 `SETUP_RATE_LIMIT_PER_10MIN` 为 `0` 或负数时启动报错退出。
   - `SETUP_TOKEN` 隔离：`config.json` 中写入 `"setupToken"` 时因 `DisallowUnknownFields` 显式报错拒绝加载；仅通过环境变量 `SETUP_TOKEN` 读取且日志脱敏不包含口令原文。
2. Go 接口测试（`internal/httpx`、`internal/app`）：
   - **AC29**：`PUBLIC_ORIGIN=https://hub.example.com` 且后端以明文 HTTP（`r.TLS == nil`）收到反代转发的请求：带 `Origin: https://hub.example.com` 或等价大小写/默认端口 `Origin: https://HUB.EXAMPLE.COM:443` 的 POST/PATCH/DELETE 均通过；带 `Origin: http://hub.example.com`、`https://hub.example.com:8443` 或 `https://evil.example` 返回 `403 ORIGIN_REJECTED`。
   - **AC30**：`PUBLIC_ORIGIN=https://hub.example.com` 时，初始化自动登录、登录、滑动续期、退出清除 4 处 `Set-Cookie` 均含 `Secure` 且响应带 `Strict-Transport-Security`；`PUBLIC_ORIGIN=""`（局域网明文）且 `COOKIE_SECURE=true` 时不因 Cookie 开关误发 HSTS；默认局域网模式 4 处均不含 `Secure` 且无 HSTS。
   - `GET /api/health` 按 C4 确认结果验证 `cloud` 与 `lan` 模式返回字段。

### 5.2 M7.5-02 真实 IP 提取、限流与初始化口令

1. Go 单测（`internal/httpx`）：
   - `ClientIP`：无 `TRUSTED_PROXIES` 或 `RemoteAddr` 不受信任时，带任意 `X-Forwarded-For` 均被忽略并返回 `RemoteAddr`；受信任代理转发 `X-Forwarded-For: 203.0.113.9, 10.0.0.2`（其中 `10.0.0.2` 在信任网段）时准确提取 `203.0.113.9`。
   - `RateLimiter`（滑动时间窗口 + 满载保护）：
     - 窗口边界验证：在 `t=59s` 连续发满限额后，推进时钟至 `t=61s` 仍受限（验证不存在固定窗口边界 2 倍突发），推进至 `t=119s+` 才逐步恢复，且返回的 `retryAfterSeconds` 与最早时间戳滑出窗口的剩余秒数一致。
     - 容量满载 fail-closed：构造满容量（测试注入小上限如 `maxEntries=3`）且均在活跃窗口内的 IP 桶后，第 4 个新 IP 直接被拒返回 `429`，且原有活跃 IP 的计数**未被淘汰**（继续发请求仍受限）；推进时钟使旧桶过期后，新 IP 触发清扫并成功放行。
2. Go 接口测试（`internal/app`）：
   - **AC31**：经受信任代理模拟同一 IP 超过登录阈值，立即返回 `429 RATE_LIMITED` + `Retry-After` 头 + `details.retryAfterSeconds`，且不增加目标账号 `failed_login_count`；非受信任直连伪造不同 `X-Forwarded-For` 仍命中限流。
   - **AC32**：未初始化且 `SETUP_TOKEN=secret-test` 时：`GET /api/bootstrap` 返回 `deploymentMode` 与 `setupTokenRequired: true`；`POST /api/setup` 缺口令、不同长度错口令、同长度错口令均返回 `403 SETUP_TOKEN_INVALID` 且不写库；连续超限触发 `429 RATE_LIMITED`；正确口令初始化成功，之后 `GET /api/bootstrap` 返回 `setupTokenRequired: false`；未配置 `SETUP_TOKEN` 时免口令行为与 v1.0.0 一致。
3. 契约双端校验：`contract/fixtures/` 新增样例同时通过 `go test ./internal/app/...` 与 `bun run test`（Vitest）。

### 5.3 M7.5-03 前端云端模式适配与异常提示

1. Vitest：测试 `AuthLayout` / `AppShell` 在 `lan`、`cloud + https:`、`cloud + http:` 三种情况下的标签与信任文案（确认非 HTTPS 下不显示“HTTPS 加密传输”）、`SetupPage` 根据 `setupTokenRequired` 显隐口令框与 `403 SETUP_TOKEN_INVALID` 字段报错、`LoginPage` 处理 `429 RATE_LIMITED` 倒计时与表单保留行为。
2. Playwright E2E（Edge 与 Chrome）：
   - **AC32 + AC33（cloud 模式）**：以 `PUBLIC_ORIGIN` + `SETUP_TOKEN` 启动测试实例，验证 `/setup` 展示口令框、错口令就近报错且保留其他字段、正确口令初始化后进入总览且顶栏显示“云端”。
   - **AC31（登录限流 UI）**：触发 `429 RATE_LIMITED`，验证登录页展示琥珀色倒计时提示、禁用提交、保留用户名、清空密码，冷却后恢复提交。
   - **AC33（lan 模式回归）**：未配 `PUBLIC_ORIGIN` 时，验证顶栏仍为“局域网”、认证页仍为局域网文案、初始化页无口令框，且原有 58 条 P0 E2E 全绿。
3. 三视口（1440 / 1280 / 1024）截图落盘至 `docs/reviews/m7.5-03/`，逐张检查无截断与横向滚动。

### 5.4 M7.5-04 Linux 纯服务端构建、模板与本地反代验证（V5）

1. **AC34**：在 Windows 开发机运行 `bun run build:linux`，成功产出 `build/linux-amd64/projecthub-server`（无 cgo、无错误）；`go list -tags="release,server" -deps .` 输出不包含 `github.com/egoist/mygo` 与 `projecthub/internal/desktop`。
2. **V5 反代集成测试（Go `httptest.NewTLSServer` + `httputil.ReverseProxy`）**：
   - 前端静态页、登录、Cookie `Secure`、HSTS、新建项目、跨站伪造 Origin 拒收、按真实 IP 限流、SSE 实时事件流经反代无缓冲到达全部实测通过。
3. **模板与清单静态检查**：核对 `deploy/cloud/` 全部模板语法与变量名（与 `internal/config` 100% 对齐，无真实密钥或中文 SVG），`docs/发布清单.md` 新增 Linux 章节。
4. **全量门禁**：G01–G09（含 `go test -race`、E2E 连续两次、perf、audit、Windows `build:check`）全部退出码 0。

### 5.5 M7.5-05 云服务器实机部署（V6）与上线交接

1. 云服务器域名 HTTPS 访问成功，浏览器证书有效；外部扫描或 `curl` 访问 `http://<云IP>:8080/api/health` 超时/拒绝连接。
2. 首次初始化（含 `SETUP_TOKEN` 验证与移除）或局域网 `app.sqlite` 平移验证通过。
3. **AC35**：两台不同网络下的设备打开 `https://<域名>` 完成登录、写操作与 5 秒内双向 SSE 同步；备份下载与停服恢复演练通过。
4. 文档闭环：`docs/发布清单.md`、`docs/技术设计.md`（V5/V6）、`docs/使用说明.md`、`README.md`、`docs/PLAN-ROADMAP.md` 与 `CLAUDE.md` 同步更新，用户确认 v1.1.0 上线。

## 6. 验证、风险与回退

| 验证 | 方法 | 预期 |
| --- | --- | --- |
| 单元与接口（G03） | `bun run test` + `go test -race ./internal/...` | 全部通过，含 AC29–AC32 后端测试与契约双端校验 |
| 端到端与视觉（G05） | `bun run e2e`（Edge + Chrome）+ 三视口截图 | 原 58 条 P0 + 新增云端 E2E 连续两次一致通过 |
| 构建与反代集成（G08 / V5） | `bun run build:linux` + `bun run build:check` + 本地 TLS 反代测试 | Linux 单文件零 mygo 编译通过，Windows 构建无退化 |
| 门禁全套（G01–G09） | typecheck / lint / format / encoding / test / e2e / perf / audit / build | 全绿 |
| 云服务器实机（V6） | 真实域名 HTTPS、防火墙检查、异地双机同步与恢复演练 | AC35 逐条落盘通过 |

风险与回退：

- **局域网模式回归风险**：所有云端行为均以 `PUBLIC_ORIGIN != ""` 或 `SETUP_TOKEN != ""` 为触发开关；默认空值下完全走原有 v1.0.0 分支，并用全部原有 P0 自动化测试兜底。
- **反代配置失误导致 SSE 缓冲或长连接断开**：后端保持 `X-Accel-Buffering: no` 与 15s 心跳，Caddy/Nginx 模板显式关闭缓冲，并在 V5 反代集成测试中验证事件即时到达。
- **云服务器时区错配导致风险“今天”或 03:00 备份偏移**：`Dockerfile` 内置 `tzdata`，`deploy/cloud/env.example` 与 `docker-compose.yml` 提供 `TZ=<团队所在时区>`（示例 `Asia/Shanghai`）并要求部署者按实际团队所在时区选定，发布清单列入部署前必查项。
- **回退方案（区分两种场景）**：
  1. **云端后续版本升级回退（v1.1.x 之间）**：每次云端升级前必须先停服备份 `app.sqlite` 并保留上一版 Linux `projecthub-server` 二进制；若新版异常，停止服务、切回上一版 Linux 二进制并按需恢复升级前 `app.sqlite` 备份（清理 `-wal`/`-shm`）后重启。
  2. **首次上云（v1.1.0）回退回原有 Windows 局域网部署（v1.0.0）**：因 v1.0.0 仅发布了 Windows/mygo 形态、无 Linux 服务端产物，且本次云端升级数据库 schema 零变更，如需完全撤回云端并退回原局域网部署，只需停止云端服务、取回 `app.sqlite`（清理 `-wal`/`-shm`），按发布清单放回原 Windows 局域网主机数据目录并启动 v1.0.0 服务即可无损接回全部业务数据。

## 7. 未决问题与审核（按前置任务分阶段拍板）

| 标识 | 问题 | 选项与建议 | 影响 | 阻断时点 | 谁确认 |
| --- | --- | --- | --- | --- | --- |
| C1 | 首次公网初始化是否启用可选 `SETUP_TOKEN` 保护 | **建议：启用**（仅环境变量生效，`config.json` 写入则拒绝启动；未设时局域网免输）。备选：不做口令，仅靠运维手动抢先初始化 | M7.5-02、M7.5-03、API `SYS-02`/`SYS-03` | 是（**M7.5-02 前**） | 待用户确认 |
| C2 | 公网按真实 IP 限流默认阈值 | **建议**：登录每 IP 每分钟 20 次、初始化每 IP 每 10 分钟 10 次（环境变量可调，均须 `>= 1`）。备选：更严（如每分钟 10 次）或仅靠反代层限流 | M7.5-01、M7.5-02 | 是（**M7.5-01 前**） | 待用户确认 |
| C3 | 云服务器首选部署方式 | **建议**：`deploy/cloud/` 同时提供 `systemd + Caddy` 与 `Docker Compose + Caddy` 模板（另附 Nginx 参考），M7.5-05 实机首选 **`systemd + Caddy`**。备选：实机首选 Docker Compose | M7.5-04、M7.5-05 | 否（**M7.5-04 前**定） | 待用户确认 |
| C4 | `cloud` 模式下 `GET /api/health` 是否精简返回字段 | **建议**：`cloud` 模式下默认仅返回 `{"status", "db"}`，隐藏 `version` 与 `lastBackupAt`；`lan` 模式不变。备选：两种模式均返回全部 4 字段 | M7.5-01、`API.md` `SYS-01` | 是（**M7.5-01 前**） | 待用户确认 |
| C5 | 现有局域网数据是否迁移上云 | 可在 M7.5-05 上线前再决定：全新初始化，或将局域网下载的备份 `app.sqlite` 直接拷入云服务器 `DATA_DIR` | M7.5-05 | 否（**M7.5-05 前**定） | 待用户确认 |
| C6 | 本次云端升级发布版本号 | **建议**：`1.1.0`（对应 v1.1 增量版本）。备选：`1.0.1` | M7.5-04 构建产物名、发布清单、健康检查（`lan` 模式） | 否（**M7.5-04 前**定） | 待用户确认 |
| C7 | 安全改动审查与 Git 提交策略 | **建议**：M7.5-02 完成后对公网安全中间件（Origin、Cookie、ClientIP、滑动窗口限流、`SETUP_TOKEN`）做一次对照契约的重点安全复核；Git 沿用 B52 约定默认不提交（仅在用户明确指示时提交） | M7.5-02 验收与仓库状态 | 否（**M7.5-02 前**定） | 待用户确认 |

## 8. 来源基线、执行方式与批准记录

| 资料 | 版本 / 日期 | 本次范围 | 状态 |
| --- | --- | --- | --- |
| [PRODUCT.md](../../PRODUCT.md) | v1.1 草案（2026-12-07） | 单团队双部署模式与长期边界 | 待确认 |
| [PRD-云端部署.md](../PRD-云端部署.md) | v0.1 草案（2026-12-07） | F25–F28、异常矩阵、AC29–AC35 | 待确认 |
| [DESIGN.md](../../DESIGN.md) & 画板 20 | v1.1 草案（2026-12-07） | 顶栏标识、认证页文案、口令框与 429 态 | 待确认 |
| [技术设计.md](../技术设计.md) 第 12 节 | v1.1 草案（2026-12-07） | 公网安全架构、Linux 拆分、V5/V6 | 待确认 |
| [API.md](../API.md) | v1.1 增量草案（2026-12-07） | `SYS-01`/`SYS-02`/`SYS-03`/`AUTH-01`、2 个新错误码 | 待确认 |

| 批准标识 | 内容 | 依据 | 限制 | 影响 |
| --- | --- | --- | --- | --- |
| B60 | 按三步改计划并放行 M7.5-01；访问地址用子域名 + 8486；云端空库 | 2026-12-22 用户选择“A”，并确认“放行”“空库” | 只改代码、测试与文档；不部署、不提交 Git；M7.5-02/03 未放行 | M7.5 |
| B61 | 取消 M7.5-02；M7.5-01 记跳过亲测；放行 M7.5-03 部署 | 2026-12-22 用户“不用那么细致”“部署” | 不提交 Git；不影响服务器现有站点 | M7.5 |

## 9. 恢复入口与账本

- 当前阶段：M7.5 实施。
- 当前任务：M7.5-03（B61）已部署，待亲测。
- 待决事项：亲测结果；是否做恢复演练；本轮改动（含 1.0.3 端口功能）是否提交 Git。

| 时间 | 任务与状态 | 文件 / 交接 | 实际验证 | 亲测 | 下一任务 |
| --- | --- | --- | --- | --- | --- |
| 2026-12-07 | M7.5 需求/设计/技术/契约/路线/计划 v0.1 草案完成，待确认 | `PRODUCT.md`、`docs/PRD-云端部署.md`、`docs/PRD.md`、`DESIGN.md`、`docs/design/screens/20-cloud-auth-states-1440.html`、`docs/技术设计.md`（第 12 节）、`docs/API.md`、`docs/PLAN-ROADMAP.md`、本文件、`CLAUDE.md` | 编码校验（G09）、画板 20 零裸值/无中文 SVG 检查、1440×900 浏览器渲染截图视觉核对 | 待用户审阅文档与设计稿 | M7.5-01，未放行 |
| 2026-12-07 | 依用户审阅修订 PLAN-M7.5 v0.2 及关联文档（全部 6 项主要边界 + 2 项统一项） | `docs/plans/PLAN-M7.5.md`、`docs/PLAN-ROADMAP.md`、`docs/PRD-云端部署.md`、`docs/技术设计.md`、`docs/API.md`、`DESIGN.md` | 核对 `internal/config/config.go` 与 `internal/httpx/middleware.go` 现状；编码校验（G09）通过 | 待用户复核并确认 C1–C7 | M7.5-01，未放行 |
| 2026-12-22 | M7.5-01 实现完成（B60），待复核与亲测 | `internal/config/`、`internal/domain/origin.go`、`internal/httpx/middleware.go`、`internal/app/`、`internal/auth/`（含 `hashing_test.go`、`public_origin_test.go`）、`docs/API.md` | 先失败后通过（验证期间写锁被占、哈希并发 24、经代理 403）；Go 全量 17 包通过、`-race` auth/app 143 项；Vitest 98；E2E 58；typecheck/lint/format/encoding/build:check 通过；真实进程：匿名刷登录期间保存 201（约 4ms）、登录 200（0.13s）、0 个 5xx | 待用户 | M7.5-02，未放行 |
| 2026-12-22 | M7.5-01 独立复核与返修 | `internal/auth/profile.go`、`login.go`、`internal/domain/origin.go`、`internal/app/routes_auth.go` 及测试 | 复核 3 个代理：无阻断/重大；返修项先失败后通过；typecheck/lint/format/encoding/build:check/Vitest 98 通过 | 待用户 | M7.5-02，未放行 |
| 2026-12-22 | M7.5-01 跳过亲测、M7.5-02 取消（B61） | 本文件 | — | 跳过亲测 | M7.5-03 |
| 2026-12-22 | M7.5-03 部署上线 | 第 0.2 节 | 第 0.2 节实测项；未验证项同节 | 待用户 | 无 |
| 2026-12-22 | M7.5-03 追加：本地数据整库导入云端（用户确认覆盖，说“动手”）。首次上传因辅助脚本把文件当命令执行而失败（以 root 执行到第 3 行语法错误即停，检查未见新文件或服务异常），改用直接传输 | 快照清空会话后校验和一致；原云端库保存在 `/opt/projecthub/backup-before-import/` | 账号 4、分组 3、项目 9、成员关系 16、任务 28、进展 2 与本地一致；quick_check ok；健康接口正常。登录与页面内容未验证 | 待用户 | 无 |

## 10. 交付物与附录 A：AC29–AC35 验收证据表（实施期填写）

计划交付物：
- 公网安全后端中间件、配置与契约样例（M7.5-01、M7.5-02）。
- 云端模式前端界面与三视口视觉核对（M7.5-03）。
- Linux 单文件服务端构建脚本、`deploy/cloud/` 模板、V5 反代集成验证与全量门禁证据（M7.5-04）。
- 云服务器实机 V6 冒烟记录与更新后的 `docs/发布清单.md`、`docs/使用说明.md`、`README.md`（M7.5-05）。

| AC | 验证方式（PRD-云端部署） | 测试位置（文件 :: 用例）或人工证据 | 结果 | 备注 |
| --- | --- | --- | --- | --- |
| AC29 | Go 接口测试 + V5 反代集成 | `internal/app/public_origin_test.go` :: TestPublicOriginAllowsProxiedWritesAndRejectsOthers、TestPublicOriginWithCustomPort | 通过（接口测试 + 真实 Nginx 冒烟）；登录后的业务写入待亲测 | `PUBLIC_ORIGIN` 反代同源放行与跨站 403 |
| AC30 | Go 自动化测试 | `internal/app/public_origin_test.go` :: TestPublicHTTPSSetsSecureCookiesAndHSTS、TestLANModeHasNoSecureCookieOrHSTS | 通过 | 4 处 Cookie `Secure` + HSTS + 局域网无回归 |
| AC31 | Go 自动化测试 + E2E | 第 0.2 节 Nginx 限流实测 | 代码实现取消（B61），改由 Nginx 限流，429 实测通过 | 无登录页倒计时 |
| AC32 | Go 自动化测试 + E2E | — | 取消（B61） | 以开放前先建管理员代替 |
| AC33 | E2E + 三视口截图 | — | 未做（不在 v0.3 范围） | `cloud` / `lan` 顶栏与认证页文案准确切换 |
| AC34 | 本机交叉编译实测（V5） | 第 0.2 节构建命令 | 部分：无 cgo 交叉编译并在服务器无界面运行；未拆出无 `mygo` 服务端 | 原要求零 `mygo` |
| AC35 | 云服务器实机冒烟（V6）+ G01–G09 | 第 0.2 节 | 部分：域名 HTTPS 与应用端口不对外通过；双机同步与恢复演练未做 | 端口按 v0.3 调整 |
