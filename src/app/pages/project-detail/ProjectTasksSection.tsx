import { useQueryClient } from "@tanstack/react-query";
import { CircleAlert, Plus, TriangleAlert } from "lucide-react";
import { useEffect, useRef, useState } from "react";

import { ApiError, apiFetch } from "@/api/client";
import type { ProjectDetail, Task } from "@/api/types";
import { TaskDialog } from "../TaskDialog";

const priorityLabels: Record<Task["priority"], string> = {
  high: "高",
  medium: "中",
  low: "低",
};

const statusLabels: Record<Task["status"], string> = {
  todo: "待办",
  doing: "进行中",
  done: "已完成",
};

function formatDue(value: string | null): { text: string; tone: string } {
  if (!value) {
    return { text: "未设置截止日期", tone: "task-due--muted" };
  }
  const today = new Date();
  const local = `${today.getFullYear()}-${String(today.getMonth() + 1).padStart(2, "0")}-${String(today.getDate()).padStart(2, "0")}`;
  const label = value.slice(5);
  if (value < local) {
    return { text: `${label} · 已逾期`, tone: "task-due--danger" };
  }
  if (value === local) {
    return { text: `${label} · 今天`, tone: "task-due--warn" };
  }
  return { text: label, tone: "" };
}

function avatarClass(id: number): string {
  return `avatar avatar--${((id - 1) % 6) + 1}`;
}

