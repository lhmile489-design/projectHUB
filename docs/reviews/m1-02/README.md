# M1-02 视觉对照证据

- `login-1440-default.png`：登录页默认态（1440×900）。
- `login-1440-error.png`：用户名或密码错误态。
- `login-1440-locked.png`：连续 5 次失败后的锁定态（约 10 分钟）。
- `session-expired-1440.png`：业务请求收到 401 `SESSION_INVALID` 后的“登录已失效”覆盖层，背景页面保留。
- `session-switch-confirm-1440.png`：重新登录时切换账号的丢弃确认，默认焦点在“取消”。A5 修复后确认框在登录请求之前出现，取消不会改变会话；回归 E2E 见 `e2e/smoke.spec.ts` 的“switch-account confirmation does not change the session before confirmation”。

对照画板：[docs/design/screens/02-login-1440.html](../../design/screens/02-login-1440.html)、[docs/design/screens/17-*](../../design/screens/)。

核对结果（2026-12-05）：

- 登录卡片宽 448px、16px 圆角、白色表面与遮罩阴影；顶栏显示团队名与 `ProjectHub 局域网版` 标签。
- 默认态用户名自动聚焦；错误态红色 callout、输入框红边与错误说明；锁定态琥珀色提示、只读输入框、禁用按钮与剩余分钟。
- 登录页底部说明随默认/错误/锁定状态切换；按钮三态防重复提交。
- 会话失效框宽 420px，遮罩覆盖当前页面；同账号重新登录后关闭并保留页面，换账号先显示丢弃确认，取消按钮默认聚焦。

未覆盖：真实页面表单输入的保留由 M1-03/M1-05 验证；“仍然切换”成功路径尚未在自动化中覆盖（需要第二个账号，M1-04 提供成员接口后补）。
