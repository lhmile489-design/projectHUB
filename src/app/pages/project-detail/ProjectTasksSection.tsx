import { useQuery } from "@tanstack/react-query";
import { CircleAlert, Plus, TriangleAlert } from "lucide-react";
import { useEffect, useRef, useState } from "react";

import { apiFetch } from "@/api/client";
import type { ProjectDetail, ProjectListResponse, Task } from "@/api/types";
import { TaskStatusSelect } from "@/app/tasks/TaskStatusSelect";
import { TodoGroup } from "@/app/tasks/TodoList";
import { TodoRow } from "@/app/tasks/TodoRow";
import { UndoNotice } from "@/app/tasks/UndoNotice";
import { useTaskQuick } from "@/app/tasks/useTaskQuick";
import { useAuth } from "@/auth/auth-context";
import { TaskDialog } from "../TaskDialog";
import { QuickAddTask } from "./QuickAddTask";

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
  const { bootstrap } = useAuth();
  // 列表响应带服务端日期并随实时事件刷新，跨天后比登录时的日期可靠。
  const projects = useQuery<ProjectListResponse>({
    queryKey: ["projects"],
    queryFn: () => apiFetch<ProjectListResponse>("/api/projects"),
  });
  const today = projects.data?.today ?? bootstrap?.today ?? "";
  const weekEnd = projects.data?.weekEnd ?? bootstrap?.weekEnd ?? "";
  const quick = useTaskQuick();
  const [dialogTask, setDialogTask] = useState<Task | null | "new">(null);
  const [addError, setAddError] = useState<string | null>(null);
  const [doneOpen, setDoneOpen] = useState<boolean | null>(null);
  const listRef = useRef<HTMLDivElement>(null);
  const focusedRef = useRef<number | null>(null);
  const canWrite = project.permissions.writeTasks;
  const open = project.tasks.filter((task) => task.status !== "done");
  const done = project.tasks.filter((task) => task.status === "done");
  const doneExpanded = doneOpen ?? done.some((task) => task.id === focusTaskId);
  const error = quick.error ?? addError;
  // 任务被删除后撤销已无意义。
  const notice = project.tasks.some((task) => task.id === quick.notice?.taskID)
    ? quick.notice
    : null;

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

  function renderTask(task: Task) {
    const assignee = task.assignee;
    return (
      <TodoRow
        key={task.id}
        task={task}
        today={today}
        weekEnd={weekEnd}
        busy={quick.busy}
        canWrite={canWrite}
        onTitle={canWrite ? () => setDialogTask(task) : undefined}
        onToggle={() => void quick.setStatus(task, task.status === "done" ? "todo" : "done")}
        onDueChange={(dueDate) => void quick.setDueDate(task, dueDate)}
        sub={
          <>
            {assignee ? (
              <span className={`${avatarClass(assignee.id)} avatar--xs`} aria-hidden="true">
                {Array.from(assignee.displayName)[0] ?? "?"}
              </span>
            ) : null}
            {canWrite ? (
              <select
                className="todo-assignee"
                aria-label={`任务负责人：${task.title}`}
                value={assignee?.id ?? ""}
                disabled={quick.busy !== null}
                onChange={(event) =>
                  void quick.setAssignee(
                    task,
                    event.target.value ? Number(event.target.value) : null,
                  )
                }
              >
                <option value="">未指派</option>
                {assignee && (!task.assigneeInProject || assignee.disabled) ? (
                  <option value={assignee.id}>
                    {assignee.displayName}
                    {assignee.disabled ? "（已停用）" : "（已不在项目中）"}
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
            ) : (
              <span>
                {assignee ? assignee.displayName : "未指派"}
                {assignee?.disabled ? "（已停用）" : ""}
              </span>
            )}
            {assignee && !task.assigneeInProject ? (
              <span className="task-not-in-project">
                <CircleAlert size={12} strokeWidth={1.75} aria-hidden="true" />
                已不在项目中
              </span>
            ) : null}
          </>
        }
        trailing={
          <TaskStatusSelect
            task={task}
            canWrite={canWrite}
            disabled={quick.busy !== null}
            onChange={(status) => void quick.setStatus(task, status)}
          />
        }
      />
    );
  }

  return (
    <section className="drawer-section" aria-labelledby="drawer-tasks-title">
      <div className="drawer-section-header">
        <h3 id="drawer-tasks-title" className="drawer-section-title">
          任务 <span className="todo-count mono">{open.length}</span>
          <span className="drawer-title-note">个未完成</span>
        </h3>
        {canWrite ? (
          <button
            type="button"
            className="auth-submit auth-submit--secondary drawer-action"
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
      <div className="todo-box" ref={listRef}>
        {canWrite ? (
          <QuickAddTask project={project} onSaved={onChanged} onError={setAddError} />
        ) : null}
        {open.length > 0 ? <ul className="todo-items">{open.map(renderTask)}</ul> : null}
        {open.length === 0 ? (
          <p className="todo-empty">{done.length > 0 ? "任务都完成了" : "暂无任务"}</p>
        ) : null}
        {done.length > 0 ? (
          <TodoGroup
            label="已完成"
            count={done.length}
            expanded={doneExpanded}
            onToggle={() => setDoneOpen(!doneExpanded)}
          >
            {done.map(renderTask)}
          </TodoGroup>
        ) : null}
      </div>
      {dialogTask ? (
        <TaskDialog
          projectId={project.id}
          task={dialogTask === "new" ? undefined : dialogTask}
          members={project.members}
          onClose={() => setDialogTask(null)}
          onSaved={onChanged}
        />
      ) : null}
      <UndoNotice notice={notice} onHold={quick.setHeld} />
    </section>
  );
}
