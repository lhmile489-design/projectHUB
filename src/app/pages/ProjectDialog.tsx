import { useQuery } from "@tanstack/react-query";
import { LoaderCircle, TriangleAlert, X } from "lucide-react";
import { useRef, useState, type FormEvent } from "react";

import { ApiError, apiFetch } from "@/api/client";
import { statusForProgress } from "@/app/projectProgress";
import type {
  DirectoryResponse,
  GroupListResponse,
  ProjectDetail,
  ProjectStatus,
} from "@/api/types";
import { useAuth } from "@/auth/auth-context";
import { useSaveDisabled } from "@/realtime/connection-context";
import { newRequestID } from "@/lib/id";
import { ConflictDialog } from "../ConflictDialog";
import { classifyModification, diffFields, type DiffField, type FieldDiff } from "../conflict";
import { useIdempotentCreate } from "../useIdempotentCreate";

interface ProjectForm {
  name: string;
  groupId: string;
  status: ProjectStatus;
  ownerId: string;
  startDate: string;
  dueDate: string;
  progress: string;
  description: string;
  link: string;
  tags: string;
}

const statusOptions: { value: ProjectStatus; label: string }[] = [
  { value: "active", label: "进行中" },
  { value: "pending", label: "待启动" },
  { value: "blocked", label: "阻塞" },
  { value: "paused", label: "暂停" },
  { value: "done", label: "已完成" },
];

function addDays(date: string, days: number): string {
  const value = new Date(`${date}T00:00:00`);
  value.setDate(value.getDate() + days);
  return `${value.getFullYear()}-${String(value.getMonth() + 1).padStart(2, "0")}-${String(value.getDate()).padStart(2, "0")}`;
}

function splitTags(value: string): string[] {
  const seen = new Set<string>();
  const tags: string[] = [];
  for (const raw of value.split(/[,，]/)) {
    const tag = raw.trim();
    if (!tag) {
      continue;
    }
    const key = tag.toLowerCase();
    if (seen.has(key)) {
      continue;
    }
    seen.add(key);
    tags.push(tag);
  }
  return tags;
}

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

