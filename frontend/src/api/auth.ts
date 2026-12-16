import { apiFetch } from "@/api/client";
import type { AuthResponse } from "@/types/api";

export interface RegisterPayload {
  username: string;
  email: string;
  password: string;
  display_name: string;
  bio: string;
}

export interface LoginPayload {
  identifier: string;
  password: string;
}

export function register(payload: RegisterPayload): Promise<AuthResponse> {
  return apiFetch<AuthResponse>("/api/auth/register", {
    method: "POST",
    body: JSON.stringify(payload),
    skipAuth: true,
    skipUnauthorizedLogout: true,
  });
}

export function login(payload: LoginPayload): Promise<AuthResponse> {
  return apiFetch<AuthResponse>("/api/auth/login", {
    method: "POST",
    body: JSON.stringify(payload),
    skipAuth: true,
    skipUnauthorizedLogout: true,
  });
}
