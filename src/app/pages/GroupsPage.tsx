import { useQuery, useQueryClient } from "@tanstack/react-query";
import {
  ArrowDown,
  ArrowUp,
  Check,
  CheckCircle2,
  Pencil,
  Plus,
  Trash2,
  TriangleAlert,
  X,
} from "lucide-react";
import { useMemo, useRef, useState, type FormEvent } from "react";

import { ApiError, apiFetch } from "@/api/client";
import type { Group, GroupListResponse, ProjectListResponse } from "@/api/types";
import { newRequestID } from "@/lib/id";
import { useSaveDisabled } from "@/realtime/connection-context";
import { useIdempotentCreate } from "../useIdempotentCreate";

function DeleteGroupDialog({
  group,
  groups,
  onClose,
  onDeleted,
}: {
  group: Group;
  groups: Group[];
  onClose: () => void;
  onDeleted: () => Promise<unknown>;
}) {
  const [moveTo, setMoveTo] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [projectCount, setProjectCount] = useState<number | null>(null);
  const [deleting, setDeleting] = useState(false);

  async function confirm() {
    setDeleting(true);
    setError(null);
    try {
      const query = moveTo ? `?moveTo=${encodeURIComponent(moveTo)}` : "";
      await apiFetch<void>(`/api/groups/${group.id}${query}`, { method: "DELETE" });
      await onDeleted();
      onClose();
    } catch (caught) {
      if (caught instanceof ApiError && caught.code === "RULE_VIOLATION") {
        const details = (caught.details ?? {}) as { rule?: unknown; projectCount?: unknown };
        if (details.rule === "group_has_projects") {
          const count = Number(details.projectCount);
          setProjectCount(Number.isFinite(count) ? count : null);
          setError("该分组下仍有项目，请选择迁移目标分组");
        } else if (details.rule === "last_group") {
          setError("至少保留 1 个分组，不能删除最后一个分组");
        } else {
          setError(caught.message);
        }
      } else {
        setError(caught instanceof ApiError ? caught.message : "网络连接失败，请稍后重试。");
      }
    } finally {
      setDeleting(false);
    }
  }

  return (
    <div className="session-dialog-overlay">
      <section
        className="session-dialog member-dialog member-dialog--small"
        role="dialog"
        aria-modal="true"
        aria-labelledby="delete-group-title"
      >
        <header className="session-dialog-header member-dialog-header">
          <h2 id="delete-group-title" className="session-dialog-title">
            删除分组“{group.name}”
          </h2>
          <button type="button" className="member-dialog-close" aria-label="关闭" onClick={onClose}>
            <X size={18} strokeWidth={1.75} aria-hidden="true" />
          </button>
        </header>
        <div className="session-dialog-body">
          <p className="session-dialog-copy">
            {projectCount !== null
              ? `该分组下仍有 ${projectCount} 个项目（含回收站）。删除前必须指定迁移目标分组。`
              : "删除前请确认该分组下的项目迁移目标；至少保留 1 个分组。"}
          </p>
          <div className="form-field">
            <label className="form-label" htmlFor="delete-group-target">
              将这些项目移入目标分组
            </label>
            <select
              id="delete-group-target"
              className="auth-input"
              value={moveTo}
              onChange={(event) => setMoveTo(event.target.value)}
            >
              <option value="">请选择目标分组</option>
              {groups
                .filter((item) => item.id !== group.id)
                .map((item) => (
                  <option key={item.id} value={item.id}>
                    {item.name}
                  </option>
                ))}
            </select>
          </div>
          {error ? (
            <div className="auth-notice auth-notice--danger" role="alert">
              <TriangleAlert size={16} strokeWidth={1.75} aria-hidden="true" />
              <span>{error}</span>
            </div>
          ) : null}
        </div>
        <footer className="session-dialog-footer member-dialog-footer">
          <button
            type="button"
            className="auth-submit auth-submit--secondary"
            onClick={onClose}
            autoFocus
          >
            取消
          </button>
          <button
            type="button"
            className="auth-submit auth-submit--danger"
            disabled={deleting}
            onClick={() => void confirm()}
          >
            {deleting ? "正在删除…" : "迁移项目并删除分组"}
          </button>
        </footer>
      </section>
    </div>
  );
}

