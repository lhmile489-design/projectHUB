import { useQuery, useQueryClient } from "@tanstack/react-query";
import {
  ArrowRight,
  Ban,
  Check,
  CheckCheck,
  ChevronDown,
  Circle,
  CircleAlert,
  Clock,
  Plus,
  TrendingDown,
  TriangleAlert,
} from "lucide-react";
import { useState } from "react";
import { Link, useSearchParams } from "react-router";

import { ApiError, apiFetch } from "@/api/client";
import { readMyTasksCollapsed, writeMyTasksCollapsed } from "@/app/overviewPreferences";
import type {
  GroupListResponse,
  OverviewResponse,
  ProjectSummary,
  RiskLevel,
  Task,
  TaskWithProject,
} from "@/api/types";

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

const priorityLabels: Record<Task["priority"], string> = {
  high: "高",
  medium: "中",
  low: "低",
};

const weekdays = ["周日", "周一", "周二", "周三", "周四", "周五", "周六"];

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

function weekdayOf(value: string): string {
  const date = new Date(`${value}T00:00:00`);
  return weekdays[date.getDay()] ?? "";
}

function shortDate(value: string): string {
  return value.slice(5);
}

function formatDate(value: string | null): string {
  if (!value) {
    return "未排期";
  }
  return `截止 ${shortDate(value)} ${weekdayOf(value)}`;
}

function dayDiff(from: string, to: string): number {
  return Math.round(
    (new Date(`${to}T00:00:00`).getTime() - new Date(`${from}T00:00:00`).getTime()) / 86_400_000,
  );
}

function dueText(dueDate: string | null, today: string): { text: string; tone: string } {
  if (!dueDate) {
    return { text: "未设置截止日期", tone: "muted" };
  }
  const days = dayDiff(today, dueDate);
  if (days < 0) {
    return { text: `已逾期 ${-days} 天`, tone: "danger" };
  }
  if (days === 0) {
    return { text: "今天到期", tone: "warn" };
  }
  return { text: `还剩 ${days} 天`, tone: "normal" };
}

function isoWeekNumber(value: string): number {
  const date = new Date(`${value}T00:00:00Z`);
  const day = date.getUTCDay() || 7;
  date.setUTCDate(date.getUTCDate() + 4 - day);
  const yearStart = new Date(Date.UTC(date.getUTCFullYear(), 0, 1));
  return Math.ceil(((date.getTime() - yearStart.getTime()) / 86_400_000 + 1) / 7);
}

function conclusionText(data: OverviewResponse): string {
  const conclusion = data.conclusion;
  switch (conclusion.kind) {
    case "overdue":
      return `${conclusion.total} 个项目里 ${conclusion.overdue} 个已逾期、${conclusion.danger} 个需要马上处理`;
    case "attention":
      return `${conclusion.total} 个项目整体在跑，${conclusion.attention} 个需要盯一下，本周到期 ${conclusion.dueThisWeek} 个`;
    case "normal":
      return `${conclusion.total} 个项目节奏正常，平均进度 ${conclusion.avgProgress ?? "—"}%`;
    default:
      return "";
  }
}

function conclusionBadge(data: OverviewResponse): { label: string; tone: string } {
  switch (data.conclusion.kind) {
    case "overdue":
      return { label: "已逾期", tone: "risk-badge--danger" };
    case "attention":
      return { label: "需关注", tone: "risk-badge--warn" };
    case "normal":
      return { label: "正常", tone: "risk-badge--ok" };
    default:
      return { label: "空", tone: "risk-badge--neutral" };
  }
}

function avatarClass(id: number): string {
  return `avatar avatar--${((id - 1) % 6) + 1}`;
}

function ProjectName({ project, onOpen }: { project: ProjectSummary; onOpen: () => void }) {
  return (
    <button type="button" className="overview-project-button" title={project.name} onClick={onOpen}>
      {project.name}
    </button>
  );
}

