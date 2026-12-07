export type LeaderStatus = "connected" | "disconnected";

// FollowerStatus asks the leader for its current status once, and falls back
// to opening its own EventSource if no reply arrives within the timeout.
export class FollowerStatus {
  private timer: ReturnType<typeof setTimeout> | null = null;
  private fallbackTriggered = false;

  constructor(
    private readonly sendQuery: () => void,
    private readonly onStatus: (status: LeaderStatus) => void,
    private readonly onFallback: () => void,
    private readonly timeoutMs = 5000,
    private readonly schedule: (
      callback: () => void,
      delay: number,
    ) => ReturnType<typeof setTimeout> = setTimeout,
    private readonly cancel: (timer: ReturnType<typeof setTimeout>) => void = clearTimeout,
  ) {}

  start(): void {
    if (this.fallbackTriggered) {
      return;
    }
    this.sendQuery();
    this.timer = this.schedule(() => {
      if (this.fallbackTriggered) {
        return;
      }
      this.fallbackTriggered = true;
      this.timer = null;
      this.onFallback();
    }, this.timeoutMs);
  }

  receive(status: LeaderStatus): void {
    if (this.fallbackTriggered) {
      return;
    }
    if (this.timer !== null) {
      this.cancel(this.timer);
      this.timer = null;
    }
    this.onStatus(status);
  }

  dispose(): void {
    this.fallbackTriggered = true;
    if (this.timer !== null) {
      this.cancel(this.timer);
      this.timer = null;
    }
  }
}

export interface LeaderOpenActions {
  refresh: boolean;
  broadcast: boolean;
  reconnected: boolean;
}

export function leaderOpenActions(tookOver: boolean, hadDisconnect: boolean): LeaderOpenActions {
  return {
    refresh: tookOver || hadDisconnect,
    broadcast: tookOver,
    reconnected: hadDisconnect,
  };
}

export function leaderStart(sourceOpen: boolean): "reuse" | "connect" {
  return sourceOpen ? "reuse" : "connect";
}

export class TakeoverRefresh {
  private pending = false;

  mark(): void {
    this.pending = true;
  }

  consume(): boolean {
    const value = this.pending;
    this.pending = false;
    return value;
  }
}
