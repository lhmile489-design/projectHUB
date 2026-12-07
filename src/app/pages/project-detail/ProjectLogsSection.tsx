import { useInfiniteQuery, useQueryClient } from "@tanstack/react-query";
import { LoaderCircle, Trash2, TriangleAlert } from "lucide-react";
import { useRef, useState } from "react";

import { ApiError, apiFetch } from "@/api/client";
import type { Log, LogPage, ProjectDetail } from "@/api/types";
import { useAuth } from "@/auth/auth-context";
import { useSaveDisabled } from "@/realtime/connection-context";
import { newRequestID } from "@/lib/id";
import { useIdempotentCreate } from "../../useIdempotentCreate";

const kindLabels: Record<Log["kind"], string> = {
  note: "记录",
  progress: "进展",
  blocker: "阻塞",
  decision: "决策",
};

const kindTone: Record<Log["kind"], string> = {
  note: "badge--neutral",
  progress: "badge--info",
  blocker: "badge--danger",
  decision: "badge--warn",
};

function formatTime(value: string): string {
  const date = new Date(value);
  return `${date.getFullYear()}-${String(date.getMonth() + 1).padStart(2, "0")}-${String(date.getDate()).padStart(2, "0")} ${String(date.getHours()).padStart(2, "0")}:${String(date.getMinutes()).padStart(2, "0")}`;
}

