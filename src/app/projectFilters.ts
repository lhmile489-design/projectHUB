import type { Group, ProjectSummary, RiskLevel } from "@/api/types";

const attentionLevels = new Set(["overdue", "blocked", "urgent", "slipping", "soon"]);
const dangerLevels = new Set(["overdue", "blocked", "urgent"]);

export const QUICK_VIEWS = [
  "attention",
  "overdue",
  "dueThisWeek",
  "hasOpenTasks",
  "mine",
  "participating",
  "done",
] as const;

export type QuickView = (typeof QUICK_VIEWS)[number];
export type ProjectView = "kanban" | "list";
export type ProjectSort = "risk" | "due" | "progress" | "name";

export interface ProjectFilters {
  view: ProjectView;
  group: string;
  quick: QuickView | "";
  q: string;
  sort: ProjectSort;
}

export interface FilterContext {
  today: string;
  weekEnd: string;
  userId: number;
}

export interface KanbanSection {
  group: Group;
  items: ProjectSummary[];
  attention: number;
  openTasks: number;
  avgProgress: number | null;
}

const riskOrder: Record<RiskLevel, number> = {
  overdue: 0,
  blocked: 1,
  urgent: 2,
  slipping: 3,
  soon: 4,
  unscheduled: 5,
  normal: 6,
  done: 7,
};

export interface StorageLike {
  getItem(key: string): string | null;
  setItem(key: string, value: string): void;
}

export const DEFAULT_FILTERS: ProjectFilters = {
  view: "kanban",
  group: "",
  quick: "",
  q: "",
  sort: "risk",
};

const FILTER_KEYS = ["view", "group", "quick", "q", "sort"] as const;

export function filtersStorageKey(userId: number): string {
  return `ph:projects:${userId}`;
}

// Unified definitions for VIEW-01 and project-page filtering (PLAN-M4 3.2).
export function needsAttention(project: ProjectSummary): boolean {
  return attentionLevels.has(project.risk.level);
}

export function isDanger(project: ProjectSummary): boolean {
  return dangerLevels.has(project.risk.level);
}

export function isOverdue(project: ProjectSummary): boolean {
  return project.risk.level === "overdue";
}

export function isDueThisWeek(project: ProjectSummary, today: string, weekEnd: string): boolean {
  if (project.status === "done" || project.dueDate === null) {
    return false;
  }
  return project.dueDate >= today && project.dueDate <= weekEnd;
}

export function matchesQuick(
  project: ProjectSummary,
  quick: QuickView,
  ctx: FilterContext,
): boolean {
  switch (quick) {
    case "attention":
      return needsAttention(project);
    case "overdue":
      return isOverdue(project);
    case "dueThisWeek":
      return isDueThisWeek(project, ctx.today, ctx.weekEnd);
    case "hasOpenTasks":
      return project.openTaskCount > 0;
    case "mine":
      return project.owner.id === ctx.userId;
    case "participating":
      return project.memberIds.includes(ctx.userId);
    case "done":
      return project.status === "done";
    default:
      return false;
  }
}

export function countQuick(
  projects: ProjectSummary[],
  ctx: FilterContext,
): Record<QuickView, number> {
  const counts = {} as Record<QuickView, number>;
  for (const quick of QUICK_VIEWS) {
    counts[quick] = projects.filter((project) => matchesQuick(project, quick, ctx)).length;
  }
  return counts;
}

export function countGroups(
  projects: ProjectSummary[],
): Record<number, { attention: number; total: number }> {
  const groups: Record<number, { attention: number; total: number }> = {};
  for (const project of projects) {
    const entry = groups[project.groupId] ?? { attention: 0, total: 0 };
    entry.total += 1;
    if (needsAttention(project)) {
      entry.attention += 1;
    }
    groups[project.groupId] = entry;
  }
  return groups;
}

export function applyFilters(
  projects: ProjectSummary[],
  filters: ProjectFilters,
  searchIds: Set<number> | null,
  ctx: FilterContext,
): ProjectSummary[] {
  const group = filters.group === "" ? null : Number(filters.group);
  return projects.filter((project) => {
    if (group !== null && project.groupId !== group) {
      return false;
    }
    if (filters.quick !== "" && !matchesQuick(project, filters.quick, ctx)) {
      return false;
    }
    if (filters.q !== "") {
      if (searchIds === null) {
        return false;
      }
      if (!searchIds.has(project.id)) {
        return false;
      }
    }
    return true;
  });
}

