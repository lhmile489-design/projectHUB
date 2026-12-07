import { useQueryClient } from "@tanstack/react-query";
import { Check, CircleAlert, LoaderCircle, TriangleAlert } from "lucide-react";
import { useEffect, useRef, useState, type FormEvent } from "react";
import { useNavigate } from "react-router";

import { ApiError, apiFetch } from "@/api/client";
import type { Bootstrap, SetupResponse } from "@/api/types";
import { AuthLayout } from "@/auth/AuthLayout";
import { useAuth } from "@/auth/auth-context";
import { newRequestID } from "@/lib/id";

interface SetupForm {
  teamName: string;
  username: string;
  displayName: string;
  password: string;
  confirmPassword: string;
}

type FieldName = keyof SetupForm;

const initialForm: SetupForm = {
  teamName: "",
  username: "",
  displayName: "",
  password: "",
  confirmPassword: "",
};

const thirdFieldID = "init-secret";
const fourthFieldID = "init-confirm";

const fieldIDs: Record<FieldName, string> = {
  teamName: "init-team",
  username: "init-user",
  displayName: "init-display",
  password: thirdFieldID,
  confirmPassword: fourthFieldID,
};

function charCount(value: string): number {
  return Array.from(value).length;
}

function validate(form: SetupForm): Partial<Record<FieldName, string>> {
  const errors: Partial<Record<FieldName, string>> = {};
  const teamName = form.teamName.trim();
  const username = form.username.trim();
  const displayName = form.displayName.trim();

  if (charCount(teamName) < 1 || charCount(teamName) > 30) {
    errors.teamName = "团队名需为 1–30 个字符";
  }
  if (!/^[A-Za-z0-9_.-]{3,32}$/.test(username)) {
    errors.username = "用户名需为 3–32 位字母、数字、_ . -";
  }
  if (charCount(displayName) < 1 || charCount(displayName) > 20) {
    errors.displayName = "显示名需为 1–20 个字符";
  }
  if (charCount(form.password) < 8 || charCount(form.password) > 64) {
    errors.password = "密码需为 8–64 个字符";
  } else if (form.password.toLowerCase() === username.toLowerCase()) {
    errors.password = "密码不能与用户名相同";
  }
  if (form.confirmPassword !== form.password) {
    errors.confirmPassword = "两次输入的密码不一致";
  }
  return errors;
}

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

function focusFirstError(errors: Partial<Record<FieldName, string>>) {
  const first = (Object.keys(fieldIDs) as FieldName[]).find((field) => errors[field]);
  if (first) {
    document.getElementById(fieldIDs[first])?.focus();
  }
}

