import { apiFetch } from "@/api/client";
import type {
  Coordinates,
  NotePinDTO,
  UserProfileDTO,
  UserSearchResultDTO,
} from "@/types/api";

export interface UpdateProfilePayload {
  display_name: string;
  bio: string;
}

export function getMe(): Promise<UserProfileDTO> {
  return apiFetch<UserProfileDTO>("/api/users/me");
}

export function updateMe(
  payload: UpdateProfilePayload,
): Promise<UserProfileDTO> {
  return apiFetch<UserProfileDTO>("/api/users/me", {
    method: "PUT",
    body: JSON.stringify(payload),
  });
}

export function searchUsers(query: string): Promise<UserSearchResultDTO[]> {
  const params = new URLSearchParams({ q: query });
  return apiFetch<UserSearchResultDTO[]>(`/api/users/search?${params.toString()}`);
}

export function getUserProfile(userId: string): Promise<UserProfileDTO> {
  return apiFetch<UserProfileDTO>(`/api/users/${encodeURIComponent(userId)}`);
}

export function getUserNotes(
  userId: string,
  viewerLocation?: Coordinates,
): Promise<NotePinDTO[]> {
  const params = new URLSearchParams();
  if (viewerLocation) {
    params.set("lat", String(viewerLocation.latitude));
    params.set("lng", String(viewerLocation.longitude));
  }
  const qs = params.toString();
  const suffix = qs ? `?${qs}` : "";
  return apiFetch<NotePinDTO[]>(
    `/api/users/${encodeURIComponent(userId)}/notes${suffix}`,
  );
}
