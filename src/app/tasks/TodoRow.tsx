import type { ReactNode } from "react";

import type { Task } from "@/api/types";
import { DuePicker } from "./DuePicker";
import { dueLabel } from "./taskSchedule";

export interface TaskBusy {
  id: number;
  completing: boolean;
}

export function TodoRow({
  task,
  today,
  weekEnd,
  busy,
  canWrite,
  sub,
  trailing,
  doneText,
  onTitle,
  onToggle,
  onDueChange,
}: {
  task: Task;
  today: string;
  weekEnd: string;
  busy: TaskBusy | null;
  canWrite: boolean;
  sub: ReactNode;
  trailing?: ReactNode;
  doneText?: string;
  onTitle?: () => void;
  onToggle: () => void;
  onDueChange: (dueDate: string | null) => void;
}) {
  const done = task.status === "done";
  const disabled = !canWrite || busy !== null;
  const due = dueLabel(task.dueDate, today);
  return (
    <li className={`todo-item${done ? " todo-item--done" : ""}`} data-task-id={task.id}>
      <input
        type="checkbox"
        className="task-checkbox"
        aria-label={`${done ? "取消完成" : "完成"}任务：${task.title}`}
        checked={done || (busy?.id === task.id && busy.completing)}
        disabled={disabled}
        onChange={onToggle}
      />
      <div className="todo-text">
        <span className="todo-title-line">
          {onTitle ? (
            <button type="button" className="todo-title" onClick={onTitle}>
              {task.title}
            </button>
          ) : (
            <span className="todo-title todo-title--text">{task.title}</span>
          )}
          {task.priority === "high" ? <span className="todo-priority">高优先</span> : null}
        </span>
        <span className="todo-sub">{sub}</span>
      </div>
      <div className="todo-trailing">
        {canWrite && !done ? (
          <DuePicker
            task={task}
            today={today}
            weekEnd={weekEnd}
            disabled={disabled}
            onChange={onDueChange}
          />
        ) : (
          <span className={`due-text due-trigger--${done ? "muted" : due.tone}`}>
            {done ? (doneText ?? task.dueDate?.slice(5) ?? "") : due.text}
          </span>
        )}
        {trailing}
      </div>
    </li>
  );
}
