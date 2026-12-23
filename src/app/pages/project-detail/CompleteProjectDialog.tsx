export function CompleteProjectDialog({
  count,
  onCancel,
  onConfirm,
  onKeepProgress,
}: {
  count: number;
  onCancel: () => void;
  onConfirm: () => void;
  onKeepProgress?: () => void;
}) {
  return (
    <div
      className="session-dialog-overlay"
      role="presentation"
      onKeyDown={(event) => {
        if (event.key === "Escape") {
          event.stopPropagation();
          onCancel();
        }
      }}
    >
      <section
        className="session-dialog confirm-dialog"
        role="dialog"
        aria-modal="true"
        aria-labelledby="complete-project-title"
      >
        <header className="session-dialog-header">
          <h2 id="complete-project-title" className="session-dialog-title">
            标记项目完成？
          </h2>
        </header>
        <div className="session-dialog-body">
          <p className="auth-copy">
            还有 {count} 个未完成任务。确认后项目标记为已完成，进度设为 100%，这些任务保持不变。
          </p>
        </div>
        <footer className="session-dialog-footer">
          <button type="button" className="auth-submit auth-submit--secondary" onClick={onCancel}>
            取消
          </button>
          {onKeepProgress ? (
            <button
              type="button"
              className="auth-submit auth-submit--secondary"
              onClick={onKeepProgress}
            >
              只保存进度
            </button>
          ) : null}
          <button type="button" className="auth-submit" autoFocus onClick={onConfirm}>
            仍要标记完成
          </button>
        </footer>
      </section>
    </div>
  );
}
