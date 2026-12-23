# 增量产品需求文档：v1.1 单团队云端独立部署与公网安全基线

> 状态：**v0.1 草案待确认（2026-12-07）**。按 WORKFLOW 第 4 节已上线后增量变更规范编写，对应 [PRD.md](PRD.md) 第 13 节变更 `CR04`。获用户确认前不进入代码实施。
> 适用范围：在已上线的 P0 局域网版 v1.0.0（M0–M7）基础上，升级支持部署至团队自有 Linux 云服务器并通过域名 HTTPS 公网访问；**完全向下兼容现有 Windows 局域网部署模式**。
> 产品定位见 [PRODUCT.md](../PRODUCT.md)（v1.1 草案）；基线需求见 [PRD.md](PRD.md) v1.0。

---

## 1. 变更摘要（当前行为 → 新行为 → 保持不变）

| 维度 | 当前行为（v1.0.0 局域网版） | 新行为（v1.1 云端独立部署版） | 必须保持不变的内容 |
| --- | --- | --- | --- |
| 部署形态 | 仅支持 Windows 10/11 局域网主机（mygo 桌面壳 / `--headless`） | 新增 Linux（`amd64` / `arm64`）无 GUI 独立服务端单二进制构建及 `systemd + Caddy` / `Docker Compose + Caddy` 云端部署方案 | Windows 局域网安装包与无窗口模式构建、启动与配置方式不变 |
| 传输与会话安全 | 仅 HTTP 明文；`ph_sid` Cookie 不带 `Secure`；`OriginCheck` 依赖直连 `r.TLS` 与 `r.Host`（挂 HTTPS 反代后所有写请求会 403 失败） | 支持显式配置 `PUBLIC_ORIGIN`（如 `https://hub.example.com`）与 `TRUSTED_PROXIES`：反代 HTTPS 下同源校验准确通过且防伪造；`ph_sid` 自动带 `Secure`；响应头增加 HSTS | 未配置 `PUBLIC_ORIGIN` 时，局域网 HTTP 行为 100% 不变 |
| 公网防爆破与初始化保护 | 仅按账号 5 次错误锁定 10 分钟；无按 IP 限流；`POST /api/setup` 任何人打开即可抢先初始化 | 新增按客户端真实 IP 限流（保护登录与初始化接口免受公网撞库与 scrypt CPU 耗尽，超限返回 `429 RATE_LIMITED`）；新增可选环境变量 `SETUP_TOKEN`，公网首次部署必须凭口令完成初始化 | 原按账号 5 次错误锁定 10 分钟规则、登录统一错误提示、初始化幂等重放规则不变；不设 `SETUP_TOKEN` 时局域网初始化免口令 |
| 界面部署模式标识 | 顶栏写死“局域网”、认证页写死“ProjectHub 局域网版 / 内网本地部署 · 数据不出局域网” | 由服务端 `GET /api/bootstrap` 下发 `deploymentMode`（`lan` / `cloud`）与 `setupTokenRequired`；云端模式显示“云端”与“HTTPS 加密传输 · 私有云独立部署”，初始化页按需显示口令框，登录页增加 `429` 频率限制提示 | 全部业务页面（总览、项目、抽屉、任务、进展、我的任务、回收站、设置）的业务规则、权限矩阵、风险算法、冲突处理与设计风格不变 |

---

## 2. 本次范围、优先级与明确非目标

| 编号 | 功能或能力 | 优先级 | 本期是否交付 | 前置依赖 | 验收入口 |
| --- | --- | --- | --- | --- | --- |
| F25 | 公网 HTTPS 反向代理兼容、安全 Cookie 与 HSTS | 云端 P0 | 是 | v1.0.0（M0–M7） | 全站写接口、Cookie 属性、响应头 |
| F26 | 公网按真实 IP 限流与首次初始化口令保护 | 云端 P0 | 是 | F25 | 登录页、初始化页、`POST /api/auth/login`、`POST /api/setup` |
| F27 | 部署模式界面标识与异常提示适配 | 云端 P0 | 是 | F25、F26 | 顶栏、初始化页、登录页 |
| F28 | Linux 独立服务端构建、云端部署模板与发布运维清单 | 云端 P0 | 是 | F25–F27 | Linux 云服务器域名 HTTPS 访问、SSE 同步与备份恢复 |

