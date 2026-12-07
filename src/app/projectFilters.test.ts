import { describe, expect, test } from "vitest";

import overviewFixture from "../../contract/fixtures/overview-200.json";
import projectsFixture from "../../contract/fixtures/projects-list-m4-sample-200.json";
import {
  isOverviewResponse,
  isProjectListResponse,
  type OverviewResponse,
  type ProjectListResponse,
} from "../api/types";
import {
  DEFAULT_FILTERS,
  applyFilters,
  groupIntoKanban,
  averageProgress,
  countGroups,
  countQuick,
  filtersStorageKey,
  isDanger,
  isDueThisWeek,
  isOverdue,
  matchesQuick,
  needsAttention,
  readFilters,
  writeFilters,
} from "./projectFilters";
import type { Group } from "../api/types";

const overview = overviewFixture.response.body as OverviewResponse;
const projects = projectsFixture.response.body as ProjectListResponse;
const items = projects.items;

describe("overview AC17 cross-check", () => {
  test("fixtures satisfy their runtime validators", () => {
    expect(isOverviewResponse(overview)).toBe(true);
    expect(isProjectListResponse(projects)).toBe(true);
  });

  test("project-page counts equal overview KPI numbers", () => {
    expect(items.filter(needsAttention)).toHaveLength(overview.kpis.attentionProjects);
    expect(items.filter(isDanger)).toHaveLength(overview.kpis.dangerProjects);
    expect(items.filter(isOverdue)).toHaveLength(overview.conclusion.overdue);
    expect(
      items.filter((item) => isDueThisWeek(item, projects.today, projects.weekEnd)),
    ).toHaveLength(overview.kpis.dueThisWeekProjects);
    expect(averageProgress(items)).toBe(overview.kpis.avgProgress);
    expect(overview.conclusion).toMatchObject({
      kind: "overdue",
      total: 12,
      overdue: 1,
      danger: 3,
      attention: 5,
      dueThisWeek: 1,
      avgProgress: 33,
    });
  });

  test("attention and due lists follow the same definition and CR01 order", () => {
    const attention = items.filter(needsAttention).slice(0, 10);
    expect(overview.attention.items.map((item) => item.id)).toEqual(
      attention.map((item) => item.id),
    );
    expect(overview.attention.total).toBe(items.filter(needsAttention).length);
    expect(overview.dueThisWeek.map((item) => item.id)).toEqual(
      items
        .filter((item) => isDueThisWeek(item, projects.today, projects.weekEnd))
        .map((item) => item.id),
    );
  });
});

describe("project filter pure functions", () => {
  const [base] = items;
  if (!base) {
    throw new Error("m4-sample fixture has no projects");
  }

  test("average progress excludes done projects and rounds half up", () => {
    expect(
      averageProgress([
        { ...base, id: 1, status: "active", progress: 42 },
        { ...base, id: 2, status: "active", progress: 43 },
      ]),
    ).toBe(43);
    expect(averageProgress([{ ...base, status: "done", progress: 100 }])).toBeNull();
    expect(averageProgress([])).toBeNull();
  });

  test("due this week excludes done, overdue and next-week dates", () => {
    expect(
      isDueThisWeek(
        { ...base, status: "active", dueDate: "2026-12-04" },
        "2026-12-04",
        "2026-12-06",
      ),
    ).toBe(true);
    expect(
      isDueThisWeek(
        { ...base, status: "active", dueDate: "2026-12-07" },
        "2026-12-04",
        "2026-12-06",
      ),
    ).toBe(false);
    expect(
      isDueThisWeek(
        { ...base, status: "active", dueDate: "2026-12-03" },
        "2026-12-04",
        "2026-12-06",
      ),
    ).toBe(false);
    expect(
      isDueThisWeek({ ...base, status: "done", dueDate: "2026-12-04" }, "2026-12-04", "2026-12-06"),
    ).toBe(false);
  });
});

