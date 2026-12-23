import { describe, expect, test } from "vitest";

import type { TaskWithProject } from "@/api/types";
import { bucketTasks, dueLabel, groupTasksByProject, quickDueOptions } from "./taskSchedule";

const today = "2026-12-22";
const weekEnd = "2026-12-27";

function task(id: number, dueDate: string | null, projectId = 1): TaskWithProject {
  return {
    id,
    projectId,
    title: `任务 ${id}`,
    dueDate,
    project: { id: projectId, name: `项目 ${projectId}`, groupId: 1 },
  } as TaskWithProject;
}

describe("dueLabel", () => {
  test.each([
    [null, "未排期", "muted"],
    ["2026-12-20", "逾期 2 天", "danger"],
    ["2026-12-22", "今天", "warn"],
    ["2026-12-23", "明天", "normal"],
    ["2026-12-25", "12-25 周五", "normal"],
    ["2027-01-04", "01-04 周一", "normal"],
  ])("%s 显示为 %s", (due, text, tone) => {
    expect(dueLabel(due, today)).toEqual({ text, tone });
  });
});

test("按时间分组：今天到期单独一组，周日算本周，空组不出现", () => {
  const buckets = bucketTasks(
    [
      task(1, "2026-12-21"),
      task(2, "2026-12-22"),
      task(3, "2026-12-27"),
      task(4, "2026-12-28"),
      task(5, null),
    ],
    today,
    weekEnd,
  );
  expect(buckets.map((bucket) => [bucket.key, bucket.tasks.map((item) => item.id)])).toEqual([
    ["overdue", [1]],
    ["today", [2]],
    ["thisWeek", [3]],
    ["later", [4]],
    ["unscheduled", [5]],
  ]);
  expect(bucketTasks([task(1, null)], today, weekEnd)).toHaveLength(1);
});

test("按项目分组保持任务原有顺序", () => {
  const groups = groupTasksByProject([task(1, today, 2), task(2, today, 1), task(3, null, 2)]);
  expect(groups.map((group) => [group.label, group.tasks.map((item) => item.id)])).toEqual([
    ["项目 2", [1, 3]],
    ["项目 1", [2]],
  ]);
});

describe("quickDueOptions", () => {
  test("周二：今天、明天、本周五、下周一", () => {
    expect(quickDueOptions(today, weekEnd)).toEqual([
      { label: "今天", value: "2026-12-22" },
      { label: "明天", value: "2026-12-23" },
      { label: "本周五", value: "2026-12-25" },
      { label: "下周一", value: "2026-12-28" },
    ]);
  });
  test("周四起不重复给出本周五，周日的明天就是下周一", () => {
    expect(quickDueOptions("2026-12-24", weekEnd).map((item) => item.label)).toEqual([
      "今天",
      "明天",
      "下周一",
    ]);
    expect(quickDueOptions("2026-12-27", weekEnd).map((item) => item.label)).toEqual([
      "今天",
      "明天",
    ]);
  });
});
