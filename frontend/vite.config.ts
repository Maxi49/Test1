import fs from "node:fs";
import path from "node:path";
import type { IncomingMessage } from "node:http";
import { defineConfig, type Plugin, type PluginOption } from "vite";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";
import basicSsl from "@vitejs/plugin-basic-ssl";

const useHttps = process.env.VITE_HTTPS === "true";
const TRACE_ENDPOINT = "/__debug/trace";
const TRACE_FILE_PATH = path.resolve(__dirname, "debug-trace.jsonl");
const MAX_TRACE_BODY_BYTES = 1024 * 1024; // 1 MB safety cap

interface RawTraceEvent {
  sessionId?: string;
  seq?: number;
  ts?: string;
  relMs?: number;
  type?: string;
  data?: Record<string, unknown>;
  [key: string]: unknown;
}

class PayloadTooLargeError extends Error {
  constructor() {
    super("PAYLOAD_TOO_LARGE");
    this.name = "PayloadTooLargeError";
  }
}

function readRequestBody(req: IncomingMessage, maxBytes: number): Promise<string> {
  return new Promise((resolve, reject) => {
    const chunks: Buffer[] = [];
    let total = 0;
    let settled = false;

    req.on("data", (chunk: Buffer | string) => {
      if (settled) return;
      const buf = Buffer.isBuffer(chunk) ? chunk : Buffer.from(chunk);
      total += buf.length;
      if (total > maxBytes) {
        settled = true;
        // Drain remaining bytes instead of destroying the socket so HTTP 413 reaches the client
        req.resume();
        reject(new PayloadTooLargeError());
        return;
      }
      chunks.push(buf);
    });

    req.on("end", () => {
      if (settled) return;
      settled = true;
      resolve(Buffer.concat(chunks).toString("utf8"));
    });

    req.on("error", (err) => {
      if (settled) return;
      settled = true;
      reject(err);
    });
  });
}

function formatTimeHHMMSS(date: Date): string {
  const pad = (n: number, len = 2) => String(n).padStart(len, "0");
  return `${pad(date.getHours())}:${pad(date.getMinutes())}:${pad(date.getSeconds())}.${pad(date.getMilliseconds(), 3)}`;
}

function formatNum(v: unknown, digits = 2): string {
  return typeof v === "number" && Number.isFinite(v) ? v.toFixed(digits) : String(v);
}

function formatTraceSummary(ev: RawTraceEvent, now: Date): string {
  const time = formatTimeHHMMSS(now);
  const sid = ev.sessionId ? String(ev.sessionId).slice(0, 8) : "?";
  const seq = typeof ev.seq === "number" ? `#${ev.seq}` : "#?";
  const type = ev.type ?? "unknown";
  const d = (ev.data ?? {}) as Record<string, unknown>;
  const parts: string[] = [];

  if (typeof d.mapId === "string") {
    parts.push(`[${d.mapId}]`);
  }

  if (typeof d.zoom === "number") {
    const dir = typeof d.zoomDir === "string" ? `(${d.zoomDir})` : "";
    parts.push(`z=${formatNum(d.zoom, 2)}${dir}`);
  }
  if (Array.isArray(d.center) && d.center.length === 2) {
    parts.push(`center=(${formatNum(d.center[1], 4)},${formatNum(d.center[0], 4)})`);
  }
  if (typeof d.canvasWidth === "number" && typeof d.canvasHeight === "number") {
    parts.push(`canvas=${d.canvasWidth}x${d.canvasHeight}`);
  }
  if (typeof d.isStyleLoaded === "boolean") {
    parts.push(`style=${d.isStyleLoaded}`);
  }
  if (typeof d.contextLost === "boolean" && d.contextLost) {
    parts.push("CONTEXT_LOST=true");
  }
  if (typeof d.collapsed === "boolean" && d.collapsed) {
    parts.push("COLLAPSED_0x0=true");
  }
  if (typeof d.hasNaN === "boolean" && d.hasNaN) {
    parts.push("HAS_NAN=true");
  }
  if (typeof d.pinsCount === "number") {
    parts.push(`pins=${d.pinsCount}`);
  }
  if (typeof d.sourceId === "string") {
    parts.push(`src=${d.sourceId}`);
  }

  // API summaries
  if (typeof d.method === "string" && typeof d.path === "string") {
    parts.push(`${d.method} ${d.path}`);
  }
  if (typeof d.status === "number") {
    parts.push(`status=${d.status}`);
  }
  if (typeof d.durationMs === "number") {
    parts.push(`${d.durationMs}ms`);
  }
  const summary = d.summary as Record<string, unknown> | undefined;
  if (summary && typeof summary === "object" && typeof summary.count === "number") {
    parts.push(`items=${summary.count}`);
  }
  if (typeof d.errorCode === "string") {
    parts.push(`code=${d.errorCode}`);
  }

  // UI target & transition summaries
  if (typeof d.from === "string" && typeof d.to === "string") {
    parts.push(`${d.from}->${d.to}`);
  }
  if (typeof d.open === "boolean") {
    parts.push(`open=${d.open}`);
  }
  const target = d.target as Record<string, unknown> | undefined;
  if (target && typeof target === "object") {
    const label = target.ariaLabel || target.text || target.id || target.testId || "";
    parts.push(
      `<${String(target.tag ?? "?")}>${label ? ` "${String(label).slice(0, 32)}"` : ""}`,
    );
  }
  if (typeof d.x === "number" && typeof d.y === "number") {
    parts.push(`@(${Math.round(d.x)},${Math.round(d.y)})`);
  }
  if (typeof d.touches === "number") {
    parts.push(`touches=${d.touches}`);
  }

  // Screen / Window / GPS / Errors
  if (typeof d.screen === "string") {
    parts.push(`screen=${d.screen}`);
  }
  if (typeof d.visibilityState === "string") {
    parts.push(`vis=${d.visibilityState}`);
  }
  if (typeof d.innerWidth === "number" && typeof d.innerHeight === "number") {
    parts.push(`vp=${d.innerWidth}x${d.innerHeight}`);
  }
  if (typeof d.mode === "string") {
    parts.push(`mode=${d.mode}`);
  }
  if (Array.isArray(d.coords) && d.coords.length === 2) {
    parts.push(`coords=(${formatNum(d.coords[1], 4)},${formatNum(d.coords[0], 4)})`);
  }
  if (typeof d.gpsStatus === "string") {
    parts.push(`gps=${d.gpsStatus}`);
  }
  if (typeof d.message === "string") {
    parts.push(`msg=${JSON.stringify(d.message.slice(0, 140))}`);
  } else if (typeof d.errorMessage === "string") {
    parts.push(`err=${JSON.stringify(d.errorMessage.slice(0, 140))}`);
  } else if (typeof d.error === "string") {
    parts.push(`err=${JSON.stringify(d.error.slice(0, 140))}`);
  }
  if (typeof d.url === "string" && type === "map:error") {
    parts.push(`url=${d.url.slice(0, 90)}`);
  }

  const detail = parts.length > 0 ? ` ${parts.join(" ")}` : "";
  return `[TRACE ${time}] [${sid} ${seq}] ${type}${detail}`;
}

