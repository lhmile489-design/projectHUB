import type { ReactNode } from "react";

export function ProgressPanel({
  value,
  badge,
  detail,
  children,
  footer,
}: {
  value: number;
  badge: ReactNode;
  detail: string;
  children: ReactNode;
  footer: ReactNode;
}) {
  return (
    <div className="progress-panel">
      <div className="progress-panel-head">
        <span className="progress-panel-title">整体进度</span>
        {badge}
        <output className="progress-panel-value">{value}%</output>
      </div>
      {children}
      <div className="progress-panel-foot">
        <span>{detail}</span>
        {footer}
      </div>
    </div>
  );
}
