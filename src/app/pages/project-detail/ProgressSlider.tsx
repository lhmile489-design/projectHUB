import { useQueryClient } from "@tanstack/react-query";
import {
  useEffect,
  useEffectEvent,
  useRef,
  useState,
  type CSSProperties,
  type ReactNode,
} from "react";

import { ApiError, apiFetch } from "@/api/client";
import type { ProjectDetail } from "@/api/types";
import { statusForProgress } from "@/app/projectProgress";
import { CompleteProjectDialog } from "./CompleteProjectDialog";
import { openTaskCount } from "./openTaskCount";
import { ProgressPanel } from "./ProgressPanel";

const COMMIT_DELAY = 400;

interface Target {
  progress: number;
  mode: "linked" | "confirmed" | "progress-only";
}

export function ProgressSlider({
  project,
  tone,
  badge,
  detail,
  onSaved,
}: {
  project: ProjectDetail;
  tone: string;
  badge: ReactNode;
  detail: string;
  onSaved: () => Promise<unknown>;
}) {
  const queryClient = useQueryClient();
  const inputRef = useRef<HTMLInputElement>(null);
  const baseVersion = useRef<number | null>(null);
  const target = useRef<Target | null>(null);
  const running = useRef(false);
  const timer = useRef<number | null>(null);
  const [draft, setDraft] = useState<number | null>(null);
  const [status, setStatus] = useState<"idle" | "saving" | "saved">("idle");
  const [error, setError] = useState<string | null>(null);
  const [confirmCount, setConfirmCount] = useState<number | null>(null);
  const value = draft ?? project.progress;

  async function flush() {
    if (timer.current !== null) {
      window.clearTimeout(timer.current);
      timer.current = null;
    }
    if (running.current || target.current === null) {
      return;
    }
    running.current = true;
    setStatus("saving");
    try {
      while (target.current !== null) {
        const { progress, mode }: Target = target.current;
        target.current = null;
        const latest = queryClient.getQueryData<ProjectDetail>(["project", project.id]) ?? project;
        const nextStatus =
          mode === "progress-only" ? latest.status : statusForProgress(latest.status, progress);
        const saved: ProjectDetail = await apiFetch<ProjectDetail>(`/api/projects/${project.id}`, {
          method: "PATCH",
          body: JSON.stringify({
            baseVersion: baseVersion.current ?? latest.version,
            progress,
            ...(nextStatus === latest.status ? {} : { status: nextStatus }),
            ...(mode === "confirmed" ? { confirmOpenTasks: true } : {}),
          }),
        });
        baseVersion.current = saved.version;
        queryClient.setQueryData(["project", project.id], saved);
        // 保存期间用户又拖动时保留新的草稿，不把滑块拉回去。
        setDraft((current) => (current === progress ? null : current));
      }
      setStatus("saved");
    } catch (caught) {
      target.current = null;
      setStatus("idle");
      if (caught instanceof ApiError && caught.code === "NEEDS_CONFIRM") {
        setConfirmCount(openTaskCount(caught));
        return;
      }
      setDraft(null);
      setError(
        caught instanceof ApiError && caught.code === "VERSION_CONFLICT"
          ? "项目刚被其他人更新，已显示最新进度，请确认后重新调整。"
          : caught instanceof ApiError
            ? caught.message
            : "网络连接失败，请稍后重试。",
      );
    } finally {
      running.current = false;
      baseVersion.current = null;
    }
    await onSaved();
  }

  function finish(mode: Target["mode"]) {
    setConfirmCount(null);
    setError(null);
    target.current = { progress: 100, mode };
    void flush();
  }

  function onInput(next: number) {
    // 冲突以开始拖动时看到的版本为准。
    baseVersion.current ??= project.version;
    setDraft(next);
    setError(null);
    setStatus("idle");
  }

  const onCommit = useEffectEvent(() => {
    const next = Number(inputRef.current?.value);
    if (next === project.progress && !running.current) {
      if (timer.current !== null) {
        window.clearTimeout(timer.current);
        timer.current = null;
      }
      target.current = null;
      baseVersion.current = null;
      setDraft(null);
      return;
    }
    target.current = { progress: next, mode: "linked" };
    if (timer.current !== null) {
      window.clearTimeout(timer.current);
    }
    timer.current = window.setTimeout(() => void flush(), COMMIT_DELAY);
  });
  const flushPending = useEffectEvent(() => void flush());

  useEffect(() => {
    const input = inputRef.current;
    // React 的 onChange 对应 input 事件；松手才触发的是原生 change。
    const listener = () => onCommit();
    input?.addEventListener("change", listener);
    return () => {
      input?.removeEventListener("change", listener);
      flushPending();
    };
  }, []);

  const time = project.risk.timeProgress;
  const canFinish =
    draft === null && status !== "saving" && project.progress === 100 && project.status !== "done";
  return (
    <ProgressPanel
      value={value}
      badge={badge}
      detail={detail}
      footer={
        error ? (
          <span className="auth-field-error" role="alert">
            {error}
          </span>
        ) : canFinish ? (
          <button type="button" className="progress-finish" onClick={() => finish("linked")}>
            标记为已完成
          </button>
        ) : (
          <span role="status">
            {status === "saving"
              ? "保存中…"
              : status === "saved"
                ? "已保存"
                : "拖动调整，松手自动保存"}
          </span>
        )
      }
    >
      <input
        ref={inputRef}
        type="range"
        className={`progress-range progress-range--${tone}`}
        style={
          {
            "--progress-value": `${value}%`,
            "--time-value": `${Math.max(time ?? 0, value)}%`,
          } as CSSProperties
        }
        min={0}
        max={100}
        step={1}
        value={value}
        aria-label="整体进度"
        aria-valuetext={`${value}%`}
        onChange={(event) => onInput(Number(event.target.value))}
      />
      {confirmCount !== null ? (
        <CompleteProjectDialog
          count={confirmCount}
          onCancel={() => {
            setConfirmCount(null);
            setDraft(null);
          }}
          onConfirm={() => finish("confirmed")}
          onKeepProgress={project.progress === 100 ? undefined : () => finish("progress-only")}
        />
      ) : null}
    </ProgressPanel>
  );
}
