import { describe, expect, test, vi } from "vitest";

import {
  canSave,
  connectionReducer,
  createInvalidator,
  queryKeysForEvent,
  type RealtimeEvent,
} from "./events";
import { LeaderElection } from "./leader";
import { FollowerStatus, TakeoverRefresh, leaderOpenActions, leaderStart } from "./status";

function change(entity: string, extra: Record<string, unknown> = {}): RealtimeEvent {
  return {
    name: "change",
    data: { seq: 1, entity, entityId: 9, projectId: 7, op: "update", ...extra },
  };
}

describe("realtime invalidation map", () => {
  test("project/task/log events invalidate the shared project queries", () => {
    for (const entity of ["project_member", "task", "log"]) {
      const keys = queryKeysForEvent(change(entity), 1);
      expect(keys).toEqual(
        expect.arrayContaining([
          ["projects"],
          ["overview"],
          ["project", 7],
          ["my-tasks"],
          ["project-logs", 7],
          ["project-search"],
        ]),
      );
    }
    expect(queryKeysForEvent(change("project"), 1)).toEqual(
      expect.arrayContaining([
        ["projects"],
        ["overview"],
        ["project", 9],
        ["project-logs", 9],
        ["my-tasks"],
        ["project-search"],
      ]),
    );
  });

  test("group, user and workspace events follow the table", () => {
    expect(queryKeysForEvent(change("group"), 1)).toEqual([["groups"], ["projects"], ["overview"]]);
    expect(queryKeysForEvent(change("user", { actorId: 2 }), 1)).toEqual(
      expect.arrayContaining([["directory"], ["members"], ["projects"], ["project"]]),
    );
    expect(queryKeysForEvent(change("user", { actorId: 1 }), 1)).toContainEqual(["bootstrap"]);
    expect(queryKeysForEvent(change("workspace"), 1)).toEqual([["bootstrap"]]);
    expect(queryKeysForEvent(change("backup"), 1)).toEqual([["backups"]]);
  });

  test("resync and day-changed require a full refresh", () => {
    expect(queryKeysForEvent({ name: "resync", data: {} }, 1)).toBe("all");
    expect(queryKeysForEvent({ name: "day-changed", data: { today: "2026-12-05" } }, 1)).toBe(
      "all",
    );
  });

  test("five events within 200ms trigger one batch of invalidations", () => {
    vi.useFakeTimers();
    const invalidate = vi.fn();
    const invalidator = createInvalidator(invalidate, 200);
    for (let index = 0; index < 5; index++) {
      invalidator.push(change("task"), 1);
    }
    expect(invalidate).not.toHaveBeenCalled();
    vi.advanceTimersByTime(200);
    expect(invalidate).toHaveBeenCalledTimes(6);
    const keys = invalidate.mock.calls.map(([key]) => JSON.stringify(key));
    expect(new Set(keys).size).toBe(keys.length);
    invalidator.dispose();
    vi.useRealTimers();
  });

  test("a full refresh supersedes pending key invalidations", () => {
    vi.useFakeTimers();
    const invalidate = vi.fn();
    const invalidator = createInvalidator(invalidate, 200);
    invalidator.push(change("task"), 1);
    invalidator.push({ name: "resync", data: {} }, 1);
    vi.advanceTimersByTime(200);
    expect(invalidate).toHaveBeenCalledTimes(1);
    expect(invalidate).toHaveBeenCalledWith(undefined);
    invalidator.dispose();
    vi.useRealTimers();
  });
});

describe("connection state", () => {
  test("disconnect disables saving and reconnect refreshes", () => {
    let state = connectionReducer({ status: "connecting", reconnected: false }, { type: "open" });
    expect(state).toEqual({ status: "connected", reconnected: false });
    expect(canSave(state.status)).toBe(true);
    state = connectionReducer(state, { type: "error" });
    expect(state.status).toBe("disconnected");
    expect(canSave(state.status)).toBe(false);
    state = connectionReducer(state, { type: "open" });
    expect(state).toEqual({ status: "connected", reconnected: true });
  });
});

describe("leader election", () => {
  test("only one tab connects and the next takes over after release", async () => {
    const locks = new FakeLocks();
    const hub = new FakeChannelHub();
    const roles: boolean[] = [];
    const first = new LeaderElection(locks, hub.create(), (leader) => roles.push(leader));
    const second = new LeaderElection(locks, hub.create(), (leader) => roles.push(leader));
    first.start();
    second.start();
    await settle();
    expect(first.isLeader).toBe(true);
    expect(second.isLeader).toBe(false);

    first.dispose();
    await settle();
    expect(second.isLeader).toBe(true);
    second.dispose();
    await settle();
    expect(roles).toEqual([true, false, true, false]);
  });

  test("followers receive leader messages through the channel", async () => {
    const locks = new FakeLocks();
    const hub = new FakeChannelHub();
    const received: unknown[] = [];
    const leader = new LeaderElection(locks, hub.create(), () => {});
    const follower = new LeaderElection(locks, hub.create(), () => {});
    const followerChannel = hub.create();
    followerChannel.addEventListener("message", (event) => received.push(event.data));
    leader.start();
    follower.start();
    await settle();
    leader.post({ type: "event", name: "change" });
    expect(received).toEqual([{ type: "event", name: "change" }]);
    follower.post({ type: "ignored" });
    expect(received).toHaveLength(1);
    leader.dispose();
    follower.dispose();
  });
});

