# M5-01 推送服务端证据

日期：2026-12-06。环境：本机 Windows，headless release 构建，临时数据目录，真实 SQLite。

本项为服务端能力，无页面截图。证据：

## 自动测试

- `internal/realtime/events_test.go`：`httptest.Server` + 真实 SQLite + Cookie 流式客户端，覆盖：
  - 未登录 401、`text/event-stream`、首帧 `retry: 3000`；
  - 任务创建的 `change` 事件（`id=seq`、`entity=task`、`op=create`、`projectId`、`actorId`、RFC3339 `at`）；
  - 同一事务两条变更按 `seq` 顺序；
  - 断开后带 `Last-Event-ID` 补发，无重复无遗漏；
  - 推送中心与 HTTP 重启后仍可从数据库补发；
  - 过旧编号收到一次 `resync`（`id` 为当前最大序号）；
  - 停用 `disabled`、重置密码 `password_reset`、本人改密仅其他会话 `password_changed`；
  - 会话过期 / 直接删除会话在下一次心跳静默关闭；
  - 跨天 `day-changed`；心跳 `: hb`；关闭时流结束；
  - 慢客户端队列满被断开，其他客户端不受影响（内部测试）。
- `internal/auth/profile_test.go`、`internal/members/members_test.go`：假 `Revoker` 验证成功路径与拒绝/回滚路径不调用。
- 结果：Go 159 个顶层测试函数、277 passed / 16 packages；race 151 passed / 5 packages；Vitest 73；E2E 44 passed 连续两次。

## 手动 curl

在临时数据目录启动 headless 服务，初始化管理员、创建项目，先连接：

```text
curl.exe -sN -b cookies.txt http://127.0.0.1:18300/api/events
```

另开请求创建任务后，流中观察到：

```text
retry: 3000
event: change
data: {"seq":7,"entity":"task","entityId":1,"projectId":1,"op":"create","version":1,"actorId":1,"at":"2026-12-06T16:58:57+07:00"}
```

心跳间隔 15 秒，手动窗口未等待；由测试覆盖。汇报与本文未记录 Cookie 值。

## 未验证

- 浏览器 EventSource、多标签页单连接、断线通栏等属于 M5-02。
- SSE 不适合静态 JSON 契约样例，本项未新增 fixture。
- 冲突、结果未知核实、回收站提示属于 M5-03。