export function ProjectLogsSection({
  project,
  onChanged,
}: {
  project: ProjectDetail;
  onChanged: () => Promise<unknown>;
}) {
  const { bootstrap } = useAuth();
  const queryClient = useQueryClient();
  const requestID = useRef(newRequestID());
  const [kind, setKind] = useState<Log["kind"]>("note");
  const [body, setBody] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const create = useIdempotentCreate<Log>({
    onSuccess: async () => {
      setBody("");
      requestID.current = newRequestID();
      await refresh();
    },
    onError: (caught) => {
      setError(caught instanceof ApiError ? caught.message : "网络连接失败，请稍后重试。");
    },
  });
  const saveDisabled = useSaveDisabled(saving || create.verifying);
  const [deleteTarget, setDeleteTarget] = useState<Log | null>(null);
  const [deleting, setDeleting] = useState(false);
  const logsQuery = useInfiniteQuery({
    queryKey: ["project-logs", project.id],
    initialPageParam: "",
    queryFn: ({ pageParam }) => {
      const cursor = pageParam ? `&before=${encodeURIComponent(pageParam)}` : "";
      return apiFetch<LogPage>(`/api/projects/${project.id}/logs?limit=50${cursor}`);
    },
    getNextPageParam: (last) => last.nextCursor ?? undefined,
  });
  const items = logsQuery.data?.pages.flatMap((page) => page.items) ?? [];
  const canAdd = project.permissions.addLogs;
  const canDeleteAny = project.permissions.deleteAnyLog;
  const currentUserID = bootstrap?.user?.id;
  const canDelete = (log: Log) =>
    canDeleteAny ||
    ((project.role === "owner" || project.role === "member") && log.author.id === currentUserID);

  async function refresh() {
    await queryClient.invalidateQueries({ queryKey: ["project-logs", project.id] });
    await queryClient.invalidateQueries({ queryKey: ["project", project.id] });
    await queryClient.invalidateQueries({ queryKey: ["projects"] });
    await onChanged();
  }

  async function append() {
    const text = body.trim();
    if (!text || Array.from(text).length > 4000) {
      setError("进展内容需为 1–4000 个字符");
      return;
    }
    setSaving(true);
    setError(null);
    await create.run(() =>
      apiFetch<Log>(`/api/projects/${project.id}/logs`, {
        method: "POST",
        body: JSON.stringify({ requestId: requestID.current, kind, body: text }),
      }),
    );
    setSaving(false);
  }

  async function removeLog() {
    if (!deleteTarget || deleting) {
      return;
    }
    setDeleting(true);
    setError(null);
    try {
      await apiFetch<void>(`/api/logs/${deleteTarget.id}`, { method: "DELETE" });
      setDeleteTarget(null);
      await refresh();
    } catch (caught) {
      setError(caught instanceof ApiError ? caught.message : "网络连接失败，请稍后重试。");
    } finally {
      setDeleting(false);
    }
  }

  return (
    <section className="drawer-section" aria-labelledby="drawer-logs-title">
      <div className="drawer-section-header">
        <h3 id="drawer-logs-title" className="drawer-section-title">
          进展记录
        </h3>
        <span className="drawer-muted text-12">追加后全员可见，不可编辑</span>
      </div>
      {canAdd ? (
        <div className="log-composer">
          <div className="log-composer-row">
            <select
              className="task-inline-select"
              aria-label="进展类型"
              value={kind}
              onChange={(event) => setKind(event.target.value as Log["kind"])}
            >
              {Object.entries(kindLabels).map(([value, label]) => (
                <option key={value} value={value}>
                  {label}
                </option>
              ))}
            </select>
            <span className="drawer-muted text-12">追加“阻塞”记录不会自动改动项目状态</span>
          </div>
          <textarea
            className="auth-input project-textarea log-textarea"
            aria-label="进展内容"
            placeholder="记录最新进展、阻塞原因或关键决策…"
            value={body}
            onChange={(event) => {
              setBody(event.target.value);
              setError(null);
            }}
            rows={3}
          />
          <div className="log-composer-footer">
            <span className="drawer-muted text-12">{Array.from(body).length} / 4000</span>
            <button
              type="button"
              className="auth-submit drawer-action"
              disabled={saveDisabled}
              onClick={() => void append()}
            >
              {saving || create.status === "saving" ? (
                <LoaderCircle
                  className="auth-spinner"
                  size={14}
                  strokeWidth={1.75}
                  aria-hidden="true"
                />
              ) : null}
              发布记录
            </button>
          </div>
        </div>
      ) : null}
      {error ? (
        <div className="auth-notice auth-notice--danger" role="alert">
          <TriangleAlert size={15} strokeWidth={1.75} aria-hidden="true" />
          <span>{error}</span>
        </div>
      ) : null}
      {items.length === 0 ? (
        <div className="drawer-empty">暂无进展记录</div>
      ) : (
        <div className="log-list">
          {items.map((log) => (
            <article className="log-item" key={log.id}>
              <div className="log-meta">
                <span className={`badge ${kindTone[log.kind]}`}>{kindLabels[log.kind]}</span>
                <span className="user-chip">
                  <span
                    className={`avatar avatar--${((log.author.id - 1) % 6) + 1}`}
                    aria-hidden="true"
                  >
                    {Array.from(log.author.displayName)[0] ?? "?"}
                  </span>
                  <span>{log.author.displayName}</span>
                  {log.author.disabled ? (
                    <span className="member-disabled-note">（已停用）</span>
                  ) : null}
                </span>
                <span className="mono drawer-muted text-12">{formatTime(log.createdAt)}</span>
                {canDelete(log) ? (
                  <button
                    type="button"
                    className="log-delete"
                    aria-label={`删除进展：${log.body.slice(0, 20)}`}
                    onClick={() => setDeleteTarget(log)}
                  >
                    <Trash2 size={13} strokeWidth={1.75} aria-hidden="true" />
                  </button>
                ) : null}
              </div>
              <p className="log-body">{log.body}</p>
            </article>
          ))}
          {logsQuery.hasNextPage ? (
            <button
              type="button"
              className="auth-submit auth-submit--secondary log-load-more"
              disabled={logsQuery.isFetchingNextPage}
              onClick={() => void logsQuery.fetchNextPage()}
            >
              {logsQuery.isFetchingNextPage ? "正在加载…" : "加载更多"}
            </button>
          ) : null}
        </div>
      )}
      {deleteTarget ? (
        <div className="session-dialog-overlay">
          <section
            className="session-dialog confirm-dialog"
            role="dialog"
            aria-modal="true"
            aria-labelledby="delete-log-title"
          >
            <header className="session-dialog-header">
              <h2 id="delete-log-title" className="session-dialog-title">
                删除进展？
              </h2>
            </header>
            <div className="session-dialog-body">
              <p className="auth-copy">这条进展删除后不可恢复。</p>
            </div>
            <footer className="session-dialog-footer">
              <button
                type="button"
                className="auth-submit auth-submit--secondary"
                onClick={() => setDeleteTarget(null)}
              >
                取消
              </button>
              <button
                type="button"
                className="auth-submit auth-submit--danger"
                disabled={deleting}
                onClick={() => void removeLog()}
              >
                删除进展
              </button>
            </footer>
          </section>
        </div>
      ) : null}
    </section>
  );
}
