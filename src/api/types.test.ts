import { describe, expect, test } from "vitest";

import {
  isMyTasksDoneResponse,
  isMyTasksOpenResponse,
  isTaskWithProject,
  type TaskWithProject,
} from "./types";

function task(overrides: Partial<TaskWithProject> = {}): TaskWithProject {
  return {
    id: 1,
    projectId: 2,
    title: "核对退款口径",
    description: null,
    assignee: { id: 3, displayName: "李四", disabled: false },
    assigneeInProject: true,
    dueDate: "2026-12-04",
    priority: "high",
    status: "todo",
    completedAt: null,
    completedBy: null,
    createdBy: { id: 3, displayName: "李四", disabled: false },
    updatedBy: { id: 3, displayName: "李四", disabled: false },
    createdAt: "2026-12-01T09:00:00+08:00",
    updatedAt: "2026-12-01T09:00:00+08:00",
    version: 1,
    project: { id: 2, name: "数据中台订单域接入", groupId: 1 },
    ...overrides,
  };
}

describe("my tasks validators", () => {
  test("accepts a task with project", () => {
    expect(isTaskWithProject(task())).toBe(true);
    expect(isTaskWithProject({ ...task(), project: undefined })).toBe(false);
    expect(isTaskWithProject({ ...task(), status: "blocked" })).toBe(false);
  });

  test("accepts an open response and rejects missing buckets", () => {
    const response = {
      today: "2026-12-04",
      weekEnd: "2026-12-06",
      buckets: {
        overdue: [task({ id: 1 })],
        today: [],
        thisWeek: [task({ id: 2, dueDate: "2026-12-06" })],
        later: [],
        unscheduled: [task({ id: 3, dueDate: null })],
      },
    };
    expect(isMyTasksOpenResponse(response)).toBe(true);
    expect(isMyTasksOpenResponse({ ...response, buckets: undefined })).toBe(false);
    expect(isMyTasksOpenResponse({ ...response, today: 20261204 })).toBe(false);
    expect(
      isMyTasksOpenResponse({
        ...response,
        buckets: { ...response.buckets, later: [{ ...task(), project: null }] },
      }),
    ).toBe(false);
  });

  test("accepts a done response with an empty array and rejects non-arrays", () => {
    expect(isMyTasksDoneResponse({ items: [] })).toBe(true);
    expect(isMyTasksDoneResponse({ items: [task({ status: "done" })] })).toBe(true);
    expect(isMyTasksDoneResponse({ items: null })).toBe(false);
    expect(isMyTasksDoneResponse({})).toBe(false);
  });
});