export function ProjectTasksSection({
  project,
  focusTaskId,
  onChanged,
}: {
  project: ProjectDetail;
  focusTaskId?: number;
  onChanged: () => Promise<unknown>;
}) {
  const queryClient = useQueryClient();
  const [dialogTask, setDialogTask] = useState<Task | null | "new">(null);
  const [error, setError] = useState<string | null>(null);
  const [busyID, setBusyID] = useState<number | null>(null);
  const listRef = useRef<HTMLDivElement>(null);
  const focusedRef = useRef<number | null>(null);
  const canWrite = project.permissions.writeTasks;
  const open = project.tasks.filter((task) => task.status !== "done");
  const done = project.tasks.filter((task) => task.status === "done");

  useEffect(() => {
    if (!focusTaskId || focusedRef.current === focusTaskId) {
      return;
    }
    const row = listRef.current?.querySelector<HTMLElement>(`[data-task-id="${focusTaskId}"]`);
    if (!row) {
      return;
    }
    focusedRef.current = focusTaskId;
    const reduced = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
    row.scrollIntoView({ block: "center", behavior: reduced ? "auto" : "smooth" });
    row.classList.add("task-row--focus");
    const timer = window.setTimeout(() => row.classList.remove("task-row--focus"), 1200);
    return () => {
      window.clearTimeout(timer);
      row.classList.remove("task-row--focus");
    };
  }, [focusTaskId, project.tasks]);

  async function refresh() {
    await queryClient.invalidateQueries({ queryKey: ["project", project.id] });
    await queryClient.invalidateQueries({ queryKey: ["projects"] });
    await queryClient.invalidateQueries({ queryKey: ["my-tasks"] });
    await onChanged();
  }

  async function quick(task: Task, field: string, value: unknown) {
    setError(null);
    setBusyID(task.id);
    try {
      await apiFetch<Task>(`/api/tasks/${task.id}/quick`, {
        method: "POST",
        body: JSON.stringify({ field, value }),
      });
      await refresh();
    } catch (caught) {
      setError(caught instanceof ApiError ? caught.message : "网络连接失败，请稍后重试。");
    } finally {
      setBusyID(null);
    }
  }

  return (
    <section className="drawer-section" aria-labelledby="drawer-tasks-title">
      <div className="drawer-section-header">
        <h3 id="drawer-tasks-title" className="drawer-section-title">
          任务（未完成 <span className="mono">{open.length}</span> · 已完成{" "}
          <span className="mono">{done.length}</span>）
        </h3>
        {canWrite ? (
          <button
            type="button"
            className="auth-submit drawer-action"
            onClick={() => setDialogTask("new")}
          >
            <Plus size={14} strokeWidth={1.75} aria-hidden="true" />
            新建任务
          </button>
        ) : (
          <span className="drawer-muted text-12">只读模式</span>
        )}
      </div>
      {error ? (
        <div className="auth-notice auth-notice--danger" role="alert">
          <TriangleAlert size={15} strokeWidth={1.75} aria-hidden="true" />
          <span>{error}</span>
        </div>
      ) : null}
      {project.tasks.length === 0 ? (
        <div className="drawer-empty">暂无任务</div>
      ) : (
        <div className="task-list" ref={listRef}>
          {project.tasks.map((task) => {
            const due = formatDue(task.dueDate);
            return (
              <div
                className={`task-row${task.status === "done" ? " task-row--done" : ""}`}
                key={task.id}
                data-task-id={task.id}
              >
                <div className="task-main">
                  <input
                    type="checkbox"
                    className="task-checkbox"
                    aria-label={`${task.status === "done" ? "取消完成" : "完成"}任务：${task.title}`}
                    checked={task.status === "done"}
                    disabled={!canWrite || busyID === task.id}
                    onChange={() =>
                      void quick(task, "status", task.status === "done" ? "todo" : "done")
                    }
                  />
                  {canWrite ? (
                    <button
                      type="button"
                      className="task-title-button"
                      onClick={() => setDialogTask(task)}
                    >
                      {task.title}
                    </button>
                  ) : (
                    <span className="task-title-text">{task.title}</span>
                  )}
                </div>
                <div className="task-meta">
                  {canWrite ? (
                    <select
                      className="task-inline-select task-assignee-select"
                      aria-label={`任务负责人：${task.title}`}
                      value={task.assignee?.id ?? ""}
                      disabled={busyID === task.id}
                      onChange={(event) =>
                        void quick(
                          task,
                          "assigneeId",
                          event.target.value ? Number(event.target.value) : null,
                        )
                      }
                    >
                      <option value="">未指派</option>
                      {task.assignee && (!task.assigneeInProject || task.assignee.disabled) ? (
                        <option value={task.assignee.id}>
                          {task.assignee.displayName}
                          {task.assignee.disabled ? "（已停用）" : "（已不在项目中）"}
                        </option>
                      ) : null}
                      {project.members
                        .filter((member) => !member.user.disabled)
                        .map((member) => (
                          <option key={member.user.id} value={member.user.id}>
                            {member.user.displayName}
                          </option>
                        ))}
                    </select>
                  ) : task.assignee ? (
                    <span className="user-chip">
                      <span className={avatarClass(task.assignee.id)} aria-hidden="true">
                        {Array.from(task.assignee.displayName)[0] ?? "?"}
                      </span>
                      <span>{task.assignee.displayName}</span>
                      {task.assignee.disabled ? (
                        <span className="member-disabled-note">（已停用）</span>
                      ) : null}
                    </span>
                  ) : (
                    <span className="drawer-muted text-12">未指派</span>
                  )}
                  {canWrite ? (
                    <input
                      type="date"
                      className="task-due-input"
                      aria-label={`截止日期：${task.title}`}
                      value={task.dueDate ?? ""}
                      disabled={busyID === task.id}
                      onChange={(event) => void quick(task, "dueDate", event.target.value || null)}
                    />
                  ) : (
                    <span className={`task-due ${due.tone}`}>{due.text}</span>
                  )}
                  <span className={`priority-badge priority-badge--${task.priority}`}>
                    优先级·{priorityLabels[task.priority]}
                  </span>
                  {canWrite ? (
                    <select
                      className="task-inline-select"
                      aria-label={`任务状态：${task.title}`}
                      value={task.status}
                      disabled={busyID === task.id}
                      onChange={(event) => void quick(task, "status", event.target.value)}
                    >
                      {Object.entries(statusLabels).map(([value, label]) => (
                        <option key={value} value={value}>
                          {label}
                        </option>
                      ))}
                    </select>
                  ) : (
                    <span className={`badge badge--${task.status === "done" ? "ok" : "neutral"}`}>
                      {statusLabels[task.status]}
                    </span>
                  )}
                  {task.assignee && !task.assigneeInProject ? (
                    <span className="task-not-in-project">
                      <CircleAlert size={12} strokeWidth={1.75} aria-hidden="true" />
                      已不在项目中
                    </span>
                  ) : null}
                </div>
              </div>
            );
          })}
        </div>
      )}
      {dialogTask ? (
        <TaskDialog
          projectId={project.id}
          task={dialogTask === "new" ? undefined : dialogTask}
          members={project.members}
          onClose={() => setDialogTask(null)}
          onSaved={refresh}
        />
      ) : null}
    </section>
  );
}
