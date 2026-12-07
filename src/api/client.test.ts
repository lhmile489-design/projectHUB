import { afterEach, describe, expect, test, vi } from "vitest";

import { ApiError, SESSION_EXPIRED_EVENT, apiFetch } from "./client";

function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

describe("apiFetch", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  test("returns the parsed body on 2xx", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(jsonResponse({ status: "ok" })));
    await expect(apiFetch<{ status: string }>("/api/health")).resolves.toEqual({ status: "ok" });
  });

  test("throws ApiError with the server error envelope", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(
        jsonResponse(
          {
            error: {
              code: "NOT_FOUND",
              message: "该对象已被删除",
              traceId: "trace-1",
            },
          },
          404,
        ),
      ),
    );
    await expect(apiFetch("/api/projects/1")).rejects.toMatchObject({
      status: 404,
      code: "NOT_FOUND",
      message: "该对象已被删除",
      traceId: "trace-1",
    });
  });

  test("maps a network failure to NETWORK_ERROR", async () => {
    vi.stubGlobal("fetch", vi.fn().mockRejectedValue(new TypeError("fetch failed")));
    await expect(apiFetch("/api/health")).rejects.toMatchObject({
      code: "NETWORK_ERROR",
    });
  });

  test("maps an aborted timeout to TIMEOUT", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn((_input: RequestInfo | URL, init?: RequestInit) => {
        return new Promise((_resolve, reject) => {
          init?.signal?.addEventListener("abort", () => {
            const error = new Error("aborted");
            error.name = "AbortError";
            reject(error);
          });
        });
      }),
    );
    await expect(apiFetch("/api/health", { timeoutMs: 10 })).rejects.toBeInstanceOf(ApiError);
    await expect(apiFetch("/api/health", { timeoutMs: 10 })).rejects.toMatchObject({
      code: "TIMEOUT",
    });
  });

  test("dispatches a session-expired event for SESSION_INVALID", async () => {
    const target = new EventTarget();
    vi.stubGlobal("window", target);
    let reason = "";
    target.addEventListener(SESSION_EXPIRED_EVENT, (event) => {
      reason = (event as CustomEvent<{ reason: string }>).detail.reason;
    });
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(
        jsonResponse(
          {
            error: {
              code: "SESSION_INVALID",
              message: "登录已失效",
              details: { reason: "expired" },
              traceId: "trace-2",
            },
          },
          401,
        ),
      ),
    );
    await expect(apiFetch("/api/users")).rejects.toMatchObject({ code: "SESSION_INVALID" });
    expect(reason).toBe("expired");
  });

  test("returns undefined for 204", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(new Response(null, { status: 204 })));
    await expect(apiFetch("/api/auth/logout")).resolves.toBeUndefined();
  });
});
