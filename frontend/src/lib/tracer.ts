const TRACE_ENDPOINT = "/__debug/trace";
const TRACE_STORAGE_KEY = "airnotes_trace";
const FLUSH_INTERVAL_MS = 250;
const MAX_BATCH_SIZE = 25;
const MAX_QUEUE_SIZE = 200;
// Stay comfortably below the 64 KB browser cap for fetch(keepalive) and sendBeacon
const MAX_CHUNK_BYTES = 48 * 1024;
const MAX_KEEPALIVE_BYTES = 60 * 1024;
const WHEEL_THROTTLE_MS = 250;
const RESIZE_DEBOUNCE_MS = 150;
const VISUAL_VP_THROTTLE_MS = 250;

export interface TraceEvent {
  sessionId: string;
  seq: number;
  ts: string;
  relMs: number;
  type: string;
  data?: Record<string, unknown>;
}

export interface TargetSummary {
  tag: string;
  id?: string;
  testId?: string;
  ariaLabel?: string;
  role?: string;
  text?: string;
}

export interface ScreenDomSnapshot {
  viewport: { w: number; h: number; dpr: number };
  visualViewport?: {
    w: number;
    h: number;
    scale: number;
    offsetTop: number;
    offsetLeft: number;
  };
  root: {
    found: boolean;
    w: number;
    h: number;
    childCount: number;
    textLen: number;
  };
  canvases: Array<{
    w: number;
    h: number;
    clientW: number;
    clientH: number;
    rectW: number;
    rectH: number;
    opacity: string;
    visibility: string;
    display: string;
  }>;
}

const URGENT_PREFIXES = [
  "error:",
  "window:error",
  "window:unhandledrejection",
  "react:error_boundary",
  "map:error",
  "map:webglcontextlost",
  "map:canvas_collapsed",
  "session:pagehide",
  "session:beforeunload",
];

function createSessionId(): string {
  const rand = Math.random().toString(36).slice(2, 7);
  const stamp = Date.now().toString(36).slice(-3);
  return `${rand}${stamp}`;
}

let sessionId = createSessionId();
let seqCounter = 0;
let queue: TraceEvent[] = [];
let flushTimer: number | null = null;
let initialized = false;
let listenerController: AbortController | null = null;

export function getTraceSessionId(): string {
  return sessionId;
}

export function isTracingEnabled(): boolean {
  try {
    if (typeof localStorage !== "undefined") {
      const override = localStorage.getItem(TRACE_STORAGE_KEY);
      if (override === "1" || override === "true") return true;
      if (override === "0" || override === "false") return false;
    }
  } catch {
    // Ignore storage access failures in private/restricted browsers
  }

  // Keep Vitest unit tests isolated unless a test explicitly turns tracing on
  if (import.meta.env.MODE === "test") {
    return false;
  }

  return Boolean(import.meta.env.DEV);
}

export function setTracingEnabled(enabled: boolean): void {
  try {
    if (typeof localStorage !== "undefined") {
      localStorage.setItem(TRACE_STORAGE_KEY, enabled ? "1" : "0");
    }
  } catch {
    // Ignore
  }
}

function safeJsonStringify(value: unknown): string {
  const seen = new WeakSet<object>();
  return JSON.stringify(value, (_key, val: unknown) => {
    if (typeof val === "bigint") {
      return val.toString();
    }
    if (typeof val === "string" && val.length > 2000) {
      return `${val.slice(0, 2000)}…[truncated]`;
    }
    if (val instanceof Error) {
      return {
        name: val.name,
        message: val.message,
        stack: val.stack?.slice(0, 2000),
      };
    }
    if (typeof val === "number" && !Number.isFinite(val)) {
      return String(val);
    }
    if (val && typeof val === "object") {
      if (seen.has(val)) return "[Circular]";
      seen.add(val);
    }
    return val;
  });
}

function isUrgentType(type: string): boolean {
  return URGENT_PREFIXES.some((prefix) => type.startsWith(prefix));
}

function round1(n: number): number {
  return Math.round(n * 10) / 10;
}