function devTracePlugin(): Plugin {
  return {
    name: "airnotes-dev-trace",
    apply: "serve",
    configureServer(server) {
      server.middlewares.use(TRACE_ENDPOINT, async (req, res, next) => {
        const reqPath = (req.url ?? "").split("?")[0];
        if (reqPath !== "" && reqPath !== "/") {
          next();
          return;
        }

        if (req.method === "OPTIONS") {
          res.statusCode = 204;
          res.end();
          return;
        }

        if (req.method === "DELETE") {
          try {
            await fs.promises.writeFile(TRACE_FILE_PATH, "", "utf8");
            console.log(`[TRACE ${formatTimeHHMMSS(new Date())}] Cleared ${TRACE_FILE_PATH}`);
            res.statusCode = 204;
            res.end();
          } catch (err) {
            console.error("[TRACE] Failed to clear trace log:", err);
            res.statusCode = 500;
            res.end();
          }
          return;
        }

        if (req.method !== "POST") {
          res.statusCode = 405;
          res.end();
          return;
        }

        let rawBody: string;
        try {
          rawBody = await readRequestBody(req, MAX_TRACE_BODY_BYTES);
        } catch (err) {
          if (err instanceof PayloadTooLargeError) {
            res.writeHead(413, { Connection: "close" });
            res.end("Payload too large");
            return;
          }
          res.statusCode = 400;
          res.end("Failed to read body");
          return;
        }

        if (!rawBody.trim()) {
          res.statusCode = 204;
          res.end();
          return;
        }

        let parsed: unknown;
        try {
          parsed = JSON.parse(rawBody);
        } catch {
          res.statusCode = 400;
          res.end("Invalid JSON");
          return;
        }

        const isPlainObject = (v: unknown): v is RawTraceEvent =>
          Boolean(v) && typeof v === "object" && !Array.isArray(v);

        let rawEvents: unknown[];
        if (Array.isArray(parsed)) {
          rawEvents = parsed;
        } else if (
          isPlainObject(parsed) &&
          Array.isArray((parsed as { events?: unknown }).events)
        ) {
          rawEvents = (parsed as { events: unknown[] }).events;
        } else if (isPlainObject(parsed)) {
          rawEvents = [parsed];
        } else {
          res.statusCode = 400;
          res.end("Invalid trace payload");
          return;
        }

        const events = rawEvents.filter(isPlainObject);
        if (rawEvents.length > 0 && events.length === 0) {
          res.statusCode = 400;
          res.end("Invalid trace payload");
          return;
        }

        if (events.length > 0) {
          try {
            const now = new Date();
            const serverTs = now.toISOString();
            const lines: string[] = [];

            for (const ev of events) {
              const record = { serverTs, ...ev };
              lines.push(JSON.stringify(record));
              console.log(formatTraceSummary(ev, now));
            }

            await fs.promises.appendFile(
              TRACE_FILE_PATH,
              `${lines.join("\n")}\n`,
              "utf8",
            );
          } catch (err) {
            console.error("[TRACE] Failed to write trace log:", err);
            res.statusCode = 500;
            res.end("Failed to write trace");
            return;
          }
        }

        res.statusCode = 204;
        res.end();
      });
    },
  };
}

export default defineConfig({
  plugins: [
    devTracePlugin(),
    react(),
    tailwindcss(),
    ...(useHttps ? [basicSsl() as PluginOption] : []),
  ],
  resolve: {
    alias: {
      "@": path.resolve(__dirname, "./src"),
    },
  },
  build: {
    rollupOptions: {
      output: {
        manualChunks: {
          maplibre: ["maplibre-gl"],
          motion: ["motion"],
        },
      },
    },
  },
  server: {
    host: true,
    port: 5173,
    allowedHosts: true,
    proxy: {
      "/api": {
        target: "http://127.0.0.1:8080",
        changeOrigin: true,
      },
    },
  },
});
