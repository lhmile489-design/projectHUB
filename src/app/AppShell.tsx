import { useQuery, useQueryClient } from "@tanstack/react-query";
import {
  ChevronDown,
  FolderKanban,
  LayoutDashboard,
  ListTodo,
  LogOut,
  Plus,
  Search,
  Settings,
  Trash2,
  UserRound,
} from "lucide-react";
import type { LucideIcon } from "lucide-react";
import { useCallback, useEffect, useRef, useState, type FormEvent } from "react";
import { Link, Outlet, useLocation, useNavigate, useSearchParams } from "react-router";

import { apiFetch } from "@/api/client";
import type {
  GroupListResponse,
  OverviewResponse,
  ProjectListResponse,
  TrashListResponse,
} from "@/api/types";
import { useAuth } from "@/auth/auth-context";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { cn } from "@/lib/utils";
import { ConnectionBanner } from "@/realtime/ConnectionBanner";
import { useConnection } from "@/realtime/connection-context";
import { ProjectDetailRoute } from "./ProjectDetailRoute";
import { QUICK_VIEWS, countGroups, countQuick, type QuickView } from "./projectFilters";
import { isCloud } from "@/lib/deployment";

interface NavItem {
  to: string;
  label: string;
  icon: LucideIcon;
  end?: boolean;
}

const overviewNav: NavItem = { to: "/", label: "总览", icon: LayoutDashboard, end: true };
const projectsNav: NavItem = { to: "/projects", label: "项目", icon: FolderKanban };
const myTasksNav: NavItem = { to: "/my-tasks", label: "我的任务", icon: ListTodo };
const trashNav: NavItem = { to: "/trash", label: "回收站", icon: Trash2 };
const settingsNav: NavItem = { to: "/settings", label: "设置", icon: Settings };

const quickLabels: Record<QuickView, string> = {
  attention: "需关注",
  overdue: "已逾期",
  dueThisWeek: "本周到期",
  hasOpenTasks: "有未完成任务",
  mine: "我负责的",
  participating: "我参与的",
  done: "已完成",
};

function NavEntry({
  item,
  count,
  dangerCount,
  tooltip,
}: {
  item: NavItem;
  count?: number;
  dangerCount?: number;
  tooltip?: string;
}) {
  const Icon = item.icon;
  const { pathname } = useLocation();
  const active = item.end
    ? pathname === item.to
    : pathname === item.to || pathname.startsWith(`${item.to}/`);
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <Link
          to={item.to}
          aria-label={item.label}
          aria-current={active ? "page" : undefined}
          className={cn("nav-item", active && "nav-item--active")}
        >
          <Icon aria-hidden="true" />
          <span className="nav-label">{item.label}</span>
          {count !== undefined || dangerCount !== undefined ? (
            <span className="nav-item-counts">
              {dangerCount ? (
                <span className="nav-danger-pill" title={`${dangerCount} 个需关注项目`}>
                  {dangerCount}
                </span>
              ) : null}
              {count !== undefined ? <span className="nav-count">{count}</span> : null}
            </span>
          ) : null}
        </Link>
      </TooltipTrigger>
      <TooltipContent side="right" className="sidebar-tooltip">
        {tooltip ?? item.label}
      </TooltipContent>
    </Tooltip>
  );
}

function StatusPill() {
  const { status } = useConnection();
  let variant = "status-pill";
  let label = "正在重连";
  if (status === "connected") {
    label = "已连接";
  } else if (status === "disconnected") {
    variant = "status-pill status-pill--error";
    label = "连接已断开";
  } else {
    variant = "status-pill status-pill--checking";
  }

  return (
    <div className={variant} role="status" aria-live="polite">
      <span className="status-dot" aria-hidden="true" />
      <span>{label}</span>
    </div>
  );
}

