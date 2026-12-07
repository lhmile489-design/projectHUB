import { useQueryClient } from "@tanstack/react-query";
import { CheckCircle2, LoaderCircle, TriangleAlert } from "lucide-react";
import { useState, type FormEvent } from "react";

import { ApiError, apiFetch } from "@/api/client";
import type { Bootstrap, Me } from "@/api/types";
import { useAuth } from "@/auth/auth-context";
import { useSaveDisabled } from "@/realtime/connection-context";

interface PasswordForm {
  currentPassword: string;
  newPassword: string;
  confirmPassword: string;
}

type PasswordField = keyof PasswordForm;

function passwordFieldErrors(
  form: PasswordForm,
  username: string,
): Partial<Record<PasswordField, string>> {
  const errors: Partial<Record<PasswordField, string>> = {};
  if (!form.currentPassword) {
    errors.currentPassword = "请输入原密码";
  }
  if (Array.from(form.newPassword).length < 8 || Array.from(form.newPassword).length > 64) {
    errors.newPassword = "新密码需为 8–64 个字符";
  } else if (form.newPassword.toLowerCase() === username.toLowerCase()) {
    errors.newPassword = "新密码不能与用户名相同";
  } else if (form.newPassword === form.currentPassword) {
    errors.newPassword = "新密码不能与当前密码相同";
  }
  if (form.confirmPassword !== form.newPassword) {
    errors.confirmPassword = "两次输入的新密码不一致";
  }
  return errors;
}

function parseFieldErrors(details: unknown): Partial<Record<PasswordField, string>> {
  if (typeof details !== "object" || details === null) {
    return {};
  }
  const fields = (details as { fields?: unknown }).fields;
  if (!Array.isArray(fields)) {
    return {};
  }
  const errors: Partial<Record<PasswordField, string>> = {};
  for (const item of fields) {
    if (typeof item !== "object" || item === null) {
      continue;
    }
    const path = (item as { path?: unknown }).path;
    const message = (item as { message?: unknown }).message;
    if (
      typeof path === "string" &&
      (path === "currentPassword" || path === "newPassword") &&
      typeof message === "string"
    ) {
      errors[path] = message;
    }
  }
  return errors;
}

function latestMe(details: unknown): Me | null {
  if (typeof details !== "object" || details === null) {
    return null;
  }
  const latest = (details as { latest?: unknown }).latest;
  if (typeof latest !== "object" || latest === null) {
    return null;
  }
  const value = latest as Partial<Me>;
  if (
    typeof value.id === "number" &&
    typeof value.username === "string" &&
    typeof value.displayName === "string" &&
    (value.role === "admin" || value.role === "member") &&
    typeof value.mustChangePassword === "boolean" &&
    typeof value.version === "number"
  ) {
    return value as Me;
  }
  return null;
}

