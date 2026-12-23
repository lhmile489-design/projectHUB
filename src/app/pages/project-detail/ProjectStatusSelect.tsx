import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";

import { ApiError, apiFetch } from "@/api/client";
import type { ProjectDetail, ProjectStatus, ProjectSummary } from "@/api/types";
import { CompleteProjectDialog } from "./CompleteProjectDialog";
import { openTaskCount } from "./openTaskCount";

export function ProjectStatusSelect({
  project,
  labels,
  onSaved,
}: {
  project: ProjectDetail;
  labels: Record<string, string>;
  onSaved: () => Promise<unknown>;
}) {
  const queryClient = useQueryClient();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [confirmCount, setConfirmCount] = useState<number | null>(null);

  async function save(status: ProjectStatus, confirmOpenTasks = false) {
    setBusy(true);
    setError(null);
    setConfirmCount(null);
    try {
      await apiFetch<ProjectSummary>(`/api/projects/${project.id}/quick`, {
        method: "POST",
        body: JSON.stringify({ field: "status", value: status, confirmOpenTasks }),
      });
      await queryClient.invalidateQueries({ queryKey: ["project", project.id] });
      await onSaved();
    } catch (caught) {
      if (caught instanceof ApiError && caught.code === "NEEDS_CONFIRM") {
        setConfirmCount(openTaskCount(caught));
      } else {
        setError(caught instanceof ApiError ? caught.message : "网络连接失败，请稍后重试。");
      }
    } finally {
      setBusy(false);
    }
  }

  return (
    <>
      <select
        className={`project-status-select project-status-select--${project.status}`}
        aria-label="项目状态"
        value={project.status}
        disabled={busy}
        onChange={(event) => void save(event.target.value as ProjectStatus)}
      >
        {Object.entries(labels).map(([value, label]) => (
          <option key={value} value={value}>
            {label}
          </option>
        ))}
      </select>
      {error ? (
        <span className="auth-field-error" role="alert">
          {error}
        </span>
      ) : null}
      {confirmCount !== null ? (
        <CompleteProjectDialog
          count={confirmCount}
          onCancel={() => setConfirmCount(null)}
          onConfirm={() => void save("done", true)}
        />
      ) : null}
    </>
  );
}
