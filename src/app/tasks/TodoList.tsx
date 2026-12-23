import { ChevronDown } from "lucide-react";
import type { ReactNode } from "react";

import type { Task, TaskWithProject } from "@/api/types";
import { TodoRow, type TaskBusy } from "./TodoRow";
import type { DueTone, TaskGroup } from "./taskSchedule";

export function TodoGroup({
  label,
  count,
  tone = "normal",
  expanded,
  onToggle,
  children,
}: {
  label: string;
  count: number;
  tone?: DueTone;
  expanded: boolean;
  onToggle: () => void;
  children: ReactNode;
}) {
  return (
    <div className="todo-group" role="group" aria-label={label}>
      <button
        type="button"
        className={`todo-group-header todo-group-header--${tone}`}
        aria-expanded={expanded}
        onClick={onToggle}
      >
        <ChevronDown size={14} strokeWidth={1.75} aria-hidden="true" />
        <span className="todo-group-label">{label}</span>{" "}
        <span className="mono todo-group-count">{count}</span>
      </button>
      {expanded ? <ul className="todo-items">{children}</ul> : null}
    </div>
  );
}

export function TaskProject({ name, dot }: { name: string; dot: number }) {
  return (
    <>
      <span className={`group-dot group-dot--${dot}`} aria-hidden="true" />
      <span className="todo-project">{name}</span>
    </>
  );
}

export function TodoList({
  groups,
  collapsed,
  today,
  weekEnd,
  busy,
  canWrite,
  groupDot,
  onToggleGroup,
  onComplete,
  onDueChange,
  onOpen,
  trailing,
}: {
  groups: TaskGroup[];
  collapsed: string[];
  today: string;
  weekEnd: string;
  busy: TaskBusy | null;
  canWrite: (task: TaskWithProject) => boolean;
  groupDot: (task: TaskWithProject) => number;
  onToggleGroup: (key: string) => void;
  onComplete: (task: Task) => void;
  onDueChange: (task: Task, dueDate: string | null) => void;
  onOpen: (task: TaskWithProject) => void;
  trailing?: (task: TaskWithProject) => ReactNode;
}) {
  return groups.map((group) => (
    <TodoGroup
      key={group.key}
      label={group.label}
      count={group.tasks.length}
      tone={group.tone}
      expanded={!collapsed.includes(group.key)}
      onToggle={() => onToggleGroup(group.key)}
    >
      {group.tasks.map((task) => (
        <TodoRow
          key={task.id}
          task={task}
          today={today}
          weekEnd={weekEnd}
          busy={busy}
          canWrite={canWrite(task)}
          onTitle={() => onOpen(task)}
          onToggle={() => onComplete(task)}
          onDueChange={(dueDate) => onDueChange(task, dueDate)}
          sub={<TaskProject name={task.project.name} dot={groupDot(task)} />}
          trailing={trailing?.(task)}
        />
      ))}
    </TodoGroup>
  ));
}
