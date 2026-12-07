import { isApiErrorEnvelope } from "./types";

export const SESSION_EXPIRED_EVENT = "app:session-expired";

export class ApiError extends Error {
  readonly status: number;
  readonly code: string;
  readonly details?: unknown;
  readonly traceId?: string;

  constructor(
    status: number,
    code: string,
    message: string,
    options: { details?: unknown; traceId?: string } = {},
  ) {
    super(message);
    this.name = "ApiError";
    this.status = status;
    this.code = code;
    this.details = options.details;
    this.traceId = options.traceId;
  }
}

function dispatchSessionExpired(details: unknown): void {
  if (typeof window === "undefined") {
    return;
  }
  const reason =
    typeof details === "object" &&
    details !== null &&
    typeof (details as { reason?: unknown }).reason === "string"
      ? (details as { reason: string }).reason
      : "revoked";
  window.dispatchEvent(new CustomEvent(SESSION_EXPIRED_EVENT, { detail: { reason } }));
}

export interface ApiFetchInit extends RequestInit {
  timeoutMs?: number;
}

export async function apiFetch<T>(path: string, init: ApiFetchInit = {}): Promise<T> {
  const { timeoutMs = 10_000, headers, signal, ...rest } = init;
  const controller = new AbortController();
  let timedOut = false;

  const timeout = globalThis.setTimeout(() => {
    timedOut = true;
    controller.abort();
  }, timeoutMs);

  const forwardAbort = () => controller.abort();
  if (signal) {
    if (signal.aborted) {
      controller.abort();
    } else {
      signal.addEventListener("abort", forwardAbort, { once: true });
    }
  }

  const requestHeaders = new Headers(headers);
  if (!requestHeaders.has("Accept")) {
    requestHeaders.set("Accept", "application/json");
  }
  if (rest.body && !requestHeaders.has("Content-Type")) {
    requestHeaders.set("Content-Type", "application/json");
  }

  try {
    const response = await fetch(path, {
      ...rest,
      headers: requestHeaders,
      signal: controller.signal,
    });

    if (response.status === 204) {
      return undefined as T;
    }

    if (!response.ok) {
      const payload: unknown = await response.json().catch(() => null);
      if (isApiErrorEnvelope(payload)) {
        const apiError = new ApiError(response.status, payload.error.code, payload.error.message, {
          details: payload.error.details,
          traceId: payload.error.traceId,
        });
        if (response.status === 401 && payload.error.code === "SESSION_INVALID") {
          dispatchSessionExpired(payload.error.details);
        }
        throw apiError;
      }
      throw new ApiError(response.status, "HTTP_ERROR", "请求失败", {
        traceId: response.headers.get("X-Trace-Id") ?? undefined,
      });
    }

    return (await response.json()) as T;
  } catch (error) {
    if (error instanceof ApiError) {
      throw error;
    }
    const name = (error as { name?: string } | null)?.name;
    if (name === "AbortError") {
      throw new ApiError(
        0,
        timedOut ? "TIMEOUT" : "NETWORK_ERROR",
        timedOut ? "请求超时" : "网络连接失败",
      );
    }
    throw new ApiError(0, "NETWORK_ERROR", "网络连接失败");
  } finally {
    globalThis.clearTimeout(timeout);
    signal?.removeEventListener("abort", forwardAbort);
  }
}
