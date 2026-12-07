import { useQuery, useQueryClient } from "@tanstack/react-query";
import {
  Ban,
  Check,
  CheckCheck,
  Circle,
  CircleAlert,
  Clock,
  LayoutGrid,
  LayoutList,
  Pencil,
  SearchX,
  TrendingDown,
} from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { useSearchParams } from "react-router";

import { ApiError, apiFetch } from "@/api/client";
import type {
  GroupListResponse,
  ProjectDetail,
  ProjectListResponse,
  ProjectSearchResponse,
  ProjectStatus,
  ProjectSummary,
  RiskLevel,
} from "@/api/types";
import { useAuth } from "@/auth/auth-context";
import {
  DEFAULT_FILTERS,
  applyFilters,
  countGroups,
  countQuick,
  groupIntoKanban,
  hasActiveFilters,
  readFilters,
  writeFilters,
  type FilterContext,
  type ProjectFilters as Filters,
  type ProjectSort,
} from "../projectFilters";
import { ProjectDialog } from "./ProjectDialog";
import { ProjectFilters } from "./projects/ProjectFilters";
import { ProjectsKanbanView } from "./projects/ProjectsKanbanView";

const riskLabels: Record<RiskLevel, string> = {
  done: "已完成",
  overdue: "已逾期",
  blocked: "阻塞",
  unscheduled: "未排期",
  urgent: "紧急",
  slipping: "进度风险",
  soon: "临近",
  normal: "正常",
};

const riskRank: Record<RiskLevel, number> = {
  overdue: 0,
  blocked: 1,
  urgent: 2,
  slipping: 3,
  soon: 4,
  unscheduled: 5,
  normal: 6,
  done: 7,
};

const statusLabels: Record<string, string> = {
  active: "进行中",
  pending: "待启动",
  blocked: "阻塞",
  paused: "暂停",
  done: "已完成",
};

const filterKeys = ["view", "group", "quick", "q", "sort"] as const;

function riskIcon(level: RiskLevel) {
  switch (level) {
    case "overdue":
      return <CircleAlert size={14} strokeWidth={1.75} aria-hidden="true" />;
    case "blocked":
      return <Ban size={14} strokeWidth={1.75} aria-hidden="true" />;
    case "urgent":
      return <Clock size={14} strokeWidth={1.75} aria-hidden="true" />;
    case "slipping":
      return <TrendingDown size={14} strokeWidth={1.75} aria-hidden="true" />;
    case "normal":
      return <Check size={14} strokeWidth={1.75} aria-hidden="true" />;
    case "done":
      return <CheckCheck size={14} strokeWidth={1.75} aria-hidden="true" />;
    default:
      return <Circle size={14} strokeWidth={1.75} aria-hidden="true" />;
  }
}

function riskTone(level: RiskLevel): string {
  if (level === "overdue" || level === "blocked" || level === "urgent") {
    return "risk-badge--danger";
  }
  if (level === "slipping" || level === "soon") {
    return "risk-badge--warn";
  }
  if (level === "normal") {
    return "risk-badge--ok";
  }
  return "risk-badge--neutral";
}

function formatDate(value: string | null): string {
  if (!value) {
    return "—";
  }
  const date = new Date(`${value}T00:00:00`);
  const month = String(date.getMonth() + 1).padStart(2, "0");
  const day = String(date.getDate()).padStart(2, "0");
  const weekdays = ["周日", "周一", "周二", "周三", "周四", "周五", "周六"];
  return `${month}-${day} ${weekdays[date.getDay()]}`;
}

function daysText(item: ProjectSummary): string {
  if (item.status === "done") {
    return "—";
  }
  const days = item.risk.daysLeft;
  if (days === null) {
    return "—";
  }
  if (days < 0) {
    return `已逾期 ${-days} 天`;
  }
  if (days === 0) {
    return "今天到期";
  }
  return `还剩 ${days} 天`;
}