export function GroupsPage() {
  const queryClient = useQueryClient();
  const [newName, setNewName] = useState("");
  const [editing, setEditing] = useState<Group | null>(null);
  const [editName, setEditName] = useState("");
  const [deleting, setDeleting] = useState<Group | null>(null);
  const [message, setMessage] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const requestID = useRef(newRequestID());
  const create = useIdempotentCreate<Group>({
    onSuccess: async () => {
      setNewName("");
      requestID.current = newRequestID();
      await refresh();
      setMessage("分组已新增");
    },
    onError: (caught) => {
      if (caught instanceof ApiError && caught.code === "NAME_TAKEN") {
        setError("该分组名已被使用");
      } else {
        setError(caught instanceof ApiError ? caught.message : "网络连接失败，请稍后重试。");
      }
    },
  });
  const saveDisabled = useSaveDisabled(busy || create.verifying);
  const query = useQuery<GroupListResponse>({
    queryKey: ["groups"],
    queryFn: () => apiFetch<GroupListResponse>("/api/groups"),
  });
  const projects = useQuery<ProjectListResponse>({
    queryKey: ["projects"],
    queryFn: () => apiFetch<ProjectListResponse>("/api/projects"),
  });
  const groups = query.data?.items ?? [];
  const projectCounts = useMemo(() => {
    const counts = new Map<number, number>();
    for (const project of projects.data?.items ?? []) {
      counts.set(project.groupId, (counts.get(project.groupId) ?? 0) + 1);
    }
    return counts;
  }, [projects.data]);

  async function refresh() {
    await queryClient.invalidateQueries({ queryKey: ["groups"] });
  }

  async function addGroup(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (busy) {
      return;
    }
    const name = newName.trim();
    if (Array.from(name).length < 1 || Array.from(name).length > 20) {
      setError("分组名需为 1–20 个字符");
      return;
    }
    setBusy(true);
    setError(null);
    setMessage(null);
    await create.run(() =>
      apiFetch<Group>("/api/groups", {
        method: "POST",
        body: JSON.stringify({ requestId: requestID.current, name }),
      }),
    );
    setBusy(false);
  }

  async function saveRename(group: Group) {
    const name = editName.trim();
    if (Array.from(name).length < 1 || Array.from(name).length > 20) {
      setError("分组名需为 1–20 个字符");
      return;
    }
    setBusy(true);
    setError(null);
    setMessage(null);
    try {
      await apiFetch<Group>(`/api/groups/${group.id}`, {
        method: "PATCH",
        body: JSON.stringify({ baseVersion: group.version, name }),
      });
      setEditing(null);
      await refresh();
      setMessage("分组已重命名");
    } catch (caught) {
      if (caught instanceof ApiError && caught.code === "VERSION_CONFLICT") {
        setError("分组已被他人修改，请刷新后重试");
      } else if (caught instanceof ApiError && caught.code === "NAME_TAKEN") {
        setError("该分组名已被使用");
      } else {
        setError(caught instanceof ApiError ? caught.message : "网络连接失败，请稍后重试。");
      }
    } finally {
      setBusy(false);
    }
  }

  async function move(index: number, direction: -1 | 1) {
    const target = index + direction;
    if (target < 0 || target >= groups.length || busy) {
      return;
    }
    const ids = groups.map((group) => group.id);
    const current = ids[index]!;
    ids[index] = ids[target]!;
    ids[target] = current;
    setBusy(true);
    setError(null);
    setMessage(null);
    try {
      await apiFetch<GroupListResponse>("/api/groups/order", {
        method: "PUT",
        body: JSON.stringify({ ids }),
      });
      await refresh();
      setMessage("分组顺序已更新");
    } catch (caught) {
      setError(caught instanceof ApiError ? caught.message : "网络连接失败，请稍后重试。");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="groups-page">
      <form className="group-add-card" onSubmit={addGroup} noValidate>
        <div className="form-field">
          <label className="form-label" htmlFor="new-group-input">
            新增分组名称（1–20 字符，色标按顺序自动分配）
          </label>
          <input
            id="new-group-input"
            className="auth-input"
            disabled={create.verifying}
            value={newName}
            onChange={(event) => {
              setNewName(event.target.value);
              setError(null);
              setMessage(null);
            }}
            placeholder="例如：基础设施专项"
          />
        </div>
        <button type="submit" className="auth-submit" disabled={saveDisabled}>
          <Plus size={16} strokeWidth={1.75} aria-hidden="true" />
          {create.verifying ? "正在核实…" : "新增分组"}
        </button>
      </form>

      {create.verifying ? (
        <div className="auth-notice auth-notice--warn" role="status" aria-live="polite">
          <span>
            保存结果未知，正在核实… 网络请求超时，系统正凭唯一请求标识向服务端核实是否已创建成功。
          </span>
        </div>
      ) : null}
      {message ? (
        <div className="auth-notice auth-notice--success" role="status">
          <CheckCircle2 size={16} strokeWidth={1.75} aria-hidden="true" />
          <span>{message}</span>
        </div>
      ) : null}
      {error ? (
        <div className="auth-notice auth-notice--danger" role="alert">
          <TriangleAlert size={16} strokeWidth={1.75} aria-hidden="true" />
          <span>{error}</span>
        </div>
      ) : null}

      <div className="member-table-wrap">
        <table className="member-table group-table" aria-label="分组管理列表">
          <thead>
            <tr>
              <th>顺序与色标</th>
              <th>分组名称</th>
              <th className="col-num">关联项目（未删除）</th>
              <th>调整顺序</th>
              <th>操作</th>
            </tr>
          </thead>
          <tbody>
            {query.isLoading ? (
              <tr>
                <td colSpan={5} className="member-empty">
                  正在加载分组…
                </td>
              </tr>
            ) : null}
            {query.isError ? (
              <tr>
                <td colSpan={5} className="member-empty">
                  无法加载分组，请稍后重试。
                </td>
              </tr>
            ) : null}
            {groups.map((group, index) => (
              <tr key={group.id}>
                <td>
                  <span className="group-order mono">
                    <span
                      className={`group-dot group-dot--${(index % 6) + 1}`}
                      aria-hidden="true"
                    />
                    #{group.sortOrder}
                  </span>
                </td>
                <td>
                  {editing?.id === group.id ? (
                    <div className="group-rename-row">
                      <input
                        className="auth-input"
                        value={editName}
                        onChange={(event) => setEditName(event.target.value)}
                        aria-label="重命名分组"
                        autoFocus
                      />
                      <button
                        type="button"
                        className="auth-submit auth-submit--small"
                        disabled={busy}
                        onClick={() => void saveRename(group)}
                      >
                        <Check size={14} strokeWidth={1.75} aria-hidden="true" />
                        保存
                      </button>
                      <button
                        type="button"
                        className="auth-submit auth-submit--secondary auth-submit--small"
                        onClick={() => setEditing(null)}
                      >
                        取消
                      </button>
                    </div>
                  ) : (
                    <span className="group-name">{group.name}</span>
                  )}
                </td>
                <td className="mono col-num">{projectCounts.get(group.id) ?? 0}</td>
                <td>
                  <div className="group-move">
                    <button
                      type="button"
                      className="auth-submit auth-submit--secondary auth-submit--small"
                      aria-label="上移"
                      disabled={index === 0 || busy}
                      onClick={() => void move(index, -1)}
                    >
                      <ArrowUp size={14} strokeWidth={1.75} aria-hidden="true" />
                    </button>
                    <button
                      type="button"
                      className="auth-submit auth-submit--secondary auth-submit--small"
                      aria-label="下移"
                      disabled={index === groups.length - 1 || busy}
                      onClick={() => void move(index, 1)}
                    >
                      <ArrowDown size={14} strokeWidth={1.75} aria-hidden="true" />
                    </button>
                  </div>
                </td>
                <td>
                  <div className="group-actions">
                    <button
                      type="button"
                      className="auth-submit auth-submit--secondary auth-submit--small"
                      onClick={() => {
                        setEditing(group);
                        setEditName(group.name);
                        setError(null);
                        setMessage(null);
                      }}
                    >
                      <Pencil size={14} strokeWidth={1.75} aria-hidden="true" />
                      重命名
                    </button>
                    <button
                      type="button"
                      className="auth-submit auth-submit--danger-outline auth-submit--small"
                      disabled={groups.length <= 1}
                      title={groups.length <= 1 ? "至少保留 1 个分组" : undefined}
                      onClick={() => {
                        setDeleting(group);
                        setError(null);
                        setMessage(null);
                      }}
                    >
                      <Trash2 size={14} strokeWidth={1.75} aria-hidden="true" />
                      删除…
                    </button>
                  </div>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>

      {deleting ? (
        <DeleteGroupDialog
          group={deleting}
          groups={groups}
          onClose={() => setDeleting(null)}
          onDeleted={refresh}
        />
      ) : null}
    </div>
  );
}
