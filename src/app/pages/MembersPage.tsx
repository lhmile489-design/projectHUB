import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Ban, CheckCircle2, KeyRound, Pencil, Plus, Search, X } from "lucide-react";
import { useEffect, useRef, useState, type FormEvent, type ReactNode } from "react";

import { ApiError, apiFetch } from "@/api/client";
import type { Member, MemberListResponse, Role } from "@/api/types";
import { useAuth } from "@/auth/auth-context";
import { useSaveDisabled } from "@/realtime/connection-context";
import { useIdempotentCreate } from "../useIdempotentCreate";
import { newRequestID } from "@/lib/id";

function formatDate(value: string): string {
  return value.slice(0, 10);
}

function parseFields(details: unknown): Record<string, string> {
  if (typeof details !== "object" || details === null) {
    return {};
  }
  const fields = (details as { fields?: unknown }).fields;
  if (!Array.isArray(fields)) {
    return {};
  }
  const result: Record<string, string> = {};
  for (const item of fields) {
    if (typeof item !== "object" || item === null) {
      continue;
    }
    const path = (item as { path?: unknown }).path;
    const message = (item as { message?: unknown }).message;
    if (typeof path === "string" && typeof message === "string") {
      result[path] = message;
    }
  }
  return result;
}

function ruleOf(error: ApiError): string | null {
  if (typeof error.details !== "object" || error.details === null) {
    return null;
  }
  const rule = (error.details as { rule?: unknown }).rule;
  return typeof rule === "string" ? rule : null;
}

function ModalFrame({
  title,
  children,
  footer,
  onClose,
  width = "medium",
}: {
  title: string;
  children: ReactNode;
  footer: ReactNode;
  onClose: () => void;
  width?: "small" | "medium";
}) {
  useEffect(() => {
    function handleKey(event: KeyboardEvent) {
      if (event.key === "Escape") {
        onClose();
      }
    }
    window.addEventListener("keydown", handleKey);
    return () => window.removeEventListener("keydown", handleKey);
  }, [onClose]);

  return (
    <div className="session-dialog-overlay">
      <section
        className={`session-dialog member-dialog member-dialog--${width}`}
        role="dialog"
        aria-modal="true"
        aria-labelledby="member-dialog-title"
      >
        <header className="session-dialog-header member-dialog-header">
          <h2 id="member-dialog-title" className="session-dialog-title">
            {title}
          </h2>
          <button type="button" className="member-dialog-close" aria-label="关闭" onClick={onClose}>
            <X size={18} strokeWidth={1.75} aria-hidden="true" />
          </button>
        </header>
        <div className="session-dialog-body">{children}</div>
        <footer className="session-dialog-footer member-dialog-footer">{footer}</footer>
      </section>
    </div>
  );
}

