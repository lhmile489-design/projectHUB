import { ShieldCheck } from "lucide-react";
import type { ReactNode } from "react";
import { isCloud } from "@/lib/deployment";

interface AuthLayoutProps {
  children: ReactNode;
  brandName?: string;
  tag?: string;
  right?: ReactNode;
}

export function AuthLayout({
  children,
  brandName = isCloud ? "ProjectHub 云端版" : "ProjectHub 局域网版",
  tag,
  right,
}: AuthLayoutProps) {
  return (
    <div className="auth-shell">
      <header className="app-topbar auth-topbar">
        <div className="brand auth-brand">
          <div className="brand-mark brand-mark--logo" aria-hidden="true">
            <img src="/app-icon.png" alt="" width={32} height={32} />
          </div>
          <span className="brand-name">{brandName}</span>
          {tag ? <span className="brand-tag">{tag}</span> : null}
        </div>
        <div className="topbar-spacer" />
        {right ?? (
          <div className="auth-conn">
            <ShieldCheck size={16} strokeWidth={1.75} aria-hidden="true" />
            <span>
              {isCloud ? "HTTPS 加密传输 · 私有云独立部署" : "内网本地部署 · 数据不出局域网"}
            </span>
          </div>
        )}
      </header>
      <main className="auth-canvas">{children}</main>
    </div>
  );
}
