export const MY_TASKS_COLLAPSED_KEY = "projecthub:overview:my-tasks-collapsed";

interface StorageLike {
  getItem(key: string): string | null;
  setItem(key: string, value: string): void;
}

export function readMyTasksCollapsed(storage: StorageLike | null | undefined): boolean {
  if (!storage) return false;
  try {
    return storage.getItem(MY_TASKS_COLLAPSED_KEY) === "1";
  } catch {
    return false;
  }
}

export function writeMyTasksCollapsed(
  storage: StorageLike | null | undefined,
  collapsed: boolean,
): void {
  if (!storage) return;
  try {
    storage.setItem(MY_TASKS_COLLAPSED_KEY, collapsed ? "1" : "0");
  } catch {
    // 浏览器禁用存储时保持当前会话状态即可。
  }
}
