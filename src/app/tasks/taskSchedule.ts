import type { TaskWithProject } from "@/api/types";

const weekdays = ["周日", "周一", "周二", "周三", "周四", "周五", "周六"];

export type DueTone = "danger" | "warn" | "normal" | "muted";

export interface TaskGroup {
  key: string;
  label: string;
  tone: DueTone;
  tasks: TaskWithProject[];
}

export function weekdayOf(value: string): string {
  return weekdays[new Date(`${value}T00:00:00Z`).getUTCDay()] ?? "";
}

export function dayDiff(from: string, to: string): number {
  return (Date.parse(`${to}T00:00:00Z`) - Date.parse(`${from}T00:00:00Z`)) / 86_400_000;
}

export function addDays(value: string, days: number): string {
  return new Date(Date.parse(`${value}T00:00:00Z`) + days * 86_400_000).toISOString().slice(0, 10);
}

export function shortDue(value: string): string {
  return `${value.slice(5)} ${weekdayOf(value)}`;
}

export function dueLabel(dueDate: string | null, today: string): { text: string; tone: DueTone } {
  if (!dueDate) {
    return { text: "未排期", tone: "muted" };
  }
  const days = dayDiff(today, dueDate);
  if (days < 0) {
    return { text: `逾期 ${-days} 天`, tone: "danger" };
  }
  if (days === 0) {
    return { text: "今天", tone: "warn" };
  }
  return { text: days === 1 ? "明天" : shortDue(dueDate), tone: "normal" };
}

export function bucketTasks(tasks: TaskWithProject[], today: string, weekEnd: string): TaskGroup[] {
  const groups: TaskGroup[] = [
    { key: "overdue", label: "已逾期", tone: "danger", tasks: [] },
    { key: "today", label: "今天", tone: "warn", tasks: [] },
    { key: "thisWeek", label: "本周", tone: "normal", tasks: [] },
    { key: "later", label: "以后", tone: "normal", tasks: [] },
    { key: "unscheduled", label: "未排期", tone: "normal", tasks: [] },
  ];
  for (const task of tasks) {
    const due = task.dueDate;
    const index = !due ? 4 : due < today ? 0 : due === today ? 1 : due <= weekEnd ? 2 : 3;
    groups[index]?.tasks.push(task);
  }
  return groups.filter((group) => group.tasks.length > 0);
}

export function groupTasksByProject(tasks: TaskWithProject[]): TaskGroup[] {
  const groups = new Map<number, TaskGroup>();
  for (const task of tasks) {
    const group = groups.get(task.project.id) ?? {
      key: `project-${task.project.id}`,
      label: task.project.name,
      tone: "normal" as const,
      tasks: [],
    };
    group.tasks.push(task);
    groups.set(task.project.id, group);
  }
  return [...groups.values()];
}

export function quickDueOptions(
  today: string,
  weekEnd: string,
): { label: string; value: string }[] {
  const tomorrow = addDays(today, 1);
  const friday = addDays(weekEnd, -2);
  const nextMonday = addDays(weekEnd, 1);
  const options = [
    { label: "今天", value: today },
    { label: "明天", value: tomorrow },
  ];
  if (friday > tomorrow) {
    options.push({ label: "本周五", value: friday });
  }
  if (nextMonday > tomorrow) {
    options.push({ label: "下周一", value: nextMonday });
  }
  return options;
}
