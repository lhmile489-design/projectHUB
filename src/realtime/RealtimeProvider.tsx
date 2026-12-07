import { useQueryClient } from "@tanstack/react-query";
import { useEffect, useMemo, useReducer, useRef, useState, type ReactNode } from "react";

import { SESSION_EXPIRED_EVENT, apiFetch } from "@/api/client";
import type { Bootstrap } from "@/api/types";
import { useAuth } from "@/auth/auth-context";
import { RealtimeContext, type ConnectionValue } from "./connection-context";
import {
  connectionReducer,
  createInvalidator,
  type RealtimeEvent,
  type RealtimeEventName,
  type RealtimePayload,
} from "./events";
import { LeaderElection, type ChannelLike, type LockManagerLike } from "./leader";
import {
  FollowerStatus,
  TakeoverRefresh,
  leaderOpenActions,
  leaderStart,
  type LeaderStatus,
} from "./status";

const CHANNEL_NAME = "ph-events";
const EVENT_NAMES: RealtimeEventName[] = ["change", "resync", "day-changed", "session-revoked"];

export function RealtimeProvider({ children }: { children: ReactNode }) {
  const { bootstrap } = useAuth();
  const queryClient = useQueryClient();
  const user = bootstrap?.user ?? null;
  const userID = user?.id ?? 0;
  const userIDRef = useRef(userID);
  useEffect(() => {
    userIDRef.current = userID;
  }, [userID]);
  const [state, dispatch] = useReducer(connectionReducer, {
    status: "idle",
    reconnected: false,
  });
  const [reconnected, setReconnected] = useState(false);
  const reconnectedTimer = useRef<number | null>(null);
  const requiresPasswordChange = user?.mustChangePassword ?? false;
  const status =
    !user || requiresPasswordChange
      ? "idle"
      : state.status === "idle"
        ? "connecting"
        : state.status;
  const canSave = !user || requiresPasswordChange || status === "connected";
  const canSaveRef = useRef(canSave);
  useEffect(() => {
    canSaveRef.current = canSave;
  }, [canSave]);

  useEffect(() => {
    if (status === "disconnected") {
      document.body.dataset.connection = "disconnected";
    } else {
      delete document.body.dataset.connection;
    }
  }, [status]);

  useEffect(() => {
    function guard(event: Event) {
      if (canSaveRef.current) {
        return;
      }
      const target = event.target;
      if (target instanceof Element && target.closest('[data-allow-offline="true"]')) {
        return;
      }
      if (event.type === "submit") {
        event.preventDefault();
        event.stopPropagation();
        return;
      }
      if (
        target instanceof Element &&
        target.closest('button[type="submit"], button[data-save="true"]')
      ) {
        event.preventDefault();
        event.stopPropagation();
      }
    }
    document.addEventListener("submit", guard, true);
    document.addEventListener("click", guard, true);
    return () => {
      document.removeEventListener("submit", guard, true);
      document.removeEventListener("click", guard, true);
    };
  }, []);

  useEffect(() => {
    if (!userID || requiresPasswordChange) {
      return;
    }
    let disposed = false;
    let source: EventSource | null = null;
    let channel: BroadcastChannel | null = null;
    let election: LeaderElection | null = null;
    let follower: FollowerStatus | null = null;
    let leaderStatus: LeaderStatus = "disconnected";
    let observedLeaderStatus = false;
    let sourceOpen = false;
    const takeoverRefresh = new TakeoverRefresh();
    let hadDisconnect = false;
    let followerProbeRef: number | null = null;
    let checkingSession = false;
    const invalidator = createInvalidator((key) =>
      key === undefined
        ? queryClient.invalidateQueries()
        : queryClient.invalidateQueries({ queryKey: key }),
    );

    function showReconnected() {
      setReconnected(true);
      if (reconnectedTimer.current !== null) {
        window.clearTimeout(reconnectedTimer.current);
      }
      reconnectedTimer.current = window.setTimeout(() => setReconnected(false), 2000);
    }

    function applyEvent(event: RealtimeEvent, fromLeader: boolean) {
      if (disposed) {
        return;
      }
      if (event.name === "session-revoked") {
        if (fromLeader) {
          election?.post({ type: "session-revoked", reason: event.data.reason });
        }
        window.dispatchEvent(
          new CustomEvent(SESSION_EXPIRED_EVENT, { detail: { reason: event.data.reason } }),
        );
        return;
      }
      invalidator.push(event, userIDRef.current);
      if (fromLeader) {
        election?.post({ type: "event", event });
      }
    }

    async function checkSession() {
      if (checkingSession || disposed) {
        return;
      }
      checkingSession = true;
      try {
        const latest = await apiFetch<Bootstrap>("/api/bootstrap");
        if (!latest.user) {
          window.dispatchEvent(
            new CustomEvent(SESSION_EXPIRED_EVENT, { detail: { reason: "revoked" } }),
          );
        }
      } catch {
        // The server is unreachable; EventSource keeps retrying.
      } finally {
        checkingSession = false;
      }
    }

    function handleLeaderReady() {
      sourceOpen = true;
      const actions = leaderOpenActions(takeoverRefresh.consume(), hadDisconnect);
      if (actions.broadcast) {
        election?.post({
          type: "event",
          event: { name: "resync", data: {} } satisfies RealtimeEvent,
        });
      }
      if (actions.reconnected) {
        hadDisconnect = false;
        showReconnected();
      }
      if (actions.refresh) {
        invalidator.push({ name: "resync", data: {} }, userIDRef.current);
      }
      leaderStatus = "connected";
      dispatch({ type: "open" });
      election?.post({ type: "status", status: "connected" });
    }

    function connect() {
      if (disposed || source) {
        return;
      }
      source = new EventSource("/api/events");
      source.onopen = () => {
        if (disposed) {
          return;
        }
        handleLeaderReady();
      };
      source.onerror = () => {
        if (disposed) {
          return;
        }
        sourceOpen = false;
        hadDisconnect = true;
        leaderStatus = "disconnected";
        dispatch({ type: "error" });
        election?.post({ type: "status", status: "disconnected" });
        void checkSession();
      };
      for (const name of EVENT_NAMES) {
        source.addEventListener(name, (message) => {
          let data: RealtimePayload = {};
          try {
            data = JSON.parse((message as MessageEvent<string>).data) as RealtimePayload;
          } catch {
            // Ignore malformed event data and keep the empty payload.
          }
          applyEvent({ name, data }, true);
        });
      }
    }

    function applyStatus(status: LeaderStatus) {
      if (disposed) {
        return;
      }
      if (status === "connected") {
        if (hadDisconnect) {
          hadDisconnect = false;
          showReconnected();
          invalidator.push({ name: "resync", data: {} }, userIDRef.current);
        }
        dispatch({ type: "open" });
      } else {
        hadDisconnect = true;
        dispatch({ type: "error" });
      }
    }

    function handleOffline() {
      hadDisconnect = true;
      leaderStatus = "disconnected";
      dispatch({ type: "error" });
      election?.post({ type: "status", status: "disconnected" });
      source?.close();
      source = null;
      sourceOpen = false;
    }

    function handleOnline() {
      if (!election || election.isLeader) {
        if (source && sourceOpen) {
          dispatch({ type: "open" });
        } else {
          dispatch({ type: "connect" });
          connect();
        }
      }
    }

    function startFollower() {
      if (disposed || follower || election?.isLeader) {
        return;
      }
      follower = new FollowerStatus(
        () => channel?.postMessage({ type: "status-query" }),
        (next) => applyStatus(next),
        () => connect(),
      );
      follower.start();
    }

    window.addEventListener("offline", handleOffline);
    window.addEventListener("online", handleOnline);

    const hasLocks = typeof navigator !== "undefined" && "locks" in navigator;
    const hasChannel = typeof BroadcastChannel !== "undefined";
    if (hasLocks && hasChannel) {
      channel = new BroadcastChannel(CHANNEL_NAME);
      channel.addEventListener("message", (message) => {
        const payload = message.data as
          | { type: "event"; event: RealtimeEvent }
          | { type: "status"; status: LeaderStatus }
          | { type: "status-query" }
          | { type: "session-revoked"; reason: string };
        switch (payload?.type) {
          case "event":
            applyEvent(payload.event, false);
            break;
          case "status":
            if (election?.isLeader) {
              // Ignore a late status from the previous leader; this tab owns
              // the connection now.
              break;
            }
            observedLeaderStatus = true;
            if (follower) {
              follower.receive(payload.status);
            } else {
              applyStatus(payload.status);
            }
            break;
          case "status-query":
            if (election?.isLeader) {
              election.post({ type: "status", status: leaderStatus });
            }
            break;
          case "session-revoked":
            window.dispatchEvent(
              new CustomEvent(SESSION_EXPIRED_EVENT, { detail: { reason: payload.reason } }),
            );
            break;
        }
      });
      election = new LeaderElection(
        navigator.locks as unknown as LockManagerLike,
        channel as unknown as ChannelLike,
        (leader) => {
          if (disposed) {
            return;
          }
          if (leader) {
            follower?.dispose();
            follower = null;
            if (observedLeaderStatus) {
              takeoverRefresh.mark();
            }
            if (leaderStart(sourceOpen) === "reuse") {
              handleLeaderReady();
            } else {
              dispatch({ type: "connect" });
              connect();
            }
          } else {
            source?.close();
            source = null;
            sourceOpen = false;
            follower?.dispose();
            follower = null;
            startFollower();
          }
        },
      );
      election.start();
      // A tab that never acquired the lock has no callback; ask the current
      // leader for its status after the initial lock attempt has settled.
      const followerProbe = window.setTimeout(() => {
        if (!disposed && election && !election.isLeader) {
          startFollower();
        }
      }, 0);
      followerProbeRef = followerProbe;
    } else {
      dispatch({ type: "connect" });
      connect();
    }

    return () => {
      disposed = true;
      window.removeEventListener("offline", handleOffline);
      window.removeEventListener("online", handleOnline);
      source?.close();
      source = null;
      sourceOpen = false;
      follower?.dispose();
      follower = null;
      election?.dispose();
      election = null;
      channel?.close();
      channel = null;
      if (followerProbeRef !== null) {
        window.clearTimeout(followerProbeRef);
        followerProbeRef = null;
      }
      invalidator.dispose();
      if (reconnectedTimer.current !== null) {
        window.clearTimeout(reconnectedTimer.current);
        reconnectedTimer.current = null;
      }
    };
  }, [userID, requiresPasswordChange, queryClient]);

  const value = useMemo<ConnectionValue>(
    () => ({ status, canSave, reconnected }),
    [status, canSave, reconnected],
  );

  return <RealtimeContext.Provider value={value}>{children}</RealtimeContext.Provider>;
}