describe("quick views and filter model", () => {
  const ctx = { today: projects.today, weekEnd: projects.weekEnd, userId: 1 };
  const ids = (list: { id: number }[]) => list.map((item) => item.id);

  test("matchesQuick follows the 3.2 definitions", () => {
    const cases: [string, number[]][] = [
      ["attention", [1, 2, 3, 4, 5]],
      ["overdue", [1]],
      ["dueThisWeek", [3]],
      ["hasOpenTasks", [1, 2, 3, 6, 7]],
      ["mine", [1, 2, 3, 4, 5, 6, 7, 10, 13, 11, 8, 12]],
      ["participating", [1, 2, 3, 4, 5, 6, 7, 10, 13, 11, 8, 12]],
      ["done", [11, 8, 12]],
    ];
    for (const [key, expected] of cases) {
      expect(ids(items.filter((item) => matchesQuick(item, key as never, ctx)))).toEqual(expected);
    }
    expect(
      ids(items.filter((item) => matchesQuick(item, "participating", { ...ctx, userId: 2 }))),
    ).toEqual([2]);
  });

  test("countQuick counts all seven views; counts ignore the quick filter itself", () => {
    expect(countQuick(items, ctx)).toEqual({
      attention: 5,
      overdue: 1,
      dueThisWeek: 1,
      hasOpenTasks: 5,
      mine: 12,
      participating: 12,
      done: 3,
    });
    const groupFiltered = items.filter((item) => item.groupId === 1);
    expect(countQuick(groupFiltered, ctx)).toEqual(countQuick(items, ctx));
  });

  test("countGroups reports attention and total per group", () => {
    const mixed = items.map((item) => (item.id === 2 ? { ...item, groupId: 2 } : item));
    expect(countGroups(mixed)).toEqual({
      1: { attention: 4, total: 11 },
      2: { attention: 1, total: 1 },
    });
  });

  test("applyFilters intersects group, quick view and search ids", () => {
    const filters = { ...DEFAULT_FILTERS, group: "1", quick: "attention" as const, q: "Overdue" };
    expect(ids(applyFilters(items, filters, new Set([1, 2]), ctx))).toEqual([1, 2]);
    const moved = items.map((item) => (item.id === 2 ? { ...item, groupId: 2 } : item));
    expect(ids(applyFilters(moved, filters, new Set([1, 2]), ctx))).toEqual([1]);
    expect(applyFilters(items, filters, null, ctx)).toEqual([]);
    expect(ids(applyFilters(items, { ...filters, q: "" }, null, ctx))).toEqual([1, 2, 3, 4, 5]);
    expect(ids(applyFilters(items, { ...filters, quick: "" }, new Set([1, 2]), ctx))).toEqual([
      1, 2,
    ]);
  });

  test("readFilters uses address first, then storage, and ignores project/task", () => {
    const storage = new MemoryStorage();
    const params = new URLSearchParams(
      "view=list&sort=due&group=1&quick=attention&q=alpha&project=9&task=7",
    );
    const filters = readFilters(params, storage, 7);
    expect(filters).toEqual({
      view: "list",
      sort: "due",
      group: "1",
      quick: "attention",
      q: "alpha",
    });

    const written = writeFilters(new URLSearchParams("project=9&task=7"), filters, storage, 7);
    expect(written.get("group")).toBe("1");
    expect(written.get("quick")).toBe("attention");
    expect(written.get("q")).toBe("alpha");
    expect(written.get("sort")).toBe("due");
    expect(written.get("project")).toBe("9");
    expect(written.get("task")).toBe("7");
    const saved = JSON.parse(storage.getItem(filtersStorageKey(7)) ?? "{}");
    expect(saved).not.toHaveProperty("project");
    expect(saved).not.toHaveProperty("task");

    expect(readFilters(new URLSearchParams("project=9"), storage, 7)).toMatchObject({
      group: "1",
      quick: "attention",
      q: "alpha",
      sort: "due",
    });
    expect(readFilters(new URLSearchParams(), storage, 8)).toEqual(DEFAULT_FILTERS);
  });

  test("writeFilters drops default values from the URL but persists them", () => {
    const storage = new MemoryStorage();
    const written = writeFilters(new URLSearchParams(), DEFAULT_FILTERS, storage, 1);
    expect([...written.keys()]).toEqual([]);
    expect(JSON.parse(storage.getItem(filtersStorageKey(1)) ?? "{}")).toEqual(DEFAULT_FILTERS);
  });
});

describe("kanban sections", () => {
  const groups: Group[] = [
    { id: 1, name: "公司项目", sortOrder: 1, version: 1 },
    { id: 2, name: "日常工作", sortOrder: 2, version: 1 },
    { id: 3, name: "其他项目", sortOrder: 3, version: 1 },
    { id: 4, name: "空分组", sortOrder: 4, version: 1 },
  ];
  const moved = items.map((item) =>
    item.id === 2 ? { ...item, groupId: 2 } : item.id === 8 ? { ...item, groupId: 3 } : item,
  );

  test("orders sections by group sort, hides empty groups and sorts CR01", () => {
    const sections = groupIntoKanban([...moved].reverse(), groups);
    expect(sections.map((section) => section.group.id)).toEqual([1, 2, 3]);
    const [first] = sections;
    if (!first) {
      throw new Error("expected a first kanban section");
    }
    expect(first.items.map((item) => item.id)).toEqual([1, 3, 4, 5, 6, 7, 10, 13, 11, 12]);
  });

  test("section header stats follow the filtered items and CR02", () => {
    const sections = groupIntoKanban(moved, groups);
    const [first, second, third] = sections;
    if (!first || !second || !third) {
      throw new Error("expected three kanban sections");
    }
    expect({
      attention: first.attention,
      openTasks: first.openTasks,
      avgProgress: first.avgProgress,
    }).toEqual({ attention: 4, openTasks: 4, avgProgress: 35 });
    expect({
      attention: second.attention,
      openTasks: second.openTasks,
      avgProgress: second.avgProgress,
    }).toEqual({ attention: 1, openTasks: 1, avgProgress: 20 });
    expect({
      attention: third.attention,
      openTasks: third.openTasks,
      avgProgress: third.avgProgress,
    }).toEqual({ attention: 0, openTasks: 0, avgProgress: null });
  });

  test("empty filtered results produce no sections", () => {
    expect(groupIntoKanban([], groups)).toEqual([]);
  });
});

class MemoryStorage {
  private data = new Map<string, string>();

  getItem(key: string): string | null {
    return this.data.get(key) ?? null;
  }

  setItem(key: string, value: string): void {
    this.data.set(key, value);
  }
}
