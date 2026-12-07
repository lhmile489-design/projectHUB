import type { QueryKey } from "@tanstack/react-query";

export interface RealtimePayload {
  seq?: number;
  entity?: string;
  entityId?: number;
  projectId?: number | null;
  op?: string;
  version?: number | null;
  actorId?: number | null;
  at?: string;
  today?: string;
  reason?: string;
}

export type RealtimeEventName = "change" | "resync" | "day-changed" | "session-revoked";

export interface RealtimeEvent {
  name: RealtimeEventName;
  data: RealtimePayload;
}

export type ConnectionStatus = "idle" | "connecting" | "connected" | "disconnected";

export interface ConnectionState {
  status: ConnectionStatus;
  reconnected: boolean;
}

export type ConnectionAction =
  { type: "connect" } | { type: "open" } | { type: "error" } | { type: "reset" };

export function connectionReducer(
  state: ConnectionState,
  action: ConnectionAction,
): ConnectionState {
  switch (action.type) {
    case "connect":
      return { status: "connecting", reconnected: false };
    case "open":
      return {
        status: "connected",
        reconnected: state.status === "disconnected",
      };
    case "error":
      return { status: "disconnected", reconnected: false };
    case "reset":
      return { status: "idle", reconnected: false };
    default:
      return state;
  }
}

export function canSave(status: ConnectionStatus): boolean {
  return status === "connected";
}

export function queryKeysForEvent(event: RealtimeEvent, currentUserID: number): "all" | QueryKey[] {
  if (event.name === "resync" || event.name === "day-changed") {
    return "all";
  }
  if (event.name !== "change") {
    return [];
  }
  const entity = event.data.entity ?? "";
  const projectID = event.data.projectId ?? undefined;
  switch (entity) {
    case "project":
    case "project_member":
    case "task":
    case "log": {
      const detailID = entity === "project" ? event.data.entityId : projectID;
      const keys: QueryKey[] = [["projects"], ["overview"], ["my-tasks"], ["project-search"]];
      keys.push(detailID === undefined ? ["project"] : ["project", detailID]);
      keys.push(detailID === undefined ? ["project-logs"] : ["project-logs", detailID]);
      if (
        entity === "project" &&
        (event.data.op === "trash" || event.data.op === "restore" || event.data.op === "purge")
      ) {
        keys.push(["trash"]);
      }
      return keys;
    }
    case "group":
      return [["groups"], ["projects"], ["overview"]];
    case "user": {
      const keys: QueryKey[] = [["directory"], ["members"], ["projects"], ["project"]];
      if (event.data.actorId === currentUserID) {
        keys.push(["bootstrap"]);
      }
      return keys;
    }
    case "workspace":
      return [["bootstrap"]];
    case "backup":
      return [["backups"]];
    default:
      return [];
  }
}

type Invalidate = (queryKey?: QueryKey) => unknown;
type Schedule = (callback: () => void, delay: number) => ReturnType<typeof setTimeout>;
type Cancel = (timer: ReturnType<typeof setTimeout>) => void;

export interface Invalidator {
  push: (event: RealtimeEvent, currentUserID: number) => void;
  flush: () => void;
  dispose: () => void;
}

export function createInvalidator(
  invalidate: Invalidate,
  delay = 200,
  schedule: Schedule = (callback, ms) => setTimeout(callback, ms),
  cancel: Cancel = (timer) => clearTimeout(timer),
): Invalidator {
  const pending = new Map<string, QueryKey>();
  let full = false;
  let timer: ReturnType<typeof setTimeout> | null = null;

  function flush() {
    if (timer !== null) {
      cancel(timer);
      timer = null;
    }
    if (full) {
      full = false;
      pending.clear();
      invalidate(undefined);
      return;
    }
    const keys = [...pending.values()];
    pending.clear();
    for (const key of keys) {
      invalidate(key);
    }
  }

  function push(event: RealtimeEvent, currentUserID: number) {
    const result = queryKeysForEvent(event, currentUserID);
    if (result === "all") {
      full = true;
    } else {
      for (const key of result) {
        pending.set(JSON.stringify(key), key);
      }
    }
    if (timer === null) {
      timer = schedule(flush, delay);
    }
  }

  return {
    push,
    flush,
    dispose: () => {
      if (timer !== null) {
        cancel(timer);
        timer = null;
      }
      pending.clear();
      full = false;
    },
  };
}
