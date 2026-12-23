import type { ApiError } from "@/api/client";

export function openTaskCount(error: ApiError): number {
  const count = Number((error.details as { openTaskCount?: unknown } | undefined)?.openTaskCount);
  return Number.isFinite(count) ? count : 0;
}