- **本次明确不做（非目标，已与用户 2026-12-07 确认）**：
  - 多团队 / 多工作区 / 多租户 SaaS 化。
  - 自助注册、邀请链接加入、邮箱通知 / 邮箱找回密码、第三方 OAuth 登录。
  - 文件或图片附件上传、移动端适配、桌面壳连远程云端。
  - 原路线图 M8 的 P1 功能（状态看板、日历、时间线、图表、汇报草稿、界面恢复备份、变更历史）仍保持独立里程碑，不在本次云端基线中混做。

---

## 3. 功能需求（统一 8 要素）

### F25 公网 HTTPS 反向代理兼容、安全 Cookie 与 HSTS（云端 P0）

1. **使用者与入口**：团队管理员通过环境变量或 `DATA_DIR/config.json` 配置服务运行参数；全体成员通过 `https://<域名>` 访问。
2. **正常流程与配置规则**：
   - `PUBLIC_ORIGIN`（选填，默认空）：公网访问源站地址，格式必须为 `http://` 或 `https://` 加主机名（可选端口），不得带用户信息、路径、查询串、片段或尾部斜杠；启动时校验非法格式直接报错退出（fail-fast），并将协议与主机名规范化为小写且剔除默认端口（`http` 剔除 `:80`，`https` 剔除 `:443`）。其中 `http://` 仅供本地模拟反代测试，生产云端部署必须使用 `https://`。
   - `TRUSTED_PROXIES`（选填，默认空）：受信任反向代理的 IP 或 CIDR 列表（逗号分隔，如 `127.0.0.1/32,::1/128`）；配置非法 CIDR 启动报错退出。
   - `COOKIE_SECURE`（选填，默认 `"auto"`）：可选 `"auto" | "true" | "false"`；`"auto"` 时若 `PUBLIC_ORIGIN` 为 `https://` 则开启 `Secure`，否则关闭。**冲突强校验**：当 `PUBLIC_ORIGIN` 为 `https://` 时，禁止显式设置 `COOKIE_SECURE=false`，否则启动直接报错退出。
   - **同源校验（CSRF）**：当 `PUBLIC_ORIGIN` 非空时，非 GET/HEAD/OPTIONS 请求的 `Origin`（缺失时取 `Referer` 的源）经相同规范化（协议与主机名小写、剔除默认端口）后，必须与规范化后的 `PUBLIC_ORIGIN` 严格一致，否则返回 `403 ORIGIN_REJECTED`；不再受反代后端内网 `r.TLS == nil` 或 `Host` 改写干扰。
   - **安全响应头**：HSTS 由对外是否为 HTTPS 独立决定（`PUBLIC_ORIGIN` 为 `https://` 或直连 `r.TLS != nil`，不跟随 `COOKIE_SECURE` 开关），满足条件时响应头追加 `Strict-Transport-Security: max-age=31536000; includeSubDomains`。
   - **Cookie `Secure` 一致性**：登录、初始化签发、会话滑动续期、退出清除 4 处统一遵循 `CookieSecure` 策略。
3. **权限与安全边界**：反代后端服务建议仅绑定 `HOST=127.0.0.1`（或容器内网），不直接向公网暴露 8080 端口；由前置 Caddy / Nginx 统一终止 TLS 并反代。
4. **异常处理**：配置 `PUBLIC_ORIGIN` 格式非法或 `TRUSTED_PROXIES` 含非法 CIDR 时拒绝启动并输出明确错误日志；非受信任来源伪造 `X-Forwarded-For` / `X-Forwarded-Proto` 一律忽略。
5. **关联影响**：与 `EVT-01` SSE 兼容（已带 `X-Accel-Buffering: no`，需在反代配置中关闭缓冲并确保长连接超时不提前断开）。
6. **验收场景**：见第 5 节 AC29、AC30。

### F26 公网按真实 IP 限流与首次初始化口令保护（云端 P0）

