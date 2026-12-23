import { useQueryClient } from "@tanstack/react-query";
import { CircleAlert, LoaderCircle, Lock, TriangleAlert } from "lucide-react";
import { useEffect, useState, type FormEvent } from "react";
import { useLocation, useNavigate } from "react-router";

import { ApiError, apiFetch } from "@/api/client";
import type { Bootstrap, LoginResponse } from "@/api/types";
import { AuthLayout } from "@/auth/AuthLayout";
import { useAuth } from "@/auth/auth-context";
import { isCloud } from "@/lib/deployment";

interface LoginForm {
  username: string;
  password: string;
}

interface LoginLocationState {
  from?: { pathname?: string; search?: string };
  message?: string;
  username?: string;
}

type Phase = "idle" | "submitting" | "error" | "locked" | "disabled";

function errorDetails(error: ApiError): Record<string, unknown> {
  if (typeof error.details !== "object" || error.details === null) {
    return {};
  }
  return error.details as Record<string, unknown>;
}

export function LoginPage() {
  const { bootstrap } = useAuth();
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const location = useLocation();
  const state = (location.state as LoginLocationState | null) ?? {};
  const [form, setForm] = useState<LoginForm>({
    username: state.username ?? "",
    password: "",
  });
  const [phase, setPhase] = useState<Phase>("idle");
  const [message, setMessage] = useState<string | null>(state.message ?? null);
  const [lockedSeconds, setLockedSeconds] = useState(0);

  useEffect(() => {
    if (phase !== "locked") {
      return;
    }
    const timer = window.setInterval(() => {
      setLockedSeconds((current) => {
        if (current <= 1) {
          window.clearInterval(timer);
          setPhase("idle");
          setMessage(null);
          return 0;
        }
        return current - 1;
      });
    }, 1000);
    return () => window.clearInterval(timer);
  }, [phase]);

  function updateField(field: keyof LoginForm, value: string) {
    setForm((current) => ({ ...current, [field]: value }));
    if (phase === "error") {
      setPhase("idle");
      setMessage(null);
    }
  }

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (phase === "submitting" || phase === "locked" || phase === "disabled") {
      return;
    }
    setPhase("submitting");
    setMessage(null);
    try {
      const response = await apiFetch<LoginResponse>("/api/auth/login", {
        method: "POST",
        body: JSON.stringify({
          username: form.username.trim(),
          password: form.password,
        }),
      });
      const current = bootstrap;
      queryClient.setQueryData<Bootstrap>(["bootstrap"], {
        initialized: true,
        teamName: current?.teamName ?? null,
        today: current?.today ?? "",
        weekStart: current?.weekStart ?? "",
        weekEnd: current?.weekEnd ?? "",
        user: response.user,
      });
      const destination = state.from?.pathname
        ? `${state.from.pathname}${state.from.search ?? ""}`
        : response.user.mustChangePassword
          ? "/change-password"
          : "/";
      navigate(destination, { replace: true });
    } catch (error) {
      if (!(error instanceof ApiError)) {
        setPhase("error");
        setMessage("网络连接失败，请确认服务正在运行后重试。");
        return;
      }
      if (error.code === "ACCOUNT_LOCKED") {
        const details = errorDetails(error);
        const seconds = Number(details.retryAfterSeconds);
        setLockedSeconds(Number.isFinite(seconds) && seconds > 0 ? seconds : 600);
        setForm((current) => ({ ...current, password: "" }));
        setPhase("locked");
        return;
      }
      if (error.code === "ACCOUNT_DISABLED") {
        setForm((current) => ({ ...current, password: "" }));
        setPhase("disabled");
        setMessage("账号已停用，请联系管理员");
        return;
      }
      if (error.code === "LOGIN_FAILED") {
        setPhase("error");
        setMessage("用户名或密码错误");
        return;
      }
      setPhase("error");
      setMessage(error.message);
    }
  }

  const locked = phase === "locked";
  const disabled = phase === "disabled";
  const submitting = phase === "submitting";
  const error = phase === "error";
  const lockedMinutes = Math.max(1, Math.ceil(lockedSeconds / 60));
  const describedBy = error || disabled ? "login-error" : locked ? "login-locked" : undefined;

  return (
    <AuthLayout
      brandName={bootstrap?.teamName ?? undefined}
      tag={isCloud ? "ProjectHub 云端版" : "ProjectHub 局域网版"}
    >
      <section className="auth-card" aria-labelledby="login-title">
        <div className="auth-heading">
          <h1 id="login-title" className="page-title">
            成员登录
          </h1>
          <p className="auth-copy">请输入管理员分配的账号登录工作区。</p>
        </div>

        {message ? (
          <div
            id={error || disabled ? "login-error" : undefined}
            className={`auth-notice${error || disabled ? " auth-notice--danger" : ""}`}
            role={error || disabled ? "alert" : "status"}
          >
            {error || disabled ? (
              <TriangleAlert size={16} strokeWidth={1.75} aria-hidden="true" />
            ) : (
              <CircleAlert size={16} strokeWidth={1.75} aria-hidden="true" />
            )}
            <span>{message}</span>
          </div>
        ) : null}

        {locked ? (
          <div id="login-locked" className="auth-notice auth-notice--warn" role="alert">
            <Lock size={16} strokeWidth={1.75} aria-hidden="true" />
            <div className="auth-notice-stack">
              <span className="auth-notice-strong">已锁定，约 {lockedMinutes} 分钟后再试</span>
              <span className="auth-notice-small">
                账号 {form.username.trim() || "该账号"} 连续 5 次密码验证失败，锁定期内无法登录。
              </span>
            </div>
          </div>
        ) : null}

        <form className="auth-form" onSubmit={handleSubmit} noValidate>
          <div className="auth-form-stack">
            <div className="form-field">
              <label className="form-label" htmlFor="login-user">
                用户名<span className="form-req">*</span>
              </label>
              <input
                id="login-user"
                className={`auth-input mono${error ? " auth-input--error" : ""}`}
                type="text"
                value={form.username}
                onChange={(event) => updateField("username", event.target.value)}
                aria-invalid={error ? "true" : undefined}
                aria-describedby={describedBy}
                autoComplete="username"
                spellCheck={false}
                readOnly={locked || disabled}
                autoFocus
              />
            </div>
            <div className="form-field">
              <label className="form-label" htmlFor="login-secret">
                密码<span className="form-req">*</span>
              </label>
              <input
                id="login-secret"
                className={`auth-input mono${error ? " auth-input--error" : ""}`}
                type="password"
                value={form.password}
                onChange={(event) => updateField("password", event.target.value)}
                aria-invalid={error ? "true" : undefined}
                aria-describedby={describedBy}
                autoComplete="current-password"
                readOnly={locked || disabled}
                placeholder={locked ? "锁定期间不可输入" : undefined}
              />
            </div>
          </div>

          <button
            type="submit"
            className="auth-submit auth-submit--full"
            disabled={submitting || locked || disabled}
          >
            {submitting ? (
              <LoaderCircle
                className="auth-spinner"
                size={16}
                strokeWidth={1.75}
                aria-hidden="true"
              />
            ) : null}
            {locked ? `已锁定（约 ${lockedMinutes} 分钟后再试）` : disabled ? "账号已停用" : "登录"}
          </button>
        </form>

        <p className="auth-footnote">
          {locked
            ? "如需立即恢复，可联系管理员在“设置 · 成员管理”重置密码。"
            : error
              ? "不区分用户名或密码哪项错误；连续 5 次失败将临时锁定 10 分钟。"
              : "忘记密码请联系团队管理员重置临时密码。"}
        </p>
      </section>
    </AuthLayout>
  );
}
