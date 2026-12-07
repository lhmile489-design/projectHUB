import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Download, HardDrive, LoaderCircle, TriangleAlert } from "lucide-react";
import { useState } from "react";

import { ApiError, apiFetch } from "@/api/client";
import type { BackupItem, BackupsResponse } from "@/api/types";
import { useSaveDisabled } from "@/realtime/connection-context";

function formatTime(value: string): string {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) {
    return "—";
  }
  return `${date.getFullYear()}-${String(date.getMonth() + 1).padStart(2, "0")}-${String(date.getDate()).padStart(2, "0")} ${String(date.getHours()).padStart(2, "0")}:${String(date.getMinutes()).padStart(2, "0")}:${String(date.getSeconds()).padStart(2, "0")}`;
}

function formatSize(value: number): string {
  if (value >= 1024 * 1024) {
    return `${(value / (1024 * 1024)).toFixed(2)} MB`;
  }
  if (value >= 1024) {
    return `${(value / 1024).toFixed(1)} KB`;
  }
  return `${value} B`;
}

export function BackupsPage() {
  const queryClient = useQueryClient();
  const backups = useQuery<BackupsResponse>({
    queryKey: ["backups"],
    queryFn: () => apiFetch<BackupsResponse>("/api/backups"),
  });
  const [creating, setCreating] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [message, setMessage] = useState<string | null>(null);
  const saveDisabled = useSaveDisabled(creating);

  async function createBackup() {
    if (creating) {
      return;
    }
    setCreating(true);
    setError(null);
    setMessage(null);
    try {
      const item = await apiFetch<BackupItem>("/api/backups", { method: "POST" });
      setMessage(`已创建备份 ${item.fileName}`);
      await queryClient.invalidateQueries({ queryKey: ["backups"] });
    } catch (caught) {
      setError(caught instanceof ApiError ? caught.message : "备份失败，请稍后重试。");
    } finally {
      setCreating(false);
    }
  }

  const items = backups.data?.items ?? [];
  return (
    <div className="settings-page">
      <div className="page-header">
        <div className="page-title-group">
          <h1 className="page-title">数据备份</h1>
          <span className="page-subtitle">数据库在线备份 · 每日自动备份一次并保留最近 7 份</span>
        </div>
        <button
          type="button"
          className="auth-submit"
          disabled={saveDisabled}
          onClick={() => void createBackup()}
        >
          {creating ? (
            <LoaderCircle
              className="auth-spinner"
              size={16}
              strokeWidth={1.75}
              aria-hidden="true"
            />
          ) : (
            <HardDrive size={16} strokeWidth={1.75} aria-hidden="true" />
          )}
          {creating ? "正在备份…" : "立即备份"}
        </button>
      </div>

      {backups.data?.lastFailure ? (
        <div className="auth-notice auth-notice--danger" role="alert">
          <TriangleAlert size={16} strokeWidth={1.75} aria-hidden="true" />
          <div className="auth-notice-stack">
            <span className="weight-semibold">
              最近一次自动备份失败（{formatTime(backups.data.lastFailure.at)}）
            </span>
            <span>
              原因：{backups.data.lastFailure.reason}
              。已有历史备份与当前业务数据未受影响；清理磁盘后可点击右上角“立即备份”验证。
            </span>
          </div>
        </div>
      ) : null}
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

      {backups.isLoading ? <p className="auth-copy">正在加载备份列表…</p> : null}
      {backups.isError ? (
        <div className="auth-notice auth-notice--danger" role="alert">
          无法加载备份列表，请稍后重试。
        </div>
      ) : null}
      {backups.isSuccess && items.length === 0 ? (
        <div className="trash-empty">
          <HardDrive size={28} strokeWidth={1.5} aria-hidden="true" />
          <p className="auth-copy">还没有备份</p>
        </div>
      ) : null}
      {items.length > 0 ? (
        <div className="member-table-wrap">
          <table className="member-table backups-table" aria-label="备份文件列表">
            <thead>
              <tr>
                <th>备份时间</th>
                <th>备份文件名</th>
                <th>类型</th>
                <th>大小</th>
                <th>操作</th>
              </tr>
            </thead>
            <tbody>
              {items.map((item) => (
                <tr key={item.id}>
                  <td className="mono weight-medium">{formatTime(item.createdAt)}</td>
                  <td className="mono drawer-muted">{item.fileName}</td>
                  <td>
                    <span className={item.kind === "auto" ? "tag" : "badge badge--info"}>
                      {item.kind === "auto" ? "自动" : "手动"}
                    </span>
                  </td>
                  <td>{formatSize(item.sizeBytes)}</td>
                  <td>
                    <a
                      className="auth-submit auth-submit--secondary auth-submit--small"
                      href={`/api/backups/${item.id}/file`}
                      download
                    >
                      <Download size={14} strokeWidth={1.75} aria-hidden="true" />
                      下载备份
                    </a>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      ) : null}
      <p className="drawer-muted">
        注：当前版本（V1 P0）如需从备份文件恢复，请按《发布清单》停服替换步骤执行；界面一键恢复将在
        P1 提供。
      </p>
    </div>
  );
}