1. **使用者与入口**：所有经公网访问 `POST /api/auth/login` 与 `POST /api/setup` 的请求；管理员在首次部署云服务器时设置环境变量 `SETUP_TOKEN`。
2. **按真实 IP 限流规则（建议值，待确认）**：
   - **客户端真实 IP 提取**：仅当 TCP 直接对端 `RemoteAddr` 落在 `TRUSTED_PROXIES` 内时，解析 `X-Forwarded-For`（从右向左取第一个不在 `TRUSTED_PROXIES` 内的合法 IP）；否则严格使用 `RemoteAddr` 的 IP。
   - **限流阈值与算法（建议值，待确认 C2）**：
     - 采用**精确滑动时间窗口**（按 IP 记录窗口内请求时间戳，消除固定窗口边界 2 倍突发问题）。阈值配置必须 **`>= 1`**（`0` 或负数启动直接报错退出，不允许在运行配置中关闭限流）。
     - `POST /api/auth/login`：同 IP 每 1 分钟滑动窗口最多 **20** 次请求（足以覆盖同一办公室出口 NAT 下 3–20 人早上集中登录，同时阻断公网高频撞库与 scrypt CPU 耗尽）。
     - `POST /api/setup`：同 IP 每 10 分钟滑动窗口最多 **10** 次请求（防止暴力猜测 `SETUP_TOKEN`）。
   - **超限响应**：在执行密码 `scrypt` 校验**之前**拦截，返回 HTTP `429 Too Many Requests`、响应头 `Retry-After: <秒>`、错误码 `RATE_LIMITED`、详情 `{"retryAfterSeconds": <秒>}`、文案“请求过于频繁，请稍后再试”；不消耗账号错误次数。
   - **内存边界与满载保护**：内存限流器设最大跟踪 IP 数上限（`10,000`）；新 IP 写入前先清扫全部过期空桶；若清扫后仍达上限，**禁止淘汰仍在活跃窗口内的桶**，改为 fail-closed 直接返回 `429 RATE_LIMITED` 并记录限频告警日志，防止恶意高基数来源 IP 通过淘汰活跃桶绕过限流。
3. **首次初始化口令保护（`SETUP_TOKEN`）**：
   - **配置方式**：仅允许通过环境变量 `SETUP_TOKEN` 传入（`config.json` 启用严格字段校验，写入 `"setupToken"` 将直接报错拒绝启动；不写入数据库、日志或备份文件；初始化完成后可随时从环境变量移除）。
   - **生效条件**：仅当工作区尚未初始化且 `SETUP_TOKEN` 非空时生效；`GET /api/bootstrap` 返回 `setupTokenRequired: true`（初始化完成后恒为 `false`）。
   - **校验规则**：`POST /api/setup` 对请求体中的 `setupToken` 与环境变量 `SETUP_TOKEN` 分别计算 `SHA-256` 定长摘要后再执行恒定时间比较（`subtle.ConstantTimeCompare`，消除不同长度输入导致的时序泄露）；缺失或错误时返回 `403 SETUP_TOKEN_INVALID`（提示“初始化口令不正确”），不创建任何数据。
   - **兼容规则**：局域网未设置 `SETUP_TOKEN` 时，`setupTokenRequired: false`，`POST /api/setup` 无需传 `setupToken`，与 v1.0.0 完全一致。
4. **公网 `/api/health` 暴露控制（待确认）**：
   - 默认行为：当前 `GET /api/health` 返回 `status`、`version`、`db`、`lastBackupAt`。建议在 `cloud` 模式下默认仅返回 `{"status": "ok"|"degraded", "db": "ok"|"unavailable"}`（或保持原字段，见第 6 节待确认项），减少公网指纹暴露。
5. **异常处理**：登录页收到 `429 RATE_LIMITED` 时显示剩余冷却时间并保留用户名、清空密码；初始化页收到 `403 SETUP_TOKEN_INVALID` 时在口令字段下方就近报错并保留其他已填表单项。
6. **验收场景**：见第 5 节 AC31、AC32。

### F27 部署模式界面标识与异常提示适配（云端 P0）

1. **使用者与入口**：所有访问系统的成员与管理员；涉及顶栏、初始化页、登录页。
2. **界面文案与状态规则**：
   - 顶栏环境标识：`bootstrap.deploymentMode === "cloud"` 显示“云端”，`"lan"` 显示“局域网”。
   - 认证页（初始化页、登录页、强制改密页）默认标题改为“ProjectHub”（不再写死“局域网版”）；右侧信任提示按部署模式与实际传输协议展示：`cloud` 模式且当前为 HTTPS（`window.location.protocol === "https:"`）时显示“HTTPS 加密传输 · 私有云独立部署”；`cloud` 模式但当前为 HTTP（仅本地测试或反代未配 HTTPS）时显示“私有云独立部署（未启用 HTTPS）”，避免在明文连接下虚假宣称加密传输；`lan` 模式保留“内网本地部署 · 数据不出局域网”。
   - 初始化页：当 `bootstrap.setupTokenRequired === true` 时，在表单顶部展示必填输入框“部署初始化口令”（密码遮罩输入，提示“由运维在云服务器环境变量 SETUP_TOKEN 中设置”）；校验失败时就近提示。
   - 登录页：新增 `429 RATE_LIMITED` 提示态（琥珀色警示条：“请求过于频繁，约 N 秒后再试”，冷却期间禁用提交并倒计时恢复，与账号锁定态保持视觉一致但不混淆原因）。