export function getScreenDomSnapshot(): ScreenDomSnapshot {
  const fallback: ScreenDomSnapshot = {
    viewport: { w: 0, h: 0, dpr: 1 },
    root: { found: false, w: 0, h: 0, childCount: 0, textLen: 0 },
    canvases: [],
  };
  if (typeof window === "undefined" || typeof document === "undefined") {
    return fallback;
  }

  try {
    const vv = window.visualViewport;
    const rootEl = document.getElementById("root");
    const rootRect = rootEl?.getBoundingClientRect();
    const canvasNodes = Array.from(document.querySelectorAll("canvas")).slice(0, 6);

    const canvases = canvasNodes.map((canvas) => {
      const rect = canvas.getBoundingClientRect();
      const style = window.getComputedStyle(canvas);
      return {
        w: canvas.width,
        h: canvas.height,
        clientW: canvas.clientWidth,
        clientH: canvas.clientHeight,
        rectW: round1(rect.width),
        rectH: round1(rect.height),
        opacity: style.opacity,
        visibility: style.visibility,
        display: style.display,
      };
    });

    return {
      viewport: {
        w: window.innerWidth,
        h: window.innerHeight,
        dpr: window.devicePixelRatio || 1,
      },
      ...(vv
        ? {
            visualViewport: {
              w: round1(vv.width),
              h: round1(vv.height),
              scale: round1(vv.scale),
              offsetTop: round1(vv.offsetTop),
              offsetLeft: round1(vv.offsetLeft),
            },
          }
        : {}),
      root: {
        found: Boolean(rootEl),
        w: rootRect ? round1(rootRect.width) : 0,
        h: rootRect ? round1(rootRect.height) : 0,
        childCount: rootEl?.childElementCount ?? 0,
        textLen: (rootEl?.textContent ?? "").trim().length,
      },
      canvases,
    };
  } catch {
    return fallback;
  }
}

export function describeTarget(eventTarget: EventTarget | null): TargetSummary | undefined {
  if (!eventTarget || !(eventTarget instanceof Element)) {
    return undefined;
  }

  try {
    // Prefer the closest interactive ancestor if the user tapped an inner <svg>/<path>/<span>
    const interactive =
      eventTarget.closest("button, a, input, textarea, select, [role='button'], [data-testid]") ??
      eventTarget;

    const tag = interactive.tagName.toLowerCase();
    const id = interactive.id || undefined;
    const testId = interactive.getAttribute("data-testid") || undefined;
    const ariaLabel = interactive.getAttribute("aria-label") || undefined;
    const role = interactive.getAttribute("role") || undefined;

    // Never read value/text from form inputs so passwords or user secrets are never traced
    let text: string | undefined;
    if (tag !== "input" && tag !== "textarea" && tag !== "select") {
      const raw = (interactive.textContent ?? "").replace(/\s+/g, " ").trim();
      if (raw) {
        text = raw.length > 40 ? `${raw.slice(0, 40)}…` : raw;
      }
    }

    const summary: TargetSummary = { tag };
    if (id) summary.id = id;
    if (testId) summary.testId = testId;
    if (ariaLabel) summary.ariaLabel = ariaLabel.slice(0, 60);
    if (role) summary.role = role;
    if (text) summary.text = text;
    return summary;
  } catch {
    return undefined;
  }
}

function getUtf8ByteLength(text: string): number {
  if (typeof TextEncoder !== "undefined") {
    return new TextEncoder().encode(text).length;
  }
  return text.length * 2;
}

function trySendBeacon(body: string, byteLength: number): boolean {
  if (
    byteLength > MAX_KEEPALIVE_BYTES ||
    typeof navigator === "undefined" ||
    typeof navigator.sendBeacon !== "function"
  ) {
    return false;
  }
  try {
    const blob = new Blob([body], { type: "application/json" });
    return navigator.sendBeacon(TRACE_ENDPOINT, blob);
  } catch {
    return false;
  }
}

