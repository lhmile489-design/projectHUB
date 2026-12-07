import { useQuery, useQueryClient } from "@tanstack/react-query";
import { ListTodo, TriangleAlert } from "lucide-react";
import { useMemo, useState } from "react";
import { Link, useSearchParams } from "react-router";

import { ApiError, apiFetch } from "@/api/client";
import type {
  GroupListResponse,
  MyTaskBuckets,
  MyTasksDoneResponse,
  MyTasksOpenResponse,
  Task,
  TaskWithProject,
} from "@/api/types";
import { useAuth } from "@/auth/auth-context";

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

const weekdays = ["周日", "周一", "周二", "周三", "周四", "周五", "周六"];

type BucketKey = keyof MyTaskBuckets;
type View = "open" | "done30";

const bucketOrder: { key: BucketKey; label: (weekEnd: string) => string }[] = [
  { key: "overdue", label: () => "已逾期" },
  { key: "today", label: () => "今天到期" },
  { key: "thisWeek", label: (weekEnd) => `本周内（明天至本周日 ${shortDate(weekEnd)}）` },
  { key: "later", label: () => "更晚" },
  { key: "unscheduled", label: () => "未排期" },
];

function shortDate(value: string): string {
  return value.slice(5);
}

function weekdayOf(value: string): string {
  const date = new Date(`${value}T00:00:00`);
  return weekdays[date.getDay()] ?? "";
}

function dayDiff(from: string, to: string): number {
  return Math.round(
    (new Date(`${to}T00:00:00`).getTime() - new Date(`${from}T00:00:00`).getTime()) / 86_400_000,
  );
}

function dueInfo(dueDate: string | null, today: string): { text: string; tone: string } {
  if (!dueDate) {
    return { text: "未设置截止日期", tone: "muted" };
  }
  const label = `${shortDate(dueDate)} ${weekdayOf(dueDate)}`;
  const days = dayDiff(today, dueDate);
  if (days < 0) {
    return { text: `${label} · 已逾期 ${-days} 天`, tone: "danger" };
  }
  if (days === 0) {
    return { text: `${label} · 今天到期`, tone: "warn" };
  }
  return { text: `${label} · 还剩 ${days} 天`, tone: "normal" };
}

