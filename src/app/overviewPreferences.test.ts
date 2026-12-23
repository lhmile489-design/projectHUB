import { describe, expect, test } from "vitest";

import {
  readTaskPreferences,
  TASK_PREFERENCES_KEY,
  writeTaskPreferences,
} from "./overviewPreferences";

function memoryStorage(initial?: string) {
  const values = new Map<string, string>();
  if (initial !== undefined) values.set(TASK_PREFERENCES_KEY, initial);
  return {
    getItem: (key: string) => values.get(key) ?? null,
    setItem: (key: string, value: string) => void values.set(key, value),
  };
}

describe("待办列表偏好", () => {
  test("默认按时间分组、全部展开", () => {
    expect(readTaskPreferences(memoryStorage())).toEqual({ grouping: "time", collapsed: [] });
    expect(readTaskPreferences(null)).toEqual({ grouping: "time", collapsed: [] });
  });

  test("保存后能读回", () => {
    const storage = memoryStorage();
    writeTaskPreferences(storage, { grouping: "project", collapsed: ["later", "project-3"] });
    expect(readTaskPreferences(storage)).toEqual({
      grouping: "project",
      collapsed: ["later", "project-3"],
    });
  });

  test.each(["{", "null", '{"grouping":"x","collapsed":[1,"later"]}'])(
    "内容损坏时回退：%s",
    (raw) => {
      const result = readTaskPreferences(memoryStorage(raw));
      expect(result.grouping).toBe("time");
      expect(result.collapsed.every((key) => typeof key === "string")).toBe(true);
    },
  );

  test("浏览器禁用存储时不报错", () => {
    const blocked = {
      getItem: () => {
        throw new Error("blocked");
      },
      setItem: () => {
        throw new Error("blocked");
      },
    };
    expect(readTaskPreferences(blocked).grouping).toBe("time");
    expect(() => writeTaskPreferences(blocked, { grouping: "time", collapsed: [] })).not.toThrow();
  });
});
