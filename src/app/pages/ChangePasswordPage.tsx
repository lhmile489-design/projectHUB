import { useQueryClient } from "@tanstack/react-query";
import { LoaderCircle, LogOut, TriangleAlert } from "lucide-react";
import { useState, type FormEvent } from "react";
import { useNavigate } from "react-router";

import { ApiError, apiFetch } from "@/api/client";
import type { Bootstrap } from "@/api/types";
import { AuthLayout } from "@/auth/AuthLayout";
import { useAuth } from "@/auth/auth-context";
import { useSaveDisabled } from "@/realtime/connection-context";

interface PasswordForm {
  currentPassword: string;
  newPassword: string;
  confirmPassword: string;
}

type FieldName = keyof PasswordForm;

const fieldIDs: Record<FieldName, string> = {
  currentPassword: "fp-current",
  newPassword: "fp-new",
  confirmPassword: "fp-confirm",
};

function parseFieldErrors(details: unknown): Partial<Record<FieldName, string>> {
  if (typeof details !== "object" || details === null) {
    return {};
  }
  const fields = (details as { fields?: unknown }).fields;
  if (!Array.isArray(fields)) {
    return {};
  }
  const errors: Partial<Record<FieldName, string>> = {};
  for (const item of fields) {
    if (typeof item !== "object" || item === null) {
      continue;
    }
    const path = (item as { path?: unknown }).path;
    const message = (item as { message?: unknown }).message;
    if (typeof path === "string" && path in fieldIDs && typeof message === "string") {
      errors[path as FieldName] = message;
    }
  }
  return errors;
}