async function settle() {
  for (let index = 0; index < 5; index++) {
    await Promise.resolve();
  }
}

class FakeLocks {
  private queue: (() => Promise<void>)[] = [];
  private running = false;

  request(_name: string, callback: (_lock?: unknown) => Promise<void> | void): Promise<unknown> {
    return new Promise<void>((resolve) => {
      this.queue.push(async () => {
        await callback();
        resolve();
        this.running = false;
        this.runNext();
      });
      this.runNext();
    });
  }

  private runNext() {
    if (this.running) {
      return;
    }
    const next = this.queue.shift();
    if (!next) {
      return;
    }
    this.running = true;
    void next();
  }
}

class FakeChannelHub {
  private channels: FakeChannel[] = [];

  create(): FakeChannel {
    const channel = new FakeChannel(this);
    this.channels.push(channel);
    return channel;
  }

  broadcast(sender: FakeChannel, message: unknown) {
    for (const channel of this.channels) {
      if (channel !== sender) {
        channel.emit(message);
      }
    }
  }
}

class FakeChannel {
  private listeners: ((event: { data: unknown }) => void)[] = [];
  private closed = false;

  constructor(private readonly hub: FakeChannelHub) {}

  addEventListener(_type: string, listener: (event: { data: unknown }) => void) {
    this.listeners.push(listener);
  }

  postMessage(message: unknown) {
    if (!this.closed) {
      this.hub.broadcast(this, message);
    }
  }

  emit(message: unknown) {
    for (const listener of this.listeners) {
      listener({ data: message });
    }
  }

  close() {
    this.closed = true;
    this.listeners = [];
  }
}

describe("follower status handshake", () => {
  test("a late follower receives the leader's connected status", () => {
    vi.useFakeTimers();
    const query = vi.fn();
    const statuses: string[] = [];
    const fallback = vi.fn();
    const follower = new FollowerStatus(query, (status) => statuses.push(status), fallback);
    follower.start();
    expect(query).toHaveBeenCalledTimes(1);
    follower.receive("connected");
    vi.advanceTimersByTime(5000);
    expect(statuses).toEqual(["connected"]);
    expect(fallback).not.toHaveBeenCalled();
    follower.dispose();
    vi.useRealTimers();
  });

  test("a disconnected reply is superseded by a later connected status", () => {
    vi.useFakeTimers();
    const statuses: string[] = [];
    const fallback = vi.fn();
    const follower = new FollowerStatus(
      () => {},
      (status) => statuses.push(status),
      fallback,
    );
    follower.start();
    follower.receive("disconnected");
    follower.receive("connected");
    vi.advanceTimersByTime(5000);
    expect(statuses).toEqual(["disconnected", "connected"]);
    expect(fallback).not.toHaveBeenCalled();
    follower.dispose();
    vi.useRealTimers();
  });

  test("a follower falls back after five seconds without a reply", () => {
    vi.useFakeTimers();
    const fallback = vi.fn();
    const statuses: string[] = [];
    const follower = new FollowerStatus(
      () => {},
      (status) => statuses.push(status),
      fallback,
    );
    follower.start();
    vi.advanceTimersByTime(4999);
    expect(fallback).not.toHaveBeenCalled();
    vi.advanceTimersByTime(1);
    expect(fallback).toHaveBeenCalledTimes(1);
    expect(statuses).toEqual([]);
    follower.receive("connected");
    expect(statuses).toEqual([]);
    follower.dispose();
    vi.useRealTimers();
  });

  test("leader takeover refreshes and broadcasts exactly once", () => {
    const refresh = new TakeoverRefresh();
    expect(leaderOpenActions(refresh.consume(), false)).toEqual({
      refresh: false,
      broadcast: false,
      reconnected: false,
    });
    refresh.mark();
    expect(leaderOpenActions(refresh.consume(), false)).toEqual({
      refresh: true,
      broadcast: true,
      reconnected: false,
    });
    expect(leaderOpenActions(refresh.consume(), false)).toEqual({
      refresh: false,
      broadcast: false,
      reconnected: false,
    });
  });

  test("a fallback source is reused when the follower takes over", () => {
    expect(leaderStart(true)).toBe("reuse");
    expect(leaderStart(false)).toBe("connect");
  });
});
