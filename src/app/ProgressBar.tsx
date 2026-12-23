export function ProgressBar({
  progress,
  timeProgress,
  tone,
  hideValue = false,
}: {
  progress: number;
  timeProgress: number | null;
  tone: string;
  hideValue?: boolean;
}) {
  return (
    <span
      className={`progress-meter${hideValue ? " progress-meter--bare" : ""}`}
      title={timeProgress === null ? undefined : `进度 ${progress}%，时间已过 ${timeProgress}%`}
    >
      <span className="progress-meter-track">
        {timeProgress !== null && timeProgress > progress ? (
          <span className="progress-time" style={{ width: `${timeProgress}%` }} />
        ) : null}
        <span
          className={`progress-fill progress-fill--${progress === 100 ? "ok" : tone}`}
          style={{ width: `${progress}%` }}
        />
      </span>
      {hideValue ? null : <span className="progress-meter-value mono">{progress}%</span>}
    </span>
  );
}
