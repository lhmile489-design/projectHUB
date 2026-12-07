import { describe, expect, it } from "vitest";

import { classifyModification, diffFields, type DiffField } from "./conflict";

interface Sample {
  name: string;
  dueDate: string | null;
  tags: string[];
  assignee: { id: number; displayName: string } | null;
  status: string;
}

const fields: DiffField<Sample>[] = [
  { key: "name", label: "项目名称", value: (item) => item.name },
  { key: "dueDate", label: "截止日期", value: (item) => item.dueDate },
  { key: "tags", label: "标签", value: (item) => item.tags },
  {
    key: "assignee",
    label: "负责人",
    value: (item) => item.assignee?.id ?? null,
    format: (value, item) => (value === null ? "未指派" : (item.assignee?.displayName ?? "")),
  },
  {
    key: "status",
    label: "状态",
    value: (item) => item.status,
    format: (value) => ({ todo: "待办", done: "已完成" })[String(value)] ?? String(value),
  },
];

describe("diffFields", () => {
  it("lists only changed fields with old and new display values", () => {
    const before: Sample = {
      name: "Alpha",
      dueDate: null,
      tags: ["a", "b"],
      assignee: { id: 2, displayName: "李四" },
      status: "todo",
    };
    const after: Sample = {
      ...before,
      dueDate: "2026-12-25",
      tags: ["a", "b"],
      assignee: { id: 3, displayName: "王五" },
      status: "done",
    };
    expect(diffFields(before, after, fields)).toEqual([
      { key: "dueDate", label: "截止日期", before: "未设置", after: "2026-12-25" },
      { key: "assignee", label: "负责人", before: "李四", after: "王五" },
      { key: "status", label: "状态", before: "待办", after: "已完成" },
    ]);
  });

  it("compares tags by value and ignores unchanged fields", () => {
    const before: Sample = {
      name: "Alpha",
      dueDate: null,
      tags: ["a", "b"],
      assignee: null,
      status: "todo",
    };
    const after: Sample = { ...before, tags: ["a", "b", "c"] };
    expect(diffFields(before, after, fields)).toEqual([
      { key: "tags", label: "标签", before: "a, b", after: "a, b, c" },
    ]);
  });
});

describe("classifyModification", () => {
  it("treats own next version as saved", () => {
    expect(classifyModification(5, 7, 4, 7)).toBe("saved");
  });

  it("treats another user's newer version as conflict", () => {
    expect(classifyModification(6, 8, 4, 7)).toBe("conflict");
    expect(classifyModification(5, 7, 4, 8)).toBe("conflict");
  });

  it("returns retry when the version did not advance", () => {
    expect(classifyModification(4, 7, 4, 7)).toBe("retry");
  });
});
