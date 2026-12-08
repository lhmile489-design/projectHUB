import { describe, expect, it } from "vitest";

import {
  MY_TASKS_COLLAPSED_KEY,
  readMyTasksCollapsed,
  writeMyTasksCollapsed,
} from "./overviewPreferences";

function memoryStorage(initial: Record<string, string> = {}) {
  const values = new Map(Object.entries(initial));
  return {
    getItem: (key: string) => values.get(key) ?? null,
    setItem: (key: string, value: string) => {
      values.set(key, value);
    },
    values,
  };
}

describe("overview my-task collapse preference", () => {
  it("defaults to expanded", () => {
    expect(readMyTasksCollapsed(null)).toBe(false);
    expect(readMyTasksCollapsed(memoryStorage())).toBe(false);
  });

  it("round-trips collapsed and expanded", () => {
    const storage = memoryStorage();
    writeMyTasksCollapsed(storage, true);
    expect(storage.values.get(MY_TASKS_COLLAPSED_KEY)).toBe("1");
    expect(readMyTasksCollapsed(storage)).toBe(true);

    writeMyTasksCollapsed(storage, false);
    expect(readMyTasksCollapsed(storage)).toBe(false);
  });

  it("falls back to expanded when storage throws", () => {
    const broken = {
      getItem: () => {
        throw new Error("blocked");
      },
      setItem: () => {
        throw new Error("blocked");
      },
    };
    expect(readMyTasksCollapsed(broken)).toBe(false);
    expect(() => writeMyTasksCollapsed(broken, true)).not.toThrow();
  });
});
