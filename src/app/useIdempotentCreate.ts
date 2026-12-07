import { useCallback, useEffect, useRef, useState } from "react";

import { ApiError } from "@/api/client";
import { useConnection } from "@/realtime/connection-context";

export type CreateStatus = "idle" | "saving" | "verifying";

export function useIdempotentCreate<T>({
  onSuccess,
  onError,
}: {
  onSuccess: (result: T) => Promise<unknown> | void;
  onError: (error: unknown) => void;
}): {
  status: CreateStatus;
  verifying: boolean;
  run: (attempt: () => Promise<T>) => Promise<void>;
} {
  const { status: connection } = useConnection();
  const [status, setStatus] = useState<CreateStatus>("idle");
  const attemptRef = useRef<(() => Promise<T>) | null>(null);
  const running = useRef(false);
  const successRef = useRef(onSuccess);
  const errorRef = useRef(onError);
  useEffect(() => {
    successRef.current = onSuccess;
  }, [onSuccess]);
  useEffect(() => {
    errorRef.current = onError;
  }, [onError]);

  const execute = useCallback(async (attempt: () => Promise<T>, initial: boolean) => {
    if (running.current) {
      return;
    }
    running.current = true;
    if (initial) {
      setStatus("saving");
    }
    try {
      const result = await attempt();
      attemptRef.current = null;
      setStatus("idle");
      await successRef.current(result);
    } catch (caught) {
      if (
        caught instanceof ApiError &&
        (caught.code === "TIMEOUT" || caught.code === "NETWORK_ERROR")
      ) {
        attemptRef.current = attempt;
        setStatus("verifying");
      } else {
        attemptRef.current = null;
        setStatus("idle");
        errorRef.current(caught);
      }
    } finally {
      running.current = false;
    }
  }, []);

  const run = useCallback(
    async (attempt: () => Promise<T>) => {
      await execute(attempt, true);
    },
    [execute],
  );

  useEffect(() => {
    if (status !== "verifying" || connection !== "connected") {
      return;
    }
    const timer = window.setInterval(() => {
      const attempt = attemptRef.current;
      if (attempt) {
        void execute(attempt, false);
      }
    }, 1500);
    return () => window.clearInterval(timer);
  }, [status, connection, execute]);

  return { status, verifying: status === "verifying", run };
}
