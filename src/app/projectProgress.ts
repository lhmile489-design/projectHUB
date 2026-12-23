import type { ProjectStatus } from "@/api/types";

// 进度与完成状态联动：到 100% 即完成，完成后调低则恢复进行中。
export function statusForProgress(status: ProjectStatus, progress: number): ProjectStatus {
  if (progress === 100) {
    return "done";
  }
  return status === "done" ? "active" : status;
}
