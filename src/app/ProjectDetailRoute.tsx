import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { useSearchParams } from "react-router";

import type { ProjectDetail } from "@/api/types";
import { ProjectDetailDrawer } from "./pages/ProjectDetailDrawer";
import { ProjectDialog } from "./pages/ProjectDialog";

function positiveID(value: string | null): number | null {
  if (!value) {
    return null;
  }
  const id = Number(value);
  return Number.isSafeInteger(id) && id > 0 ? id : null;
}

export function ProjectDetailRoute() {
  const [searchParams, setSearchParams] = useSearchParams();
  const queryClient = useQueryClient();
  const [editing, setEditing] = useState<ProjectDetail | null>(null);
  const projectID = positiveID(searchParams.get("project"));
  const focusTaskID = positiveID(searchParams.get("task")) ?? undefined;

  function closeDrawer() {
    const next = new URLSearchParams(searchParams);
    next.delete("project");
    next.delete("task");
    setSearchParams(next, { replace: true });
  }

  async function refresh() {
    await queryClient.invalidateQueries({ queryKey: ["projects"] });
    await queryClient.invalidateQueries({ queryKey: ["groups"] });
    await queryClient.invalidateQueries({ queryKey: ["my-tasks"] });
  }

  return (
    <>
      {projectID ? (
        <ProjectDetailDrawer
          projectId={projectID}
          focusTaskId={focusTaskID}
          onClose={closeDrawer}
          onChanged={refresh}
          onEdit={(project) => {
            closeDrawer();
            setEditing(project);
          }}
          onTrashed={() => {
            closeDrawer();
            void refresh();
          }}
        />
      ) : null}
      {editing ? (
        <ProjectDialog
          key={editing.id}
          project={editing}
          onClose={() => setEditing(null)}
          onSaved={refresh}
        />
      ) : null}
    </>
  );
}