export function ProjectDialog({
  project,
  onClose,
  onSaved,
}: {
  project?: ProjectDetail;
  onClose: () => void;
  onSaved: () => Promise<unknown>;
}) {
  const { bootstrap } = useAuth();
  const today = bootstrap?.today ?? "";
  const currentUser = bootstrap?.user;
  const isEdit = Boolean(project);
  const requestID = useRef(newRequestID());
  const [form, setForm] = useState<ProjectForm>({
    name: project?.name ?? "",
    groupId: project ? String(project.groupId) : "",
    status: project?.status ?? "active",
    ownerId: project ? String(project.owner.id) : currentUser ? String(currentUser.id) : "",
    startDate: project?.startDate ?? today,
    dueDate: project?.dueDate ?? (today ? addDays(today, 14) : ""),
    progress: String(project?.progress ?? 0),
    description: project?.description ?? "",
    link: project?.link ?? "",
    tags: project?.tags.join(", ") ?? "",
  });
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [formError, setFormError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const [conflict, setConflict] = useState<{ latest: ProjectDetail; diffs: FieldDiff[] } | null>(
    null,
  );
  const [overwriting, setOverwriting] = useState(false);
  const [openTaskCount, setOpenTaskCount] = useState<number | null>(null);
  const groups = useQuery<GroupListResponse>({
    queryKey: ["groups"],
    queryFn: () => apiFetch<GroupListResponse>("/api/groups"),
  });
  const directory = useQuery<DirectoryResponse>({
    queryKey: ["directory"],
    queryFn: () => apiFetch<DirectoryResponse>("/api/directory"),
  });
  const defaultGroupId = project
    ? String(project.groupId)
    : groups.data?.items[0]
      ? String(groups.data.items[0].id)
      : "";
  const groupValue = form.groupId || defaultGroupId;
  const create = useIdempotentCreate<ProjectDetail>({
    onSuccess: async () => {
      await onSaved();
      onClose();
    },
    onError: (caught) => handleError(caught, "create"),
  });
  const saveDisabled = useSaveDisabled(saving || create.verifying);
  const conflictFields: DiffField<ProjectDetail>[] = [
    { key: "name", label: "项目名称", value: (item) => item.name },
    {
      key: "group",
      label: "分组",
      value: (item) => item.groupId,
      format: (value) =>
        groups.data?.items.find((group) => group.id === Number(value))?.name ?? `#${value}`,
    },
    {
      key: "status",
      label: "状态",
      value: (item) => item.status,
      format: (value) =>
        statusOptions.find((option) => option.value === value)?.label ?? String(value),
    },
    {
      key: "owner",
      label: "负责人",
      value: (item) => item.owner.id,
      format: (value, item) =>
        item.owner.id === Number(value) ? item.owner.displayName : `#${value}`,
    },
    { key: "startDate", label: "开始日期", value: (item) => item.startDate },
    { key: "dueDate", label: "截止日期", value: (item) => item.dueDate },
    { key: "progress", label: "整体进度", value: (item) => item.progress },
    { key: "description", label: "说明", value: (item) => item.description },
    { key: "link", label: "链接", value: (item) => item.link },
    { key: "tags", label: "标签", value: (item) => item.tags },
  ];

  function buildDiffs(latest: ProjectDetail): FieldDiff[] {
    return diffFields(project ?? latest, latest, conflictFields);
  }

  function openConflict(latest: ProjectDetail) {
    setConflict({ latest, diffs: buildDiffs(latest) });
  }

  function editPayload(baseVersion: number, onlyDirty: boolean): Record<string, unknown> {
    const payload: Record<string, unknown> = { baseVersion };
    const tags = splitTags(form.tags);
    const progress = Number(form.progress);
    const add = (key: string, value: unknown, changed: boolean) => {
      if (!onlyDirty || changed) {
        payload[key] = value;
      }
    };
    add("name", form.name.trim(), project?.name !== form.name.trim());
    add("groupId", Number(groupValue), project?.groupId !== Number(groupValue));
    add("status", form.status, project?.status !== form.status);
    add("ownerId", Number(form.ownerId), project?.owner.id !== Number(form.ownerId));
    add(
      "startDate",
      form.startDate || null,
      (project?.startDate ?? null) !== (form.startDate || null),
    );
    add("dueDate", form.dueDate || null, (project?.dueDate ?? null) !== (form.dueDate || null));
    add("progress", progress, project?.progress !== progress);
    add(
      "description",
      form.description.trim() || null,
      (project?.description ?? null) !== (form.description.trim() || null),
    );
    add("link", form.link.trim() || null, (project?.link ?? null) !== (form.link.trim() || null));
    add("tags", tags, JSON.stringify(project?.tags ?? []) !== JSON.stringify(tags));
    return payload;
  }

  async function verifyProjectModification(baseVersion: number) {
    if (!project || !currentUser) {
      return;
    }
    try {
      const latest = await apiFetch<ProjectDetail>(`/api/projects/${project.id}`);
      const result = classifyModification(
        latest.version,
        latest.updatedBy.id,
        baseVersion,
        currentUser.id,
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
        setFormError(typeof by === "string" ? `该项目已被 ${by} 移入回收站` : "该对象已被删除");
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
    if (caught.code === "NEEDS_CONFIRM") {
      const details = (caught.details ?? {}) as { openTaskCount?: unknown };
      const count = Number(details.openTaskCount);
      setOpenTaskCount(Number.isFinite(count) ? count : 0);
      return;
    }
    if (caught.code === "NAME_TAKEN") {
      setErrors({ name: "已有同名项目" });
      return;
    }
    if (caught.code === "VERSION_CONFLICT") {
      const latest = (caught.details as { latest?: ProjectDetail } | undefined)?.latest;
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
    if (
      mode === "edit" &&
      (caught.code === "TIMEOUT" || caught.code === "NETWORK_ERROR") &&
      project
    ) {
      void verifyProjectModification(project.version);
      return;
    }
    if (caught.code === "RULE_VIOLATION") {
      const rule = (caught.details as { rule?: unknown } | undefined)?.rule;
      setFormError(rule === "owner_not_member" ? "负责人必须是项目成员" : caught.message);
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
    if (!conflict || !project || overwriting) {
      return;
    }
    setOverwriting(true);
    setFormError(null);
    try {
      await apiFetch<ProjectDetail>(`/api/projects/${project.id}`, {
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

  function update(field: keyof ProjectForm, value: string) {
    setForm((current) => {
      const next = { ...current, [field]: value };
      const progress = Number(value);
      if (field === "progress" && value !== "" && Number.isInteger(progress)) {
        next.status = statusForProgress(current.status, progress);
      }
      if (field === "status" && value === "done") {
        next.progress = "100";
      }
      return next;
    });
    setErrors((current) => {
      if (!current[field]) {
        return current;
      }
      const next = { ...current };
      delete next[field];
      return next;
    });
    setFormError(null);
    setOpenTaskCount(null);
  }

  async function submit(event: FormEvent<HTMLFormElement>, confirmOpenTasks = false) {
    event.preventDefault();
    if (saving) {
      return;
    }
    const next: Record<string, string> = {};
    if (Array.from(form.name.trim()).length < 1 || Array.from(form.name.trim()).length > 100) {
      next.name = "项目名需为 1–100 个字符";
    }
    if (!groupValue) {
      next.groupId = "请选择分组";
    }
    if (!form.ownerId) {
      next.ownerId = "请选择负责人";
    }
    if (form.startDate && form.dueDate && form.dueDate < form.startDate) {
      next.dueDate = "截止日期不能早于开始日期";
    }
    const progress = Number(form.progress);
    if (!Number.isInteger(progress) || progress < 0 || progress > 100) {
      next.progress = "进度需为 0–100 的整数";
    }
    if (form.link.trim() && !/^https?:\/\//i.test(form.link.trim())) {
      next.link = "链接只允许 http:// 或 https://";
    }
    const tags = splitTags(form.tags);
    if (tags.length > 20) {
      next.tags = "标签最多 20 个";
    } else if (tags.some((tag) => Array.from(tag).length < 1 || Array.from(tag).length > 20)) {
      next.tags = "每个标签需为 1–20 个字符";
    }
    if (Object.keys(next).length > 0) {
      setErrors(next);
      return;
    }

    setSaving(true);
    setFormError(null);
    const payload = {
      name: form.name.trim(),
      groupId: Number(groupValue),
      status: form.status,
      ownerId: Number(form.ownerId),
      startDate: form.startDate || null,
      dueDate: form.dueDate || null,
      progress,
      description: form.description.trim() || null,
      link: form.link.trim() || null,
      tags,
    };
    if (!project) {
      await create.run(() =>
        apiFetch<ProjectDetail>("/api/projects", {
          method: "POST",
          body: JSON.stringify({ ...payload, requestId: requestID.current }),
        }),
      );
      setSaving(false);
      return;
    }
    try {
      await apiFetch<ProjectDetail>(`/api/projects/${project.id}`, {
        method: "PATCH",
        body: JSON.stringify({
          ...editPayload(project.version, false),
          confirmOpenTasks,
        }),
      });
      await onSaved();
      onClose();
    } catch (caught) {
      handleError(caught, "edit");
    } finally {
      setSaving(false);
    }
  }

  const ownerOptions = (directory.data?.items ?? []).filter(
    (entry) => !entry.disabled || String(entry.id) === form.ownerId,
  );

  return (
    <div className="session-dialog-overlay">
      <section
        className="session-dialog project-dialog"
        role="dialog"
        aria-modal="true"
        aria-labelledby="project-dialog-title"
      >
        <header className="session-dialog-header member-dialog-header">
          <h2 id="project-dialog-title" className="session-dialog-title">
            {isEdit ? "编辑项目" : "新建项目"}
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
            <>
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
                  <label className="form-label" htmlFor="project-name">
                    项目名称<span className="form-req">*</span>
                  </label>
                  <input
                    id="project-name"
                    className={`auth-input${errors.name ? " auth-input--error" : ""}`}
                    value={form.name}
                    onChange={(event) => update("name", event.target.value)}
                    aria-invalid={errors.name ? "true" : undefined}
                    autoFocus
                  />
                  {errors.name ? <p className="auth-field-error">{errors.name}</p> : null}
                </div>
                <div className="form-field">
                  <label className="form-label" htmlFor="project-group">
                    分组<span className="form-req">*</span>
                  </label>
                  <select
                    id="project-group"
                    className="auth-input"
                    value={groupValue}
                    onChange={(event) => update("groupId", event.target.value)}
                  >
                    <option value="">请选择分组</option>
                    {(groups.data?.items ?? []).map((group) => (
                      <option key={group.id} value={group.id}>
                        {group.name}
                      </option>
                    ))}
                  </select>
                  {errors.groupId ? <p className="auth-field-error">{errors.groupId}</p> : null}
                </div>
                <div className="form-field">
                  <label className="form-label" htmlFor="project-status">
                    状态
                  </label>
                  <select
                    id="project-status"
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
                <div className="form-field">
                  <label className="form-label" htmlFor="project-owner">
                    负责人<span className="form-req">*</span>
                  </label>
                  <select
                    id="project-owner"
                    className="auth-input"
                    value={form.ownerId}
                    onChange={(event) => update("ownerId", event.target.value)}
                  >
                    <option value="">请选择负责人</option>
                    {ownerOptions.map((entry) => (
                      <option key={entry.id} value={entry.id}>
                        {entry.displayName}
                        {entry.disabled ? "（已停用）" : ""}
                      </option>
                    ))}
                  </select>
                  {errors.ownerId ? <p className="auth-field-error">{errors.ownerId}</p> : null}
                </div>
                <div className="form-field">
                  <label className="form-label" htmlFor="project-start">
                    开始日期
                  </label>
                  <input
                    id="project-start"
                    className="auth-input"
                    type="date"
                    value={form.startDate}
                    onChange={(event) => update("startDate", event.target.value)}
                  />
                </div>
                <div className="form-field">
                  <label className="form-label" htmlFor="project-due">
                    截止日期
                  </label>
                  <input
                    id="project-due"
                    className={`auth-input${errors.dueDate ? " auth-input--error" : ""}`}
                    type="date"
                    value={form.dueDate}
                    onChange={(event) => update("dueDate", event.target.value)}
                    aria-invalid={errors.dueDate ? "true" : undefined}
                  />
                  {errors.dueDate ? <p className="auth-field-error">{errors.dueDate}</p> : null}
                </div>
                <div className="form-field">
                  <label className="form-label" htmlFor="project-progress">
                    进度（%）
                  </label>
                  <input
                    id="project-progress"
                    className={`auth-input${errors.progress ? " auth-input--error" : ""}`}
                    type="number"
                    min={0}
                    max={100}
                    value={form.progress}
                    onChange={(event) => update("progress", event.target.value)}
                    aria-invalid={errors.progress ? "true" : undefined}
                  />
                  {errors.progress ? <p className="auth-field-error">{errors.progress}</p> : null}
                </div>
                <div className="form-field">
                  <label className="form-label" htmlFor="project-link">
                    链接
                  </label>
                  <input
                    id="project-link"
                    className={`auth-input${errors.link ? " auth-input--error" : ""}`}
                    value={form.link}
                    onChange={(event) => update("link", event.target.value)}
                    placeholder="https://"
                    aria-invalid={errors.link ? "true" : undefined}
                  />
                  {errors.link ? <p className="auth-field-error">{errors.link}</p> : null}
                </div>
                <div className="form-field form-field--full">
                  <label className="form-label" htmlFor="project-tags">
                    标签（逗号分隔）
                  </label>
                  <input
                    id="project-tags"
                    className={`auth-input${errors.tags ? " auth-input--error" : ""}`}
                    value={form.tags}
                    onChange={(event) => update("tags", event.target.value)}
                    aria-invalid={errors.tags ? "true" : undefined}
                  />
                  {errors.tags ? <p className="auth-field-error">{errors.tags}</p> : null}
                </div>
                <div className="form-field form-field--full">
                  <label className="form-label" htmlFor="project-description">
                    说明
                  </label>
                  <textarea
                    id="project-description"
                    className="auth-input project-textarea"
                    value={form.description}
                    onChange={(event) => update("description", event.target.value)}
                    rows={4}
                  />
                </div>
              </div>
              {openTaskCount !== null ? (
                <div className="auth-notice auth-notice--warn" role="alert">
                  <TriangleAlert size={16} strokeWidth={1.75} aria-hidden="true" />
                  <span>
                    还有 {openTaskCount} 个未完成任务，仍要标记完成吗？确认后项目完成、进度设为
                    100%。
                  </span>
                </div>
              ) : null}
              {formError ? (
                <div className="auth-notice auth-notice--danger" role="alert">
                  <TriangleAlert size={16} strokeWidth={1.75} aria-hidden="true" />
                  <span>{formError}</span>
                </div>
              ) : null}
            </>
          </div>
          <footer className="session-dialog-footer member-dialog-footer">
            <button
              type="button"
              className="auth-submit auth-submit--secondary"
              disabled={create.verifying}
              onClick={onClose}
            >
              取消
            </button>
            <button
              type="submit"
              className="auth-submit"
              disabled={saveDisabled}
              onClick={(event) => {
                if (openTaskCount !== null) {
                  event.preventDefault();
                  void submit(event as unknown as FormEvent<HTMLFormElement>, true);
                }
              }}
            >
              {saving || create.status === "saving" ? (
                <LoaderCircle
                  className="auth-spinner"
                  size={16}
                  strokeWidth={1.75}
                  aria-hidden="true"
                />
              ) : null}
              {create.verifying
                ? "正在核实…"
                : openTaskCount !== null
                  ? "仍要标记完成"
                  : isEdit
                    ? "保存修改"
                    : "创建项目"}
            </button>
          </footer>
        </form>
      </section>
      {conflict ? (
        <ConflictDialog
          entityLabel="项目"
          updatedByName={conflict.latest.updatedBy.displayName}
          updatedAt={conflict.latest.updatedAt}
          diffs={conflict.diffs}
          overwriting={overwriting}
          onDiscard={() => void discardConflict()}
          onOverwrite={() => void overwrite()}
        />
      ) : null}
    </div>
  );
}