export function ChangePasswordPage() {
  const { bootstrap } = useAuth();
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const user = bootstrap?.user;
  const [form, setForm] = useState<PasswordForm>({
    currentPassword: "",
    newPassword: "",
    confirmPassword: "",
  });
  const [errors, setErrors] = useState<Partial<Record<FieldName, string>>>({});
  const [formError, setFormError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const saveDisabled = useSaveDisabled(submitting);

  function updateField(field: FieldName, value: string) {
    setForm((current) => ({ ...current, [field]: value }));
    setErrors((current) => {
      if (!current[field]) {
        return current;
      }
      const next = { ...current };
      delete next[field];
      return next;
    });
    setFormError(null);
  }

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (submitting) {
      return;
    }
    const nextErrors: Partial<Record<FieldName, string>> = {};
    const username = user?.username ?? "";
    if (!form.currentPassword) {
      nextErrors.currentPassword = "请输入当前临时密码";
    }
    if (Array.from(form.newPassword).length < 8 || Array.from(form.newPassword).length > 64) {
      nextErrors.newPassword = "新密码需为 8–64 个字符";
    } else if (form.newPassword.toLowerCase() === username.toLowerCase()) {
      nextErrors.newPassword = "新密码不能与用户名相同";
    } else if (form.newPassword === form.currentPassword) {
      nextErrors.newPassword = "新密码不能与当前密码相同";
    }
    if (form.confirmPassword !== form.newPassword) {
      nextErrors.confirmPassword = "两次输入的新密码不一致";
    }
    if (Object.keys(nextErrors).length > 0) {
      setErrors(nextErrors);
      return;
    }

    setSubmitting(true);
    setFormError(null);
    try {
      await apiFetch<void>("/api/me/password", {
        method: "POST",
        body: JSON.stringify({
          currentPassword: form.currentPassword,
          newPassword: form.newPassword,
        }),
      });
      if (bootstrap && user) {
        queryClient.setQueryData<Bootstrap>(["bootstrap"], {
          ...bootstrap,
          user: { ...user, mustChangePassword: false },
        });
      }
      navigate("/", { replace: true });
    } catch (caught) {
      if (caught instanceof ApiError && caught.code === "VALIDATION_FAILED") {
        const fieldErrors = parseFieldErrors(caught.details);
        if (Object.keys(fieldErrors).length > 0) {
          setErrors(fieldErrors);
          return;
        }
      }
      setFormError(
        caught instanceof ApiError ? caught.message : "网络连接失败，请确认服务正在运行后重试。",
      );
    } finally {
      setSubmitting(false);
    }
  }

  async function logout() {
    try {
      await apiFetch("/api/auth/logout", { method: "POST" });
      if (bootstrap) {
        queryClient.setQueryData<Bootstrap>(["bootstrap"], { ...bootstrap, user: null });
      }
      navigate("/login", { replace: true });
    } catch {
      setFormError("退出失败，请重试");
    }
  }

  const initial = user ? (Array.from(user.displayName)[0] ?? user.username[0] ?? "?") : "?";
  const avatarClass = `avatar avatar--${(((user?.id ?? 1) - 1) % 6) + 1}`;

  return (
    <AuthLayout
      brandName={bootstrap?.teamName ?? undefined}
      tag="安全验证"
      right={
        <div className="auth-topbar-actions">
          <span className="auth-user-chip">
            <span className={avatarClass} aria-hidden="true">
              {initial}
            </span>
            <span className="auth-user-name">{user?.displayName}</span>
          </span>
          <button type="button" className="auth-logout" onClick={() => void logout()}>
            <LogOut size={16} strokeWidth={1.75} aria-hidden="true" />
            退出登录
          </button>
        </div>
      }
    >
      <section className="auth-card" aria-labelledby="force-password-title">
        <div className="auth-heading">
          <h1 id="force-password-title" className="page-title">
            {user?.mustChangePassword ? "首次登录需修改密码" : "修改密码"}
          </h1>
          <p className="auth-copy">
            你好，{user?.displayName}（<span className="mono">{user?.username}</span>
            ）。当前账号使用的是管理员设置的初始密码或临时重置密码，修改完成后即可进入工作区。
          </p>
        </div>

        <div className="auth-notice auth-notice--warn" role="status">
          <TriangleAlert size={16} strokeWidth={1.75} aria-hidden="true" />
          <span>完成修改前，总览与项目页面暂不可访问。</span>
        </div>

        <form className="auth-form" onSubmit={handleSubmit} noValidate>
          <div className="auth-form-stack">
            <div className="form-field">
              <label className="form-label" htmlFor={fieldIDs.currentPassword}>
                当前临时密码<span className="form-req">*</span>
              </label>
              <input
                id={fieldIDs.currentPassword}
                className={`auth-input mono${errors.currentPassword ? " auth-input--error" : ""}`}
                type="password"
                value={form.currentPassword}
                onChange={(event) => updateField("currentPassword", event.target.value)}
                aria-invalid={errors.currentPassword ? "true" : undefined}
                aria-describedby={errors.currentPassword ? "fp-current-error" : undefined}
                autoComplete="current-password"
                autoFocus
              />
              {errors.currentPassword ? (
                <p id="fp-current-error" className="auth-field-error">
                  {errors.currentPassword}
                </p>
              ) : null}
            </div>

            <div className="form-field">
              <label className="form-label" htmlFor={fieldIDs.newPassword}>
                新密码<span className="form-req">*</span>
              </label>
              <input
                id={fieldIDs.newPassword}
                className={`auth-input mono${errors.newPassword ? " auth-input--error" : ""}`}
                type="password"
                value={form.newPassword}
                onChange={(event) => updateField("newPassword", event.target.value)}
                aria-invalid={errors.newPassword ? "true" : undefined}
                aria-describedby={errors.newPassword ? "fp-new-error" : "fp-new-hint"}
                autoComplete="new-password"
              />
              {errors.newPassword ? (
                <p id="fp-new-error" className="auth-field-error">
                  {errors.newPassword}
                </p>
              ) : (
                <p id="fp-new-hint" className="auth-hint">
                  8–64 字符，不能与用户名（{user?.username}）或原临时密码相同
                </p>
              )}
            </div>

            <div className="form-field">
              <label className="form-label" htmlFor={fieldIDs.confirmPassword}>
                确认新密码<span className="form-req">*</span>
              </label>
              <input
                id={fieldIDs.confirmPassword}
                className={`auth-input mono${errors.confirmPassword ? " auth-input--error" : ""}`}
                type="password"
                value={form.confirmPassword}
                onChange={(event) => updateField("confirmPassword", event.target.value)}
                aria-invalid={errors.confirmPassword ? "true" : undefined}
                aria-describedby={errors.confirmPassword ? "fp-confirm-error" : undefined}
                autoComplete="new-password"
              />
              {errors.confirmPassword ? (
                <p id="fp-confirm-error" className="auth-field-error">
                  {errors.confirmPassword}
                </p>
              ) : null}
            </div>
          </div>

          {formError ? (
            <div className="auth-notice auth-notice--danger" role="alert">
              <TriangleAlert size={16} strokeWidth={1.75} aria-hidden="true" />
              <span>{formError}</span>
            </div>
          ) : null}

          <div className="auth-card-footer">
            <button
              type="button"
              className="auth-submit auth-submit--secondary"
              onClick={() => void logout()}
            >
              <LogOut size={16} strokeWidth={1.75} aria-hidden="true" />
              退出登录
            </button>
            <button type="submit" className="auth-submit" disabled={saveDisabled}>
              {submitting ? (
                <LoaderCircle
                  className="auth-spinner"
                  size={16}
                  strokeWidth={1.75}
                  aria-hidden="true"
                />
              ) : null}
              {submitting ? "正在保存…" : "保存新密码并进入工作区"}
            </button>
          </div>
        </form>
      </section>
    </AuthLayout>
  );
}