export function ProfilePage() {
  const { bootstrap } = useAuth();
  const queryClient = useQueryClient();
  const user = bootstrap?.user;
  const [displayName, setDisplayName] = useState(user?.displayName ?? "");
  const [profileMessage, setProfileMessage] = useState<string | null>(null);
  const [profileError, setProfileError] = useState<string | null>(null);
  const [savingProfile, setSavingProfile] = useState(false);
  const saveDisabled = useSaveDisabled(savingProfile);
  const [passwordForm, setPasswordForm] = useState<PasswordForm>({
    currentPassword: "",
    newPassword: "",
    confirmPassword: "",
  });
  const [passwordErrors, setPasswordErrors] = useState<Partial<Record<PasswordField, string>>>({});
  const [passwordMessage, setPasswordMessage] = useState<string | null>(null);
  const [passwordError, setPasswordError] = useState<string | null>(null);
  const [savingPassword, setSavingPassword] = useState(false);

  if (!user) {
    return null;
  }
  const currentUser = user;

  const initial = Array.from(currentUser.displayName)[0] ?? currentUser.username[0] ?? "?";
  const avatarClass = `avatar avatar--${((currentUser.id - 1) % 6) + 1}`;
  const roleLabel = currentUser.role === "admin" ? "管理员" : "成员";

  function updatePasswordField(field: PasswordField, value: string) {
    setPasswordForm((current) => ({ ...current, [field]: value }));
    setPasswordErrors((current) => {
      if (!current[field]) {
        return current;
      }
      const next = { ...current };
      delete next[field];
      return next;
    });
    setPasswordError(null);
    setPasswordMessage(null);
  }

  async function saveDisplayName(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (savingProfile) {
      return;
    }
    const normalized = displayName.trim();
    if (Array.from(normalized).length < 1 || Array.from(normalized).length > 20) {
      setProfileError("显示名需为 1–20 个字符");
      return;
    }
    setSavingProfile(true);
    setProfileError(null);
    setProfileMessage(null);
    try {
      const response = await apiFetch<{ user: Me }>("/api/me", {
        method: "PATCH",
        body: JSON.stringify({ baseVersion: currentUser.version, displayName: normalized }),
      });
      if (bootstrap) {
        queryClient.setQueryData<Bootstrap>(["bootstrap"], { ...bootstrap, user: response.user });
      }
      setDisplayName(response.user.displayName);
      setProfileMessage("显示名已更新");
    } catch (caught) {
      if (caught instanceof ApiError && caught.code === "VERSION_CONFLICT") {
        const latest = latestMe(caught.details);
        if (latest) {
          if (bootstrap) {
            queryClient.setQueryData<Bootstrap>(["bootstrap"], { ...bootstrap, user: latest });
          }
          setDisplayName(latest.displayName);
        }
        setProfileError("显示名已被他人修改，已刷新为最新值，请确认后再保存");
      } else {
        setProfileError(caught instanceof ApiError ? caught.message : "网络连接失败，请稍后重试。");
      }
    } finally {
      setSavingProfile(false);
    }
  }

  async function savePassword(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (savingPassword) {
      return;
    }
    const errors = passwordFieldErrors(passwordForm, currentUser.username);
    if (Object.keys(errors).length > 0) {
      setPasswordErrors(errors);
      return;
    }
    setSavingPassword(true);
    setPasswordError(null);
    setPasswordMessage(null);
    try {
      await apiFetch<void>("/api/me/password", {
        method: "POST",
        body: JSON.stringify({
          currentPassword: passwordForm.currentPassword,
          newPassword: passwordForm.newPassword,
        }),
      });
      setPasswordForm({ currentPassword: "", newPassword: "", confirmPassword: "" });
      setPasswordErrors({});
      setPasswordMessage("密码已更新，其他设备上的登录会话已失效");
      if (bootstrap) {
        queryClient.setQueryData<Bootstrap>(["bootstrap"], {
          ...bootstrap,
          user: { ...currentUser, mustChangePassword: false },
        });
      }
    } catch (caught) {
      if (caught instanceof ApiError && caught.code === "VALIDATION_FAILED") {
        const fieldErrors = parseFieldErrors(caught.details);
        if (Object.keys(fieldErrors).length > 0) {
          setPasswordErrors(fieldErrors);
          return;
        }
      }
      setPasswordError(caught instanceof ApiError ? caught.message : "网络连接失败，请稍后重试。");
    } finally {
      setSavingPassword(false);
    }
  }

  return (
    <div className="settings-grid">
      <section className="settings-card" aria-labelledby="profile-basic-title">
        <div className="settings-card-heading">
          <h2 id="profile-basic-title" className="settings-card-title">
            个人资料
          </h2>
          <p className="auth-hint">修改显示名后，你负责的项目、任务与历史进展将同步展示新姓名。</p>
        </div>
        <div className="profile-identity">
          <span className={`avatar avatar--lg ${avatarClass}`} aria-hidden="true">
            {initial}
          </span>
          <div className="profile-identity-text">
            <span className="profile-name">{currentUser.displayName}</span>
            <span className="auth-hint">
              角色：{roleLabel} · 用户名：<span className="mono">{currentUser.username}</span>
            </span>
          </div>
        </div>

        <form className="auth-form" onSubmit={saveDisplayName} noValidate>
          <div className="form-field">
            <label className="form-label" htmlFor="prof-username">
              用户名（登录账号，不可修改）
            </label>
            <input
              id="prof-username"
              className="auth-input mono"
              type="text"
              value={currentUser.username}
              readOnly
            />
          </div>
          <div className="form-field">
            <div className="form-label-row">
              <label className="form-label" htmlFor="prof-display">
                显示名<span className="form-req">*</span>
              </label>
              <span className="form-counter mono">{Array.from(displayName).length} / 20</span>
            </div>
            <input
              id="prof-display"
              className="auth-input"
              type="text"
              value={displayName}
              onChange={(event) => {
                setDisplayName(event.target.value);
                setProfileError(null);
                setProfileMessage(null);
              }}
              aria-invalid={profileError ? "true" : undefined}
              aria-describedby={profileError ? "prof-display-error" : undefined}
            />
          </div>
          {profileError ? (
            <div id="prof-display-error" className="auth-notice auth-notice--danger" role="alert">
              <TriangleAlert size={16} strokeWidth={1.75} aria-hidden="true" />
              <span>{profileError}</span>
            </div>
          ) : null}
          {profileMessage ? (
            <div className="auth-notice auth-notice--success" role="status">
              <CheckCircle2 size={16} strokeWidth={1.75} aria-hidden="true" />
              <span>{profileMessage}</span>
            </div>
          ) : null}
          <div className="settings-card-footer">
            <button type="submit" className="auth-submit" disabled={saveDisabled}>
              {savingProfile ? (
                <LoaderCircle
                  className="auth-spinner"
                  size={16}
                  strokeWidth={1.75}
                  aria-hidden="true"
                />
              ) : null}
              保存显示名
            </button>
          </div>
        </form>
      </section>

      <section className="settings-card" aria-labelledby="profile-password-title">
        <div className="settings-card-heading">
          <h2 id="profile-password-title" className="settings-card-title">
            修改密码
          </h2>
          <p className="auth-hint">
            修改成功后，你在其他浏览器或电脑上的登录会话将立即失效，当前会话保持登录。
          </p>
        </div>

        <form className="auth-form" onSubmit={savePassword} noValidate>
          <div className="form-field">
            <label className="form-label" htmlFor="cp-old">
              原密码<span className="form-req">*</span>
            </label>
            <input
              id="cp-old"
              className={`auth-input mono${passwordErrors.currentPassword ? " auth-input--error" : ""}`}
              type="password"
              value={passwordForm.currentPassword}
              onChange={(event) => updatePasswordField("currentPassword", event.target.value)}
              aria-invalid={passwordErrors.currentPassword ? "true" : undefined}
              aria-describedby={passwordErrors.currentPassword ? "cp-old-error" : undefined}
              autoComplete="current-password"
            />
            {passwordErrors.currentPassword ? (
              <p id="cp-old-error" className="auth-field-error">
                {passwordErrors.currentPassword}
              </p>
            ) : null}
          </div>
          <div className="form-field">
            <label className="form-label" htmlFor="cp-new">
              新密码<span className="form-req">*</span>
            </label>
            <input
              id="cp-new"
              className={`auth-input mono${passwordErrors.newPassword ? " auth-input--error" : ""}`}
              type="password"
              value={passwordForm.newPassword}
              onChange={(event) => updatePasswordField("newPassword", event.target.value)}
              aria-invalid={passwordErrors.newPassword ? "true" : undefined}
              aria-describedby={passwordErrors.newPassword ? "cp-new-error" : "cp-new-hint"}
              autoComplete="new-password"
            />
            {passwordErrors.newPassword ? (
              <p id="cp-new-error" className="auth-field-error">
                {passwordErrors.newPassword}
              </p>
            ) : (
              <p id="cp-new-hint" className="auth-hint">
                8–64 字符，不能与用户名 {currentUser.username} 相同
              </p>
            )}
          </div>
          <div className="form-field">
            <label className="form-label" htmlFor="cp-new2">
              确认新密码<span className="form-req">*</span>
            </label>
            <input
              id="cp-new2"
              className={`auth-input mono${passwordErrors.confirmPassword ? " auth-input--error" : ""}`}
              type="password"
              value={passwordForm.confirmPassword}
              onChange={(event) => updatePasswordField("confirmPassword", event.target.value)}
              aria-invalid={passwordErrors.confirmPassword ? "true" : undefined}
              aria-describedby={passwordErrors.confirmPassword ? "cp-new2-error" : undefined}
              autoComplete="new-password"
            />
            {passwordErrors.confirmPassword ? (
              <p id="cp-new2-error" className="auth-field-error">
                {passwordErrors.confirmPassword}
              </p>
            ) : null}
          </div>
          {passwordError ? (
            <div className="auth-notice auth-notice--danger" role="alert">
              <TriangleAlert size={16} strokeWidth={1.75} aria-hidden="true" />
              <span>{passwordError}</span>
            </div>
          ) : null}
          {passwordMessage ? (
            <div className="auth-notice auth-notice--success" role="status">
              <CheckCircle2 size={16} strokeWidth={1.75} aria-hidden="true" />
              <span>{passwordMessage}</span>
            </div>
          ) : null}
          <div className="settings-card-footer">
            <button
              type="submit"
              className="auth-submit auth-submit--secondary"
              disabled={savingPassword}
            >
              {savingPassword ? (
                <LoaderCircle
                  className="auth-spinner"
                  size={16}
                  strokeWidth={1.75}
                  aria-hidden="true"
                />
              ) : null}
              更新密码
            </button>
          </div>
        </form>
      </section>
    </div>
  );
}