function sendPayload(
  body: string,
  options: { useBeacon?: boolean; fallbackBeacon?: boolean } = {},
): void {
  try {
    const byteLength = getUtf8ByteLength(body);
    const canKeepalive = byteLength <= MAX_KEEPALIVE_BYTES;

    if (options.useBeacon && trySendBeacon(body, byteLength)) {
      return;
    }

    if (typeof fetch === "function") {
      try {
        void fetch(TRACE_ENDPOINT, {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body,
          keepalive: canKeepalive,
        }).catch(() => {
          // On urgent errors, try sendBeacon fallback if fetch fails (e.g. page crashing/closing)
          if (options.fallbackBeacon && trySendBeacon(body, byteLength)) {
            return;
          }
          // If keepalive failed (e.g. 64 KB concurrent keepalive quota on mobile), retry once without keepalive
          if (canKeepalive && !options.useBeacon) {
            void fetch(TRACE_ENDPOINT, {
              method: "POST",
              headers: { "Content-Type": "application/json" },
              body,
              keepalive: false,
            }).catch(() => {
              // Never disrupt app execution if dev trace server is unavailable
            });
          }
        });
      } catch {
        // Synchronous fetch throw (e.g. keepalive limit violation)
        if (options.fallbackBeacon && trySendBeacon(body, byteLength)) {
          return;
        }
        if (canKeepalive && !options.useBeacon) {
          void fetch(TRACE_ENDPOINT, {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body,
            keepalive: false,
          }).catch(() => {});
        }
      }
    } else if (options.fallbackBeacon) {
      trySendBeacon(body, byteLength);
    }
  } catch {
    // Ignore delivery errors completely
  }
}

function splitBatchIntoPayloads(batch: TraceEvent[]): string[] {
  const fullBody = safeJsonStringify({ events: batch });
  if (batch.length <= 1 || getUtf8ByteLength(fullBody) <= MAX_CHUNK_BYTES) {
    return [fullBody];
  }

  const payloads: string[] = [];
  let current: TraceEvent[] = [];
  let currentBytes = 16; // {"events":[]}

  for (const ev of batch) {
    const evBytes = getUtf8ByteLength(safeJsonStringify(ev)) + 1;
    if (current.length > 0 && currentBytes + evBytes > MAX_CHUNK_BYTES) {
      payloads.push(safeJsonStringify({ events: current }));
      current = [];
      currentBytes = 16;
    }
    current.push(ev);
    currentBytes += evBytes;
  }

  if (current.length > 0) {
    payloads.push(safeJsonStringify({ events: current }));
  }
  return payloads;
}

export function flushTrace(options?: {
  useBeacon?: boolean;
  fallbackBeacon?: boolean;
}): void {
  try {
    if (flushTimer !== null && typeof window !== "undefined") {
      window.clearTimeout(flushTimer);
      flushTimer = null;
    }
    if (queue.length === 0) return;

    const batch = queue;
    queue = [];
    const payloads = splitBatchIntoPayloads(batch);
    for (const body of payloads) {
      sendPayload(body, {
        useBeacon: Boolean(options?.useBeacon),
        fallbackBeacon: Boolean(options?.fallbackBeacon),
      });
    }
  } catch {
    queue = [];
  }
}

function scheduleFlush(): void {
  if (flushTimer !== null || typeof window === "undefined") return;
  flushTimer = window.setTimeout(() => {
    flushTimer = null;
    flushTrace();
  }, FLUSH_INTERVAL_MS);
}

export function trace(
  type: string,
  data?: Record<string, unknown>,
  options?: { urgent?: boolean; useBeacon?: boolean; fallbackBeacon?: boolean },
): void {
  try {
    if (!isTracingEnabled()) return;

    const nowMs =
      typeof performance !== "undefined" && typeof performance.now === "function"
        ? Math.round(performance.now())
        : 0;

    const event: TraceEvent = {
      sessionId,
      seq: ++seqCounter,
      ts: new Date().toISOString(),
      relMs: nowMs,
      type,
      ...(data ? { data } : {}),
    };

    if (queue.length >= MAX_QUEUE_SIZE) {
      // Drop oldest buffered events rather than growing unbounded if offline
      queue.shift();
    }
    queue.push(event);

    const urgent = Boolean(options?.urgent) || isUrgentType(type);
    const fallbackBeacon = options?.fallbackBeacon ?? urgent;
    if (urgent || queue.length >= MAX_BATCH_SIZE) {
      flushTrace({ useBeacon: options?.useBeacon, fallbackBeacon });
    } else {
      scheduleFlush();
    }
  } catch {
    // Never throw from tracer
  }
}

export function traceImmediate(
  type: string,
  data?: Record<string, unknown>,
  useBeacon = false,
): void {
  trace(type, data, { urgent: true, useBeacon, fallbackBeacon: true });
}

export function clearRemoteTrace(): void {
  try {
    if (typeof fetch === "function") {
      void fetch(TRACE_ENDPOINT, { method: "DELETE" }).catch(() => {});
    }
  } catch {
    // Ignore
  }
}

