# M6-03 恢复步骤与演练：交付证据

日期：2026-12-06
任务：M6-03（B47 放行）
状态：已完成，用户跳过亲测并验收 M6（B48）。

## 交付内容

- `internal/realtime/hub.go`：`Last-Event-ID` 大于当前最大序号时发一次 `resync`，不再静默压回游标。
- `internal/realtime/events_test.go`：新增 `TestEventsResyncWhenLastIDIsBeyondMax`（先失败，修复后通过）。
- `docs/发布清单.md`：第 5.2 节可执行的备份恢复步骤与回退步骤；第 6 节恢复演练记录。
- `docs/reviews/m6-03/restored-live-1440.png`：恢复后浏览器页面截图。

## 恢复演练（AC26）

- 环境：开发机临时 `DATA_DIR=test-results-m6/drill`（非真实数据目录）。
- 步骤：建立 `Drill Project A` 与任务 → 立即备份（143,360 bytes）→ 下载 → 修改任务标题、新建 `Drill Project B` → 停止服务 → 保留当前 `app.sqlite` / `-wal` / `-shm` → 用下载备份替换 `app.sqlite` → 启动。
- 结果：`/api/health` 200；恢复后的项目与详情 JSON 与备份时 `projects_equal=true`、`detail_equal=true`；`Drill Project B` 消失，任务标题回到备份时值；`Last-Event-ID: 999999` 收到 `event: resync`（`id: 8`）。
- 浏览器：使用备份中的会话打开 `/projects`，恢复后页面显示“已重新连接（数据已自动刷新）”，只剩 `Drill Project A`；截图见 `restored-live-1440.png`。
- 演练目录与临时文件已清理；恢复后备份内会话仍有效（P0 已知限制）。

## 验证

| 项目 | 结果 |
| --- | --- |
| Go | 176 个顶层测试函数；294 passed / 18 packages |
| Go race | 179 passed / 8 packages |
| Vitest | 6 文件 86 passed |
| E2E | 连续两次 Edge/Chrome 54 passed |
| 门禁 | typecheck、lint（0 errors，1 条既有 warning）、format:check、encoding（446 文件）、build:check 通过 |
| 发布清单 | 第 5.2 节步骤与演练逐条对应；未实测的部署机步骤已标注 |

## 未验证与差异

- 真实部署机停服/替换/启动、防火墙与管理员操作待 M7 V4。
- 恢复后备份内会话仍有效（P0 接受）；P1 界面恢复再要求重新登录。
- 界面一键恢复未实现（P1 F21）。
- M6 验收与 M7 详细计划需用户另行确认。
