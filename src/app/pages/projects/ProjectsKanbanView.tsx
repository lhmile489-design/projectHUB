import {
  Ban,
  Check,
  CheckCheck,
  Circle,
  CircleAlert,
  Clock,
  SquareCheckBig,
  TrendingDown,
} from "lucide-react";

import type { ProjectSummary, RiskLevel } from "@/api/types";
import type { KanbanSection } from "../../projectFilters";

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

const statusLabels: Record<string, string> = {
  active: "进行中",
  pending: "待启动",
  blocked: "阻塞",
  paused: "暂停",
  done: "已完成",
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

function statusBadge(status: string): string {
  switch (status) {
    case "active":
      return "badge--info";
    case "blocked":
      return "badge--danger";
    case "done":
      return "badge--ok";
    default:
      return "badge--neutral";
  }
}

function dueText(project: ProjectSummary): { text: string; tone: string } {
  if (project.status === "done") {
    return { text: "已交付", tone: "muted" };
  }
  if (project.dueDate === null || project.risk.daysLeft === null) {
    return { text: "未设置截止日期", tone: "muted" };
  }
  const date = new Date(`${project.dueDate}T00:00:00`);
  const label = `${String(date.getMonth() + 1).padStart(2, "0")}-${String(date.getDate()).padStart(2, "0")} ${weekdays[date.getDay()]}`;
  const days = project.risk.daysLeft;
  if (days < 0) {
    return { text: `${label} · 已逾期 ${-days} 天`, tone: "danger" };
  }
  if (days === 0) {
    return { text: `${label} · 今天到期`, tone: "warn" };
  }
  return { text: `${label} · 还剩 ${days} 天`, tone: "normal" };
}

function avatarClass(id: number): string {
  return `avatar avatar--${((id - 1) % 6) + 1}`;
}

export function ProjectsKanbanView({
  sections,
  onOpen,
}: {
  sections: KanbanSection[];
  onOpen: (projectID: number) => void;
}) {
  return (
    <div className="kanban-board">
      {sections.map((section) => {
        const dot = ((section.group.sortOrder - 1) % 6) + 1;
        return (
          <section
            className="kanban-section"
            aria-label={`分组：${section.group.name}`}
            key={section.group.id}
          >
            <div className="kanban-section-header">
              <div className="kanban-section-title">
                <span className={`group-dot group-dot--${dot}`} aria-hidden="true" />
                <h2>{section.group.name}</h2>
                <span className="tag mono">{section.items.length} 个项目</span>
              </div>
              <div className="kanban-section-meta">
                <span>
                  需关注{" "}
                  <strong className={section.attention > 0 ? "mono kanban-danger" : "mono"}>
                    {section.attention}
                  </strong>
                </span>
                <span>
                  未完成任务 <strong className="mono">{section.openTasks}</strong>
                </span>
                <span>
                  平均进度{" "}
                  <strong className="mono">
                    {section.avgProgress === null ? "—" : `${section.avgProgress}%`}
                  </strong>
                </span>
              </div>
            </div>
            <div className="kanban-grid">
              {section.items.map((project) => {
                const due = dueText(project);
                const tone = riskTone(project.risk.level).replace("risk-badge--", "");
                return (
                  <button
                    type="button"
                    className="project-card"
                    aria-label={project.name}
                    key={project.id}
                    onClick={() => onOpen(project.id)}
                  >
                    <span className="project-card-top">
                      <span className="project-card-title" title={project.name}>
                        {project.name}
                      </span>
                      <span className={`risk-badge ${riskTone(project.risk.level)}`}>
                        {riskIcon(project.risk.level)}
                        {riskLabels[project.risk.level]}
                      </span>
                    </span>
                    <span className="project-card-owner">
                      <span className="user-chip">
                        <span className={avatarClass(project.owner.id)} aria-hidden="true">
                          {Array.from(project.owner.displayName)[0] ?? "?"}
                        </span>
                        <span>{project.owner.displayName}</span>
                        {project.owner.disabled ? (
                          <span className="member-disabled-note">（已停用）</span>
                        ) : null}
                      </span>
                      <span className={`badge ${statusBadge(project.status)}`}>
                        {statusLabels[project.status] ?? project.status}
                      </span>
                    </span>
                    <span
                      className="project-card-progress"
                      aria-label={`进度 ${project.progress}%`}
                    >
                      <span className="progress-track">
                        <span
                          className={`progress-fill progress-fill--${tone}`}
                          style={{ width: `${project.progress}%` }}
                        />
                      </span>
                      <span className="progress-num mono">{project.progress}%</span>
                    </span>
                    <span className="project-card-footer">
                      <span className={`kanban-due kanban-due--${due.tone}`}>{due.text}</span>
                      <span className="kanban-open">
                        <SquareCheckBig size={13} strokeWidth={1.75} aria-hidden="true" />
                        未完成 {project.openTaskCount}
                      </span>
                    </span>
                  </button>
                );
              })}
            </div>
          </section>
        );
      })}
    </div>
  );
}
