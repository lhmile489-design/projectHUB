export interface LockManagerLike {
  request(
    name: string,
    callback: (lock: unknown) => Promise<void> | void,
    options?: { mode?: "exclusive" | "shared" },
  ): Promise<unknown>;
}

export interface ChannelLike {
  postMessage(message: unknown): void;
  close(): void;
  addEventListener(type: "message", listener: (event: { data: unknown }) => void): void;
}

// One tab holds the browser lock and owns the EventSource. The next waiting
// tab becomes leader after the current one releases the lock.
export class LeaderElection {
  private release: (() => void) | null = null;
  private disposed = false;
  private leader = false;

  constructor(
    private readonly locks: LockManagerLike,
    private readonly channel: ChannelLike,
    private readonly onRole: (leader: boolean) => void,
  ) {}

  get isLeader(): boolean {
    return this.leader;
  }

  start(): void {
    void this.locks.request("ph-events", async () => {
      if (this.disposed) {
        return;
      }
      this.leader = true;
      this.onRole(true);
      await new Promise<void>((resolve) => {
        this.release = resolve;
      });
      this.leader = false;
      this.onRole(false);
    });
  }

  post(message: unknown): void {
    if (this.leader) {
      this.channel.postMessage(message);
    }
  }

  dispose(): void {
    if (this.disposed) {
      return;
    }
    this.disposed = true;
    this.release?.();
    this.channel.close();
  }
}
