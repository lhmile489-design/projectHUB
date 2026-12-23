import { useQuery, useQueryClient } from "@tanstack/react-query";
import {
  ArrowRightLeft,
  Ban,
  Check,
  CheckCheck,
  Circle,
  CircleAlert,
  Clock,
  ExternalLink,
  LoaderCircle,
  Pencil,
  Plus,
  Trash2,
  TrendingDown,
  TriangleAlert,
  UserPlus,
  X,
} from "lucide-react";
import { useEffect, useState } from "react";

import { ApiError, apiFetch } from "@/api/client";
import { ProgressBar } from "@/app/ProgressBar";
import { ProgressPanel } from "./project-detail/ProgressPanel";
import { ProjectStatusSelect } from "./project-detail/ProjectStatusSelect";
import { ProgressSlider } from "./project-detail/ProgressSlider";
import { ProjectLogsSection } from "./project-detail/ProjectLogsSection";
import { ProjectTasksSection } from "./project-detail/ProjectTasksSection";
import type {
  DirectoryResponse,
  GroupListResponse,
  ProjectDetail,
  ProjectMember,
  ProjectMembersResponse,
  RiskLevel,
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

const statusLabels: Record<string, string> = {
  active: "进行中",
  pending: "待启动",
  blocked: "阻塞",
  paused: "暂停",
  done: "已完成",
};

const roleHints: Record<string, string> = {
  admin: "你是管理员",
  owner: "你是项目负责人",
  member: "你是项目成员",
  viewer: "你不是项目成员，只能查看",
};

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

function riskBadge(project: ProjectDetail) {
  if (project.risk.level === "normal") {
    return null;
  }
  return (
    <span className={`risk-badge ${riskTone(project.risk.level)}`}>
      {riskIcon(project.risk.level)}
      {riskLabels[project.risk.level]}
    </span>
  );
}

function progressDetail(project: ProjectDetail): string {
  const time = project.risk.timeProgress;
  return time === null || project.status === "done" || project.risk.level === "slipping"
    ? project.risk.reason
    : `时间已过 ${time}% · ${project.risk.reason}`;
}

function daysText(detail: ProjectDetail): string {
  if (detail.status === "done") {
    return "已交付";
  }
  const days = detail.risk.daysLeft;
  if (days === null) {
    return "未排期";
  }
  if (days < 0) {
    return `已逾期 ${-days} 天`;
  }
  if (days === 0) {
    return "今天到期";
  }
  return `还剩 ${days} 天`;
}

function avatarClass(id: number): string {
  return `avatar avatar--${((id - 1) % 6) + 1}`;
}

export function ProjectDetailDrawer({
  projectId,
  focusTaskId,
  onClose,
  onChanged,
  onEdit,
  onTrashed,
}: {
  projectId: number;
  focusTaskId?: number;
  onClose: () => void;
  onChanged: () => Promise<unknown>;
  onEdit: (project: ProjectDetail) => void;
  onTrashed: () => void;
}) {
  const queryClient = useQueryClient();
  const detail = useQuery<ProjectDetail>({
    queryKey: ["project", projectId],
    queryFn: () => apiFetch<ProjectDetail>(`/api/projects/${projectId}`),
  });
  useEffect(() => {
    if (
      !detail.isError ||
      !(detail.error instanceof ApiError) ||
      detail.error.code !== "NOT_FOUND"
    ) {
      return;
    }
    const details = detail.error.details as { trashedBy?: unknown } | undefined;
    if (!details?.trashedBy) {
      return;
    }
    const timer = window.setTimeout(onTrashed, 2000);
    return () => window.clearTimeout(timer);
  }, [detail.isError, detail.error, onTrashed]);
  const groups = useQuery<GroupListResponse>({
    queryKey: ["groups"],
    queryFn: () => apiFetch<GroupListResponse>("/api/groups"),
  });
  const directory = useQuery<DirectoryResponse>({
    queryKey: ["directory"],
    queryFn: () => apiFetch<DirectoryResponse>("/api/directory"),
  });
  const [addOpen, setAddOpen] = useState(false);
  const [selected, setSelected] = useState<number[]>([]);
  const [transferOpen, setTransferOpen] = useState(false);
  const [transferID, setTransferID] = useState("");
  const [removeTarget, setRemoveTarget] = useState<ProjectMember | null>(null);
  const [trashOpen, setTrashOpen] = useState(false);
  const [busy, setBusy] = useState(false);
  const [actionError, setActionError] = useState<string | null>(null);

  useEffect(() => {
    function onKey(event: KeyboardEvent) {
      // 改期菜单等浮层已处理 Esc 时不关闭抽屉。
      if (event.key === "Escape" && !event.defaultPrevented) {
        onClose();
      }
    }
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [onClose]);

  async function reload() {
    await queryClient.invalidateQueries({ queryKey: ["project", projectId] });
    await queryClient.invalidateQueries({ queryKey: ["projects"] });
    await queryClient.invalidateQueries({ queryKey: ["groups"] });
    await queryClient.invalidateQueries({ queryKey: ["overview"] });
    await onChanged();
  }

  async function addMembers() {
    if (selected.length === 0 || busy) {
      return;
    }
    setBusy(true);
    setActionError(null);
    try {
      await apiFetch<ProjectMembersResponse>(`/api/projects/${projectId}/members`, {
        method: "POST",
        body: JSON.stringify({ userIds: selected }),
      });
      setAddOpen(false);
      setSelected([]);
      await reload();
    } catch (caught) {
      setActionError(caught instanceof ApiError ? caught.message : "网络连接失败，请稍后重试。");
    } finally {
      setBusy(false);
    }
  }

  async function removeMember() {
    if (!removeTarget || busy) {
      return;
    }
    setBusy(true);
    setActionError(null);
    try {
      await apiFetch<void>(`/api/projects/${projectId}/members/${removeTarget.user.id}`, {
        method: "DELETE",
      });
      setRemoveTarget(null);
      await reload();
    } catch (caught) {
      setActionError(caught instanceof ApiError ? caught.message : "网络连接失败，请稍后重试。");
    } finally {
      setBusy(false);
    }
  }

  async function transferOwner() {
    if (!transferID || busy) {
      return;
    }
    setBusy(true);
    setActionError(null);
    try {
      await apiFetch<ProjectDetail>(`/api/projects/${projectId}/owner`, {
        method: "POST",
        body: JSON.stringify({ userId: Number(transferID) }),
      });
      setTransferOpen(false);
      setTransferID("");
      await reload();
    } catch (caught) {
      setActionError(caught instanceof ApiError ? caught.message : "网络连接失败，请稍后重试。");
    } finally {
      setBusy(false);
    }
  }

  async function trashProject() {
    if (busy) {
      return;
    }
    setBusy(true);
    setActionError(null);
    try {
      await apiFetch<void>(`/api/projects/${projectId}/trash`, { method: "POST" });
      setTrashOpen(false);
      onTrashed();
    } catch (caught) {
      setActionError(caught instanceof ApiError ? caught.message : "网络连接失败，请稍后重试。");
    } finally {
      setBusy(false);
    }
  }

  const project = detail.data;
  const group = groups.data?.items.find((item) => item.id === project?.groupId);
  const dot = (((group?.sortOrder ?? 1) - 1) % 6) + 1;
  const availableMembers = (directory.data?.items ?? []).filter(
    (entry) => !entry.disabled && !project?.members.some((member) => member.user.id === entry.id),
  );
  const transferCandidates = (project?.members ?? []).filter(
    (member) => member.user.id !== project?.owner.id && !member.user.disabled,
  );

  return (
    <div className="drawer-scrim" role="presentation" onMouseDown={onClose}>
      <aside
        className="project-drawer"
        role="dialog"
        aria-modal="true"
        aria-labelledby="project-drawer-title"
        onMouseDown={(event) => event.stopPropagation()}
      >
        <header className="drawer-header">
          <div className="drawer-header-top">
            <div className="drawer-heading">
              <div className="drawer-eyebrow">
                <span className={`group-dot group-dot--${dot}`} aria-hidden="true" />
                <span>{group?.name ?? "—"}</span>
                <span className="drawer-role-hint">{project ? roleHints[project.role] : ""}</span>
              </div>
              <h2 id="project-drawer-title" className="drawer-title">
                {project?.name ?? "正在加载项目…"}
              </h2>
            </div>
            <div className="drawer-actions">
              {project?.permissions.editProject ? (
                <button
                  type="button"
                  className="auth-submit auth-submit--secondary drawer-action"
                  onClick={() => onEdit(project)}
                >
                  <Pencil size={14} strokeWidth={1.75} aria-hidden="true" />
                  编辑
                </button>
              ) : null}
              {project?.permissions.trashProject ? (
                <button
                  type="button"
                  className="drawer-icon-button drawer-icon-button--danger"
                  aria-label="移入回收站"
                  onClick={() => setTrashOpen(true)}
                >
                  <Trash2 size={16} strokeWidth={1.75} aria-hidden="true" />
                </button>
              ) : null}
              <button
                type="button"
                className="drawer-icon-button"
                aria-label="关闭项目详情"
                onClick={onClose}
              >
                <X size={18} strokeWidth={1.75} aria-hidden="true" />
              </button>
            </div>
          </div>
          {project ? (
            <p className="drawer-description">{project.description ?? "暂无项目说明"}</p>
          ) : null}
          {project && project.role === "viewer" ? (
            <p className="drawer-readonly-note">
              如需协作，请联系负责人 {project.owner.displayName} 添加你为成员。
            </p>
          ) : null}
        </header>

        {detail.isError ? (
          <div className="drawer-body">
            <div
              className={`auth-notice ${isTrashError(detail.error) ? "auth-notice--warn" : "auth-notice--danger"}`}
              role="alert"
            >
              {isTrashError(detail.error) && detail.error instanceof ApiError
                ? trashedMessage(detail.error)
                : "无法加载项目，请稍后重试。"}
            </div>
          </div>
        ) : null}
        {detail.isLoading || !project ? (
          <div className="drawer-body">
            <div className="auth-copy">正在加载项目…</div>
          </div>
        ) : null}
        {project ? (
          <div className="drawer-body drawer-body--split">
            <div className="drawer-main">
              {project.permissions.editProject ? (
                <ProgressSlider
                  key={project.id}
                  project={project}
                  tone={riskTone(project.risk.level).replace("risk-badge--", "")}
                  badge={riskBadge(project)}
                  detail={progressDetail(project)}
                  onSaved={reload}
                />
              ) : (
                <ProgressPanel
                  value={project.progress}
                  badge={riskBadge(project)}
                  detail={progressDetail(project)}
                  footer={<span>由负责人维护</span>}
                >
                  <ProgressBar
                    progress={project.progress}
                    timeProgress={project.risk.timeProgress}
                    tone={riskTone(project.risk.level).replace("risk-badge--", "")}
                    hideValue
                  />
                </ProgressPanel>
              )}

              <ProjectTasksSection project={project} focusTaskId={focusTaskId} onChanged={reload} />

              <ProjectLogsSection project={project} onChanged={reload} />
              {actionError ? (
                <div className="auth-notice auth-notice--danger" role="alert">
                  <TriangleAlert size={16} strokeWidth={1.75} aria-hidden="true" />
                  <span>{actionError}</span>
                </div>
              ) : null}
            </div>
            <aside className="drawer-side">
              <section className="drawer-section drawer-side-info" aria-label="关键信息">
                <div className="kv-grid">
                  <div className="kv-item">
                    <span className="kv-label">负责人</span>
                    <span className="kv-value">
                      <span className="user-chip">
                        <span className={avatarClass(project.owner.id)} aria-hidden="true">
                          {Array.from(project.owner.displayName)[0] ?? "?"}
                        </span>
                        <span>{project.owner.displayName}</span>
                        {project.owner.disabled ? (
                          <span className="member-disabled-note">（已停用）</span>
                        ) : null}
                      </span>
                    </span>
                  </div>
                  <div className="kv-item">
                    <span className="kv-label">状态</span>
                    <span className="kv-value kv-value--stack">
                      {project.permissions.editProject ? (
                        <ProjectStatusSelect
                          project={project}
                          labels={statusLabels}
                          onSaved={reload}
                        />
                      ) : (
                        (statusLabels[project.status] ?? project.status)
                      )}
                    </span>
                  </div>
                  <div className="kv-item">
                    <span className="kv-label">起止</span>
                    <span className="kv-value mono">
                      {project.startDate ?? "未定"} 至 <br className="kv-break" />
                      {project.dueDate ?? "未定"}
                    </span>
                  </div>
                  <div className="kv-item">
                    <span className="kv-label">剩余</span>
                    <span className="kv-value mono">{daysText(project)}</span>
                  </div>
                </div>
                {project.link || project.tags.length > 0 ? (
                  <div className="drawer-link-row">
                    {project.link ? (
                      <a
                        className="drawer-link mono"
                        href={project.link}
                        target="_blank"
                        rel="noreferrer"
                      >
                        {project.link}
                        <ExternalLink size={13} strokeWidth={1.75} aria-hidden="true" />
                      </a>
                    ) : null}
                    {project.tags.length > 0 ? (
                      <div className="drawer-tags">
                        {project.tags.map((tag) => (
                          <span className="tag" key={tag}>
                            {tag}
                          </span>
                        ))}
                      </div>
                    ) : null}
                  </div>
                ) : null}
              </section>
              <section className="drawer-section" aria-labelledby="drawer-members-title">
                <div className="drawer-section-header">
                  <h3 id="drawer-members-title" className="drawer-section-title">
                    项目成员（{project.members.length} 人）
                  </h3>
                  {project.permissions.manageMembers ? (
                    <div className="drawer-section-actions">
                      <button
                        type="button"
                        className="auth-submit auth-submit--secondary drawer-action"
                        onClick={() => {
                          setTransferOpen(true);
                          setActionError(null);
                        }}
                      >
                        <ArrowRightLeft size={14} strokeWidth={1.75} aria-hidden="true" />
                        移交负责人
                      </button>
                      <button
                        type="button"
                        className="auth-submit auth-submit--secondary drawer-action"
                        onClick={() => {
                          setAddOpen(true);
                          setSelected([]);
                          setActionError(null);
                        }}
                      >
                        <UserPlus size={14} strokeWidth={1.75} aria-hidden="true" />
                        添加成员
                      </button>
                    </div>
                  ) : null}
                </div>
                <div className="member-pill-row">
                  {project.members.map((member) => (
                    <span className="member-pill" key={member.user.id}>
                      <span className="user-chip">
                        <span className={avatarClass(member.user.id)} aria-hidden="true">
                          {Array.from(member.user.displayName)[0] ?? "?"}
                        </span>
                        <span>{member.user.displayName}</span>
                        {member.user.disabled ? (
                          <span className="member-disabled-note">（已停用）</span>
                        ) : null}
                      </span>
                      {member.isOwner ? <span className="tag">负责人</span> : null}
                      {!member.isOwner && project.permissions.manageMembers ? (
                        <button
                          type="button"
                          className="member-remove"
                          aria-label={`移除 ${member.user.displayName}`}
                          onClick={() => {
                            setRemoveTarget(member);
                            setActionError(null);
                          }}
                        >
                          <X size={13} strokeWidth={1.75} aria-hidden="true" />
                        </button>
                      ) : null}
                    </span>
                  ))}
                </div>
                {project.role === "member" ? (
                  <p className="drawer-muted text-12">
                    你可以编辑任务和追加进展；成员与项目信息由负责人维护。
                  </p>
                ) : null}
                {project.role === "viewer" ? (
                  <p className="drawer-muted text-12">你不是项目成员，只能查看。</p>
                ) : null}
              </section>
            </aside>
          </div>
        ) : null}

        {addOpen && project ? (
          <div className="session-dialog-overlay">
            <section
              className="session-dialog member-dialog"
              role="dialog"
              aria-modal="true"
              aria-labelledby="add-member-title"
            >
              <header className="session-dialog-header member-dialog-header">
                <h2 id="add-member-title" className="session-dialog-title">
                  添加项目成员
                </h2>
                <button
                  type="button"
                  className="member-dialog-close"
                  aria-label="关闭"
                  onClick={() => setAddOpen(false)}
                >
                  <X size={18} strokeWidth={1.75} aria-hidden="true" />
                </button>
              </header>
              <div className="session-dialog-body">
                {availableMembers.length === 0 ? (
                  <div className="auth-copy">没有可添加的启用成员</div>
                ) : (
                  <div className="member-picker-list">
                    {availableMembers.map((entry) => (
                      <label className="member-picker-row" key={entry.id}>
                        <input
                          type="checkbox"
                          checked={selected.includes(entry.id)}
                          onChange={(event) =>
                            setSelected((current) =>
                              event.target.checked
                                ? [...current, entry.id]
                                : current.filter((id) => id !== entry.id),
                            )
                          }
                        />
                        <span className="user-chip">
                          <span className={avatarClass(entry.id)} aria-hidden="true">
                            {Array.from(entry.displayName)[0] ?? "?"}
                          </span>
                          <span>{entry.displayName}</span>
                        </span>
                      </label>
                    ))}
                  </div>
                )}
              </div>
              <footer className="session-dialog-footer member-dialog-footer">
                <button
                  type="button"
                  className="auth-submit auth-submit--secondary"
                  onClick={() => setAddOpen(false)}
                >
                  取消
                </button>
                <button
                  type="button"
                  className="auth-submit"
                  disabled={busy || selected.length === 0}
                  onClick={() => void addMembers()}
                >
                  {busy ? (
                    <LoaderCircle
                      className="auth-spinner"
                      size={16}
                      strokeWidth={1.75}
                      aria-hidden="true"
                    />
                  ) : (
                    <Plus size={16} strokeWidth={1.75} aria-hidden="true" />
                  )}
                  添加 {selected.length > 0 ? `(${selected.length})` : ""}
                </button>
              </footer>
            </section>
          </div>
        ) : null}

        {transferOpen && project ? (
          <div className="session-dialog-overlay">
            <section
              className="session-dialog member-dialog"
              role="dialog"
              aria-modal="true"
              aria-labelledby="transfer-owner-title"
            >
              <header className="session-dialog-header member-dialog-header">
                <h2 id="transfer-owner-title" className="session-dialog-title">
                  移交负责人
                </h2>
                <button
                  type="button"
                  className="member-dialog-close"
                  aria-label="关闭"
                  onClick={() => setTransferOpen(false)}
                >
                  <X size={18} strokeWidth={1.75} aria-hidden="true" />
                </button>
              </header>
              <div className="session-dialog-body">
                <p className="auth-copy">选择一位项目成员接任负责人。原负责人会保留为项目成员。</p>
                {transferCandidates.length === 0 ? (
                  <div className="auth-copy">没有其他可用的项目成员</div>
                ) : (
                  <select
                    className="auth-input"
                    aria-label="选择新负责人"
                    value={transferID}
                    onChange={(event) => setTransferID(event.target.value)}
                  >
                    <option value="">请选择成员</option>
                    {transferCandidates.map((member) => (
                      <option key={member.user.id} value={member.user.id}>
                        {member.user.displayName}
                      </option>
                    ))}
                  </select>
                )}
              </div>
              <footer className="session-dialog-footer member-dialog-footer">
                <button
                  type="button"
                  className="auth-submit auth-submit--secondary"
                  onClick={() => setTransferOpen(false)}
                >
                  取消
                </button>
                <button
                  type="button"
                  className="auth-submit"
                  disabled={busy || !transferID}
                  onClick={() => void transferOwner()}
                >
                  {busy ? (
                    <LoaderCircle
                      className="auth-spinner"
                      size={16}
                      strokeWidth={1.75}
                      aria-hidden="true"
                    />
                  ) : (
                    <ArrowRightLeft size={16} strokeWidth={1.75} aria-hidden="true" />
                  )}
                  确认移交
                </button>
              </footer>
            </section>
          </div>
        ) : null}

        {removeTarget && project ? (
          <div className="session-dialog-overlay">
            <section
              className="session-dialog confirm-dialog"
              role="dialog"
              aria-modal="true"
              aria-labelledby="remove-member-title"
            >
              <header className="session-dialog-header">
                <h2 id="remove-member-title" className="session-dialog-title">
                  移除项目成员？
                </h2>
              </header>
              <div className="session-dialog-body">
                <p className="auth-copy">
                  {removeTarget.user.displayName} 在本项目中仍有{" "}
                  {
                    project.tasks.filter(
                      (task) =>
                        task.status !== "done" && task.assignee?.id === removeTarget.user.id,
                    ).length
                  }{" "}
                  个未完成任务。移除后将变为只读，这些任务仍指派给 {removeTarget.user.displayName}{" "}
                  并标“已不在项目中”，可稍后改派。
                </p>
              </div>
              <footer className="session-dialog-footer">
                <button
                  type="button"
                  className="auth-submit auth-submit--secondary"
                  onClick={() => setRemoveTarget(null)}
                >
                  取消
                </button>
                <button
                  type="button"
                  className="auth-submit auth-submit--danger"
                  disabled={busy}
                  onClick={() => void removeMember()}
                >
                  移除成员
                </button>
              </footer>
            </section>
          </div>
        ) : null}

        {trashOpen && project ? (
          <div className="session-dialog-overlay">
            <section
              className="session-dialog confirm-dialog"
              role="dialog"
              aria-modal="true"
              aria-labelledby="trash-project-title"
            >
              <header className="session-dialog-header">
                <h2 id="trash-project-title" className="session-dialog-title">
                  移入回收站？
                </h2>
              </header>
              <div className="session-dialog-body">
                <p className="auth-copy">
                  “{project.name}”及其任务、进展会从列表和统计中消失，可在回收站恢复。
                </p>
              </div>
              <footer className="session-dialog-footer">
                <button
                  type="button"
                  className="auth-submit auth-submit--secondary"
                  onClick={() => setTrashOpen(false)}
                >
                  取消
                </button>
                <button
                  type="button"
                  className="auth-submit auth-submit--danger"
                  disabled={busy}
                  onClick={() => void trashProject()}
                >
                  移入回收站
                </button>
              </footer>
            </section>
          </div>
        ) : null}
      </aside>
    </div>
  );
}

function isTrashError(error: unknown): boolean {
  if (!(error instanceof ApiError) || error.code !== "NOT_FOUND") {
    return false;
  }
  const details = error.details as { trashedBy?: unknown } | undefined;
  return Boolean(details?.trashedBy);
}

function trashedMessage(error: ApiError): string {
  const details = error.details as { trashedBy?: { displayName?: string } } | undefined;
  const name = details?.trashedBy?.displayName;
  return name ? `该项目已被 ${name} 移入回收站` : "该项目已被移入回收站";
}
