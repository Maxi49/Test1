import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { apiFetch } from "@/api/client";
import {
  __resetTracerForTests,
  describeTarget,
  flushTrace,
  getTraceSessionId,
  initTracer,
  isTracingEnabled,
  setTracingEnabled,
  trace,
  traceImmediate,
} from "@/lib/tracer";

describe("Dev Tracer (src/lib/tracer.ts)", () => {
  const fetchMock = vi.fn();

  beforeEach(() => {
    vi.useFakeTimers();
    __resetTracerForTests();
    localStorage.clear();
    fetchMock.mockReset();
    fetchMock.mockResolvedValue(new Response(null, { status: 204 }));
    vi.stubGlobal("fetch", fetchMock);
  });

  afterEach(() => {
    __resetTracerForTests();
    localStorage.clear();
    vi.unstubAllGlobals();
    vi.useRealTimers();
  });

  it("is disabled by default in Vitest test mode unless explicitly toggled on", () => {
    expect(isTracingEnabled()).toBe(false);
    trace("ui:click", { x: 10, y: 20 });
    vi.advanceTimersByTime(500);
    expect(fetchMock).not.toHaveBeenCalled();

    setTracingEnabled(true);
    expect(isTracingEnabled()).toBe(true);
  });

  it("batches non-urgent events and flushes after ~250ms with sequential seq and shared sessionId", () => {
    setTracingEnabled(true);
    const sid = getTraceSessionId();

    trace("ui:click", { x: 12, y: 34 });
    trace("map:zoom", { zoom: 4.5, zoomDir: "out" });

    expect(fetchMock).not.toHaveBeenCalled();

    vi.advanceTimersByTime(260);
    expect(fetchMock).toHaveBeenCalledTimes(1);

    const [url, init] = fetchMock.mock.calls[0];
    expect(url).toBe("/__debug/trace");
    expect(init.method).toBe("POST");
    expect(init.keepalive).toBe(true);

    const payload = JSON.parse(init.body as string) as {
      events: Array<{ sessionId: string; seq: number; type: string; data?: Record<string, unknown> }>;
    };
    expect(payload.events).toHaveLength(2);
    expect(payload.events[0].sessionId).toBe(sid);
    expect(payload.events[0].seq).toBe(1);
    expect(payload.events[0].type).toBe("ui:click");
    expect(payload.events[1].sessionId).toBe(sid);
    expect(payload.events[1].seq).toBe(2);
    expect(payload.events[1].type).toBe("map:zoom");
  });

  it("flushes immediately on urgent error events", () => {
    setTracingEnabled(true);
    trace("map:error", { message: "tile failed", status: 500 });

    expect(fetchMock).toHaveBeenCalledTimes(1);
    const payload = JSON.parse(fetchMock.mock.calls[0][1].body as string) as {
      events: Array<{ type: string; data: { message: string } }>;
    };
    expect(payload.events[0].type).toBe("map:error");
    expect(payload.events[0].data.message).toBe("tile failed");
  });

  it("uses sendBeacon when requested and falls back to fetch if sendBeacon returns false", () => {
    setTracingEnabled(true);
    const sendBeaconMock = vi.fn().mockReturnValueOnce(true).mockReturnValueOnce(false);
    Object.defineProperty(navigator, "sendBeacon", {
      value: sendBeaconMock,
      configurable: true,
    });

    traceImmediate("session:pagehide", { persisted: false }, true);
    expect(sendBeaconMock).toHaveBeenCalledTimes(1);
    expect(fetchMock).not.toHaveBeenCalled();

    traceImmediate("session:beforeunload", undefined, true);
    expect(sendBeaconMock).toHaveBeenCalledTimes(2);
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });

  it("handles circular references, NaN, and failed fetch without ever throwing", () => {
    setTracingEnabled(true);
    fetchMock.mockRejectedValueOnce(new Error("network down"));

    const circular: Record<string, unknown> = { zoom: Number.NaN };
    circular.self = circular;

    expect(() => {
      trace("map:zoomend", circular);
      flushTrace();
    }).not.toThrow();

    expect(fetchMock).toHaveBeenCalledTimes(1);
    const body = fetchMock.mock.calls[0][1].body as string;
    expect(body).toContain("[Circular]");
    expect(body).toContain("NaN");
  });

  it("describeTarget redacts form input content and truncates long button text", () => {
    const input = document.createElement("input");
    input.type = "password";
    input.value = "super-secret-password";
    input.setAttribute("aria-label", "Contraseña");

    const inputSummary = describeTarget(input);
    expect(inputSummary).toEqual({
      tag: "input",
      ariaLabel: "Contraseña",
    });
    expect(JSON.stringify(inputSummary)).not.toContain("super-secret-password");

    const btn = document.createElement("button");
    btn.textContent = "A".repeat(80);
    const btnSummary = describeTarget(btn);
    expect(btnSummary?.tag).toBe("button");
    expect(btnSummary?.text?.length).toBeLessThanOrEqual(41);
  });

  it("splits oversized batches into <64KB chunks so keepalive/sendBeacon limits are respected", () => {
    setTracingEnabled(true);

    // Queue 40 events of ~1.9KB each (> 76KB total, well above the 48KB chunk threshold)
    // Use 20 events first (< MAX_BATCH_SIZE=25) with 3KB each (2 strings of 1800 chars)
    for (let i = 0; i < 20; i++) {
      trace("map:zoom", {
        a: "x".repeat(1800),
        b: "y".repeat(1800),
      });
    }
    flushTrace();

    expect(fetchMock.mock.calls.length).toBeGreaterThanOrEqual(2);
    for (const [, init] of fetchMock.mock.calls) {
      const bytes = new TextEncoder().encode(init.body as string).length;
      expect(bytes).toBeLessThanOrEqual(60 * 1024);
      expect(init.keepalive).toBe(true);
    }
  });

  it("falls back to sendBeacon when urgent error fetch rejects, and retries without keepalive on normal batch failure", async () => {
    setTracingEnabled(true);
    const sendBeaconMock = vi.fn().mockReturnValue(true);
    Object.defineProperty(navigator, "sendBeacon", {
      value: sendBeaconMock,
      configurable: true,
    });

    // Urgent error: fetch rejects -> falls back to sendBeacon
    fetchMock.mockRejectedValueOnce(new Error("fetch aborted during crash"));
    traceImmediate("map:error", { message: "WebGL boom" });
    await vi.waitFor(() => {
      expect(sendBeaconMock).toHaveBeenCalledTimes(1);
    });

    // Non-urgent batch: keepalive fetch rejects -> retries once with keepalive: false
    fetchMock.mockReset();
    fetchMock
      .mockRejectedValueOnce(new Error("keepalive quota exceeded"))
      .mockResolvedValueOnce(new Response(null, { status: 204 }));
    trace("ui:click", { x: 1, y: 2 });
    flushTrace();
    await vi.waitFor(() => {
      expect(fetchMock).toHaveBeenCalledTimes(2);
    });
    expect(fetchMock.mock.calls[0][1].keepalive).toBe(true);
    expect(fetchMock.mock.calls[1][1].keepalive).toBe(false);
  });

  it("initTracer captures session:start, global clicks, pinch touches, errors, and cleans up listeners on reset", () => {
    setTracingEnabled(true);
    initTracer();

    // Click event
    const btn = document.createElement("button");
    btn.setAttribute("aria-label", "Centrar");
    document.body.appendChild(btn);
    btn.dispatchEvent(new MouseEvent("click", { bubbles: true, clientX: 42, clientY: 99 }));

    // 2-finger pinch touchstart
    const touchEv = new Event("touchstart", { bubbles: true }) as Event & {
      touches: Array<{ clientX: number; clientY: number }>;
    };
    Object.defineProperty(touchEv, "touches", {
      value: [
        { clientX: 0, clientY: 0 },
        { clientX: 30, clientY: 40 },
      ],
    });
    document.body.dispatchEvent(touchEv);

    flushTrace();
    const batch1 = JSON.parse(fetchMock.mock.calls[0][1].body as string) as {
      events: Array<{ type: string; data?: Record<string, unknown> }>;
    };
    const types = batch1.events.map((e) => e.type);
    expect(types).toContain("session:start");
    expect(types).toContain("ui:click");
    const pinchEvent = batch1.events.find((e) => e.type === "ui:touchstart");
    expect(pinchEvent?.data?.isPinch).toBe(true);
    expect(pinchEvent?.data?.pinchDist).toBe(50);

    // Unhandled rejection with plain object reason (non-Error)
    fetchMock.mockClear();
    const rejEv = new Event("unhandledrejection") as Event & { reason: unknown };
    Object.defineProperty(rejEv, "reason", {
      value: { message: "Tile worker crashed", status: 503 },
    });
    window.dispatchEvent(rejEv);
    expect(fetchMock).toHaveBeenCalledTimes(1);
    const rejPayload = JSON.parse(fetchMock.mock.calls[0][1].body as string) as {
      events: Array<{ type: string; data: { message: string } }>;
    };
    expect(rejPayload.events[0].type).toBe("window:unhandledrejection");
    expect(rejPayload.events[0].data.message).toBe("Tile worker crashed");

    // Resetting tears down listeners cleanly so subsequent clicks don't fire
    __resetTracerForTests();
    fetchMock.mockClear();
    btn.dispatchEvent(new MouseEvent("click", { bubbles: true }));
    flushTrace();
    expect(fetchMock).not.toHaveBeenCalled();

    btn.remove();
  });

  it("apiFetch traces request/response while redacting sensitive query params and response keys", async () => {
    setTracingEnabled(true);
    fetchMock.mockImplementation((input: string | URL) => {
      const url = String(input);
      if (url === "/__debug/trace") {
        return Promise.resolve(new Response(null, { status: 204 }));
      }
      return Promise.resolve(
        new Response(
          JSON.stringify({ token: "jwt-secret", user: { id: "u1" }, password_hash: "x" }),
          { status: 200, headers: { "Content-Type": "application/json" } },
        ),
      );
    });

    await apiFetch("/api/auth/login?token=leakme&lat=-34.6", { skipAuth: true });
    flushTrace();

    const traceCall = fetchMock.mock.calls.find(([url]) => url === "/__debug/trace");
    expect(traceCall).toBeDefined();
    const rawBody = traceCall![1].body as string;
    expect(rawBody).not.toContain("leakme");
    expect(rawBody).not.toContain("jwt-secret");
    expect(rawBody).not.toContain("password_hash");
    expect(rawBody).toContain("REDACTED");
  });
});