3. **验收场景**：见第 5 节 AC32、AC33。

### F28 Linux 独立服务端构建、云端部署模板与发布运维清单（云端 P0）

1. **使用者与入口**：运维 / 团队管理员在开发机或 CI 构建 Linux 服务端产物并部署到 Linux 云服务器。
2. **构建与交付物**：
   - 新增无桌面/无 `mygo` 依赖的独立服务端构建形态（`//go:build server`，复用根目录前端嵌入），内嵌 Vite 构建出的前端静态资源，纯 Go 编译（`CGO_ENABLED=0`），产出单个可执行文件 `projecthub-server`（支持 `linux/amd64` 与 `linux/arm64`），云服务器无需安装 Go、Node、Bun 或 WebView。
   - 新增云端部署模板目录（`deploy/cloud/`）：
     - `Caddyfile.example`（自动 HTTPS 证书申请与续期、反向代理至 `127.0.0.1:8080`、SSE 实时流无缓冲透传）。
     - `nginx.conf.example`（供习惯 Nginx + Certbot 的服务器参考，显式配置 `proxy_buffering off`、`proxy_read_timeout 1h` 与 `X-Forwarded-*`）。
     - `projecthub.service`（Linux `systemd` 单元模板：专用非 root 用户运行、自动重启、`EnvironmentFile` 加载 `PUBLIC_ORIGIN` / `TRUSTED_PROXIES` / `SETUP_TOKEN` / `DATA_DIR` / `TZ=<团队所在时区>`，示例值如 `Asia/Shanghai`，要求部署者按实际团队时区选定）。
     - `Dockerfile` 与 `docker-compose.yml`（多阶段构建精简镜像 + Caddy 容器 + 持久化数据卷，与 `systemd` 方案二选一，均经过构建验证）。
   - 更新 [发布清单.md](发布清单.md) 增加 Linux 云端部署、防火墙（仅开放 TCP 80/443，不开放 8080）、异地备份拉取与回滚演练章节。
3. **验收场景**：见第 5 节 AC34、AC35。

---

## 4. 异常、边界与兼容矩阵

| 场景 | 用户 / 运维看到什么 | 数据与输入如何处理 | 恢复方式 |
| --- | --- | --- | --- |
| 反代未配置 `PUBLIC_ORIGIN` 导致 Origin 不匹配 | 所有写操作返回 `403 ORIGIN_REJECTED` | 不写入，前端保留表单输入 | 在服务端环境变量配置与浏览器地址完全一致的 `PUBLIC_ORIGIN` 并重启 |
| 非受信任公网客户端伪造 `X-Forwarded-For` | 服务端忽略伪造头，按真实 `RemoteAddr` 限流 | 无法绕过按 IP 限流 | 无需人工干预 |
| 同一办公室多人同时登录触发 `429` | 登录页提示“请求过于频繁，约 N 秒后再试”并倒计时 | 用户名保留，密码清空，不增加账号锁定计数 | 倒计时结束后自动恢复可提交 |
| 云服务器首次上线未及时初始化，公网扫描器访问 `/api/setup` | 缺少正确 `SETUP_TOKEN` 一律返回 `403 SETUP_TOKEN_INVALID`，连续尝试触发 `429` | 拒绝初始化，不写入数据库 | 管理员凭服务器 `SETUP_TOKEN` 完成初始化，随后移除环境变量 |
| 服务端配置了非法 `PUBLIC_ORIGIN`（如带路径）或非法 `TRUSTED_PROXIES` | 进程拒绝启动，日志打印具体配置错误字段 | 不启动监听，不损坏数据库 | 修正配置后重启 |
| 原 Windows 局域网部署升级到 v1.1 | 未设 `PUBLIC_ORIGIN` 与 `SETUP_TOKEN`，行为与 v1.0.0 完全一致 | 现有 `app.sqlite` 直接兼容，无破坏性迁移 | 零额外配置 |

---

## 5. 验收场景（AC29–AC35）

