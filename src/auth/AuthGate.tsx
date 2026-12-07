import { AlertTriangle, LoaderCircle, RotateCcw } from "lucide-react";
import { Navigate, Outlet, useLocation } from "react-router";

import { useAuth } from "./auth-context";
import { AuthLayout } from "./AuthLayout";
import { ChangePasswordPage } from "@/app/pages/ChangePasswordPage";
import { LoginPage } from "@/app/pages/LoginPage";
import { SetupPage } from "@/app/pages/SetupPage";

function AuthLoading() {
  return (
    <AuthLayout>
      <section className="auth-card auth-card--state" aria-live="polite" aria-busy="true">
        <LoaderCircle className="auth-spinner" size={24} strokeWidth={1.75} aria-hidden="true" />
        <h1 className="page-title">正在加载工作区</h1>
        <p className="auth-copy">正在读取团队信息与登录状态，请稍候。</p>
      </section>
    </AuthLayout>
  );
}

function AuthError() {
  const { error, refresh } = useAuth();
  return (
    <AuthLayout>
      <section className="auth-card auth-card--state" role="alert">
        <span className="auth-state-icon" aria-hidden="true">
          <AlertTriangle size={22} strokeWidth={1.75} />
        </span>
        <h1 className="page-title">无法连接服务</h1>
        <p className="auth-copy">
          {error?.message ?? "请确认 ProjectHub 服务正在运行，然后重试。"}
        </p>
        <button type="button" className="auth-submit" onClick={() => void refresh()}>
          <RotateCcw size={16} strokeWidth={1.75} aria-hidden="true" />
          重新加载
        </button>
      </section>
    </AuthLayout>
  );
}

function useReadyBootstrap() {
  const auth = useAuth();
  if (auth.isLoading) {
    return { state: "loading" as const };
  }
  if (auth.isError || !auth.bootstrap) {
    return { state: "error" as const };
  }
  return { state: "ready" as const, bootstrap: auth.bootstrap };
}

export function SetupRoute() {
  const ready = useReadyBootstrap();
  if (ready.state === "loading") {
    return <AuthLoading />;
  }
  if (ready.state === "error") {
    return <AuthError />;
  }
  if (ready.bootstrap.initialized) {
    return <Navigate to="/login" replace />;
  }
  return <SetupPage />;
}

export function LoginRoute() {
  const ready = useReadyBootstrap();
  const location = useLocation();
  if (ready.state === "loading") {
    return <AuthLoading />;
  }
  if (ready.state === "error") {
    return <AuthError />;
  }
  if (!ready.bootstrap.initialized) {
    return <Navigate to="/setup" replace />;
  }
  if (ready.bootstrap.user) {
    const state = location.state as { from?: { pathname?: string; search?: string } } | null;
    const destination = state?.from?.pathname
      ? `${state.from.pathname}${state.from.search ?? ""}`
      : "/";
    return <Navigate to={destination} replace />;
  }
  return <LoginPage />;
}

export function ChangePasswordRoute() {
  const ready = useReadyBootstrap();
  if (ready.state === "loading") {
    return <AuthLoading />;
  }
  if (ready.state === "error") {
    return <AuthError />;
  }
  if (!ready.bootstrap.initialized) {
    return <Navigate to="/setup" replace />;
  }
  if (!ready.bootstrap.user) {
    return <Navigate to="/login" replace />;
  }
  if (!ready.bootstrap.user.mustChangePassword) {
    return <Navigate to="/" replace />;
  }
  return <ChangePasswordPage />;
}

export function RequireAuth() {
  const ready = useReadyBootstrap();
  const location = useLocation();
  if (ready.state === "loading") {
    return <AuthLoading />;
  }
  if (ready.state === "error") {
    return <AuthError />;
  }
  if (!ready.bootstrap.initialized) {
    return <Navigate to="/setup" replace state={{ from: location }} />;
  }
  if (!ready.bootstrap.user) {
    return <Navigate to="/login" replace state={{ from: location }} />;
  }
  if (ready.bootstrap.user.mustChangePassword && location.pathname !== "/change-password") {
    return <Navigate to="/change-password" replace />;
  }
  return <Outlet />;
}
