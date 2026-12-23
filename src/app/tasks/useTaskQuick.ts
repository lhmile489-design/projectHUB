import { useQueryClient } from "@tanstack/react-query";
import { useEffect, useState } from "react";

import { ApiError, apiFetch } from "@/api/client";
import type { Task } from "@/api/types";
import { shortDue } from "./taskSchedule";

const NOTICE_DURATION = 6000;

interface Notice {
  taskID: number;
  message: string;
  undo: () => Promise<void>;
}

export function useTaskQuick() {
  const queryClient = useQueryClient();
  const [busy, setBusy] = useState<{ id: number; completing: boolean } | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<Notice | null>(null);
  const [held, setHeld] = useState(false);

  useEffect(() => {
    if (!notice || held) {
      return;
    }
    const timer = window.setTimeout(() => setNotice(null), NOTICE_DURATION);
    return () => window.clearTimeout(timer);
  }, [notice, held]);

  async function send(
    task: Task,
    field: "status" | "dueDate" | "assigneeId",
    value: string | number | null,
  ) {
    if (busy) {
      return false;
    }
    setError(null);
    setNotice(null);
    setHeld(false);
    setBusy({ id: task.id, completing: field === "status" && value === "done" });
    try {
      await apiFetch<Task>(`/api/tasks/${task.id}/quick`, {
        method: "POST",
        body: JSON.stringify({ field, value }),
      });
      await Promise.all(
        [["overview"], ["projects"], ["my-tasks"], ["project", task.projectId]].map((queryKey) =>
          queryClient.invalidateQueries({ queryKey }),
        ),
      );
      return true;
    } catch (caught) {
      setError(caught instanceof ApiError ? caught.message : "网络连接失败，请稍后重试。");
      return false;
    } finally {
      setBusy(null);
    }
  }

  async function setStatus(task: Task, status: Task["status"]) {
    if ((await send(task, "status", status)) && status === "done") {
      setNotice({
        taskID: task.id,
        message: `已完成“${task.title}”`,
        undo: async () => void (await send(task, "status", task.status)),
      });
    }
  }

  async function setDueDate(task: Task, dueDate: string | null) {
    if (dueDate !== task.dueDate && (await send(task, "dueDate", dueDate))) {
      setNotice({
        taskID: task.id,
        message: dueDate ? `截止日期已改为 ${shortDue(dueDate)}` : "已清除截止日期",
        undo: async () => void (await send(task, "dueDate", task.dueDate)),
      });
    }
  }

  async function setAssignee(task: Task, assigneeId: number | null) {
    await send(task, "assigneeId", assigneeId);
  }

  return { busy, error, notice, setHeld, setStatus, setDueDate, setAssignee };
}