| 验收编号 / 需求 | 给定条件 | 操作 | 预期可观察结果 | 验证方式 |
| --- | --- | --- | --- | --- |
| AC29 / F25 | 配置 `PUBLIC_ORIGIN=https://hub.example.com`、`TRUSTED_PROXIES=127.0.0.1/32` | 经本地模拟 HTTPS 反代发起登录、新建项目与跨站伪造 Origin 写请求 | 同源 `https://hub.example.com` 写请求成功；跨站或 HTTP Origin 返回 `403 ORIGIN_REJECTED` | Go 接口测试 + 本地反代集成验证（V5） |
| AC30 / F25 | 同 AC29 | 检查登录、初始化、会话续期、退出响应的 `Set-Cookie` 与响应头 | `ph_sid` 均包含 `HttpOnly; SameSite=Lax; Secure`；响应含 `Strict-Transport-Security`；未设 `PUBLIC_ORIGIN` 的局域网模式不含 `Secure` 与 HSTS | Go 自动化测试 |
| AC31 / F26 | 配置 `TRUSTED_PROXIES=127.0.0.1/32`，登录限流阈值已启用 | 同一客户端 IP 在 1 分钟内连续提交超过阈值的错误登录；并测试非受信任来源伪造 `X-Forwarded-For` | 超限后立即返回 `429 RATE_LIMITED` + `Retry-After`，未执行 scrypt；伪造 `X-Forwarded-For` 无法绕过；前端登录页展示倒计时提示 | Go 自动化测试 + E2E |
| AC32 / F26、F27 | 空白库且服务端配置 `SETUP_TOKEN` | 访问 `/setup` 不填或填错口令提交；再填入正确口令提交；初始化后再查 `bootstrap` | 错口令返回 `403 SETUP_TOKEN_INVALID` 且字段就近报错；正确口令初始化成功进入总览；初始化后 `setupTokenRequired=false` | Go 自动化测试 + E2E |
| AC33 / F27 | 分别以未配置 `PUBLIC_ORIGIN`（lan）和配置 `PUBLIC_ORIGIN`（cloud）启动 | 打开初始化页、登录页与总览页 | `cloud` 模式顶栏显“云端”、认证页显“HTTPS 加密传输 · 私有云独立部署”；`lan` 模式保持 v1.0.0 文案 | E2E（含三视口截图） |
| AC34 / F28 | Windows 开发机执行 Linux 构建脚本 | 运行 `bun run build:linux`（暂定命令名） | `CGO_ENABLED=0 GOOS=linux GOARCH=amd64` 编译成功，产出内嵌前端的单文件 `projecthub-server`，不依赖 `mygo` 与外部运行时 | 本机交叉编译实测（V5） |
| AC35 / F25–F28 | 团队 Linux 云服务器部署完成并绑定域名 HTTPS | 两台不同网络下的电脑打开 `https://<域名>` 完成初始化、登录、读写、SSE 5 秒内双向同步与备份下载 | 全链路通过，浏览器地址栏显示有效 HTTPS 证书，公网无法直接访问 8080 端口，AC01–AC28 全量回归不退化 | 云服务器实机冒烟（V6）+ G01–G09 门禁 |

---

## 6. 待用户确认事项（审阅本增量 PRD 时请拍板）

| 编号 | 决策项 | 建议方案 | 备选方案 | 影响 |
| --- | --- | --- | --- | --- |
| C1 | 首次公网初始化是否启用可选 `SETUP_TOKEN` 保护 | **启用（推荐）**：环境变量设了才要求输入，局域网不设则免输 | 不做口令，靠运维手动抢先打开网页初始化 | 防止云服务器开端口后被扫描器抢注管理员 |
| C2 | 公网按 IP 登录限流默认阈值 | **每 IP 每分钟 20 次登录、每 10 分钟 10 次初始化**（环境变量可调） | 更严（如每分钟 10 次）或仅在反代层限流 | 兼顾同办公室 NAT 出口多人登录与防 scrypt DoS |
| C3 | 云端部署首选方案 | **双模板都提供，首选 `systemd + Caddy` 单二进制实测**（最省内存、配置极简、自动 HTTPS） | 首选 `Docker Compose + Caddy` 容器化部署 | 决定 M7.5-05 云服务器实操脚本主路径 |
| C4 | 公网模式下 `GET /api/health` 是否精简返回字段 | 建议 `cloud` 模式下默认隐藏 `version` 与 `lastBackupAt`（仅返回 `status` 与 `db`），避免向公网匿名暴露版本号与备份时间 | 保持与局域网一致返回全部 4 个字段 | 轻微影响外部探活展示，不影响前端业务 |
| C5 | 现有局域网数据是否迁移上云 | 待 M7.5-05 上线前由你决定：全新初始化，或直接把局域网下载的备份 `app.sqlite` 放到云服务器 `DATA_DIR` | — | 不阻断 M7.5-01 至 M7.5-04 实施 |