export function hasActiveFilters(filters: ProjectFilters): boolean {
  return filters.group !== "" || filters.quick !== "" || filters.q.trim() !== "";
}

export function readFilters(
  params: URLSearchParams,
  storage: StorageLike,
  userId: number,
): ProjectFilters {
  if (FILTER_KEYS.some((key) => params.has(key))) {
    return filtersFromValues((key) => params.get(key));
  }
  try {
    const saved = storage.getItem(filtersStorageKey(userId));
    if (!saved) {
      return { ...DEFAULT_FILTERS };
    }
    const parsed = JSON.parse(saved) as Record<string, unknown>;
    return filtersFromValues((key) => {
      const value = parsed[key];
      return typeof value === "string" ? value : null;
    });
  } catch {
    return { ...DEFAULT_FILTERS };
  }
}

export function writeFilters(
  params: URLSearchParams,
  filters: ProjectFilters,
  storage: StorageLike,
  userId: number,
): URLSearchParams {
  const next = new URLSearchParams(params);
  for (const key of FILTER_KEYS) {
    next.delete(key);
  }
  const normalized: ProjectFilters = {
    view: filters.view === "list" ? "list" : "kanban",
    group: /^\d+$/.test(filters.group) ? filters.group : "",
    quick: QUICK_VIEWS.includes(filters.quick as QuickView) ? (filters.quick as QuickView) : "",
    q: filters.q.trim(),
    sort: ["risk", "due", "progress", "name"].includes(filters.sort) ? filters.sort : "risk",
  };
  if (normalized.view !== DEFAULT_FILTERS.view) {
    next.set("view", normalized.view);
  }
  if (normalized.group !== "") {
    next.set("group", normalized.group);
  }
  if (normalized.quick !== "") {
    next.set("quick", normalized.quick);
  }
  if (normalized.q !== "") {
    next.set("q", normalized.q);
  }
  if (normalized.sort !== DEFAULT_FILTERS.sort) {
    next.set("sort", normalized.sort);
  }
  try {
    storage.setItem(filtersStorageKey(userId), JSON.stringify(normalized));
  } catch {
    // Storage can be unavailable (private mode); the address still works.
  }
  return next;
}

function filtersFromValues(get: (key: string) => string | null): ProjectFilters {
  const rawView = get("view");
  const view: ProjectView =
    rawView === "list" || rawView === "kanban" ? rawView : DEFAULT_FILTERS.view;
  const group = get("group") ?? "";
  const quick = get("quick") ?? "";
  const sort = get("sort") ?? "";
  return {
    view,
    group: /^\d+$/.test(group) ? group : "",
    quick: QUICK_VIEWS.includes(quick as QuickView) ? (quick as QuickView) : "",
    q: (get("q") ?? "").trim(),
    sort: ["risk", "due", "progress", "name"].includes(sort) ? (sort as ProjectSort) : "risk",
  };
}

export function compareRisk(a: ProjectSummary, b: ProjectSummary): number {
  const rank = riskOrder[a.risk.level] - riskOrder[b.risk.level];
  if (rank !== 0) {
    return rank;
  }
  if (a.risk.daysLeft !== b.risk.daysLeft) {
    if (a.risk.daysLeft === null) {
      return 1;
    }
    if (b.risk.daysLeft === null) {
      return -1;
    }
    return a.risk.daysLeft - b.risk.daysLeft;
  }
  return a.name.localeCompare(b.name, "zh-CN");
}

// Kanban sections follow group sort_order, hide empty groups and keep CR01
// order inside each section independently of the list sort.
export function groupIntoKanban(projects: ProjectSummary[], groups: Group[]): KanbanSection[] {
  const sections: KanbanSection[] = [];
  for (const group of [...groups].sort((a, b) => a.sortOrder - b.sortOrder || a.id - b.id)) {
    const items = projects.filter((project) => project.groupId === group.id).sort(compareRisk);
    if (items.length === 0) {
      continue;
    }
    sections.push({
      group,
      items,
      attention: items.filter(needsAttention).length,
      openTasks: items.reduce((total, project) => total + project.openTaskCount, 0),
      avgProgress: averageProgress(items),
    });
  }
  return sections;
}

export function averageProgress(projects: ProjectSummary[]): number | null {
  const open = projects.filter((project) => project.status !== "done");
  if (open.length === 0) {
    return null;
  }
  const sum = open.reduce((total, project) => total + project.progress, 0);
  return Math.round(sum / open.length);
}
