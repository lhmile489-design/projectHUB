import { TriangleAlert, X } from "lucide-react";

import type { FieldDiff } from "./conflict";

function clock(value: string): string {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) {
    return "";
  }
  return `${String(date.getHours()).padStart(2, "0")}:${String(date.getMinutes()).padStart(2, "0")}`;
}

export function ConflictDialog({
  entityLabel,
  updatedByName,
  updatedAt,
  diffs,
  overwriting,
  onDiscard,
  onOverwrite,
}: {
  entityLabel: string;
  updatedByName: string;
  updatedAt: string;
  diffs: FieldDiff[];
  overwriting: boolean;
  onDiscard: () => void;
  onOverwrite: () => void;
}) {
  const at = clock(updatedAt);
  return (
    <div className="session-dialog-overlay">
      <section
        className="session-dialog conflict-dialog"
        role="dialog"
        aria-modal="true"
        aria-labelledby="conflict-dialog-title"
      >
        <header className="session-dialog-header member-dialog-header">
          <h2 id="conflict-dialog-title" className="session-dialog-title">
            编辑{entityLabel} · 并发冲突提示
          </h2>
          <button
            type="button"
            className="member-dialog-close"
            aria-label="关闭"
            disabled={overwriting}
            onClick={onDiscard}
          >
            <X size={18} strokeWidth={1.75} aria-hidden="true" />
          </button>
        </header>
        <div className="session-dialog-body">
          <div className="auth-notice auth-notice--warn" role="alert">
            <TriangleAlert size={18} strokeWidth={1.75} aria-hidden="true" />
            <div className="auth-notice-stack">
              <span className="weight-semibold">
                该{entityLabel}已被 {updatedByName} 在 {at} 修改
              </span>
              {diffs.length > 0 ? (
                <div className="conflict-diff">
                  {diffs.map((diff) => (
                    <div key={diff.key} className="conflict-diff-row">
                      <span>{diff.label}</span>
                      <span className="mono">
                        {diff.before} → <strong>{diff.after}</strong>
                      </span>
                    </div>
                  ))}
                </div>
              ) : (
                <span className="text-12">对方的修改未体现在可展示字段中。</span>
              )}
              <span className="text-12">你当前填写的修改仍保留在下方表单中，请选择处理方式：</span>
            </div>
          </div>
        </div>
        <footer className="session-dialog-footer member-dialog-footer">
          <button
            type="button"
            className="auth-submit auth-submit--secondary"
            disabled={overwriting}
            onClick={onDiscard}
          >
            放弃我的修改（采用最新值）
          </button>
          <button
            type="button"
            className="auth-submit"
            disabled={overwriting}
            onClick={onOverwrite}
          >
            覆盖保存
          </button>
        </footer>
      </section>
    </div>
  );
}
