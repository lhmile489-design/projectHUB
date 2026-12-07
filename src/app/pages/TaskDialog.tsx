import { LoaderCircle, Trash2, TriangleAlert, X } from "lucide-react";
import { useRef, useState, type FormEvent } from "react";

import { ApiError, apiFetch } from "@/api/client";
import type { ProjectMember, Task } from "@/api/types";
import { newRequestID } from "@/lib/id";
import { useAuth } from "@/auth/auth-context";
import { useSaveDisabled } from "@/realtime/connection-context";
import { ConflictDialog } from "../ConflictDialog";
import { classifyModification, diffFields, type DiffField, type FieldDiff } from "../conflict";
import { useIdempotentCreate } from "../useIdempotentCreate";

const statusOptions = [
  { value: "todo", label: "待办" },
  { value: "doing", label: "进行中" },
  { value: "done", label: "已完成" },
];

const priorityOptions = [
  { value: "high", label: "高" },
  { value: "medium", label: "中" },
  { value: "low", label: "低" },
];

function parseFields(details: unknown): Record<string, string> {
  if (typeof details !== "object" || details === null) {
    return {};
  }
  const fields = (details as { fields?: unknown }).fields;
  if (!Array.isArray(fields)) {
    return {};
  }
  const result: Record<string, string> = {};
  for (const item of fields) {
    if (typeof item !== "object" || item === null) {
      continue;
    }
    const path = (item as { path?: unknown }).path;
    const message = (item as { message?: unknown }).message;
    if (typeof path === "string" && typeof message === "string") {
      result[path] = message;
    }
  }
  return result;
}

