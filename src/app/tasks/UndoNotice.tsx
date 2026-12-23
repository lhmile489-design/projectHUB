export function UndoNotice({
  notice,
  onHold,
}: {
  notice: { message: string; undo: () => Promise<void> } | null;
  onHold: (held: boolean) => void;
}) {
  return (
    <div className="undo-region" role="status">
      {notice ? (
        <div
          className="undo-notice"
          onMouseEnter={() => onHold(true)}
          onMouseLeave={() => onHold(false)}
          onFocus={() => onHold(true)}
          onBlur={() => onHold(false)}
        >
          <span className="undo-message">{notice.message}</span>
          <button type="button" className="undo-button" onClick={() => void notice.undo()}>
            撤销
          </button>
        </div>
      ) : null}
    </div>
  );
}
