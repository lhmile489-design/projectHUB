import { useQuery, useQueryClient } from "@tanstack/react-query";
import { LoaderCircle, RotateCcw, Trash2, TriangleAlert } from "lucide-react";
import { useState, type FormEvent } from "react";

import { ApiError, apiFetch } from "@/api/client";
import type { ProjectDetail, TrashItem, TrashListResponse } from "@/api/types";
import { useSaveDisabled } from "@/realtime/connection-context";

function formatTime(value: string): string {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) {
    return "—";
  }
  return `${date.getFullYear()}-${String(date.getMonth() + 1).padStart(2, "0")}-${String(date.getDate()).padStart(2, "0")} ${String(date.getHours()).padStart(2, "0")}:${String(date.getMinutes()).padStart(2, "0")}`;
}

function daysTone(days: number): string {
  if (days <= 3) {
    return "badge badge--danger mono";
  }
  if (days <= 7) {
    return "badge badge--warn mono";
  }
  return "badge badge--neutral mono";
}

export function TrashPage() {
  const queryClient = useQueryClient();
  const trash = useQuery<TrashListResponse>({
    queryKey: ["trash"],
    queryFn: () => apiFetch<TrashListResponse>("/api/trash"),
  });
  const [busyID, setBusyID] = useState<number | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [message, setMessage] = useState<string | null>(null);
  const [renameTarget, setRenameTarget] = useState<TrashItem | null>(null);
  const [renameName, setRenameName] = useState("");
  const [renameError, setRenameError] = useState<string | null>(null);
  const [purgeTarget, setPurgeTarget] = useState<TrashItem | null>(null);
  const saveDisabled = useSaveDisabled(busyID !== null);

  async function refresh() {
    await queryClient.invalidateQueries({ queryKey: ["trash"] });
    await queryClient.invalidateQueries({ queryKey: ["projects"] });
    await queryClient.invalidateQueries({ queryKey: ["overview"] });
    await queryClient.invalidateQueries({ queryKey: ["groups"] });
  }

  async function restore(item: TrashItem, newName?: string) {
    if (busyID !== null) {
      return;
    }
    setBusyID(item.id);
    setError(null);
    setMessage(null);
    setRenameError(null);
    try {
      await apiFetch<ProjectDetail>(`/api/trash/${item.id}/restore`, {
        method: "POST",
        body: JSON.stringify(newName === undefined ? {} : { newName }),
      });
      setRenameTarget(null);
      setMessage(`项目“${newName ?? item.name}”已恢复`);
      await refresh();
    } catch (caught) {
      if (caught instanceof ApiError && caught.code === "NAME_TAKEN") {
        setRenameTarget(item);
        setRenameName(`${item.name}（恢复）`);
        return;
      }
      setError(caught instanceof ApiError ? caught.message : "网络连接失败，请稍后重试。");
    } finally {
      setBusyID(null);
    }
  }

  async function submitRename(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!renameTarget) {
      return;
    }
    const name = renameName.trim();
    if (Array.from(name).length < 1 || Array.from(name).length > 100) {
      setRenameError("项目名需为 1–100 个字符");
      return;
    }
    await restore(renameTarget, name);
  }

  async function purge() {
    if (!purgeTarget || busyID !== null) {
      return;
    }
    setBusyID(purgeTarget.id);
    setError(null);
    setMessage(null);
    try {
      await apiFetch<void>(`/api/trash/${purgeTarget.id}`, { method: "DELETE" });
      setMessage(`项目“${purgeTarget.name}”已彻底删除`);
      setPurgeTarget(null);
      await refresh();
    } catch (caught) {
      setError(caught instanceof ApiError ? caught.message : "网络连接失败，请稍后重试。");
    } finally {
      setBusyID(null);
    }
  }

  const items = trash.data?.items ?? [];
  return (
    <div className="trash-page">
      <div className="page-header">
        <div className="page-title-group">
          <h1 className="page-title">回收站</h1>
          <span className="page-subtitle">
            移入满 30 天后系统自动彻底删除 · 全员可查看去向，负责人或管理员可恢复
          </span>
        </div>
      </div>

      {error ? (
        <div className="auth-notice auth-notice--danger" role="alert">
          <TriangleAlert size={16} strokeWidth={1.75} aria-hidden="true" />
          <span>{error}</span>
        </div>
      ) : null}
      {message ? (
        <div className="auth-notice auth-notice--ok" role="status">
          {message}
        </div>
      ) : null}

      {trash.isLoading ? <p className="auth-copy">正在加载回收站…</p> : null}
      {trash.isError ? (
        <div className="auth-notice auth-notice--danger" role="alert">
          无法加载回收站，请稍后重试。
        </div>
      ) : null}
      {trash.isSuccess && items.length === 0 ? (
        <div className="trash-empty">
          <Trash2 size={28} strokeWidth={1.5} aria-hidden="true" />
          <p className="auth-copy">回收站为空</p>
        </div>
      ) : null}
      {items.length > 0 ? (
        <div className="member-table-wrap">
          <table className="member-table trash-table" aria-label="回收站项目列表">
            <thead>
              <tr>
                <th>项目名</th>
                <th>分组</th>
                <th>原负责人</th>
                <th>移入人</th>
                <th>移入时间</th>
                <th>剩余保留天数</th>
                <th>操作</th>
              </tr>
            </thead>
            <tbody>
              {items.map((item) => (
                <tr key={item.id}>
                  <td>
                    <span className="weight-medium">{item.name}</span>
                  </td>
                  <td>{item.group.name}</td>
                  <td>
                    <span className="user-chip">
                      <span
                        className={`avatar avatar--${((item.owner.id - 1) % 6) + 1}`}
                        aria-hidden="true"
                      >
                        {Array.from(item.owner.displayName)[0] ?? "?"}
                      </span>
                      <span className="truncate">{item.owner.displayName}</span>
                    </span>
                  </td>
                  <td>
                    <span className="user-chip">
                      <span
                        className={`avatar avatar--${((item.trashedBy.id - 1) % 6) + 1}`}
                        aria-hidden="true"
                      >
                        {Array.from(item.trashedBy.displayName)[0] ?? "?"}
                      </span>
                      <span className="truncate">{item.trashedBy.displayName}</span>
                    </span>
                  </td>
                  <td className="mono">{formatTime(item.trashedAt)}</td>
                  <td>
                    <span className={daysTone(item.daysLeft)}>剩余 {item.daysLeft} 天</span>
                  </td>
                  <td>
                    {item.canRestore || item.canPurge ? (
                      <div className="member-actions">
                        {item.canRestore ? (
                          <button
                            type="button"
                            className="auth-submit auth-submit--secondary auth-submit--small"
                            disabled={saveDisabled}
                            onClick={() => void restore(item)}
                          >
                            <RotateCcw size={14} strokeWidth={1.75} aria-hidden="true" />
                            恢复
                          </button>
                        ) : null}
                        {item.canPurge ? (
                          <button
                            type="button"
                            className="auth-submit auth-submit--danger-outline auth-submit--small"
                            disabled={saveDisabled}
                            onClick={() => setPurgeTarget(item)}
                          >
                            <Trash2 size={14} strokeWidth={1.75} aria-hidden="true" />
                            彻底删除
                          </button>
                        ) : null}
                      </div>
                    ) : (
                      <span className="drawer-muted">仅负责人或管理员可操作</span>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      ) : null}

      {renameTarget ? (
        <div className="session-dialog-overlay">
          <section
            className="session-dialog confirm-dialog"
            role="dialog"
            aria-modal="true"
            aria-labelledby="restore-rename-title"
          >
            <header className="session-dialog-header">
              <h2 id="restore-rename-title" className="session-dialog-title">
                恢复项目遇到同名
              </h2>
            </header>
            <form onSubmit={(event) => void submitRename(event)} noValidate>
              <div className="session-dialog-body">
                <p className="auth-copy">
                  当前已有同名项目“{renameTarget.name}”，请修改名称后再恢复。
                </p>
                <div className="form-field">
                  <label className="form-label" htmlFor="restore-name">
                    新项目名<span className="form-req">*</span>
                  </label>
                  <input
                    id="restore-name"
                    className={`auth-input${renameError ? " auth-input--error" : ""}`}
                    value={renameName}
                    onChange={(event) => {
                      setRenameName(event.target.value);
                      setRenameError(null);
                    }}
                    autoFocus
                  />
                  {renameError ? <p className="auth-field-error">{renameError}</p> : null}
                </div>
              </div>
              <footer className="session-dialog-footer">
                <button
                  type="button"
                  className="auth-submit auth-submit--secondary"
                  disabled={busyID !== null}
                  onClick={() => setRenameTarget(null)}
                >
                  取消
                </button>
                <button type="submit" className="auth-submit" disabled={saveDisabled}>
                  {busyID !== null ? (
                    <LoaderCircle
                      className="auth-spinner"
                      size={16}
                      strokeWidth={1.75}
                      aria-hidden="true"
                    />
                  ) : null}
                  改名并恢复
                </button>
              </footer>
            </form>
          </section>
        </div>
      ) : null}

      {purgeTarget ? (
        <div className="session-dialog-overlay">
          <section
            className="session-dialog confirm-dialog"
            role="dialog"
            aria-modal="true"
            aria-labelledby="purge-project-title"
          >
            <header className="session-dialog-header">
              <h2 id="purge-project-title" className="session-dialog-title">
                彻底删除项目？
              </h2>
            </header>
            <div className="session-dialog-body">
              <p className="auth-copy">
                确定永久删除 <strong>“{purgeTarget.name}”</strong>{" "}
                吗？该项目及其全部任务、进展记录将立即销毁，
                <strong>不可恢复</strong>。
              </p>
            </div>
            <footer className="session-dialog-footer">
              <button
                type="button"
                className="auth-submit auth-submit--secondary"
                disabled={busyID !== null}
                onClick={() => setPurgeTarget(null)}
                autoFocus
              >
                取消
              </button>
              <button
                type="button"
                className="auth-submit auth-submit--danger"
                disabled={saveDisabled}
                onClick={() => void purge()}
              >
                {busyID !== null ? (
                  <LoaderCircle
                    className="auth-spinner"
                    size={16}
                    strokeWidth={1.75}
                    aria-hidden="true"
                  />
                ) : null}
                彻底删除
              </button>
            </footer>
          </section>
        </div>
      ) : null}
    </div>
  );
}