function formatTimestamp(value: string | null): string {
  if (!value) {
    return "—";
  }
  const date = new Date(value);
  const pad = (input: number) => String(input).padStart(2, "0");
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}`;
}

function avatarDot(sortOrder: number): number {
  return (((sortOrder || 1) - 1) % 6) + 1;
}

export function MyTasksPage() {
  const { bootstrap } = useAuth();
  const queryClient = useQueryClient();
  const [searchParams, setSearchParams] = useSearchParams();
  const [view, setView] = useState<View>("open");
  const [busyID, setBusyID] = useState<number | null>(null);
  const [error, setError] = useState<string | null>(null);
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
  const groupSortOrders = useMemo(
    () => new Map((groups.data?.items ?? []).map((group) => [group.id, group.sortOrder])),
    [groups.data],
  );
  const buckets = openTasks.data?.buckets;
  const openCount = buckets
    ? bucketOrder.reduce((total, bucket) => total + buckets[bucket.key].length, 0)
    : 0;
  const doneCount = doneTasks.data?.items.length ?? 0;

  async function quick(task: TaskWithProject, status: Task["status"]) {
    if (busyID !== null) {
      return;
    }
    setError(null);
    setBusyID(task.id);
    try {
      await apiFetch<Task>(`/api/tasks/${task.id}/quick`, {
        method: "POST",
        body: JSON.stringify({ field: "status", value: status }),
      });
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: ["my-tasks"] }),
        queryClient.invalidateQueries({ queryKey: ["projects"] }),
        queryClient.invalidateQueries({ queryKey: ["project", task.projectId] }),
      ]);
    } catch (caught) {
      setError(caught instanceof ApiError ? caught.message : "网络连接失败，请稍后重试。");
    } finally {
      setBusyID(null);
    }
  }

  function openProject(task: TaskWithProject) {
    const next = new URLSearchParams(searchParams);
    next.set("project", String(task.project.id));
    next.set("task", String(task.id));
    setSearchParams(next);
  }

  const displayName = bootstrap?.user?.displayName ?? "你";

  return (
    <div className="my-tasks-page">
      <div className="page-header">
        <div className="page-title-group">
          <h1 className="page-title">我的任务</h1>
          <span className="page-subtitle">指派给 {displayName} 的事项 · 按到期紧迫度分桶</span>
        </div>
        <div className="segmented" role="tablist" aria-label="我的任务范围切换">
          <button
            type="button"
            role="tab"
            aria-selected={view === "open"}
            className={`segmented-item${view === "open" ? " is-active" : ""}`}
            onClick={() => setView("open")}
          >
            未完成 ({openCount})
          </button>
          <button
            type="button"
            role="tab"
            aria-selected={view === "done30"}
            className={`segmented-item${view === "done30" ? " is-active" : ""}`}
            onClick={() => setView("done30")}
          >
            最近 30 天已完成 ({doneCount})
          </button>
        </div>
      </div>

      {openTasks.isError || doneTasks.isError ? (
        <div className="auth-notice auth-notice--danger" role="alert">
          无法加载我的任务，请稍后重试。
        </div>
      ) : null}
      {error ? (
        <div className="auth-notice auth-notice--danger" role="alert">
          <TriangleAlert size={16} strokeWidth={1.75} aria-hidden="true" />
          <span>{error}</span>
        </div>
      ) : null}

      {view === "open" ? (
        <div className="col gap-4 my-task-buckets" data-testid="my-tasks-open">
          {openTasks.isLoading ? <div className="drawer-empty">正在加载任务…</div> : null}
          {!openTasks.isLoading && openCount === 0 ? (
            <div className="my-task-empty">
              <ListTodo size={28} strokeWidth={1.5} aria-hidden="true" />
              <p>暂时没有指派给你的任务</p>
              <Link className="auth-submit my-task-empty-link" to="/projects">
                去项目页
              </Link>
            </div>
          ) : null}
          {buckets && openTasks.data
            ? bucketOrder.map((def) => {
                const items = buckets[def.key];
                if (items.length === 0) {
                  return null;
                }
                return (
                  <section
                    className="my-task-bucket"
                    aria-label={def.label(openTasks.data.weekEnd)}
                    key={def.key}
                  >
                    <div className="bucket-header">
                      <div className="my-task-bucket-title">
                        <h2>{def.label(openTasks.data.weekEnd)}</h2>
                        <span className={`my-task-count my-task-count--${def.key}`}>
                          {items.length}
                        </span>
                      </div>
                      <span className="my-task-hint">点击项目名打开右侧抽屉并定位任务</span>
                    </div>
                    <div className="task-list">
                      {items.map((task) => {
                        const due = dueInfo(task.dueDate, openTasks.data.today);
                        const sortOrder = groupSortOrders.get(task.project.groupId) ?? 1;
                        const canWrite =
                          task.assigneeInProject || bootstrap?.user?.role === "admin";
                        return (
                          <div className="task-row" key={task.id} data-task-id={task.id}>
                            <div className="my-task-main">
                              <input
                                type="checkbox"
                                className="task-checkbox"
                                aria-label={`完成任务：${task.title}`}
                                disabled={!canWrite || busyID === task.id}
                                onChange={() => void quick(task, "done")}
                              />
                              <span className="task-title-text">{task.title}</span>
                              <button
                                type="button"
                                className="my-task-project"
                                title={task.project.name}
                                onClick={() => openProject(task)}
                              >
                                <span
                                  className={`group-dot group-dot--${avatarDot(sortOrder)}`}
                                  aria-hidden="true"
                                />
                                <span className="my-task-project-name">{task.project.name}</span>
                              </button>
                            </div>
                            <div className="task-meta">
                              <span className={`my-task-due my-task-due--${due.tone}`}>
                                {due.text}
                              </span>
                              <span className={`priority-badge priority-badge--${task.priority}`}>
                                优先级·{priorityLabels[task.priority]}
                              </span>
                              <select
                                className="task-inline-select"
                                aria-label={`任务状态：${task.title}`}
                                value={task.status}
                                disabled={!canWrite || busyID === task.id}
                                onChange={(event) =>
                                  void quick(task, event.target.value as Task["status"])
                                }
                              >
                                {Object.entries(statusLabels).map(([value, label]) => (
                                  <option key={value} value={value}>
                                    {label}
                                  </option>
                                ))}
                              </select>
                            </div>
                          </div>
                        );
                      })}
                    </div>
                  </section>
                );
              })
            : null}
        </div>
      ) : (
        <div className="my-task-buckets" data-testid="my-tasks-done30">
          <div className="member-table-wrap">
            <table className="member-table" aria-label="最近 30 天已完成的任务">
              <thead>
                <tr>
                  <th>任务标题</th>
                  <th>所属项目</th>
                  <th>原截止日期</th>
                  <th>完成时间</th>
                  <th>优先级</th>
                  <th>状态</th>
                </tr>
              </thead>
              <tbody>
                {doneTasks.isLoading ? (
                  <tr>
                    <td colSpan={6} className="member-empty">
                      正在加载任务…
                    </td>
                  </tr>
                ) : null}
                {!doneTasks.isLoading && doneCount === 0 ? (
                  <tr>
                    <td colSpan={6} className="member-empty">
                      最近 30 天没有已完成的任务
                    </td>
                  </tr>
                ) : null}
                {(doneTasks.data?.items ?? []).map((task) => (
                  <tr key={task.id}>
                    <td>{task.title}</td>
                    <td>{task.project.name}</td>
                    <td className="mono">{task.dueDate ?? "—"}</td>
                    <td className="mono">{formatTimestamp(task.completedAt)}</td>
                    <td>
                      <span className={`priority-badge priority-badge--${task.priority}`}>
                        优先级·{priorityLabels[task.priority]}
                      </span>
                    </td>
                    <td>
                      <span className="badge badge--ok">已完成</span>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      )}
    </div>
  );
}