function UserMenu() {
  const { bootstrap } = useAuth();
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const [open, setOpen] = useState(false);
  const [loggingOut, setLoggingOut] = useState(false);
  const root = useRef<HTMLDivElement>(null);
  const user = bootstrap?.user;

  useEffect(() => {
    if (!open) {
      return;
    }
    function handlePointer(event: MouseEvent) {
      if (root.current && !root.current.contains(event.target as Node)) {
        setOpen(false);
      }
    }
    function handleKey(event: KeyboardEvent) {
      if (event.key === "Escape") {
        setOpen(false);
      }
    }
    window.addEventListener("mousedown", handlePointer);
    window.addEventListener("keydown", handleKey);
    return () => {
      window.removeEventListener("mousedown", handlePointer);
      window.removeEventListener("keydown", handleKey);
    };
  }, [open]);

  if (!user) {
    return null;
  }
  const initial = Array.from(user.displayName)[0] ?? user.username[0] ?? "?";
  const avatarClass = `avatar avatar--${((user.id - 1) % 6) + 1}`;

  async function logout() {
    if (loggingOut) {
      return;
    }
    setLoggingOut(true);
    try {
      await apiFetch("/api/auth/logout", { method: "POST" });
    } finally {
      setLoggingOut(false);
      setOpen(false);
      queryClient.setQueryData(["bootstrap"], {
        ...bootstrap,
        user: null,
      });
      navigate("/login", { replace: true });
    }
  }

  return (
    <div className="user-menu" ref={root}>
      <button
        type="button"
        className="user-trigger"
        aria-label={`当前用户菜单：${user.displayName}`}
        aria-haspopup="menu"
        aria-expanded={open}
        onClick={() => setOpen((current) => !current)}
      >
        <span className={avatarClass} aria-hidden="true">
          {initial}
        </span>
        <span className="user-trigger-name">{user.displayName}</span>
        <ChevronDown size={16} strokeWidth={1.75} aria-hidden="true" />
      </button>
      {open ? (
        <div className="dropdown-menu user-dropdown" role="menu">
          <Link
            className="dropdown-item"
            role="menuitem"
            to="/settings"
            onClick={() => setOpen(false)}
          >
            <UserRound size={16} strokeWidth={1.75} aria-hidden="true" />
            个人设置
          </Link>
          <button
            type="button"
            className="dropdown-item"
            role="menuitem"
            disabled={loggingOut}
            onClick={() => void logout()}
          >
            <LogOut size={16} strokeWidth={1.75} aria-hidden="true" />
            退出登录
          </button>
        </div>
      ) : null}
    </div>
  );
}

