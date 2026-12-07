import { useQueryClient } from "@tanstack/react-query";
import { LoaderCircle, Lock, TriangleAlert } from "lucide-react";
import { useState, type FormEvent } from "react";

import { ApiError, apiFetch } from "@/api/client";
import type { Bootstrap, LoginResponse, Me } from "@/api/types";
import { useAuth } from "./auth-context";

interface SessionExpiredDialogProps {
  onResolved: () => void;
}

interface PendingCredentials {
  username: string;
  password: string;
}

export function SessionExpiredDialog({ onResolved }: SessionExpiredDialogProps) {
  const { bootstrap } = useAuth();
  const queryClient = useQueryClient();
  const originalUsername = bootstrap?.user?.username ?? "";
  const [username, setUsername] = useState(originalUsername);
  const [password, setPassword] = useState("");
  const [phase, setPhase] = useState<"idle" | "submitting" | "confirm-switch">("idle");
  const [error, setError] = useState<string | null>(null);
  const [pending, setPending] = useState<PendingCredentials | null>(null);
  const [confirmBusy, setConfirmBusy] = useState(false);

  function finish(user: Me) {
    queryClient.setQueryData<Bootstrap>(["bootstrap"], {
      initialized: true,
      teamName: bootstrap?.teamName ?? null,
      today: bootstrap?.today ?? "",
      weekStart: bootstrap?.weekStart ?? "",
      weekEnd: bootstrap?.weekEnd ?? "",
      user,
    });
    onResolved();
  }

  async function loginWith(targetUsername: string, targetPassword: string, switching: boolean) {
    setError(null);
    try {
      const response = await apiFetch<LoginResponse>("/api/auth/login", {
        method: "POST",
        body: JSON.stringify({ username: targetUsername, password: targetPassword }),
      });
      if (switching) {
        window.location.replace("/");
        return;
      }
      finish(response.user);
    } catch (caught) {
      setPhase("idle");
      setPending(null);
      setConfirmBusy(false);
      setPassword("");
      if (!(caught instanceof ApiError)) {
        setError("网络连接失败，请稍后重试。");
        return;
      }
      if (caught.code === "ACCOUNT_LOCKED") {
        const details = caught.details as { retryAfterSeconds?: unknown } | undefined;
        const seconds = Number(details?.retryAfterSeconds);
        const minutes = Math.max(1, Math.ceil((Number.isFinite(seconds) ? seconds : 600) / 60));
        setError(`账号已锁定，约 ${minutes} 分钟后再试`);
        return;
      }
      if (caught.code === "ACCOUNT_DISABLED") {
        setError("账号已停用，请联系管理员");
        return;
      }
      if (caught.code === "LOGIN_FAILED") {
        setError("用户名或密码错误");
        return;
      }
      setError(caught.message);
    }
  }

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (phase === "submitting" || confirmBusy) {
      return;
    }
    const targetUsername = username.trim();
    if (!targetUsername || !password) {
      setError("请输入用户名和密码");
      return;
    }
    if (originalUsername && targetUsername.toLowerCase() !== originalUsername.toLowerCase()) {
      setPending({ username: targetUsername, password });
      setPhase("confirm-switch");
      return;
    }
    setPhase("submitting");
    await loginWith(targetUsername, password, false);
  }

  if (phase === "confirm-switch") {
    return (
      <div className="session-dialog-overlay">
        <section
          className="session-dialog"
          role="dialog"
          aria-modal="true"
          aria-labelledby="session-switch-title"
        >
          <header className="session-dialog-header">
            <h2 id="session-switch-title" className="session-dialog-title">
              切换账号
            </h2>
          </header>
          <div className="session-dialog-body">
            <p className="session-dialog-copy">
              当前页面可能有未提交的内容。切换到账号
              <span className="mono"> {pending?.username}</span> 会丢弃这些内容，确定继续吗？
            </p>
          </div>
          <footer className="session-dialog-footer session-dialog-actions">
            <button
              type="button"
              className="auth-submit auth-submit--secondary"
              autoFocus
              disabled={confirmBusy}
              onClick={() => {
                setPhase("idle");
                setPending(null);
                setUsername(originalUsername);
                setPassword("");
                setError(null);
              }}
            >
              取消
            </button>
            <button
              type="button"
              className="auth-submit"
              disabled={confirmBusy}
              onClick={() => {
                if (!pending) {
                  return;
                }
                setConfirmBusy(true);
                void loginWith(pending.username, pending.password, true);
              }}
            >
              {confirmBusy ? (
                <LoaderCircle
                  className="auth-spinner"
                  size={16}
                  strokeWidth={1.75}
                  aria-hidden="true"
                />
              ) : null}
              仍然切换
            </button>
          </footer>
        </section>
      </div>
    );
  }

  return (
    <div className="session-dialog-overlay">
      <section
        className="session-dialog"
        role="dialog"
        aria-modal="true"
        aria-labelledby="session-expired-title"
      >
        <header className="session-dialog-header">
          <h2 id="session-expired-title" className="session-dialog-title">
            登录已失效
          </h2>
        </header>
        <form onSubmit={handleSubmit} noValidate data-allow-offline="true">
          <div className="session-dialog-body">
            <p className="session-dialog-copy">
              会话已过期或密码已变更。重新登录原账号
              {originalUsername ? <span className="mono">（{originalUsername}）</span> : null}
              后可继续提交刚才编辑的内容。
            </p>
            {error ? (
              <div className="auth-notice auth-notice--danger" role="alert">
                {error.includes("锁定") ? (
                  <Lock size={16} strokeWidth={1.75} aria-hidden="true" />
                ) : (
                  <TriangleAlert size={16} strokeWidth={1.75} aria-hidden="true" />
                )}
                <span>{error}</span>
              </div>
            ) : null}
            <div className="form-field">
              <label className="form-label" htmlFor="session-user">
                用户名
              </label>
              <input
                id="session-user"
                className="auth-input mono"
                type="text"
                value={username}
                onChange={(event) => setUsername(event.target.value)}
                autoComplete="username"
                spellCheck={false}
              />
            </div>
            <div className="form-field">
              <label className="form-label" htmlFor="session-secret">
                密码<span className="form-req">*</span>
              </label>
              <input
                id="session-secret"
                className="auth-input mono"
                type="password"
                value={password}
                onChange={(event) => setPassword(event.target.value)}
                autoComplete="current-password"
                autoFocus
              />
            </div>
          </div>
          <footer className="session-dialog-footer">
            <button
              type="submit"
              className="auth-submit auth-submit--full"
              disabled={phase === "submitting" || confirmBusy}
            >
              {phase === "submitting" ? (
                <LoaderCircle
                  className="auth-spinner"
                  size={16}
                  strokeWidth={1.75}
                  aria-hidden="true"
                />
              ) : null}
              重新登录并继续
            </button>
          </footer>
        </form>
      </section>
    </div>
  );
}
