# M6-02 备份：交付证据

日期：2026-12-06
任务：M6-02 备份（B46 放行）
状态：已完成，用户跳过亲测（B46）；M6 已验收（B48）。

## 交付内容

- `internal/backup/backup.go`：BAK-01 列表、BAK-02 手动/自动备份、BAK-03 按 id 打开文件；文件名、`backup_runs`、`backup/create` 变更日志、保留 7 份与 `removed_at`；备份串行。
- `internal/app/routes_backups.go`、`internal/app/runtime.go`、`internal/httpx/health.go`：HTTP 三个接口、仅管理员、`lastBackupAt`。
- `internal/jobs/jobs.go`：03:00 自动备份；启动时无成功备份或距最近成功超过 24 小时补做。
- `src/app/pages/BackupsPage.tsx`、`src/app/pages/SettingsLayout.tsx`、`src/app/App.tsx`、`src/api/types.ts`：数据备份标签、立即备份三态、失败提示、自动/手动列表、链接下载；非管理员目录守卫。
- `e2e/m1-auth.spec.ts`：M6-02 管理员备份/下载与成员不可见用例。

## 验证

| 项目 | 结果 |
| --- | --- |
| Go | 175 个顶层测试函数；293 passed / 18 packages |
| Go race | 178 passed / 8 packages |
| Vitest | 6 文件 86 passed |
| E2E | 连续两次 Edge/Chrome 54 passed |
| 门禁 | typecheck、lint（0 errors，1 条既有 warning）、format:check、encoding（444 文件）、build:check 通过 |
| 截图 | `backups-1440.png`（管理员备份列表、自动/手动、立即备份与下载） |

## 断言覆盖

- BAK-02：备份文件存在、文件名格式、`backup_runs` 成功行、`backup/create` 变更日志；非管理员 403；失败注入返回 `disk_full` 且记录失败行。
- 保留：连续 8 次自动/手动混合后只保留 7 个文件，最旧文件删除并写 `removed_at`。
- 失败恢复：最近失败显示 `lastFailure`；成功备份后清空。
- 并发：两个同时备份都成功，执行由服务互斥串行化。
- 定时：03:00 自动备份；启动无成功备份补做、23 小时内不补做、超过 24 小时补做。
- BAK-03：下载 `application/vnd.sqlite3`、文件名响应头、内容非空；不存在 404。
- SYS-01：成功备份后健康检查 `lastBackupAt` 非空。
- E2E：管理员立即备份出现新行并可下载；成员无“数据备份”标签，直接访问跳个人设置，API 403。

## 未验证与差异

- 真实磁盘满未制造，使用注入错误验证 `disk_full`；失败提示条由服务层失败数据覆盖。
- 迁移前 `pre-migrate-*.sqlite` 不登记/不计入由代码与现有运行时逻辑核对，未单独造迁移用例。
- E2E 中启动补做自动生成第一条自动备份，属于预期。
- M6-03 恢复演练未实现；M6 未验收。