export function AppShell() {
  const { bootstrap } = useAuth();
  const { canSave } = useConnection();
  const navigate = useNavigate();
  const location = useLocation();
  const [searchParams] = useSearchParams();
  const [searchText, setSearchText] = useState("");
  const searchRef = useRef<HTMLInputElement>(null);
  const projects = useQuery<ProjectListResponse>({
    queryKey: ["projects"],
    queryFn: () => apiFetch<ProjectListResponse>("/api/projects"),
  });
  const overview = useQuery<OverviewResponse>({
    queryKey: ["overview"],
    queryFn: () => apiFetch<OverviewResponse>("/api/overview"),
  });
  const groups = useQuery<GroupListResponse>({
    queryKey: ["groups"],
    queryFn: () => apiFetch<GroupListResponse>("/api/groups"),
  });
  const trash = useQuery<TrashListResponse>({
    queryKey: ["trash"],
    queryFn: () => apiFetch<TrashListResponse>("/api/trash"),
  });
  const items = projects.data?.items ?? [];
  const userId = bootstrap?.user?.id ?? 0;
  const ctx = {
    today: projects.data?.today ?? "",
    weekEnd: projects.data?.weekEnd ?? "",
    userId,
  };
  const quickCounts = countQuick(items, ctx);
  const groupCounts = countGroups(items);
  const quickParam = searchParams.get("quick");
  const groupParam = searchParams.get("group");
  const onProjects = location.pathname === "/projects";

  const openCreateProject = useCallback(() => {
    const next = new URLSearchParams(onProjects ? location.search : "");
    next.delete("project");
    next.delete("task");
    next.set("new", "1");
    navigate(`/projects?${next.toString()}`);
  }, [navigate, onProjects, location.search]);

  useEffect(() => {
    function isTyping(target: EventTarget | null) {
      return (
        target instanceof HTMLElement &&
        (target.tagName === "INPUT" ||
          target.tagName === "TEXTAREA" ||
          target.tagName === "SELECT" ||
          target.isContentEditable)
      );
    }
    function onKey(event: KeyboardEvent) {
      if (event.defaultPrevented || event.ctrlKey || event.metaKey || event.altKey) {
        return;
      }
      if (isTyping(event.target) || document.querySelector('[role="dialog"]')) {
        return;
      }
      if (event.key === "/") {
        event.preventDefault();
        searchRef.current?.focus();
        searchRef.current?.select();
        return;
      }
      if ((event.key === "n" || event.key === "N") && canSave) {
        event.preventDefault();
        openCreateProject();
      }
    }
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [canSave, openCreateProject]);

  function filterLink(key: "group" | "quick", value: string) {
    const next = new URLSearchParams();
    const view = searchParams.get("view");
    const sort = searchParams.get("sort");
    if (view) {
      next.set("view", view);
    }
    if (sort) {
      next.set("sort", sort);
    }
    next.set(key, value);
    return `/projects?${next.toString()}`;
  }

  function submitSearch(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const q = searchText.trim();
    const next = new URLSearchParams();
    if (onProjects) {
      const current = new URLSearchParams(location.search);
      for (const key of ["view", "sort"]) {
        const value = current.get(key);
        if (value) {
          next.set(key, value);
        }
      }
    }
    if (q) {
      next.set("q", q);
    }
    const query = next.toString();
    navigate(`/projects${query ? `?${query}` : ""}`);
  }

  return (
    <div className="app-shell">
      <header className="app-topbar">
        <div className="brand">
          <div className="brand-mark brand-mark--logo" aria-hidden="true">
            <img src="/app-icon.png" alt="" width={32} height={32} />
          </div>
          <span className="brand-name">{bootstrap?.teamName ?? "ProjectHub"}</span>
          <span className="brand-tag">{isCloud ? "云端" : "局域网"}</span>
        </div>
        <form className="topbar-search" role="search" onSubmit={submitSearch}>
          <Search size={15} strokeWidth={1.75} aria-hidden="true" />
          <input
            ref={searchRef}
            type="search"
            aria-label="全局搜索项目或任务"
            placeholder="搜索项目或任务"
            value={searchText}
            onChange={(event) => setSearchText(event.target.value)}
          />
          <kbd>/</kbd>
        </form>
        <div className="topbar-spacer" />
        <button
          type="button"
          className="auth-submit topbar-create"
          disabled={!canSave}
          title={!canSave ? "连接已断开，暂时无法保存" : undefined}
          onClick={openCreateProject}
        >
          <Plus size={16} strokeWidth={1.75} aria-hidden="true" />
          新建项目
        </button>
        <StatusPill />
        <UserMenu />
      </header>
      <div className="app-banner-slot">
        <ConnectionBanner />
      </div>

      <aside className="app-sidebar">
        <nav className="sidebar-nav" aria-label="主导航">
          <NavEntry
            item={overviewNav}
            dangerCount={quickCounts.attention}
            tooltip={`总览 · 需关注 ${quickCounts.attention}`}
          />
          <NavEntry item={projectsNav} count={items.length} tooltip={`项目 · ${items.length} 个`} />
        </nav>
        <div className="sidebar-section sidebar-section--filters" aria-label="项目分组">
          <div className="nav-section-title">
            <span>分组</span>
            <span>需关注 / 总数</span>
          </div>
          {(groups.data?.items ?? []).map((group) => {
            const counts = groupCounts[group.id] ?? { attention: 0, total: 0 };
            const active = onProjects && groupParam === String(group.id);
            return (
              <Link
                key={group.id}
                className={cn("nav-item", "nav-item--sub", active && "nav-item--active")}
                to={filterLink("group", String(group.id))}
              >
                <span className="nav-item-left">
                  <span
                    className={`group-dot group-dot--${((group.sortOrder - 1) % 6) + 1}`}
                    aria-hidden="true"
                  />
                  <span className="nav-label">{group.name}</span>
                </span>
                <span className="nav-item-counts">
                  {counts.attention > 0 ? (
                    <span className="nav-danger-pill" title={`${counts.attention} 个需关注项目`}>
                      {counts.attention}
                    </span>
                  ) : null}
                  <span className="nav-count">{counts.total}</span>
                </span>
              </Link>
            );
          })}
        </div>
        <div className="sidebar-section sidebar-section--filters" aria-label="快捷视图">
          <div className="nav-section-title">
            <span>快捷视图</span>
          </div>
          {QUICK_VIEWS.map((key) => (
            <Link
              key={key}
              className={cn(
                "nav-item",
                "nav-item--sub",
                onProjects && quickParam === key && "nav-item--active",
              )}
              to={filterLink("quick", key)}
            >
              <span className="nav-item-left">
                <span className="nav-label">{quickLabels[key]}</span>
              </span>
              <span className="nav-item-counts">
                <span
                  className={cn(
                    "nav-count",
                    quickCounts[key] === 0 && "nav-count--zero",
                    (key === "attention" || key === "overdue") &&
                      quickCounts[key] > 0 &&
                      "nav-count--danger",
                  )}
                >
                  {quickCounts[key]}
                </span>
              </span>
            </Link>
          ))}
        </div>
        <nav className="sidebar-nav sidebar-nav--bottom" aria-label="次级导航">
          <NavEntry
            item={myTasksNav}
            count={overview.data?.kpis.myOpenTasks}
            tooltip={`我的任务 · ${overview.data?.kpis.myOpenTasks ?? 0} 项未完成`}
          />
          <NavEntry
            item={trashNav}
            count={trash.data?.items.length ?? 0}
            tooltip={`回收站 · ${trash.data?.items.length ?? 0} 个项目`}
          />
          <NavEntry item={settingsNav} />
        </nav>
      </aside>

      <main className="app-main">
        <Outlet />
      </main>
      <ProjectDetailRoute />
    </div>
  );
}