function extractUnknownErrorMessage(err: unknown, fallback: string): string {
  if (err instanceof Error && err.message) return err.message;
  if (typeof err === "string" && err.trim()) return err;
  if (err && typeof err === "object" && "message" in err) {
    const msg = (err as { message?: unknown }).message;
    if (typeof msg === "string" && msg.trim()) return msg;
  }
  if (err !== undefined && err !== null) {
    try {
      const serialized = safeJsonStringify(err);
      if (serialized && serialized !== "{}") {
        return serialized.slice(0, 300);
      }
    } catch {
      // Ignore
    }
  }
  return fallback;
}

export function initTracer(): void {
  if (typeof window === "undefined" || typeof document === "undefined") {
    return;
  }

  // Always expose the tiny console helper in dev so tracing can be toggled back on at runtime
  if (import.meta.env.DEV || isTracingEnabled()) {
    (
      window as unknown as {
        __airnotesTrace?: {
          trace: typeof trace;
          flush: typeof flushTrace;
          clear: typeof clearRemoteTrace;
          setEnabled: (enabled: boolean) => void;
          getSessionId: typeof getTraceSessionId;
          snapshot: typeof getScreenDomSnapshot;
        };
      }
    ).__airnotesTrace = {
      trace,
      flush: flushTrace,
      clear: clearRemoteTrace,
      setEnabled: (enabled: boolean) => {
        setTracingEnabled(enabled);
        if (enabled && !initialized) {
          initTracer();
        }
      },
      getSessionId: getTraceSessionId,
      snapshot: getScreenDomSnapshot,
    };
  }

  if (initialized || !isTracingEnabled()) {
    return;
  }
  initialized = true;
  listenerController = new AbortController();
  const { signal } = listenerController;

  // 1. Session start metadata
  trace("session:start", {
    userAgent: navigator.userAgent,
    viewport: { w: window.innerWidth, h: window.innerHeight },
    visualViewport: window.visualViewport
      ? {
          w: round1(window.visualViewport.width),
          h: round1(window.visualViewport.height),
          scale: round1(window.visualViewport.scale),
        }
      : undefined,
    devicePixelRatio: window.devicePixelRatio || 1,
    maxTouchPoints: navigator.maxTouchPoints ?? 0,
    url: window.location.href,
    online: navigator.onLine,
    dom: getScreenDomSnapshot(),
  });

  // 2. Global JS & resource errors
  window.addEventListener(
    "error",
    (ev) => {
      if (ev instanceof ErrorEvent && (ev.message || ev.error !== undefined)) {
        const err = ev.error;
        traceImmediate(
          "window:error",
          {
            message:
              ev.message ||
              extractUnknownErrorMessage(err, "Unknown window error"),
            filename: ev.filename || undefined,
            lineno: ev.lineno || undefined,
            colno: ev.colno || undefined,
            stack: err instanceof Error ? err.stack : undefined,
            dom: getScreenDomSnapshot(),
          },
          false,
        );
        return;
      }

      // Capture-phase resource load error (e.g., broken script/img/link)
      const target = ev.target;
      if (target instanceof HTMLElement) {
        const src =
          (target as HTMLImageElement).currentSrc ||
          target.getAttribute("src") ||
          target.getAttribute("href") ||
          undefined;
        traceImmediate("window:error_resource", {
          tag: target.tagName.toLowerCase(),
          src,
        });
      }
    },
    { capture: true, signal },
  );

  window.addEventListener(
    "unhandledrejection",
    (ev) => {
      const reason = ev.reason;
      const message = extractUnknownErrorMessage(
        reason,
        "Unhandled promise rejection",
      );
      const stack = reason instanceof Error ? reason.stack : undefined;
      traceImmediate("window:unhandledrejection", {
        message,
        name: reason instanceof Error ? reason.name : typeof reason,
        stack,
        dom: getScreenDomSnapshot(),
      });
    },
    { signal },
  );

  // 3. Viewport resize, visualViewport resize, visibility & network
  let resizeTimer: number | null = null;
  window.addEventListener(
    "resize",
    () => {
      if (resizeTimer !== null) window.clearTimeout(resizeTimer);
      resizeTimer = window.setTimeout(() => {
        resizeTimer = null;
        trace("window:resize", {
          innerWidth: window.innerWidth,
          innerHeight: window.innerHeight,
          dom: getScreenDomSnapshot(),
        });
      }, RESIZE_DEBOUNCE_MS);
    },
    { signal },
  );

  if (window.visualViewport) {
    let lastVvTime = 0;
    window.visualViewport.addEventListener(
      "resize",
      () => {
        const now = Date.now();
        if (now - lastVvTime < VISUAL_VP_THROTTLE_MS) return;
        lastVvTime = now;
        const vv = window.visualViewport;
        if (!vv) return;
        trace("window:visualviewport_resize", {
          w: round1(vv.width),
          h: round1(vv.height),
          scale: round1(vv.scale),
          offsetTop: round1(vv.offsetTop),
          offsetLeft: round1(vv.offsetLeft),
        });
      },
      { signal },
    );
  }

  document.addEventListener(
    "visibilitychange",
    () => {
      const state = document.visibilityState;
      const hidden = state === "hidden";
      trace(
        "window:visibilitychange",
        {
          visibilityState: state,
          dom: getScreenDomSnapshot(),
        },
        { urgent: hidden, useBeacon: hidden },
      );
    },
    { signal },
  );

  window.addEventListener(
    "pagehide",
    (ev) => {
      traceImmediate(
        "session:pagehide",
        { persisted: ev.persisted, dom: getScreenDomSnapshot() },
        true,
      );
    },
    { signal },
  );

  window.addEventListener(
    "beforeunload",
    () => {
      traceImmediate("session:beforeunload", undefined, true);
    },
    { signal },
  );

  window.addEventListener(
    "online",
    () => {
      trace("window:network", { online: true });
    },
    { signal },
  );
  window.addEventListener(
    "offline",
    () => {
      trace("window:network", { online: false });
    },
    { signal },
  );

  // 4. Global user input telemetry (capture phase, passive)
  document.addEventListener(
    "click",
    (ev) => {
      trace("ui:click", {
        x: Math.round(ev.clientX),
        y: Math.round(ev.clientY),
        target: describeTarget(ev.target),
      });
    },
    { capture: true, passive: true, signal },
  );

  document.addEventListener(
    "pointerdown",
    (ev) => {
      trace("ui:pointerdown", {
        pointerType: ev.pointerType,
        isPrimary: ev.isPrimary,
        x: Math.round(ev.clientX),
        y: Math.round(ev.clientY),
        target: describeTarget(ev.target),
      });
    },
    { capture: true, passive: true, signal },
  );

  document.addEventListener(
    "touchstart",
    (ev) => {
      const touches = ev.touches.length;
      const points = Array.from(ev.touches)
        .slice(0, 3)
        .map((t) => [Math.round(t.clientX), Math.round(t.clientY)]);
      let pinchDist: number | undefined;
      if (touches >= 2) {
        const dx = ev.touches[0].clientX - ev.touches[1].clientX;
        const dy = ev.touches[0].clientY - ev.touches[1].clientY;
        pinchDist = Math.round(Math.hypot(dx, dy));
      }
      trace("ui:touchstart", {
        touches,
        isPinch: touches >= 2,
        ...(pinchDist !== undefined ? { pinchDist } : {}),
        points,
        target: describeTarget(ev.target),
      });
    },
    { capture: true, passive: true, signal },
  );

  document.addEventListener(
    "touchend",
    (ev) => {
      if (ev.touches.length === 0 || ev.changedTouches.length >= 2) {
        trace("ui:touchend", {
          remainingTouches: ev.touches.length,
          changedTouches: ev.changedTouches.length,
        });
      }
    },
    { capture: true, passive: true, signal },
  );

  let lastWheelTime = 0;
  document.addEventListener(
    "wheel",
    (ev) => {
      const now = Date.now();
      if (now - lastWheelTime < WHEEL_THROTTLE_MS) return;
      lastWheelTime = now;
      trace("ui:wheel", {
        deltaX: Math.round(ev.deltaX),
        deltaY: Math.round(ev.deltaY),
        ctrlKey: ev.ctrlKey,
        x: Math.round(ev.clientX),
        y: Math.round(ev.clientY),
        target: describeTarget(ev.target),
      });
    },
    { capture: true, passive: true, signal },
  );
}

/** Internal test helper to reset singleton state between unit tests. */
export function __resetTracerForTests(): void {
  if (flushTimer !== null && typeof window !== "undefined") {
    window.clearTimeout(flushTimer);
    flushTimer = null;
  }
  if (listenerController) {
    listenerController.abort();
    listenerController = null;
  }
  queue = [];
  seqCounter = 0;
  sessionId = createSessionId();
  initialized = false;
}