function CreateMemberDialog({
  onClose,
  onChanged,
}: {
  onClose: () => void;
  onChanged: () => Promise<unknown>;
}) {
  const requestID = useRef(newRequestID());
  const [username, setUsername] = useState("");
  const [displayName, setDisplayName] = useState("");
  const [role, setRole] = useState<Role>("member");
  const [password, setPassword] = useState("");
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [formError, setFormError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const create = useIdempotentCreate<Member>({
    onSuccess: async () => {
      await onChanged();
      onClose();
    },
    onError: (caught) => {
      if (caught instanceof ApiError) {
        if (caught.code === "NAME_TAKEN") {
          setErrors({ username: "该用户名已被使用" });
          return;
        }
        if (caught.code === "VALIDATION_FAILED") {
          const fields = parseFields(caught.details);
          if (Object.keys(fields).length > 0) {
            setErrors(fields);
            return;
          }
        }
        setFormError(caught.message);
      } else {
        setFormError("网络连接失败，请稍后重试。");
      }
    },
  });
  const saveDisabled = useSaveDisabled(submitting || create.verifying);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (submitting) {
      return;
    }
    const next: Record<string, string> = {};
    if (!/^[A-Za-z0-9_.-]{3,32}$/.test(username.trim())) {
      next.username = "用户名需为 3–32 位字母、数字、_ . -";
    }
    if (Array.from(displayName.trim()).length < 1 || Array.from(displayName.trim()).length > 20) {
      next.displayName = "显示名需为 1–20 个字符";
    }
    if (Array.from(password).length < 8 || Array.from(password).length > 64) {
      next.initialPassword = "初始密码需为 8–64 个字符";
    } else if (password.toLowerCase() === username.trim().toLowerCase()) {
      next.initialPassword = "初始密码不能与用户名相同";
    }
    if (Object.keys(next).length > 0) {
      setErrors(next);
      return;
    }
    setSubmitting(true);
    setErrors({});
    setFormError(null);
    await create.run(() =>
      apiFetch<Member>("/api/users", {
        method: "POST",
        body: JSON.stringify({
          requestId: requestID.current,
          username: username.trim(),
          displayName: displayName.trim(),
          role,
          initialPassword: password,
        }),
      }),
    );
    setSubmitting(false);
  }

  return (
    <ModalFrame
      title="新建成员"
      onClose={onClose}
      footer={
        <>
          <button type="button" className="auth-submit auth-submit--secondary" onClick={onClose}>
            取消
          </button>
          <button
            type="submit"
            form="create-member-form"
            className="auth-submit"
            disabled={saveDisabled}
          >
            {submitting || create.status === "saving"
              ? "正在创建…"
              : create.verifying
                ? "正在核实…"
                : "创建账号"}
          </button>
        </>
      }
    >
      <form id="create-member-form" className="auth-form" onSubmit={submit} noValidate>
        {create.verifying ? (
          <div className="auth-notice auth-notice--warn" role="status" aria-live="polite">
            保存结果未知，正在核实… 网络请求超时，系统正凭唯一请求标识向服务端核实是否已创建成功。
          </div>
        ) : null}
        <div className="form-grid">
          <div className="form-field">
            <label className="form-label" htmlFor="nm-user">
              用户名<span className="form-req">*</span>
            </label>
            <input
              id="nm-user"
              disabled={create.verifying}
              className={`auth-input mono${errors.username ? " auth-input--error" : ""}`}
              value={username}
              onChange={(event) => setUsername(event.target.value)}
              aria-invalid={errors.username ? "true" : undefined}
              autoComplete="off"
              autoFocus
            />
            {errors.username ? (
              <p className="auth-field-error">{errors.username}</p>
            ) : (
              <p className="auth-hint">创建后不可修改</p>
            )}
          </div>
          <div className="form-field">
            <label className="form-label" htmlFor="nm-name">
              显示名<span className="form-req">*</span>
            </label>
            <input
              id="nm-name"
              disabled={create.verifying}
              className={`auth-input${errors.displayName ? " auth-input--error" : ""}`}
              value={displayName}
              onChange={(event) => setDisplayName(event.target.value)}
              aria-invalid={errors.displayName ? "true" : undefined}
            />
            {errors.displayName ? <p className="auth-field-error">{errors.displayName}</p> : null}
          </div>
          <div className="form-field">
            <label className="form-label" htmlFor="nm-role">
              角色<span className="form-req">*</span>
            </label>
            <select
              id="nm-role"
              disabled={create.verifying}
              className="auth-input"
              value={role}
              onChange={(event) => setRole(event.target.value as Role)}
            >
              <option value="member">成员（默认）</option>
              <option value="admin">管理员</option>
            </select>
          </div>
          <div className="form-field">
            <label className="form-label" htmlFor="nm-secret">
              初始密码<span className="form-req">*</span>
            </label>
            <input
              id="nm-secret"
              disabled={create.verifying}
              className={`auth-input mono${errors.initialPassword ? " auth-input--error" : ""}`}
              type="password"
              value={password}
              onChange={(event) => setPassword(event.target.value)}
              aria-invalid={errors.initialPassword ? "true" : undefined}
              autoComplete="new-password"
            />
            {errors.initialPassword ? (
              <p className="auth-field-error">{errors.initialPassword}</p>
            ) : (
              <p className="auth-hint">成员首次登录须强制改密</p>
            )}
          </div>
        </div>
        {formError ? (
          <div className="auth-notice auth-notice--danger" role="alert">
            {formError}
          </div>
        ) : null}
      </form>
    </ModalFrame>
  );
}