export function TaskDialog({
  projectId,
  task,
  members,
  onClose,
  onSaved,
}: {
  projectId: number;
  task?: Task;
  members: ProjectMember[];
  onClose: () => void;
  onSaved: () => Promise<unknown>;
}) {
  const { bootstrap } = useAuth();
  const currentUser = bootstrap?.user;
  const requestID = useRef(newRequestID());
  const available = members.filter((member) => !member.user.disabled);
  const preserveAssignee =
    task?.assignee &&
    !task.assigneeInProject &&
    !available.some((member) => member.user.id === task.assignee?.id);
  const initialAssignee = task
    ? task.assignee
      ? preserveAssignee
        ? "__keep__"
        : String(task.assignee.id)
      : ""
    : "";
  const [form, setForm] = useState({
    title: task?.title ?? "",
    description: task?.description ?? "",
    assigneeId: initialAssignee,
    dueDate: task?.dueDate ?? "",
    priority: task?.priority ?? "medium",
    status: task?.status ?? "todo",
  });
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [formError, setFormError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const [conflict, setConflict] = useState<{ latest: Task; diffs: FieldDiff[] } | null>(null);
  const [overwriting, setOverwriting] = useState(false);
  const create = useIdempotentCreate<Task>({
    onSuccess: async () => {
      await onSaved();
      onClose();
    },
    onError: (caught) => handleError(caught, "create"),
  });
  const saveDisabled = useSaveDisabled(saving || create.verifying);
  const [deleteOpen, setDeleteOpen] = useState(false);
  const [deleting, setDeleting] = useState(false);

  const conflictFields: DiffField<Task>[] = [
    { key: "title", label: "任务标题", value: (item) => item.title },
    { key: "description", label: "描述", value: (item) => item.description },
    {
      key: "assignee",
      label: "负责人",
      value: (item) => item.assignee?.id ?? null,
      format: (value, item) =>
        value === null ? "未指派" : (item.assignee?.displayName ?? `#${value}`),
    },
    { key: "dueDate", label: "截止日期", value: (item) => item.dueDate },
    {
      key: "priority",
      label: "优先级",
      value: (item) => item.priority,
      format: (value) =>
        priorityOptions.find((option) => option.value === value)?.label ?? String(value),
    },
    {
      key: "status",
      label: "状态",
      value: (item) => item.status,
      format: (value) =>
        statusOptions.find((option) => option.value === value)?.label ?? String(value),
    },
  ];

  function buildDiffs(latest: Task): FieldDiff[] {
    return diffFields(task ?? latest, latest, conflictFields);
  }

  function openConflict(latest: Task) {
    setConflict({ latest, diffs: buildDiffs(latest) });
  }

  function editPayload(baseVersion: number, onlyDirty: boolean): Record<string, unknown> {
    const payload: Record<string, unknown> = { baseVersion };
    const add = (key: string, value: unknown, changed: boolean) => {
      if (!onlyDirty || changed) {
        payload[key] = value;
      }
    };
    add("title", form.title.trim(), task?.title !== form.title.trim());
    add(
      "description",
      form.description.trim() || null,
      (task?.description ?? null) !== (form.description.trim() || null),
    );
    add("dueDate", form.dueDate || null, (task?.dueDate ?? null) !== (form.dueDate || null));
    add("priority", form.priority, task?.priority !== form.priority);
    add("status", form.status, task?.status !== form.status);
    if (form.assigneeId !== "__keep__") {
      const assignee = form.assigneeId ? Number(form.assigneeId) : null;
      add("assigneeId", assignee, (task?.assignee?.id ?? null) !== assignee);
    }
    return payload;
  }

  async function verifyTaskModification(baseVersion: number) {
    try {
      const latestProject = await apiFetch<{ tasks: Task[] }>(`/api/projects/${projectId}`);
      const latest = latestProject.tasks.find((item) => item.id === task?.id);
      if (!latest) {
        setFormError("该对象已被删除；当前输入已保留。");
        return;
      }
      const result = classifyModification(
        latest.version,
        latest.updatedBy.id,
        baseVersion,
        currentUser?.id ?? 0,
      );
      if (result === "saved") {
        await onSaved();
        onClose();
        return;
      }
      if (result === "conflict") {
        openConflict(latest);
        return;
      }
      setFormError("保存结果尚未确认，请稍后重试；表单内容已保留。");
    } catch (caught) {
      if (caught instanceof ApiError && caught.code === "NOT_FOUND") {
        const details = (caught.details ?? {}) as { trashedBy?: { displayName?: unknown } };
        const by = details.trashedBy?.displayName;
        setFormError(
          typeof by === "string"
            ? `该项目已被 ${by} 移入回收站`
            : "该对象已被删除；当前输入已保留。",
        );
        return;
      }
      setFormError("保存结果未知，暂时无法核实，请稍后重试；表单内容已保留。");
    }
  }

  function handleError(caught: unknown, mode: "create" | "edit" = "edit") {
    if (!(caught instanceof ApiError)) {
      setFormError("网络连接失败，请稍后重试。");
      return;
    }
    if (caught.code === "VERSION_CONFLICT") {
      const latest = (caught.details as { latest?: Task } | undefined)?.latest;
      if (latest) {
        openConflict(latest);
      } else {
        setFormError(caught.message);
      }
      return;
    }
    if (caught.code === "FORBIDDEN") {
      setFormError("你没有权限执行此操作；当前输入已保留。");
      return;
    }
    if (caught.code === "NOT_FOUND") {
      const details = (caught.details ?? {}) as { trashedBy?: { displayName?: unknown } };
      const by = details.trashedBy?.displayName;
      setFormError(
        typeof by === "string" ? `该项目已被 ${by} 移入回收站` : "该对象已被删除；当前输入已保留。",
      );
      return;
    }
    if (mode === "edit" && (caught.code === "TIMEOUT" || caught.code === "NETWORK_ERROR") && task) {
      void verifyTaskModification(task.version);
      return;
    }
    if (caught.code === "VALIDATION_FAILED") {
      const fields = parseFields(caught.details);
      if (Object.keys(fields).length > 0) {
        setErrors(fields);
        return;
      }
    }
    setFormError(caught.message);
  }

  async function overwrite() {
    if (!conflict || !task || overwriting) {
      return;
    }
    setOverwriting(true);
    setFormError(null);
    try {
      await apiFetch<Task>(`/api/tasks/${task.id}`, {
        method: "PATCH",
        body: JSON.stringify(editPayload(conflict.latest.version, true)),
      });
      await onSaved();
      onClose();
    } catch (caught) {
      handleError(caught, "edit");
    } finally {
      setOverwriting(false);
    }
  }

  async function discardConflict() {
    setConflict(null);
    await onSaved();
    onClose();
  }

  function update(field: keyof typeof form, value: string) {
    setForm((current) => ({ ...current, [field]: value }));
    setErrors((current) => {
      if (!current[field]) {
        return current;
      }
      const next = { ...current };
      delete next[field];
      return next;
    });
    setFormError(null);
  }

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (saving) {
      return;
    }
    const nextErrors: Record<string, string> = {};
    if (Array.from(form.title.trim()).length < 1 || Array.from(form.title.trim()).length > 200) {
      nextErrors.title = "任务标题需为 1–200 个字符";
    }
    if (Array.from(form.description).length > 4000) {
      nextErrors.description = "描述不能超过 4000 个字符";
    }
    if (form.dueDate && !/^\d{4}-\d{2}-\d{2}$/.test(form.dueDate)) {
      nextErrors.dueDate = "截止日期不合法";
    }
    if (Object.keys(nextErrors).length > 0) {
      setErrors(nextErrors);
      return;
    }
    setSaving(true);
    setFormError(null);
    if (!task) {
      const payload = {
        requestId: requestID.current,
        title: form.title.trim(),
        description: form.description.trim() || null,
        assigneeId: form.assigneeId ? Number(form.assigneeId) : null,
        dueDate: form.dueDate || null,
        priority: form.priority,
        status: form.status,
      };
      await create.run(() =>
        apiFetch<Task>(`/api/projects/${projectId}/tasks`, {
          method: "POST",
          body: JSON.stringify(payload),
        }),
      );
      setSaving(false);
      return;
    }
    try {
      await apiFetch<Task>(`/api/tasks/${task.id}`, {
        method: "PATCH",
        body: JSON.stringify(editPayload(task.version, false)),
      });
      await onSaved();
      onClose();
    } catch (caught) {
      handleError(caught, "edit");
    } finally {
      setSaving(false);
    }
  }

  async function deleteTask() {
    if (!task || deleting) {
      return;
    }
    setDeleting(true);
    setFormError(null);
    try {
      await apiFetch<void>(`/api/tasks/${task.id}`, { method: "DELETE" });
      setDeleteOpen(false);
      await onSaved();
      onClose();
    } catch (caught) {
      setFormError(caught instanceof ApiError ? caught.message : "网络连接失败，请稍后重试。");
    } finally {
      setDeleting(false);
    }
  }

  return (
    <div className="session-dialog-overlay">
      <section
        className="session-dialog task-dialog"
        role="dialog"
        aria-modal="true"
        aria-labelledby="task-dialog-title"
      >
        <header className="session-dialog-header member-dialog-header">
          <h2 id="task-dialog-title" className="session-dialog-title">
            {task ? "编辑任务" : "新建任务"}
          </h2>
          <button
            type="button"
            className="member-dialog-close"
            aria-label="关闭"
            disabled={create.verifying}
            onClick={onClose}
          >
            <X size={18} strokeWidth={1.75} aria-hidden="true" />
          </button>
        </header>
        <form className="project-form" onSubmit={(event) => void submit(event)} noValidate>
          <div className="session-dialog-body">
            {create.verifying ? (
              <div className="auth-notice auth-notice--warn" role="status" aria-live="polite">
                <TriangleAlert size={16} strokeWidth={1.75} aria-hidden="true" />
                <div className="auth-notice-stack">
                  <span className="weight-semibold">保存结果未知，正在核实…</span>
                  <span className="text-12">
                    网络请求超时，系统正凭唯一请求标识向服务端核实是否已创建成功，请勿关闭页面，避免重复写入。
                  </span>
                </div>
              </div>
            ) : null}
            <div className="form-grid">
              <div className="form-field form-field--full">
                <label className="form-label" htmlFor="task-title">
                  任务标题<span className="form-req">*</span>
                </label>
                <input
                  id="task-title"
                  className={`auth-input${errors.title ? " auth-input--error" : ""}`}
                  value={form.title}
                  onChange={(event) => update("title", event.target.value)}
                  autoFocus
                />
                {errors.title ? <p className="auth-field-error">{errors.title}</p> : null}
              </div>
              <div className="form-field">
                <label className="form-label" htmlFor="task-assignee">
                  负责人（仅项目启用成员）
                </label>
                <select
                  id="task-assignee"
                  className="auth-input"
                  value={form.assigneeId}
                  onChange={(event) => update("assigneeId", event.target.value)}
                >
                  <option value="">未指派</option>
                  {preserveAssignee && task?.assignee ? (
                    <option value="__keep__">
                      保持原值：{task.assignee.displayName}（已不在项目中）
                    </option>
                  ) : null}
                  {available.map((member) => (
                    <option key={member.user.id} value={member.user.id}>
                      {member.user.displayName}
                      {member.isOwner ? "（负责人）" : ""}
                    </option>
                  ))}
                </select>
                {errors.assigneeId ? <p className="auth-field-error">{errors.assigneeId}</p> : null}
              </div>
              <div className="form-field">
                <label className="form-label" htmlFor="task-due">
                  截止日期
                </label>
                <input
                  id="task-due"
                  className={`auth-input${errors.dueDate ? " auth-input--error" : ""}`}
                  type="date"
                  value={form.dueDate}
                  onChange={(event) => update("dueDate", event.target.value)}
                />
                {errors.dueDate ? <p className="auth-field-error">{errors.dueDate}</p> : null}
              </div>
              <div className="form-field">
                <label className="form-label" htmlFor="task-priority">
                  优先级
                </label>
                <select
                  id="task-priority"
                  className="auth-input"
                  value={form.priority}
                  onChange={(event) => update("priority", event.target.value)}
                >
                  {priorityOptions.map((option) => (
                    <option key={option.value} value={option.value}>
                      {option.label}
                    </option>
                  ))}
                </select>
              </div>
              <div className="form-field">
                <label className="form-label" htmlFor="task-status">
                  状态
                </label>
                <select
                  id="task-status"
                  className="auth-input"
                  value={form.status}
                  onChange={(event) => update("status", event.target.value)}
                >
                  {statusOptions.map((option) => (
                    <option key={option.value} value={option.value}>
                      {option.label}
                    </option>
                  ))}
                </select>
              </div>
              <div className="form-field form-field--full">
                <label className="form-label" htmlFor="task-description">
                  描述
                </label>
                <textarea
                  id="task-description"
                  className={`auth-input project-textarea${errors.description ? " auth-input--error" : ""}`}
                  value={form.description}
                  onChange={(event) => update("description", event.target.value)}
                  rows={5}
                />
                <div className="task-char-count">{Array.from(form.description).length} / 4000</div>
                {errors.description ? (
                  <p className="auth-field-error">{errors.description}</p>
                ) : null}
              </div>
            </div>
            {formError ? (
              <div className="auth-notice auth-notice--danger" role="alert">
                <TriangleAlert size={16} strokeWidth={1.75} aria-hidden="true" />
                <span>{formError}</span>
              </div>
            ) : null}
          </div>
          <footer className="session-dialog-footer member-dialog-footer">
            {task ? (
              <button
                type="button"
                className="auth-submit auth-submit--danger-outline task-delete-button"
                onClick={() => setDeleteOpen(true)}
              >
                <Trash2 size={14} strokeWidth={1.75} aria-hidden="true" />
                删除任务
              </button>
            ) : null}
            <span className="task-footer-spacer" />
            <button
              type="button"
              className="auth-submit auth-submit--secondary"
              disabled={create.verifying}
              onClick={onClose}
            >
              取消
            </button>
            <button type="submit" className="auth-submit" disabled={saveDisabled}>
              {saving || create.status === "saving" ? (
                <LoaderCircle
                  className="auth-spinner"
                  size={16}
                  strokeWidth={1.75}
                  aria-hidden="true"
                />
              ) : null}
              {create.verifying ? "正在核实…" : "保存任务"}
            </button>
          </footer>
        </form>
        {conflict ? (
          <ConflictDialog
            entityLabel="任务"
            updatedByName={conflict.latest.updatedBy.displayName}
            updatedAt={conflict.latest.updatedAt}
            diffs={conflict.diffs}
            overwriting={overwriting}
            onDiscard={() => void discardConflict()}
            onOverwrite={() => void overwrite()}
          />
        ) : null}
        {deleteOpen && task ? (
          <div className="session-dialog-overlay">
            <section
              className="session-dialog confirm-dialog"
              role="dialog"
              aria-modal="true"
              aria-labelledby="delete-task-title"
            >
              <header className="session-dialog-header">
                <h2 id="delete-task-title" className="session-dialog-title">
                  删除任务？
                </h2>
              </header>
              <div className="session-dialog-body">
                <p className="auth-copy">“{task.title}”删除后不可恢复。</p>
              </div>
              <footer className="session-dialog-footer">
                <button
                  type="button"
                  className="auth-submit auth-submit--secondary"
                  onClick={() => setDeleteOpen(false)}
                >
                  取消
                </button>
                <button
                  type="button"
                  className="auth-submit auth-submit--danger"
                  disabled={deleting}
                  onClick={() => void deleteTask()}
                >
                  删除任务
                </button>
              </footer>
            </section>
          </div>
        ) : null}
      </section>
    </div>
  );
}