export function SetupPage() {
  const { bootstrap, refresh } = useAuth();
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const [form, setForm] = useState<SetupForm>(initialForm);
  const [errors, setErrors] = useState<Partial<Record<FieldName, string>>>({});
  const [formError, setFormError] = useState<string | null>(null);
  const [phase, setPhase] = useState<"idle" | "submitting" | "success">("idle");
  const requestID = useRef(newRequestID());
  const successTimer = useRef<number | null>(null);

  useEffect(() => {
    return () => {
      if (successTimer.current !== null) {
        window.clearTimeout(successTimer.current);
      }
    };
  }, []);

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
    if (phase !== "idle") {
      return;
    }
    const nextErrors = validate(form);
    if (Object.keys(nextErrors).length > 0) {
      setErrors(nextErrors);
      focusFirstError(nextErrors);
      return;
    }

    setPhase("submitting");
    setErrors({});
    setFormError(null);
    try {
      const response = await apiFetch<SetupResponse>("/api/setup", {
        method: "POST",
        body: JSON.stringify({
          requestId: requestID.current,
          teamName: form.teamName.trim(),
          username: form.username.trim(),
          displayName: form.displayName.trim(),
          password: form.password,
        }),
      });

      if (response.replayed) {
        await refresh();
        navigate("/login", {
          replace: true,
          state: { message: "初始化已完成，请登录", username: form.username.trim() },
        });
        return;
      }

      setPhase("success");
      queryClient.setQueryData<Bootstrap>(["bootstrap"], {
        initialized: true,
        teamName: form.teamName.trim(),
        today: bootstrap?.today ?? "",
        weekStart: bootstrap?.weekStart ?? "",
        weekEnd: bootstrap?.weekEnd ?? "",
        user: response.user,
      });
      successTimer.current = window.setTimeout(() => {
        navigate("/", { replace: true });
      }, 350);
    } catch (error) {
      setPhase("idle");
      if (error instanceof ApiError) {
        if (error.code === "VALIDATION_FAILED") {
          const fieldErrors = parseFieldErrors(error.details);
          if (Object.keys(fieldErrors).length > 0) {
            setErrors(fieldErrors);
            focusFirstError(fieldErrors);
            return;
          }
        }
        if (error.code === "ALREADY_INITIALIZED") {
          await refresh();
          navigate("/login", {
            replace: true,
            state: { message: "工作区已被初始化，请登录", username: form.username.trim() },
          });
          return;
        }
        setFormError(error.message);
        return;
      }
      setFormError("网络连接失败，请确认服务正在运行后重试。");
    }
  }

  const submitting = phase === "submitting";
  const succeeded = phase === "success";

  return (
    <AuthLayout tag="首次部署初始化">
      <section className="auth-card" aria-labelledby="init-heading">
        <div className="auth-heading">
          <h1 id="init-heading" className="page-title">
            初始化团队工作区
          </h1>
          <p className="auth-copy">
            创建唯一团队空间与首个管理员账号。提交后自动创建“公司项目 / 日常工作 /
            其他项目”默认分组，不自动生成示例项目。
          </p>
        </div>

        <form className="auth-form" onSubmit={handleSubmit} noValidate>
          <div className="auth-form-stack">
            <div className="form-field">
              <div className="form-label-row">
                <label className="form-label" htmlFor={fieldIDs.teamName}>
                  团队名称<span className="form-req">*</span>
                </label>
                <span className="form-counter mono">{charCount(form.teamName)} / 30</span>
              </div>
              <input
                id={fieldIDs.teamName}
                className={`auth-input${errors.teamName ? " auth-input--error" : ""}`}
                type="text"
                value={form.teamName}
                onChange={(event) => updateField("teamName", event.target.value)}
                aria-invalid={errors.teamName ? "true" : undefined}
                aria-describedby={errors.teamName ? "init-team-error" : "init-team-hint"}
                autoComplete="organization"
              />
              {errors.teamName ? (
                <p id="init-team-error" className="auth-field-error">
                  <CircleAlert size={14} strokeWidth={1.75} aria-hidden="true" />
                  {errors.teamName}
                </p>
              ) : (
                <p id="init-team-hint" className="auth-hint">
                  显示在全员顶栏，1–30 字符
                </p>
              )}
            </div>

            <div className="form-grid">
              <div className="form-field">
                <label className="form-label" htmlFor={fieldIDs.username}>
                  管理员用户名<span className="form-req">*</span>
                </label>
                <input
                  id={fieldIDs.username}
                  className={`auth-input mono${errors.username ? " auth-input--error" : ""}`}
                  type="text"
                  value={form.username}
                  onChange={(event) => updateField("username", event.target.value)}
                  aria-invalid={errors.username ? "true" : undefined}
                  aria-describedby={errors.username ? "init-user-error" : "init-user-hint"}
                  autoComplete="username"
                  spellCheck={false}
                />
                {errors.username ? (
                  <p id="init-user-error" className="auth-field-error">
                    <CircleAlert size={14} strokeWidth={1.75} aria-hidden="true" />
                    {errors.username}
                  </p>
                ) : (
                  <p id="init-user-hint" className="auth-hint">
                    3–32 位，创建后不可改
                  </p>
                )}
              </div>

              <div className="form-field">
                <label className="form-label" htmlFor={fieldIDs.displayName}>
                  显示名<span className="form-req">*</span>
                </label>
                <input
                  id={fieldIDs.displayName}
                  className={`auth-input${errors.displayName ? " auth-input--error" : ""}`}
                  type="text"
                  value={form.displayName}
                  onChange={(event) => updateField("displayName", event.target.value)}
                  aria-invalid={errors.displayName ? "true" : undefined}
                  aria-describedby={errors.displayName ? "init-display-error" : "init-display-hint"}
                  autoComplete="name"
                />
                {errors.displayName ? (
                  <p id="init-display-error" className="auth-field-error">
                    <CircleAlert size={14} strokeWidth={1.75} aria-hidden="true" />
                    {errors.displayName}
                  </p>
                ) : (
                  <p id="init-display-hint" className="auth-hint">
                    1–20 字符，界面显示姓名
                  </p>
                )}
              </div>
            </div>

            <div className="form-grid">
              <div className="form-field">
                <label className="form-label" htmlFor={fieldIDs.password}>
                  密码<span className="form-req">*</span>
                </label>
                <input
                  id={fieldIDs.password}
                  className={`auth-input mono${errors.password ? " auth-input--error" : ""}`}
                  type="password"
                  value={form.password}
                  onChange={(event) => updateField("password", event.target.value)}
                  aria-invalid={errors.password ? "true" : undefined}
                  aria-describedby={errors.password ? "init-secret-error" : "init-secret-hint"}
                  autoComplete="new-password"
                />
                {errors.password ? (
                  <p id="init-secret-error" className="auth-field-error">
                    <CircleAlert size={14} strokeWidth={1.75} aria-hidden="true" />
                    {errors.password}
                  </p>
                ) : (
                  <p id="init-secret-hint" className="auth-hint">
                    8–64 字符，不能与用户名相同
                  </p>
                )}
              </div>

              <div className="form-field">
                <label className="form-label" htmlFor={fieldIDs.confirmPassword}>
                  确认密码<span className="form-req">*</span>
                </label>
                <input
                  id={fieldIDs.confirmPassword}
                  className={`auth-input mono${errors.confirmPassword ? " auth-input--error" : ""}`}
                  type="password"
                  value={form.confirmPassword}
                  onChange={(event) => updateField("confirmPassword", event.target.value)}
                  aria-invalid={errors.confirmPassword ? "true" : undefined}
                  aria-describedby={errors.confirmPassword ? "init-confirm-error" : undefined}
                  autoComplete="new-password"
                />
                {errors.confirmPassword ? (
                  <p id="init-confirm-error" className="auth-field-error">
                    <CircleAlert size={14} strokeWidth={1.75} aria-hidden="true" />
                    {errors.confirmPassword}
                  </p>
                ) : null}
              </div>
            </div>
          </div>

          {formError ? (
            <div className="auth-notice auth-notice--danger" role="alert">
              <TriangleAlert size={16} strokeWidth={1.75} aria-hidden="true" />
              <span>{formError}</span>
            </div>
          ) : null}

          <div className="auth-card-footer">
            <span className="auth-footnote">带 * 为必填项</span>
            <button
              type="submit"
              className={`auth-submit auth-submit--inline${succeeded ? " is-success" : ""}`}
              disabled={submitting || succeeded}
            >
              {submitting ? (
                <LoaderCircle
                  className="auth-spinner"
                  size={16}
                  strokeWidth={1.75}
                  aria-hidden="true"
                />
              ) : null}
              {succeeded ? <Check size={16} strokeWidth={2} aria-hidden="true" /> : null}
              {succeeded ? "初始化完成" : submitting ? "正在初始化…" : "完成初始化并进入总览"}
            </button>
          </div>
          <p className="sr-only" aria-live="polite">
            {succeeded ? "初始化完成，正在进入总览。" : submitting ? "正在初始化。" : ""}
          </p>
        </form>
      </section>
    </AuthLayout>
  );
}