function EditMemberDialog({
  member,
  onClose,
  onChanged,
}: {
  member: Member;
  onClose: () => void;
  onChanged: () => Promise<unknown>;
}) {
  const [displayName, setDisplayName] = useState(member.displayName);
  const [role, setRole] = useState<Role>(member.role);
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const saveDisabled = useSaveDisabled(submitting);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (submitting) {
      return;
    }
    if (Array.from(displayName.trim()).length < 1 || Array.from(displayName.trim()).length > 20) {
      setError("显示名需为 1–20 个字符");
      return;
    }
    setSubmitting(true);
    setError(null);
    try {
      await apiFetch<Member>(`/api/users/${member.id}`, {
        method: "PATCH",
        body: JSON.stringify({
          baseVersion: member.version,
          displayName: displayName.trim(),
          role,
        }),
      });
      await onChanged();
      onClose();
    } catch (caught) {
      if (caught instanceof ApiError) {
        if (caught.code === "VERSION_CONFLICT") {
          setError("成员信息已被他人修改，请关闭后刷新重试");
        } else if (caught.code === "RULE_VIOLATION" && ruleOf(caught) === "last_admin") {
          setError("至少保留 1 名启用管理员，不能降级最后一名管理员");
        } else {
          setError(caught.message);
        }
      } else {
        setError("网络连接失败，请稍后重试。");
      }
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <ModalFrame
      title={`编辑成员：${member.displayName}`}
      onClose={onClose}
      footer={
        <>
          <button type="button" className="auth-submit auth-submit--secondary" onClick={onClose}>
            取消
          </button>
          <button
            type="submit"
            form="edit-member-form"
            className="auth-submit"
            disabled={saveDisabled}
          >
            {submitting ? "正在保存…" : "保存修改"}
          </button>
        </>
      }
    >
      <form id="edit-member-form" className="auth-form" onSubmit={submit} noValidate>
        <div className="form-field">
          <label className="form-label" htmlFor="em-name">
            显示名<span className="form-req">*</span>
          </label>
          <input
            id="em-name"
            className="auth-input"
            value={displayName}
            onChange={(event) => setDisplayName(event.target.value)}
            autoFocus
          />
        </div>
        <div className="form-field">
          <label className="form-label" htmlFor="em-role">
            角色
          </label>
          <select
            id="em-role"
            className="auth-input"
            value={role}
            onChange={(event) => setRole(event.target.value as Role)}
          >
            <option value="member">成员</option>
            <option value="admin">管理员</option>
          </select>
        </div>
        {error ? (
          <div className="auth-notice auth-notice--danger" role="alert">
            {error}
          </div>
        ) : null}
      </form>
    </ModalFrame>
  );
}

