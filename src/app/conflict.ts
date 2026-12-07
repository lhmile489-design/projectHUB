export interface DiffField<T> {
  key: string;
  label: string;
  value: (item: T) => string | number | null | string[];
  format?: (value: string | number | null | string[], item: T) => string;
}

export interface FieldDiff {
  key: string;
  label: string;
  before: string;
  after: string;
}

function display(value: string | number | null | string[]): string {
  if (value === null || value === "") {
    return "未设置";
  }
  if (Array.isArray(value)) {
    return value.length > 0 ? value.join(", ") : "未设置";
  }
  return String(value);
}

export function diffFields<T>(snapshot: T, latest: T, fields: DiffField<T>[]): FieldDiff[] {
  const result: FieldDiff[] = [];
  for (const field of fields) {
    const before = field.value(snapshot);
    const after = field.value(latest);
    if (JSON.stringify(before) === JSON.stringify(after)) {
      continue;
    }
    result.push({
      key: field.key,
      label: field.label,
      before: field.format ? field.format(before, snapshot) : display(before),
      after: field.format ? field.format(after, latest) : display(after),
    });
  }
  return result;
}

export type ModificationResult = "saved" | "conflict" | "retry";

export function classifyModification(
  latestVersion: number,
  latestUpdatedByID: number,
  baseVersion: number,
  currentUserID: number,
): ModificationResult {
  if (latestVersion === baseVersion + 1 && latestUpdatedByID === currentUserID) {
    return "saved";
  }
  if (latestVersion > baseVersion) {
    return "conflict";
  }
  return "retry";
}
