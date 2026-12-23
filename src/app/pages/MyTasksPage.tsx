import { useQuery } from "@tanstack/react-query";
import { ListTodo, TriangleAlert } from "lucide-react";
import { useState } from "react";
import { Link, useSearchParams } from "react-router";

import { apiFetch } from "@/api/client";
import type {
  GroupListResponse,
  MyTasksDoneResponse,
  MyTasksOpenResponse,
  TaskWithProject,
} from "@/api/types";
import { GroupingToggle } from "@/app/tasks/GroupingToggle";
import { TaskStatusSelect } from "@/app/tasks/TaskStatusSelect";
import { bucketTasks, groupTasksByProject } from "@/app/tasks/taskSchedule";
import { TaskProject, TodoGroup, TodoList } from "@/app/tasks/TodoList";
import { TodoRow } from "@/app/tasks/TodoRow";
import { UndoNotice } from "@/app/tasks/UndoNotice";
import { useTaskPreferences } from "@/app/tasks/useTaskPreferences";
import { useTaskQuick } from "@/app/tasks/useTaskQuick";
import { useAuth } from "@/auth/auth-context";

function completedText(value: string | null): string {
  if (!value) {
    return "";
  }
  const date = new Date(value);
  const pad = (input: number) => String(input).padStart(2, "0");
  return `${pad(date.getMonth() + 1)}-${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())} 完成`;
}

export function MyTasksPage() {
  const { bootstrap } = useAuth();
  const [searchParams, setSearchParams] = useSearchParams();
  const [doneOpen, setDoneOpen] = useState(false);
  const preferences = useTaskPreferences();
  const quick = useTaskQuick();
  const openTasks = useQuery<MyTasksOpenResponse>({
    queryKey: ["my-tasks", "open"],
    queryFn: () => apiFetch<MyTasksOpenResponse>("/api/me/tasks?view=open"),
  });
  const doneTasks = useQuery<MyTasksDoneResponse>({
    queryKey: ["my-tasks", "done30"],
    queryFn: () => apiFetch<MyTasksDoneResponse>("/api/me/tasks?view=done30"),
  });
  const groups = useQuery<GroupListResponse>({
    queryKey: ["groups"],
    queryFn: () => apiFetch<GroupListResponse>("/api/groups"),
  });
  const groupOrders = new Map(
    (groups.data?.items ?? []).map((group) => [group.id, group.sortOrder]),
  );
  const data = openTasks.data;
  const open = data
    ? [
        ...data.buckets.overdue,
        ...data.buckets.today,
        ...data.buckets.thisWeek,
        ...data.buckets.later,
        ...data.buckets.unscheduled,
      ]
    : [];
  const done = doneTasks.data?.items ?? [];

  const canWrite = (task: TaskWithProject) =>
    task.assigneeInProject || bootstrap?.user?.role === "admin";
  const groupDot = (task: TaskWithProject) =>
    (((groupOrders.get(task.project.groupId) ?? 1) - 1) % 6) + 1;
  const statusSelect = (task: TaskWithProject) => (
    <TaskStatusSelect
      task={task}
      canWrite={canWrite(task)}
      disabled={quick.busy !== null}
      onChange={(status) => void quick.setStatus(task, status)}
    />
  );

  function openTask(task: TaskWithProject) {
    const next = new URLSearchParams(searchParams);
    next.set("project", String(task.project.id));
    next.set("task", String(task.id));
    setSearchParams(next);
  }

  return (
    <div className="my-tasks-page">
      <div className="page-header">
        <div className="page-title-group">
          <h1 className="page-title">我的任务</h1>
          <span className="page-subtitle">
            <span className="mono">{open.length}</span> 个未完成 · 点日期可以直接改期
          </span>
        </div>
        <GroupingToggle value={preferences.grouping} onChange={preferences.setGrouping} />
      </div>

      {openTasks.isError || doneTasks.isError ? (
        <div className="auth-notice auth-notice--danger" role="alert">
          无法加载我的任务，请稍后重试。
        </div>
      ) : null}
      {quick.error ? (
        <div className="auth-notice auth-notice--danger" role="alert">
          <TriangleAlert size={16} strokeWidth={1.75} aria-hidden="true" />
          <span>{quick.error}</span>
        </div>
      ) : null}

      {openTasks.isLoading ? <div className="drawer-empty">正在加载任务…</div> : null}
      {data && open.length === 0 ? (
        <div className="my-task-empty">
          <ListTodo size={28} strokeWidth={1.5} aria-hidden="true" />
          <p>暂时没有指派给你的任务</p>
          <Link className="auth-submit my-task-empty-link" to="/projects">
            去项目页
          </Link>
        </div>
      ) : null}
      {data && (open.length > 0 || done.length > 0) ? (
        <div className="todo-box todo-box--page">
          <TodoList
            groups={
              preferences.grouping === "project"
                ? groupTasksByProject(open)
                : bucketTasks(open, data.today, data.weekEnd)
            }
            collapsed={preferences.collapsed}
            today={data.today}
            weekEnd={data.weekEnd}
            busy={quick.busy}
            canWrite={canWrite}
            groupDot={groupDot}
            onToggleGroup={preferences.toggleGroup}
            onComplete={(task) => void quick.setStatus(task, "done")}
            onDueChange={(task, dueDate) => void quick.setDueDate(task, dueDate)}
            onOpen={openTask}
            trailing={statusSelect}
          />
          {done.length > 0 ? (
            <TodoGroup
              label="最近 30 天已完成"
              count={done.length}
              expanded={doneOpen}
              onToggle={() => setDoneOpen(!doneOpen)}
            >
              {done.map((task) => (
                <TodoRow
                  key={task.id}
                  task={task}
                  today={data.today}
                  weekEnd={data.weekEnd}
                  busy={quick.busy}
                  canWrite={canWrite(task)}
                  doneText={completedText(task.completedAt)}
                  onTitle={() => openTask(task)}
                  onToggle={() => void quick.setStatus(task, "todo")}
                  onDueChange={() => undefined}
                  sub={<TaskProject name={task.project.name} dot={groupDot(task)} />}
                  trailing={statusSelect(task)}
                />
              ))}
            </TodoGroup>
          ) : null}
        </div>
      ) : null}
      <UndoNotice notice={quick.notice} onHold={quick.setHeld} />
    </div>
  );
}