function DisableMemberDialog({
  member,
  onClose,
  onChanged,
}: {
  member: Member;
  onClose: () => void;
  onChanged: () => Promise<unknown>;
}) {
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const saveDisabled = useSaveDisabled(submitting);

  async function confirm() {
    setSubmitting(true);
    setError(null);
    try {
      await apiFetch<Member>(`/api/users/${member.id}/disable`, { method: "POST" });
      await onChanged();
      onClose();
    } catch (caught) {
      if (caught instanceof ApiError) {
        if (caught.code === "RULE_VIOLATION" && ruleOf(caught) === "self_disable") {
          setError("不能停用自己");
        } else if (caught.code === "RULE_VIOLATION" && ruleOf(caught) === "last_admin") {
          setError("至少保留 1 名启用管理员，不能停用最后一名管理员");
        } else {
          setError(caught.message);
        }
      } else {
        setError("网络连接失败，请稍后重试。");
      }
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <ModalFrame
      title="停用成员"
      width="small"
      onClose={onClose}
      footer={
        <>
          <button
            type="button"
            className="auth-submit auth-submit--secondary"
            onClick={onClose}
            autoFocus
          >
            取消
          </button>
          <button
            type="button"
            className="auth-submit auth-submit--danger"
            onClick={() => void confirm()}
            disabled={saveDisabled}
          >
            {submitting ? "正在停用…" : "停用账号"}
          </button>
        </>
      }
    >
      <p className="session-dialog-copy">
        停用 {member.displayName}（<span className="mono">{member.username}</span>
        ）后，其所有登录会话立即失效且无法再登录。负责的项目和任务保持不变。
      </p>
      {error ? (
        <div className="auth-notice auth-notice--danger" role="alert">
          {error}
        </div>
      ) : null}
    </ModalFrame>
  );
}

function ResetPasswordDialog({
  member,
  onClose,
  onChanged,
}: {
  member: Member;
  onClose: () => void;
  onChanged: () => Promise<unknown>;
}) {
  const [password, setPassword] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const saveDisabled = useSaveDisabled(submitting);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (submitting) {
      return;
    }
    if (Array.from(password).length < 8 || Array.from(password).length > 64) {
      setError("临时密码需为 8–64 个字符");
      return;
    }
    setSubmitting(true);
    setError(null);
    try {
      await apiFetch<void>(`/api/users/${member.id}/reset-password`, {
        method: "POST",
        body: JSON.stringify({ newPassword: password }),
      });
      await onChanged();
      onClose();
    } catch (caught) {
      setError(caught instanceof ApiError ? caught.message : "网络连接失败，请稍后重试。");
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <ModalFrame
      title={`重置密码：${member.displayName}`}
      onClose={onClose}
      footer={
        <>
          <button type="button" className="auth-submit auth-submit--secondary" onClick={onClose}>
            取消
          </button>
          <button
            type="submit"
            form="reset-member-form"
            className="auth-submit"
            disabled={saveDisabled}
          >
            {submitting ? "正在重置…" : "确认重置"}
          </button>
        </>
      }
    >
      <form id="reset-member-form" className="auth-form" onSubmit={submit} noValidate>
        <p className="session-dialog-copy">
          设置新的临时密码后，{member.displayName} 所有已登录会话将立即失效，下次登录强制修改密码。
        </p>
        <div className="form-field">
          <label className="form-label" htmlFor="rm-secret">
            新临时密码<span className="form-req">*</span>
          </label>
          <input
            id="rm-secret"
            className="auth-input mono"
            type="password"
            value={password}
            onChange={(event) => setPassword(event.target.value)}
            autoComplete="new-password"
            autoFocus
          />
        </div>
        {error ? (
          <div className="auth-notice auth-notice--danger" role="alert">
            {error}
          </div>
        ) : null}
      </form>
    </ModalFrame>
  );
}

export function MembersPage() {
  const { bootstrap } = useAuth();
  const queryClient = useQueryClient();
  const [q, setQ] = useState("");
  const [message, setMessage] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [creating, setCreating] = useState(false);
  const [editing, setEditing] = useState<Member | null>(null);
  const [disabling, setDisabling] = useState<Member | null>(null);
  const [resetting, setResetting] = useState<Member | null>(null);
  const query = useQuery<MemberListResponse>({
    queryKey: ["members", q],
    queryFn: () => apiFetch<MemberListResponse>(`/api/users?q=${encodeURIComponent(q)}`),
  });
  const currentUser = bootstrap?.user;

  async function refresh() {
    await queryClient.invalidateQueries({ queryKey: ["members"] });
  }

  async function enable(member: Member) {
    setError(null);
    setMessage(null);
    try {
      await apiFetch<Member>(`/api/users/${member.id}/enable`, { method: "POST" });
      await refresh();
      setMessage(`已启用 ${member.displayName}`);
    } catch (caught) {
      setError(caught instanceof ApiError ? caught.message : "网络连接失败，请稍后重试。");
    }
  }

  return (
    <div className="members-page">
      <div className="filter-bar">
        <label className="search-box" aria-label="按显示名或用户名搜索成员">
          <Search size={16} strokeWidth={1.75} aria-hidden="true" />
          <input
            type="search"
            placeholder="搜索显示名或用户名…"
            value={q}
            onChange={(event) => setQ(event.target.value)}
          />
        </label>
        <button type="button" className="auth-submit" onClick={() => setCreating(true)}>
          <Plus size={16} strokeWidth={1.75} aria-hidden="true" />
          新建成员
        </button>
      </div>

      {message ? (
        <div className="auth-notice auth-notice--success" role="status">
          <CheckCircle2 size={16} strokeWidth={1.75} aria-hidden="true" />
          <span>{message}</span>
        </div>
      ) : null}
      {error ? (
        <div className="auth-notice auth-notice--danger" role="alert">
          <span>{error}</span>
        </div>
      ) : null}

      <div className="member-table-wrap">
        <table className="member-table" aria-label="团队成员表格">
          <thead>
            <tr>
              <th>显示名</th>
              <th>用户名</th>
              <th>角色</th>
              <th>状态</th>
              <th>创建时间</th>
              <th>操作</th>
            </tr>
          </thead>
          <tbody>
            {query.isLoading ? (
              <tr>
                <td colSpan={6} className="member-empty">
                  正在加载成员…
                </td>
              </tr>
            ) : null}
            {query.isError ? (
              <tr>
                <td colSpan={6} className="member-empty">
                  无法加载成员，请稍后重试。
                </td>
              </tr>
            ) : null}
            {query.data?.items.length === 0 ? (
              <tr>
                <td colSpan={6} className="member-empty">
                  没有匹配的成员
                </td>
              </tr>
            ) : null}
            {query.data?.items.map((member) => {
              const self = member.id === currentUser?.id;
              return (
                <tr key={member.id} className={member.disabled ? "is-disabled-row" : undefined}>
                  <td>
                    <span className="user-chip">
                      <span
                        className={`avatar avatar--${((member.id - 1) % 6) + 1}${member.disabled ? " avatar--disabled" : ""}`}
                        aria-hidden="true"
                      >
                        {Array.from(member.displayName)[0] ?? member.username[0]}
                      </span>
                      <span className={member.disabled ? "member-name--disabled" : undefined}>
                        {member.displayName}
                      </span>
                      {member.disabled ? (
                        <span className="member-disabled-note">（已停用）</span>
                      ) : null}
                    </span>
                  </td>
                  <td className="mono">{member.username}</td>
                  <td>
                    {member.role === "admin" ? (
                      <span className="badge badge--info">管理员</span>
                    ) : (
                      <span className="tag">成员</span>
                    )}
                  </td>
                  <td>
                    {member.disabled ? (
                      <span className="badge badge--neutral">已停用</span>
                    ) : (
                      <span className="badge badge--ok">启用</span>
                    )}
                  </td>
                  <td className="mono">{formatDate(member.createdAt)}</td>
                  <td>
                    <div className="member-actions">
                      {member.disabled ? (
                        <button
                          type="button"
                          className="auth-submit auth-submit--secondary auth-submit--small"
                          onClick={() => void enable(member)}
                        >
                          启用账号
                        </button>
                      ) : (
                        <>
                          <button
                            type="button"
                            className="auth-submit auth-submit--secondary auth-submit--small"
                            onClick={() => setEditing(member)}
                          >
                            <Pencil size={14} strokeWidth={1.75} aria-hidden="true" />
                            编辑
                          </button>
                          <button
                            type="button"
                            className="auth-submit auth-submit--secondary auth-submit--small"
                            onClick={() => setResetting(member)}
                          >
                            <KeyRound size={14} strokeWidth={1.75} aria-hidden="true" />
                            重置密码
                          </button>
                          <button
                            type="button"
                            className="auth-submit auth-submit--danger-outline auth-submit--small"
                            disabled={self}
                            title={self ? "不能停用自己" : undefined}
                            onClick={() => setDisabling(member)}
                          >
                            <Ban size={14} strokeWidth={1.75} aria-hidden="true" />
                            停用
                          </button>
                        </>
                      )}
                    </div>
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>

      {creating ? (
        <CreateMemberDialog onClose={() => setCreating(false)} onChanged={refresh} />
      ) : null}
      {editing ? (
        <EditMemberDialog member={editing} onClose={() => setEditing(null)} onChanged={refresh} />
      ) : null}
      {disabling ? (
        <DisableMemberDialog
          member={disabling}
          onClose={() => setDisabling(null)}
          onChanged={refresh}
        />
      ) : null}
      {resetting ? (
        <ResetPasswordDialog
          member={resetting}
          onClose={() => setResetting(null)}
          onChanged={refresh}
        />
      ) : null}

      <span className="sr-only" aria-live="polite">
        {query.data ? `共 ${query.data.items.length} 名成员` : ""}
      </span>
    </div>
  );
}