export function OverviewPage() {
  const queryClient = useQueryClient();
  const [searchParams, setSearchParams] = useSearchParams();
  const [busyID, setBusyID] = useState<number | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [myTasksCollapsed, setMyTasksCollapsed] = useState(() => {
    if (typeof window === "undefined") return false;
    try {
      return readMyTasksCollapsed(window.localStorage);
    } catch {
      return false;
    }
  });

  function toggleMyTasks() {
    setMyTasksCollapsed((current) => {
      const next = !current;
      try {
        writeMyTasksCollapsed(window.localStorage, next);
      } catch {
        // 浏览器禁用存储时保持当前会话状态即可。
      }
      return next;
    });
  }
  const overview = useQuery<OverviewResponse>({
    queryKey: ["overview"],
    queryFn: () => apiFetch<OverviewResponse>("/api/overview"),
  });
  const groups = useQuery<GroupListResponse>({
    queryKey: ["groups"],
    queryFn: () => apiFetch<GroupListResponse>("/api/groups"),
  });
  const groupNames = new Map((groups.data?.items ?? []).map((group) => [group.id, group.name]));

  function openProject(projectID: number, taskID?: number) {
    const next = new URLSearchParams(searchParams);
    next.set("project", String(projectID));
    if (taskID) {
      next.set("task", String(taskID));
    } else {
      next.delete("task");
    }
    setSearchParams(next);
  }

  async function completeTask(task: TaskWithProject) {
    if (busyID !== null) {
      return;
    }
    setError(null);
    setBusyID(task.id);
    try {
      await apiFetch<Task>(`/api/tasks/${task.id}/quick`, {
        method: "POST",
        body: JSON.stringify({ field: "status", value: "done" }),
      });
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: ["overview"] }),
        queryClient.invalidateQueries({ queryKey: ["projects"] }),
        queryClient.invalidateQueries({ queryKey: ["my-tasks"] }),
        queryClient.invalidateQueries({ queryKey: ["project", task.projectId] }),
      ]);
    } catch (caught) {
      setError(caught instanceof ApiError ? caught.message : "网络连接失败，请稍后重试。");
    } finally {
      setBusyID(null);
    }
  }

  const data = overview.data;
  const header = data ? (
    <div className="page-header">
      <div className="page-title-group">
        <h1 className="page-title">总览</h1>
        <span className="page-subtitle mono">
          服务端日期：{data.today} {weekdayOf(data.today)}（第 {isoWeekNumber(data.today)} 周：
          {shortDate(data.weekStart)} {weekdayOf(data.weekStart)} — {shortDate(data.weekEnd)}{" "}
          {weekdayOf(data.weekEnd)}）
        </span>
      </div>
      <div className="page-actions">
        <Link className="auth-submit auth-submit--secondary" to="/projects">
          进入项目视图
        </Link>
      </div>
    </div>
  ) : null;

  if (overview.isError) {
    return (
      <div className="overview-page">
        <div className="auth-notice auth-notice--danger" role="alert">
          无法加载总览，请稍后重试。
        </div>
      </div>
    );
  }
  if (!data) {
    return (
      <div className="overview-page">
        <div className="drawer-empty">正在加载总览…</div>
      </div>
    );
  }

  if (data.kpis.totalProjects === 0) {
    return (
      <div className="overview-page" data-ready="overview">
        {header}
        <div className="overview-empty">
          <FolderEmptyIcon />
          <span className="overview-empty-title">还没有任何项目</span>
          <p>创建团队的第一个项目，按分组跟踪进度与截止日期风险。</p>
          <Link className="auth-submit" to="/projects?new=1">
            <Plus size={16} strokeWidth={1.75} aria-hidden="true" />
            新建项目
          </Link>
        </div>
      </div>
    );
  }

  const badge = conclusionBadge(data);
  const attentionTotal = data.attention.total;

  return (
    <div className="overview-page" data-ready="overview">
      {header}

      <section className="summary-strip" aria-label="今日风险结论">
        <div className="summary-strip-main">
          <span className={`risk-badge ${badge.tone}`}>
            {data.conclusion.kind === "overdue" ? (
              <CircleAlert size={14} strokeWidth={1.75} aria-hidden="true" />
            ) : data.conclusion.kind === "attention" ? (
              <TrendingDown size={14} strokeWidth={1.75} aria-hidden="true" />
            ) : (
              <Check size={14} strokeWidth={1.75} aria-hidden="true" />
            )}
            {badge.label}
          </span>
          <span>{conclusionText(data)}</span>
        </div>
        {attentionTotal > 0 ? (
          <Link className="summary-strip-link" to="/projects?quick=attention">
            筛选需关注项目 ({attentionTotal})
            <ArrowRight size={14} strokeWidth={1.75} aria-hidden="true" />
          </Link>
        ) : null}
      </section>

      <section className="kpi-grid" aria-label="关键指标">
        <Link className="overview-kpi" to="/projects">
          <span className="overview-kpi-label">进行中项目</span>
          <span className="overview-kpi-value">{data.kpis.activeProjects}</span>
          <span className="overview-kpi-note">
            共 {data.kpis.totalProjects} 个项目 · {data.kpis.blockedProjects} 阻塞
          </span>
        </Link>
        <Link className="overview-kpi" to="/projects?quick=attention">
          <span className="overview-kpi-label">需关注项目</span>
          <span className="overview-kpi-value overview-kpi-value--danger">
            {data.kpis.attentionProjects}
          </span>
          <span className="overview-kpi-note">
            {data.kpis.dangerProjects} 个危险 · {data.kpis.watchProjects} 个关注
          </span>
        </Link>
        <Link className="overview-kpi" to="/projects?quick=dueThisWeek">
          <span className="overview-kpi-label">本周到期项目</span>
          <span className="overview-kpi-value overview-kpi-value--warn">
            {data.kpis.dueThisWeekProjects}
          </span>
          <span className="overview-kpi-note">{shortDate(data.weekEnd)} 周日前交付</span>
        </Link>
        <Link className="overview-kpi" to="/projects?view=list&sort=due">
          <span className="overview-kpi-label">逾期任务</span>
          <span className="overview-kpi-value overview-kpi-value--danger">
            {data.kpis.overdueTasks}
          </span>
          <span className="overview-kpi-note">分布在 {data.kpis.overdueTaskProjects} 个项目中</span>
        </Link>
        <Link className="overview-kpi" to="/my-tasks">
          <span className="overview-kpi-label">我的未完成任务</span>
          <span className="overview-kpi-value overview-kpi-value--accent">
            {data.kpis.myOpenTasks}
          </span>
          <span className="overview-kpi-note">
            {data.kpis.myOverdueTasks} 已逾期 · {data.kpis.myDueTodayTasks} 今天到期
          </span>
        </Link>
        <div className="overview-kpi overview-kpi--static">
          <span className="overview-kpi-label">平均进度</span>
          <span className="overview-kpi-value">{data.kpis.avgProgress ?? "—"}%</span>
          <span className="overview-kpi-note">未完成项目均值</span>
        </div>
      </section>

      {error ? (
        <div className="auth-notice auth-notice--danger" role="alert">
          <TriangleAlert size={16} strokeWidth={1.75} aria-hidden="true" />
          <span>{error}</span>
        </div>
      ) : null}

      <div className="overview-columns">
        <section className="overview-panel" aria-labelledby="overview-attention-title">
          <div className="overview-panel-header">
            <h2 id="overview-attention-title" className="overview-panel-title">
              需关注项目
              <span className="overview-count overview-count--danger">{attentionTotal}</span>
            </h2>
            <span className="overview-panel-hint">按风险优先级排序 · 点击打开右侧详情抽屉</span>
          </div>
          {data.attention.items.length === 0 ? (
            <div className="drawer-empty">暂无需要关注的项目</div>
          ) : (
            <div className="overview-attention-list">
              {data.attention.items.map((project) => (
                <div className="overview-attention-row" key={project.id}>
                  <div className="overview-row-main">
                    <div className="overview-row-title">
                      <ProjectName project={project} onOpen={() => openProject(project.id)} />
                      <span className={`risk-badge ${riskTone(project.risk.level)}`}>
                        {riskIcon(project.risk.level)}
                        {riskLabels[project.risk.level]}
                      </span>
                    </div>
                    <span
                      className={`overview-risk-reason ${
                        project.risk.level === "overdue" ||
                        project.risk.level === "blocked" ||
                        project.risk.level === "urgent"
                          ? "overview-risk-reason--danger"
                          : "overview-risk-reason--warn"
                      }`}
                    >
                      {project.risk.reason}
                    </span>
                  </div>
                  <div className="overview-row-progress">
                    <div className="overview-progress-row">
                      <div className="progress-track">
                        <div
                          className={`progress-fill progress-fill--${riskTone(project.risk.level).replace("risk-badge--", "")}`}
                          style={{ width: `${project.progress}%` }}
                        />
                      </div>
                      <span className="overview-progress-num mono">{project.progress}%</span>
                    </div>
                    <div className="overview-row-meta overview-row-meta--between">
                      <span>{groupNames.get(project.groupId) ?? "—"}</span>
                      <span className="mono">{formatDate(project.dueDate)}</span>
                    </div>
                  </div>
                  <span className="user-chip overview-owner">
                    <span className={avatarClass(project.owner.id)} aria-hidden="true">
                      {Array.from(project.owner.displayName)[0] ?? "?"}
                    </span>
                    <span>{project.owner.displayName}</span>
                  </span>
                </div>
              ))}
            </div>
          )}
          {attentionTotal > 10 ? (
            <Link className="overview-panel-link" to="/projects?quick=attention">
              查看全部需关注项目 ({attentionTotal})
            </Link>
          ) : null}
        </section>

        <div className="overview-side-stack">
          <section className="overview-panel" aria-labelledby="overview-due-title">
            <div className="overview-panel-header">
              <h2 id="overview-due-title" className="overview-panel-title">
                本周到期
                <span className="tag mono">
                  {shortDate(data.weekStart)} — {shortDate(data.weekEnd)}
                </span>
              </h2>
              <span className="overview-panel-hint mono">{data.dueThisWeek.length} 项</span>
            </div>
            {data.dueThisWeek.length === 0 ? (
              <div className="drawer-empty">本周没有到期的项目</div>
            ) : (
              <div className="overview-attention-list">
                {data.dueThisWeek.map((project) => (
                  <div
                    className="overview-attention-row overview-attention-row--compact"
                    key={project.id}
                  >
                    <div className="overview-row-main">
                      <div className="overview-row-title">
                        <ProjectName project={project} onOpen={() => openProject(project.id)} />
                        <span className={`risk-badge ${riskTone(project.risk.level)}`}>
                          {riskIcon(project.risk.level)}
                          {riskLabels[project.risk.level]}
                        </span>
                      </div>
                      <span className="overview-row-meta overview-row-meta--inline">
                        {groupNames.get(project.groupId) ?? "—"} · 进度{" "}
                        <span className="mono">{project.progress}%</span> · 未完成任务{" "}
                        <span className="mono">{project.openTaskCount}</span> ·{" "}
                        <span className="mono">{formatDate(project.dueDate)}</span>
                      </span>
                    </div>
                    <span className="user-chip overview-owner">
                      <span className={avatarClass(project.owner.id)} aria-hidden="true">
                        {Array.from(project.owner.displayName)[0] ?? "?"}
                      </span>
                      <span>{project.owner.displayName}</span>
                    </span>
                  </div>
                ))}
              </div>
            )}
          </section>

          <section className="overview-panel" aria-labelledby="overview-my-tasks-title">
            <div className="overview-panel-header">
              <h2 id="overview-my-tasks-title" className="overview-panel-title">
                我的待办任务
                <span className="overview-count">{data.kpis.myOpenTasks}</span>
              </h2>
              <div className="overview-panel-actions">
                <button
                  type="button"
                  className="overview-panel-toggle"
                  aria-expanded={!myTasksCollapsed}
                  aria-controls="overview-my-tasks-body"
                  aria-label={myTasksCollapsed ? "展开我的待办任务" : "折叠我的待办任务"}
                  onClick={toggleMyTasks}
                >
                  {myTasksCollapsed ? "展开" : "折叠"}
                  <ChevronDown size={14} strokeWidth={1.75} aria-hidden="true" />
                </button>
                <Link className="overview-panel-link" to="/my-tasks">
                  查看全部我的任务 ({data.kpis.myOpenTasks})
                </Link>
              </div>
            </div>
            {data.myTasks.length === 0 ? (
              <div className="drawer-empty">当前没有待办任务</div>
            ) : myTasksCollapsed ? null : (
              <div id="overview-my-tasks-body" className="task-list overview-task-list">
                {data.myTasks.map((task) => {
                  const due = dueText(task.dueDate, data.today);
                  return (
                    <div className="task-row overview-task-row" key={task.id}>
                      <div className="overview-task-main">
                        <input
                          type="checkbox"
                          className="task-checkbox"
                          aria-label={`完成任务：${task.title}`}
                          disabled={busyID === task.id}
                          onChange={() => void completeTask(task)}
                        />
                        <div className="overview-task-text">
                          <span className="overview-task-title" title={task.title}>
                            {task.title}
                          </span>
                          <button
                            type="button"
                            className="overview-task-project"
                            onClick={() => openProject(task.project.id, task.id)}
                          >
                            {task.project.name}
                          </button>
                        </div>
                      </div>
                      <div className="task-meta">
                        <span className={`priority-badge priority-badge--${task.priority}`}>
                          优先级·{priorityLabels[task.priority]}
                        </span>
                        <span className={`overview-due overview-due--${due.tone}`}>{due.text}</span>
                      </div>
                    </div>
                  );
                })}
              </div>
            )}
          </section>
        </div>
      </div>
    </div>
  );
}

function FolderEmptyIcon() {
  return (
    <svg
      className="overview-empty-icon"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.5"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      <path d="m6 14 1.5-2.9A2 2 0 0 1 9.24 10H20a2 2 0 0 1 1.94 2.5l-1.54 6a2 2 0 0 1-1.95 1.5H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h3.9a2 2 0 0 1 1.69.9l.81 1.2a2 2 0 0 0 1.67.9H18a2 2 0 0 1 2 2v2" />
    </svg>
  );
}