function sortProjects(items: ProjectSummary[], key: ProjectSort): ProjectSummary[] {
  return [...items].sort((a, b) => {
    switch (key) {
      case "due":
        if (a.dueDate === null && b.dueDate !== null) return 1;
        if (a.dueDate !== null && b.dueDate === null) return -1;
        if (a.dueDate !== b.dueDate) return (a.dueDate ?? "").localeCompare(b.dueDate ?? "");
        break;
      case "progress":
        if (a.progress !== b.progress) return b.progress - a.progress;
        break;
      case "name":
        return a.name.localeCompare(b.name, "zh-CN");
      case "risk":
      default:
        if (riskRank[a.risk.level] !== riskRank[b.risk.level]) {
          return riskRank[a.risk.level] - riskRank[b.risk.level];
        }
        if (a.risk.daysLeft !== b.risk.daysLeft) {
          if (a.risk.daysLeft === null) return 1;
          if (b.risk.daysLeft === null) return -1;
          return a.risk.daysLeft - b.risk.daysLeft;
        }
        break;
    }
    return a.name.localeCompare(b.name, "zh-CN");
  });
}

export function ProjectsPage() {
  const { bootstrap } = useAuth();
  const queryClient = useQueryClient();
  const [searchParams, setSearchParams] = useSearchParams();
  const userId = bootstrap?.user?.id ?? 0;
  const filters = readFilters(searchParams, window.localStorage, userId);
  const searchInputRef = useRef<HTMLInputElement>(null);
  const searchTimer = useRef<number | null>(null);
  const [createOpen, setCreateOpen] = useState(false);
  const [editing, setEditing] = useState<ProjectDetail | null>(null);
  const [editLoading, setEditLoading] = useState<number | null>(null);
  const [editError, setEditError] = useState<string | null>(null);
  const [quickConfirm, setQuickConfirm] = useState<{
    id: number;
    status: ProjectStatus;
    count: number;
  } | null>(null);
  const [quickError, setQuickError] = useState<string | null>(null);
  const creating = createOpen || searchParams.get("new") === "1";
  const projects = useQuery<ProjectListResponse>({
    queryKey: ["projects"],
    queryFn: () => apiFetch<ProjectListResponse>("/api/projects"),
  });
  const groups = useQuery<GroupListResponse>({
    queryKey: ["groups"],
    queryFn: () => apiFetch<GroupListResponse>("/api/groups"),
  });
  const search = useQuery<ProjectSearchResponse>({
    queryKey: ["project-search", filters.q],
    queryFn: () =>
      apiFetch<ProjectSearchResponse>(`/api/projects/search?q=${encodeURIComponent(filters.q)}`),
    enabled: filters.q !== "",
  });
  const groupNames = new Map((groups.data?.items ?? []).map((group) => [group.id, group]));
  const items = projects.data?.items ?? [];
  const ctx: FilterContext = {
    today: projects.data?.today ?? "",
    weekEnd: projects.data?.weekEnd ?? "",
    userId,
  };
  const groupFiltered =
    filters.group === "" ? items : items.filter((item) => String(item.groupId) === filters.group);
  const quickCounts = countQuick(groupFiltered, ctx);
  const groupCounts = countGroups(items);
  const searchIds = filters.q === "" ? null : search.data ? new Set(search.data.ids) : null;
  const filtered = sortProjects(applyFilters(items, filters, searchIds, ctx), filters.sort);
  const kanbanSections = groupIntoKanban(filtered, groups.data?.items ?? []);
  const searching = filters.q !== "" && search.isFetching;

  useEffect(() => {
    if (searchInputRef.current && searchInputRef.current.value !== filters.q) {
      searchInputRef.current.value = filters.q;
    }
  }, [filters.q]);

  useEffect(
    () => () => {
      if (searchTimer.current !== null) {
        window.clearTimeout(searchTimer.current);
      }
    },
    [],
  );

  // Restore saved conditions only when the address has no condition params.
  useEffect(() => {
    if (!userId) {
      return;
    }
    if (filterKeys.some((key) => searchParams.has(key))) {
      return;
    }
    const restored = readFilters(searchParams, window.localStorage, userId);
    const differs =
      restored.view !== DEFAULT_FILTERS.view ||
      restored.group !== "" ||
      restored.quick !== "" ||
      restored.q !== "" ||
      restored.sort !== DEFAULT_FILTERS.sort;
    if (differs) {
      const next = writeFilters(searchParams, restored, window.localStorage, userId);
      setSearchParams(next, { replace: true });
    }
  }, [userId, searchParams, setSearchParams]);

  function applyFilter(patch: Partial<Filters>) {
    const nextFilters = { ...filters, ...patch };
    const next = writeFilters(searchParams, nextFilters, window.localStorage, userId);
    setSearchParams(next, { replace: true });
  }

  function clearFilters() {
    if (searchTimer.current !== null) {
      window.clearTimeout(searchTimer.current);
    }
    if (searchInputRef.current) {
      searchInputRef.current.value = "";
    }
    applyFilter({ group: "", quick: "", q: "" });
  }

  function onSearchChange(value: string) {
    if (searchTimer.current !== null) {
      window.clearTimeout(searchTimer.current);
    }
    const trimmed = value.trim();
    searchTimer.current = window.setTimeout(() => {
      applyFilter({ q: trimmed });
    }, 250);
  }

  function closeCreate() {
    setCreateOpen(false);
    if (searchParams.get("new") === "1") {
      const next = new URLSearchParams(searchParams);
      next.delete("new");
      setSearchParams(next, { replace: true });
    }
  }

  function openDetail(id: number) {
    const next = new URLSearchParams(searchParams);
    next.delete("new");
    next.set("project", String(id));
    setSearchParams(next);
  }

  async function startEdit(id: number) {
    setEditLoading(id);
    setEditError(null);
    try {
      const detail = await apiFetch<ProjectDetail>(`/api/projects/${id}`);
      setEditing(detail);
    } catch {
      setEditError("无法加载项目，请刷新后重试。");
    } finally {
      setEditLoading(null);
    }
  }

  async function refreshProjects() {
    await Promise.all([
      queryClient.invalidateQueries({ queryKey: ["projects"] }),
      queryClient.invalidateQueries({ queryKey: ["groups"] }),
      queryClient.invalidateQueries({ queryKey: ["overview"] }),
    ]);
  }

  async function quickStatus(id: number, status: ProjectStatus, confirm = false) {
    setQuickError(null);
    try {
      await apiFetch<ProjectSummary>(`/api/projects/${id}/quick`, {
        method: "POST",
        body: JSON.stringify({ field: "status", value: status, confirmOpenTasks: confirm }),
      });
      setQuickConfirm(null);
      await refreshProjects();
    } catch (caught) {
      if (caught instanceof ApiError && caught.code === "NEEDS_CONFIRM") {
        const details = (caught.details ?? {}) as { openTaskCount?: unknown };
        const count = Number(details.openTaskCount);
        setQuickConfirm({ id, status, count: Number.isFinite(count) ? count : 0 });
        return;
      }
      setQuickError(caught instanceof ApiError ? caught.message : "网络连接失败，请稍后重试。");
    }
  }

  return (
    <div className="projects-page">
      <div className="page-header">
        <div className="page-title-group">
          <h1 className="page-title">项目</h1>
          <span className="page-subtitle">
            共 <span className="mono">{filtered.length}</span> 个项目
            {hasActiveFilters(filters) ? " · 已筛选" : " · 默认按时间风险排序"}
          </span>
        </div>
        <div className="projects-header-actions">
          <div className="segmented project-view-toggle" role="group" aria-label="项目视图">
            <button
              type="button"
              className={`segmented-item${filters.view === "kanban" ? " is-active" : ""}`}
              aria-pressed={filters.view === "kanban"}
              onClick={() => applyFilter({ view: "kanban" })}
            >
              <LayoutGrid size={14} strokeWidth={1.75} aria-hidden="true" />
              分组看板
            </button>
            <button
              type="button"
              className={`segmented-item${filters.view === "list" ? " is-active" : ""}`}
              aria-pressed={filters.view === "list"}
              onClick={() => applyFilter({ view: "list" })}
            >
              <LayoutList size={14} strokeWidth={1.75} aria-hidden="true" />
              列表
            </button>
          </div>
          {filters.view === "list" ? (
            <label className="project-sort">
              <span className="auth-hint">排序</span>
              <select
                className="auth-input"
                value={filters.sort}
                onChange={(event) => applyFilter({ sort: event.target.value as ProjectSort })}
                aria-label="项目排序"
              >
                <option value="risk">风险</option>
                <option value="due">截止日期</option>
                <option value="progress">进度</option>
                <option value="name">名称</option>
              </select>
            </label>
          ) : null}
        </div>
      </div>

      <ProjectFilters
        groups={groups.data?.items ?? []}
        filters={filters}
        allCount={items.length}
        groupFilteredCount={groupFiltered.length}
        quickCounts={quickCounts}
        groupCounts={groupCounts}
        searchInputRef={searchInputRef}
        searching={searching}
        hasActive={hasActiveFilters(filters)}
        onGroupChange={(value) => applyFilter({ group: value })}
        onQuickChange={(value) => applyFilter({ quick: value })}
        onSearchChange={onSearchChange}
        onClear={clearFilters}
      />

      {projects.isError ? (
        <div className="auth-notice auth-notice--danger" role="alert">
          无法加载项目，请稍后重试。
        </div>
      ) : null}
      {search.isError && filters.q !== "" ? (
        <div className="auth-notice auth-notice--danger" role="alert">
          搜索失败，请稍后重试。
        </div>
      ) : null}
      {editError ? (
        <div className="auth-notice auth-notice--danger" role="alert">
          {editError}
        </div>
      ) : null}
      {quickError ? (
        <div className="auth-notice auth-notice--danger" role="alert">
          {quickError}
        </div>
      ) : null}

      {projects.isLoading ? (
        <div className="drawer-empty">正在加载项目…</div>
      ) : items.length === 0 ? (
        <div className="overview-empty">
          <span className="overview-empty-title">还没有项目</span>
          <p>创建第一个项目，按分组跟踪进度与截止日期风险。</p>
          <button type="button" className="auth-submit" onClick={() => setCreateOpen(true)}>
            新建项目
          </button>
        </div>
      ) : filtered.length === 0 && !searching ? (
        <div className="overview-empty">
          <SearchX className="overview-empty-icon" size={40} strokeWidth={1.5} aria-hidden="true" />
          <span className="overview-empty-title">没有符合条件的项目</span>
          <p>当前分组、快捷视图或关键字未匹配到结果，请尝试放宽条件。</p>
          <button
            type="button"
            className="auth-submit auth-submit--secondary"
            onClick={clearFilters}
          >
            清除筛选条件
          </button>
        </div>
      ) : searching ? (
        <div className="drawer-empty">正在搜索…</div>
      ) : filters.view === "kanban" ? (
        <ProjectsKanbanView sections={kanbanSections} onOpen={openDetail} />
      ) : (
        <div className="member-table-wrap">
          <table className="member-table project-table" aria-label="项目列表">
            <thead>
              <tr>
                <th>项目</th>
                <th className="col-group">分组</th>
                <th>状态</th>
                <th>负责人</th>
                <th className="col-progress">进度</th>
                <th>截止</th>
                <th className="col-days">剩余</th>
                <th>风险</th>
                <th className="col-num">未完成任务</th>
              </tr>
            </thead>
            <tbody>
              {projects.isLoading ? (
                <tr>
                  <td colSpan={9} className="member-empty">
                    正在加载项目…
                  </td>
                </tr>
              ) : null}
              {!projects.isLoading && items.length === 0 ? (
                <tr>
                  <td colSpan={9} className="member-empty">
                    还没有项目
                  </td>
                </tr>
              ) : null}
              {!projects.isLoading && searching ? (
                <tr>
                  <td colSpan={9} className="member-empty">
                    正在搜索…
                  </td>
                </tr>
              ) : null}
              {filtered.map((item) => {
                const group = groupNames.get(item.groupId);
                const dot = (((group?.sortOrder ?? 1) - 1) % 6) + 1;
                const canEdit =
                  Boolean(bootstrap?.user) &&
                  (bootstrap?.user?.role === "admin" || bootstrap?.user?.id === item.owner.id);
                return (
                  <tr key={item.id}>
                    <td>
                      <div className="project-name-cell">
                        <span className={`group-dot group-dot--${dot}`} aria-hidden="true" />
                        <button
                          type="button"
                          className="project-name-button"
                          title={item.name}
                          onClick={() => openDetail(item.id)}
                        >
                          {item.name}
                        </button>
                        {canEdit ? (
                          <button
                            type="button"
                            className="project-edit"
                            aria-label={`编辑项目 ${item.name}`}
                            disabled={editLoading === item.id}
                            onClick={() => void startEdit(item.id)}
                          >
                            <Pencil size={14} strokeWidth={1.75} aria-hidden="true" />
                          </button>
                        ) : null}
                      </div>
                    </td>
                    <td className="col-group">{group?.name ?? "—"}</td>
                    <td>
                      {canEdit ? (
                        <select
                          className="status-quick"
                          aria-label={`快速修改 ${item.name} 的状态`}
                          value={item.status}
                          onChange={(event) =>
                            void quickStatus(item.id, event.target.value as ProjectStatus)
                          }
                        >
                          {Object.entries(statusLabels).map(([value, label]) => (
                            <option key={value} value={value}>
                              {label}
                            </option>
                          ))}
                        </select>
                      ) : (
                        <span
                          className={`badge badge--${item.status === "active" ? "info" : item.status === "blocked" ? "danger" : "neutral"}`}
                        >
                          {statusLabels[item.status] ?? item.status}
                        </span>
                      )}
                    </td>
                    <td>
                      <span className="user-chip">
                        <span
                          className={`avatar avatar--${((item.owner.id - 1) % 6) + 1}`}
                          aria-hidden="true"
                        >
                          {Array.from(item.owner.displayName)[0] ?? "?"}
                        </span>
                        <span>{item.owner.displayName}</span>
                        {item.owner.disabled ? (
                          <span className="member-disabled-note">（已停用）</span>
                        ) : null}
                      </span>
                    </td>
                    <td className="col-progress">
                      <div className="project-progress">
                        <div className="progress-track">
                          <div
                            className={`progress-fill progress-fill--${riskTone(item.risk.level).replace("risk-badge--", "")}`}
                            style={{ width: `${item.progress}%` }}
                          />
                        </div>
                        <span className="mono">{item.progress}%</span>
                      </div>
                    </td>
                    <td className="mono">{formatDate(item.dueDate)}</td>
                    <td
                      className={`col-days ${
                        item.risk.daysLeft !== null && item.risk.daysLeft < 0
                          ? "project-days project-days--danger"
                          : "project-days"
                      }`}
                    >
                      {daysText(item)}
                    </td>
                    <td>
                      <span
                        className={`risk-badge ${riskTone(item.risk.level)}`}
                        title={item.risk.reason}
                      >
                        {riskIcon(item.risk.level)}
                        {riskLabels[item.risk.level]}
                      </span>
                    </td>
                    <td className="mono col-num">{item.openTaskCount}</td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      )}
      {creating ? <ProjectDialog onClose={closeCreate} onSaved={refreshProjects} /> : null}
      {editing ? (
        <ProjectDialog
          key={editing.id}
          project={editing}
          onClose={() => setEditing(null)}
          onSaved={refreshProjects}
        />
      ) : null}
      {quickConfirm ? (
        <div className="session-dialog-overlay">
          <section
            className="session-dialog confirm-dialog"
            role="dialog"
            aria-modal="true"
            aria-labelledby="quick-confirm-title"
          >
            <header className="session-dialog-header">
              <h2 id="quick-confirm-title" className="session-dialog-title">
                标记项目完成？
              </h2>
            </header>
            <div className="session-dialog-body">
              <p className="auth-copy">
                还有 {quickConfirm.count} 个未完成任务。确认后项目标记为已完成，进度设为 100%。
              </p>
            </div>
            <footer className="session-dialog-footer">
              <button
                type="button"
                className="auth-submit auth-submit--secondary"
                onClick={() => setQuickConfirm(null)}
              >
                取消
              </button>
              <button
                type="button"
                className="auth-submit"
                onClick={() => void quickStatus(quickConfirm.id, quickConfirm.status, true)}
              >
                仍要标记完成
              </button>
            </footer>
          </section>
        </div>
      ) : null}
    </div>
  );
}
