# M6 不可逆操作独立核对（M7-02 D7）

- 审查方式：task-reviewer 独立只读审查，2026-12-07；主 agent 仅落盘报告并补跑测试，未修改业务代码。
- 范围：回收站彻底删除与 30 天到期清理、备份保留/删除与备份文件处理，以及从 UI/API 可达的不可逆操作（授权、确认、事务边界、级联、失败处理）。
- 依据：`docs/API.md` TRS-01–03、BAK-01–03；`docs/PRD.md` F14/F15 与 S7；现有测试。

## 结论

**通过**：本次范围内未发现阻断问题。该结论不代表 M7 验收，也不放行 M7-03。

## 阻断问题

无。

## 非阻断问题

1. 磁盘满分类可能落空：`internal/backup/backup.go:272-280` 只匹配 `disk full`/`no space`/`enospc`；SQLite 的 `SQLITE_FULL` 常见文本是 `database or disk is full`，不含 `disk full`，可能被记为 `io_error`。现有测试只用伪造的 `no space left on device`（`internal/backup/backup_test.go:105-110`）。
2. 每日清理失败当天不重试：`internal/jobs/jobs.go:126-130` 出错仍设置 `lastDay`；`:106-113` 要求恰好 03:00，睡眠跨过 03:00 会跳过当日清理。影响是到期项目可能多保留约 1 天，不会误删。
3. 到期清理遇单个失败中止整批：`internal/projects/trash.go:249-254` 任一目标出错即 `return`；例如目标在查询后被恢复，条件删除 `:191` 返回 0 行→`ErrNotFound`，后续到期项目当天不再处理。
4. 已过期但尚未清理的项目仍可恢复：`internal/projects/trash.go:99-116` 只校验 `trashed_at`，不校验 30 天窗口；`DaysLeft` 钳为 0（`:84-86`），UI 仍给“恢复”。与 `docs/API.md:480` 的“仅不在回收站才 404”一致，属设计边界模糊。
5. 备份保留删除顺序非原子：`internal/backup/backup.go:178-185` 先删文件再写 `removed_at`；UPDATE 失败会短暂出现“条目存在但下载 404”，下次备份可自愈。
6. 统计失败路径遗留孤儿文件：`internal/backup/backup.go:105-108` 在 VACUUM/rename 成功后 `os.Stat` 失败直接返回，不写 `backup_runs` 也不删文件；该文件不在列表、不受 7 份保留约束，概率极低。
7. 迁移前备份不纳入保留：`internal/app/runtime.go:87-95` 的 `pre-migrate-*.sqlite` 与备份同目录但无 `backup_runs` 记录，不参与保留清理；只占磁盘。
8. 恢复缺少二次确认：`src/app/pages/TrashPage.tsx:196-205` 直接调用恢复；`docs/PRD.md:105` 把“恢复”列为需确认动作。无数据丢失风险。

## 验证缺口

- HTTP 层缺非管理员 403 用例：`internal/app/trash_test.go`、`internal/app/backups_test.go` 只测管理员成功路径；403 仅在 `internal/projects/trash_test.go:135-140` 服务层覆盖，备份接口无越权测试。
- 未测：`Purge` 拒绝未移入回收站的项目；Restore 与 PurgeExpired 并发；保留策略删除/标记失败路径；真实磁盘满错误。
- 审查为静态审查，未执行命令；主 agent 补跑：`go test ./internal/projects ./internal/jobs ./internal/backup ./internal/app -count=1` → **126 passed / 4 packages**（2026-12-07 16:01）。

## 已核实正面证据

- 权限：彻底删除仅管理员（`internal/projects/trash.go:174-177`）；备份三接口均 `requireAdmin`；角色按请求从数据库读取（`internal/auth/session.go:108-115`），降级立即生效。
- 事务与防误删：purge 在 `store.Tx` 中执行，条件 `trashed_at IS NOT NULL`（`internal/projects/trash.go:191`）阻止并发恢复后误删。
- 级联：任务/进展/成员均 `ON DELETE CASCADE`（`internal/store/migrations/0001_init.sql:92,103,127`），并有删除后计数测试（`internal/projects/trash_test.go:144-159`）。
- 备份保留：自动+手动合计 7 份（`internal/backup/backup.go:19,153-187`；API.md:495）；Create 互斥串行化（`:82-83`），并发测试见 `internal/backup/backup_test.go:133-159`；文件名服务端生成，下载按 id 且校验 `removed_at`（`:244-267`、`internal/app/routes_backups.go:51-84`）。
- 确认交互：彻底删除有二次确认并明示不可恢复（`src/app/pages/TrashPage.tsx:290-339`）。

## 对 M7-02 / 附录 B 的处理建议

- 无阻断，M7-02 可继续；上述 8 项按 P1 风险处理，其中第 1、3 项建议在 M8 前优先修，其余可接受。
- 验证缺口（备份 403、Purge 未入回收站、并发恢复/清理）列入 P1 测试补强，不作为 P0 阻断。
