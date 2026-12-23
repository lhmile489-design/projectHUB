export const TASK_PREFERENCES_KEY = "projecthub:task-list";

export type TaskGrouping = "time" | "project";

export interface TaskPreferences {
  grouping: TaskGrouping;
  collapsed: string[];
}

interface StorageLike {
  getItem(key: string): string | null;
  setItem(key: string, value: string): void;
}

export function readTaskPreferences(storage: StorageLike | null | undefined): TaskPreferences {
  try {
    const raw = JSON.parse(storage?.getItem(TASK_PREFERENCES_KEY) ?? "null") as {
      grouping?: unknown;
      collapsed?: unknown;
    } | null;
    return {
      grouping: raw?.grouping === "project" ? "project" : "time",
      collapsed: Array.isArray(raw?.collapsed)
        ? raw.collapsed.filter((key): key is string => typeof key === "string")
        : [],
    };
  } catch {
    return { grouping: "time", collapsed: [] };
  }
}

export function writeTaskPreferences(
  storage: StorageLike | null | undefined,
  preferences: TaskPreferences,
): void {
  try {
    storage?.setItem(TASK_PREFERENCES_KEY, JSON.stringify(preferences));
  } catch {
    // 浏览器禁用存储时保持当前会话状态即可。
  }
}
