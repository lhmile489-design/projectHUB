import type { Task } from "@/api/types";

const statusLabels: Record<Task["status"], string> = {
  todo: "待办",
  doing: "进行中",
  done: "已完成",
};

export function TaskStatusSelect({
  task,
  canWrite,
  disabled,
  onChange,
}: {
  task: Task;
  canWrite: boolean;
  disabled: boolean;
  onChange: (status: Task["status"]) => void;
}) {
  if (!canWrite) {
    return (
      <span className={`todo-status todo-status--${task.status}`}>{statusLabels[task.status]}</span>
    );
  }
  return (
    <select
      className={`todo-status todo-status--${task.status}`}
      aria-label={`任务状态：${task.title}`}
      value={task.status}
      disabled={disabled}
      onChange={(event) => onChange(event.target.value as Task["status"])}
    >
      {Object.entries(statusLabels).map(([value, label]) => (
        <option key={value} value={value}>
          {label}
        </option>
      ))}
    </select>
  );
}
