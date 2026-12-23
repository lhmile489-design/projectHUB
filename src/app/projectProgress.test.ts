import { expect, test } from "vitest";

import { statusForProgress } from "./projectProgress";

test.each([
  ["active", 100, "done"],
  ["blocked", 100, "done"],
  ["done", 99, "active"],
  ["done", 100, "done"],
  ["paused", 80, "paused"],
  ["active", 0, "active"],
] as const)("%s 进度改为 %i 后是 %s", (status, progress, expected) => {
  expect(statusForProgress(status, progress)).toBe(expected);
});
