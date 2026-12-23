import { Plus } from "lucide-react";
import { useRef, useState, type FormEvent } from "react";

import { ApiError, apiFetch } from "@/api/client";
import type { ProjectDetail, Task } from "@/api/types";
import { useIdempotentCreate } from "@/app/useIdempotentCreate";
import { useAuth } from "@/auth/auth-context";
import { newRequestID } from "@/lib/id";
import { useSaveDisabled } from "@/realtime/connection-context";

const MAX_TITLE = 200;

export function QuickAddTask({
  project,
  onSaved,
  onError,
}: {
  project: ProjectDetail;
  onSaved: () => Promise<unknown>;
  onError: (message: string | null) => void;
}) {
  const { bootstrap } = useAuth();
  const [title, setTitle] = useState("");
  const requestID = useRef(newRequestID());
  const userID = bootstrap?.user?.id;
  const assignee = project.members.some((member) => member.user.id === userID) ? userID : null;
  const create = useIdempotentCreate<Task>({
    onSuccess: async () => {
      requestID.current = newRequestID();
      setTitle("");
      await onSaved();
    },
    onError: (caught) =>
      onError(caught instanceof ApiError ? caught.message : "网络连接失败，请稍后重试。"),
  });
  const pending = create.status !== "idle";
  const blocked = useSaveDisabled(pending);

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const value = title.trim();
    if (!value || blocked) {
      return;
    }
    onError(null);
    if (Array.from(value).length > MAX_TITLE) {
      onError(`任务标题不能超过 ${MAX_TITLE} 个字符`);
      return;
    }
    const body = JSON.stringify({
      requestId: requestID.current,
      title: value,
      assigneeId: assignee,
    });
    void create.run(() =>
      apiFetch<Task>(`/api/projects/${project.id}/tasks`, { method: "POST", body }),
    );
  }

  return (
    <form className="quick-add" onSubmit={submit}>
      <Plus size={16} strokeWidth={1.75} aria-hidden="true" />
      <input
        className="quick-add-input"
        aria-label="快速添加任务"
        placeholder={assignee ? "输入任务标题，按回车添加并指派给我" : "输入任务标题，按回车添加"}
        value={title}
        readOnly={pending}
        onChange={(event) => {
          requestID.current = newRequestID();
          setTitle(event.target.value);
        }}
      />
      <span className="quick-add-state" role="status">
        {create.verifying ? "正在核实保存结果…" : pending ? "添加中…" : ""}
      </span>
    </form>
  );
}
