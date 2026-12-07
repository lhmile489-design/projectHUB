# M4-04 适配、性能与应用图标证据

日期：2026-12-06。环境：本机 Windows，headless release 构建，Chrome/Edge；性能数据来自最终代码。

## 截图

1440 / 1280 / 1024 三种视口，每种 5 张：

- `overview-{1440,1280,1024}.png`：总览。
- `kanban-{1440,1280,1024}.png`：分组看板。
- `list-{1440,1280,1024}.png`：项目列表。
- `my-tasks-{1440,1280,1024}.png`：我的任务。
- `drawer-{1440,1280,1024}.png`：项目详情抽屉。

对照画板：[04](../../design/screens/04-overview-1440.html)、[04b](../../design/screens/04b-overview-1280.html)、[05](../../design/screens/05-projects-kanban-1440.html)、[05b](../../design/screens/05b-projects-kanban-1280.html)、[05c](../../design/screens/05c-projects-kanban-1024.html)、[06](../../design/screens/06-projects-list-1440.html)。

## 适配结果

- 1440 / 1280 / 1024 下总览、看板、列表、我的任务、抽屉的 `document.documentElement.scrollWidth - clientWidth` 均为 0。
- 1024 侧栏实测 60 px，只显示图标，悬停气泡显示“总览 · 需关注 N / 项目 · N 个 / 我的任务 · N 项未完成”；分组与快捷视图区块隐藏。
- 1024 详情抽屉实测 717 px（视口 70%）。
- 列表适配：≤1280 隐藏“剩余”，≤1100 隐藏“分组/进度”，表格使用固定布局并覆盖 `min-width`，无内部横向滚动。
- 看板 1024 为三列，1280/1440 为四列；分区头吸顶。
- 1280/1024 的“我的任务”和详情抽屉截图补齐 M2/M3 未采集项。

已知差异：

- 1024 列表不显示分组/进度/剩余列，信息密度高于设计稿的 1440 列表；这是为满足无横向滚动的取舍。
- 1024 侧栏底部也保留我的任务/回收站/设置图标（画板 05c 同样保留）。
- 总览 1024 KPI 为 3×2，详情列纵向排列。

## 性能（G06）

命令：`bun run perf`。最终代码一次完整运行：

```text
seeding 500 projects / 10,000 tasks / 50,000 logs ...
seeded in 29033 ms
overview first paint: 424ms, 375ms, 357ms, 313ms, 307ms, 747ms, 297ms, 305ms, 292ms, 291ms
search reference: avg 5ms, max 7ms (target ≤ 200ms)
concurrent writes: 2763 writes, p95 101ms, errors 0 (0.00%)
M4 loop: ok (opened and closed 性能项目 046)
PERF PASS
```

- 数据：20 名成员、500 个项目（10 个回收站、72 个已完成、3 个分组）、10,000 个任务、50,000 条进展；真实迁移 + 服务层写入。
- 总览首屏 10 次全部 ≤ 2 秒（最大 747 ms）。
- 20 个虚拟用户 60 秒混合写：2,763 次写，p95 101 ms，错误 0。
- 搜索参考值 max 7 ms。
- 门禁自检：`PERF_SECONDS=1 node scripts/perf/run.mjs --self-test` 人为加入 2.1 秒延迟，输出 `PERF FAIL` 且退出码 1。

## 应用图标

- 源文件 `docs/images/appicon.png`（1254×1254）；对连通白色背景透明化并裁剪留白。
- 产物：`resources/icon.png` 1024、`public/app-icon.png` 256、`internal/desktop/tray.png` 32。
- 接入：favicon、顶栏与登录页品牌标记、Windows exe/安装包（mygo 读取 `resources/icon.png`）、系统托盘（内嵌 PNG）。
- `bun run build` 生成 14.8 MB exe 与 5.6 MB 安装包；提取 exe 图标核对为新图标。桌面窗口/托盘实际显示建议在 `mygo dev` 或安装包中确认。
