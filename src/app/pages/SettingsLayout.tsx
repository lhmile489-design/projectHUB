import { Database, Layers, UserRound, Users } from "lucide-react";
import { Link, Navigate, Outlet, useLocation } from "react-router";

import { useAuth } from "@/auth/auth-context";
import { cn } from "@/lib/utils";

export function SettingsLayout() {
  const { bootstrap } = useAuth();
  const { pathname } = useLocation();
  const user = bootstrap?.user;
  if (!user) {
    return null;
  }
  if (
    (pathname.startsWith("/settings/members") ||
      pathname.startsWith("/settings/groups") ||
      pathname.startsWith("/settings/backups")) &&
    user.role !== "admin"
  ) {
    return <Navigate to="/settings" replace />;
  }
  const isMembers = pathname.startsWith("/settings/members");
  const isGroups = pathname.startsWith("/settings/groups");
  const isBackups = pathname.startsWith("/settings/backups");
  const subtitle = isBackups
    ? "数据库在线备份 · 每日自动备份一次并保留最近 7 份"
    : isGroups
      ? "项目分组维护 · 重命名对关联项目立即生效，至少保留 1 个分组"
      : user.role === "admin"
        ? `团队与系统管理（管理员：${user.displayName}）`
        : `个人资料与登录凭据（当前登录：${user.displayName}）`;
  return (
    <div className="settings-page">
      <div className="page-header">
        <div className="page-title-group">
          <h1 className="page-title">设置</h1>
          <span className="page-subtitle">{subtitle}</span>
        </div>
      </div>

      <nav className="settings-tabs" aria-label="设置子导航">
        {user.role === "admin" ? (
          <>
            <Link className={cn("settings-tab", isMembers && "is-active")} to="/settings/members">
              <Users size={16} strokeWidth={1.75} aria-hidden="true" />
              成员管理
            </Link>
            <Link className={cn("settings-tab", isGroups && "is-active")} to="/settings/groups">
              <Layers size={16} strokeWidth={1.75} aria-hidden="true" />
              分组管理
            </Link>
            <Link className={cn("settings-tab", isBackups && "is-active")} to="/settings/backups">
              <Database size={16} strokeWidth={1.75} aria-hidden="true" />
              数据备份
            </Link>
          </>
        ) : null}
        <Link
          className={cn("settings-tab", !isMembers && !isGroups && !isBackups && "is-active")}
          to="/settings"
        >
          <UserRound size={16} strokeWidth={1.75} aria-hidden="true" />
          个人设置
        </Link>
      </nav>

      <Outlet />
    </div>
  );
}
