import { trace } from "@/lib/tracer";
import type { ErrorResponse } from "@/types/api";

const TOKEN_STORAGE_KEY = "airnotes_jwt_token";

let unauthorizedHandler: (() => void) | null = null;

export function setUnauthorizedHandler(handler: (() => void) | null) {
  unauthorizedHandler = handler;
}

export function getStoredToken(): string | null {
  try {
    return localStorage.getItem(TOKEN_STORAGE_KEY);
  } catch {
    return null;
  }
}

export function setStoredToken(token: string | null) {
  try {
    if (token) {
      localStorage.setItem(TOKEN_STORAGE_KEY, token);
    } else {
      localStorage.removeItem(TOKEN_STORAGE_KEY);
    }
  } catch {
    // Ignore storage errors in restricted environments
  }
}

export class ApiError extends Error {
  status: number;
  code: string;
  details?: Record<string, string>;

  constructor(
    status: number,
    code: string,
    message: string,
    details?: Record<string, string>,
  ) {
    super(message);
    this.name = "ApiError";
    this.status = status;
    this.code = code;
    this.details = details;
  }
}

export function getFriendlyErrorMessage(err: unknown): string {
  if (err instanceof ApiError) {
    switch (err.code) {
      case "INVALID_CREDENTIALS":
        return "Usuario/email o contraseña incorrectos.";
      case "UNAUTHORIZED":
        return "Tu sesión expiró. Iniciá sesión nuevamente.";
      case "NOTE_LOCKED":
        return "Esta nota está bloqueada. Acercate a menos de 150 m para desbloquearla.";
      case "FORBIDDEN":
        return "No tenés permiso para realizar esta acción.";
      case "NOT_FOUND":
        return "No se encontró el recurso solicitado.";
      case "CONFLICT":
        return "Ese nombre de usuario o email ya está en uso.";
      case "ALREADY_FRIENDS":
        return "Ya son amigos.";
      case "FRIEND_REQUEST_EXISTS":
        return "Ya existe una solicitud pendiente entre ambos.";
      case "INVALID_MEDIA":
        return "Archivo inválido o demasiado grande (máx. 10 fotos de 10 MB c/u y audio de 25 MB).";
      case "IMMUTABLE_COORDINATES":
        return "Las coordenadas de una nota no se pueden modificar.";
      case "INVALID_INPUT":
        if (err.details && Object.keys(err.details).length > 0) {
          return `Revisá los datos ingresados (${Object.keys(err.details).join(", ")}).`;
        }
        return err.message || "Revisá los datos ingresados.";
      default:
        return err.message || "Ocurrió un error inesperado.";
    }
  }
  if (err instanceof Error && err.message) {
    return err.message;
  }
  return "No se pudo conectar con el servidor.";
}

interface ApiFetchOptions extends RequestInit {
  skipAuth?: boolean;
  skipUnauthorizedLogout?: boolean;
}

const SENSITIVE_KEY_RE = /token|password|secret|auth/i;

function sanitizeTracePath(path: string): string {
  const qIdx = path.indexOf("?");
  if (qIdx === -1) return path;
  const base = path.slice(0, qIdx);
  const query = path.slice(qIdx + 1);
  const params = new URLSearchParams(query);
  let mutated = false;
  for (const key of Array.from(params.keys())) {
    if (SENSITIVE_KEY_RE.test(key)) {
      params.set(key, "[REDACTED]");
      mutated = true;
    }
  }
  return mutated ? `${base}?${params.toString()}` : path;
}

function summarizeResponseBody(body: unknown): Record<string, unknown> {
  if (Array.isArray(body)) {
    return { kind: "array", count: body.length };
  }
  if (body && typeof body === "object") {
    const keys = Object.keys(body as Record<string, unknown>)
      .filter((k) => !SENSITIVE_KEY_RE.test(k))
      .slice(0, 12);
    return { kind: "object", keys };
  }
  return { kind: body === null ? "null" : typeof body };
}

export async function apiFetch<T>(
  path: string,
  options: ApiFetchOptions = {},
): Promise<T> {
  const { skipAuth, skipUnauthorizedLogout, headers, body, ...rest } = options;
  const method = (rest.method ?? "GET").toUpperCase();
  const safePath = sanitizeTracePath(path);
  const startedAt =
    typeof performance !== "undefined" ? performance.now() : Date.now();

  const finalHeaders = new Headers(headers);
  if (!skipAuth) {
    const token = getStoredToken();
    if (token) {
      finalHeaders.set("Authorization", `Bearer ${token}`);
    }
  }

  const isFormData =
    typeof FormData !== "undefined" && body instanceof FormData;
  if (body !== undefined && !isFormData && !finalHeaders.has("Content-Type")) {
    finalHeaders.set("Content-Type", "application/json");
  }

  trace("api:request", { method, path: safePath });

  let response: Response;
  try {
    response = await fetch(path, {
      ...rest,
      headers: finalHeaders,
      body,
    });
  } catch (err) {
    const durationMs = Math.round(
      (typeof performance !== "undefined" ? performance.now() : Date.now()) -
        startedAt,
    );
    const aborted = err instanceof DOMException && err.name === "AbortError";
    trace("api:error", {
      method,
      path: safePath,
      durationMs,
      aborted,
      errorCode: aborted ? "ABORTED" : "NETWORK_ERROR",
      errorMessage: err instanceof Error ? err.message : String(err),
    });
    throw err;
  }

  const durationMs = Math.round(
    (typeof performance !== "undefined" ? performance.now() : Date.now()) -
      startedAt,
  );

  if (response.status === 204) {
    trace("api:response", {
      method,
      path: safePath,
      status: 204,
      durationMs,
      summary: { kind: "empty" },
    });
    return undefined as T;
  }

  const contentType = response.headers.get("content-type") ?? "";
  let parsedBody: unknown = null;
  if (contentType.includes("application/json")) {
    try {
      parsedBody = await response.json();
    } catch {
      parsedBody = null;
    }
  }

  if (!response.ok) {
    const errPayload = parsedBody as Partial<ErrorResponse> | null;
    const code = errPayload?.code ?? "HTTP_ERROR";
    const message =
      errPayload?.error ?? `Error HTTP ${response.status}`;

    trace("api:error", {
      method,
      path: safePath,
      status: response.status,
      durationMs,
      aborted: false,
      errorCode: code,
      errorMessage: message,
    });

    if (response.status === 401 && !skipUnauthorizedLogout) {
      unauthorizedHandler?.();
    }

    throw new ApiError(response.status, code, message, errPayload?.details);
  }

  trace("api:response", {
    method,
    path: safePath,
    status: response.status,
    durationMs,
    summary: summarizeResponseBody(parsedBody),
  });

  return parsedBody as T;
}
