import { useQuery } from "@tanstack/react-query";
import { Plus, TriangleAlert } from "lucide-react";
import { useState, type ReactNode } from "react";
import { Link, useSearchParams } from "react-router";

import { apiFetch } from "@/api/client";
import type {
  GroupListResponse,
  OverviewResponse,
  ProjectListResponse,
  ProjectSummary,
  RiskLevel,
} from "@/api/types";
import { ProgressBar } from "@/app/ProgressBar";
import { compareRisk, isDueThisWeek, needsAttention } from "@/app/projectFilters";
import { GroupingToggle } from "@/app/tasks/GroupingToggle";
import { bucketTasks, groupTasksByProject, weekdayOf } from "@/app/tasks/taskSchedule";
import { TodoList } from "@/app/tasks/TodoList";
import { UndoNotice } from "@/app/tasks/UndoNotice";
import { useTaskPreferences } from "@/app/tasks/useTaskPreferences";
import { useTaskQuick } from "@/app/tasks/useTaskQuick";
import { useAuth } from "@/auth/auth-context";

const PROGRESS_LIMIT = 10;

type ProgressScope = "all" | "attention" | "week";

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

function riskTone(level: RiskLevel): string {
  if (level === "overdue" || level === "blocked" || level === "urgent") {
    return "danger";
  }
  if (level === "slipping" || level === "soon") {
    return "warn";
  }
  if (level === "normal") {
    return "ok";
  }
  return "neutral";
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

function daysText(project: ProjectSummary): string {
  const days = project.risk.daysLeft;
  if (days === null) {
    return "未排期";
  }
  if (days < 0) {
    return `逾期 ${-days} 天`;
  }
  return days === 0 ? "今天到期" : `还剩 ${days} 天`;
}

function Kpi({
  to,
  value,
  label,
  danger = false,
}: {
  to?: string;
  value: ReactNode;
  label: string;
  danger?: boolean;
}) {
  const zero = value === 0;
  const content = (
    <>
      <span
        className={`overview-kpi-value${zero ? " overview-kpi-value--zero" : danger ? " overview-kpi-value--danger" : ""}`}
      >
        {value}
      </span>{" "}
      <span className="overview-kpi-label">{label}</span>
    </>
  );
  return to ? (
    <Link className="overview-kpi" to={to}>
      {content}
    </Link>
  ) : (
    <div className="overview-kpi">{content}</div>
  );
}

export function OverviewPage() {
  const { bootstrap } = useAuth();
  const [searchParams, setSearchParams] = useSearchParams();
  const [scope, setScope] = useState<ProgressScope>("all");
  const preferences = useTaskPreferences();
  const quick = useTaskQuick();
  const overview = useQuery<OverviewResponse>({
    queryKey: ["overview"],
    queryFn: () => apiFetch<OverviewResponse>("/api/overview"),
  });
  const projects = useQuery<ProjectListResponse>({
    queryKey: ["projects"],
    queryFn: () => apiFetch<ProjectListResponse>("/api/projects"),
  });
  const groups = useQuery<GroupListResponse>({
    queryKey: ["groups"],
    queryFn: () => apiFetch<GroupListResponse>("/api/groups"),
  });
  const groupOrders = new Map(
    (groups.data?.items ?? []).map((group) => [group.id, group.sortOrder]),
  );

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

  const data = overview.data;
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

  const dateText = `${Number(data.today.slice(5, 7))} 月 ${Number(data.today.slice(8))} 日 ${weekdayOf(data.today)} · 第 ${isoWeekNumber(data.today)} 周`;

  if (data.kpis.totalProjects === 0) {
    return (
      <div className="overview-page" data-ready="overview">
        <div className="page-title-group">
          <h1 className="page-title">总览</h1>
          <span className="page-subtitle">{dateText}</span>
        </div>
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

  const urgent = data.kpis.myOverdueTasks + data.kpis.myDueTodayTasks;
  const taskGroups =
    preferences.grouping === "project"
      ? groupTasksByProject(data.myTasks)
      : bucketTasks(data.myTasks, data.today, data.weekEnd);
  const active = (projects.data?.items ?? [])
    .filter((project) => project.status !== "done")
    .sort(compareRisk);
  const scopes: { key: ProgressScope; label: string; items: ProjectSummary[]; to: string }[] = [
    { key: "all", label: "全部", items: active, to: "/projects" },
    {
      key: "attention",
      label: `需关注 ${data.kpis.attentionProjects}`,
      items: active.filter(needsAttention),
      to: "/projects?quick=attention",
    },
    {
      key: "week",
      label: `本周 ${data.kpis.dueThisWeekProjects}`,
      items: active.filter((project) => isDueThisWeek(project, data.today, data.weekEnd)),
      to: "/projects?quick=dueThisWeek",
    },
  ];
  const current = scopes.find((item) => item.key === scope) ?? scopes[0]!;

  return (
    <div className="overview-page" data-ready="overview">
      <div className="overview-heading">
        <h1 className="page-title">
          {urgent > 0 ? `今天有 ${urgent} 个任务要处理` : "今天没有到期的任务"}
        </h1>
        <p className="overview-conclusion">
          {dateText} · {conclusionText(data)}
        </p>
      </div>

      <section className="kpi-strip" aria-label="关键指标">
        <Kpi to="/projects" value={data.kpis.activeProjects} label="进行中项目" />
        <Kpi
          to="/projects?quick=attention"
          value={data.kpis.attentionProjects}
          label="需关注"
          danger
        />
        <Kpi
          to="/projects?quick=dueThisWeek"
          value={data.kpis.dueThisWeekProjects}
          label="本周到期"
        />
        <Kpi
          to="/projects?view=list&sort=due"
          value={data.kpis.overdueTasks}
          label="逾期任务"
          danger
        />
        <Kpi
          value={data.kpis.avgProgress === null ? "—" : `${data.kpis.avgProgress}%`}
          label="平均进度"
        />
      </section>

      {quick.error ? (
        <div className="auth-notice auth-notice--danger" role="alert">
          <TriangleAlert size={16} strokeWidth={1.75} aria-hidden="true" />
          <span>{quick.error}</span>
        </div>
      ) : null}

      <div className="overview-columns">
        <section className="overview-panel" aria-labelledby="overview-my-tasks-title">
          <div className="overview-panel-header">
            <h2 id="overview-my-tasks-title" className="overview-panel-title">
              我的待办 <span className="todo-count mono">{data.kpis.myOpenTasks}</span>
            </h2>
            <GroupingToggle value={preferences.grouping} onChange={preferences.setGrouping} />
          </div>
          {data.myTasks.length === 0 ? (
            <p className="overview-panel-empty">当前没有待办任务</p>
          ) : (
            <TodoList
              groups={taskGroups}
              collapsed={preferences.collapsed}
              today={data.today}
              weekEnd={data.weekEnd}
              busy={quick.busy}
              canWrite={(task) => task.assigneeInProject || bootstrap?.user?.role === "admin"}
              groupDot={(task) => (((groupOrders.get(task.project.groupId) ?? 1) - 1) % 6) + 1}
              onToggleGroup={preferences.toggleGroup}
              onComplete={(task) => void quick.setStatus(task, "done")}
              onDueChange={(task, dueDate) => void quick.setDueDate(task, dueDate)}
              onOpen={(task) => openProject(task.project.id, task.id)}
            />
          )}
        </section>

        <section className="overview-panel" aria-labelledby="overview-progress-title">
          <div className="overview-panel-header">
            <h2 id="overview-progress-title" className="overview-panel-title">
              项目进度
            </h2>
            <div className="segmented" role="group" aria-label="项目范围">
              {scopes.map((item) => (
                <button
                  type="button"
                  key={item.key}
                  className={`segmented-item${scope === item.key ? " is-active" : ""}`}
                  aria-pressed={scope === item.key}
                  onClick={() => setScope(item.key)}
                >
                  {item.label}
                </button>
              ))}
            </div>
          </div>
          {projects.isError ? (
            <p className="overview-panel-empty">无法加载项目，请稍后重试。</p>
          ) : projects.isLoading ? (
            <p className="overview-panel-empty">正在加载项目…</p>
          ) : current.items.length === 0 ? (
            <p className="overview-panel-empty">这里没有项目</p>
          ) : (
            current.items.slice(0, PROGRESS_LIMIT).map((project) => {
              const tone = riskTone(project.risk.level);
              return (
                <button
                  type="button"
                  className="progress-item"
                  key={project.id}
                  onClick={() => openProject(project.id)}
                >
                  <span className="progress-item-head">
                    <span className="progress-item-name" title={project.name}>
                      {project.name}
                    </span>{" "}
                    <span className="progress-item-days mono">{daysText(project)}</span>
                  </span>
                  <ProgressBar
                    progress={project.progress}
                    timeProgress={project.risk.timeProgress}
                    tone={tone}
                  />
                  {needsAttention(project) ? (
                    <span className={`progress-item-reason progress-item-reason--${tone}`}>
                      {riskLabels[project.risk.level]} · {project.risk.reason}
                    </span>
                  ) : null}
                </button>
              );
            })
          )}
          {current.items.length > PROGRESS_LIMIT ? (
            <Link className="overview-panel-link" to={current.to}>
              查看全部 {current.items.length} 个项目
            </Link>
          ) : null}
        </section>
      </div>
      <UndoNotice notice={quick.notice} onHold={quick.setHeld} />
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
