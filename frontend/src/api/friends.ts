import { apiFetch } from "@/api/client";
import type {
  FriendDTO,
  FriendRequestDTO,
  PendingRequestsDTO,
} from "@/types/api";

export function listFriends(): Promise<FriendDTO[]> {
  return apiFetch<FriendDTO[]>("/api/friends");
}

export function listPendingRequests(): Promise<PendingRequestsDTO> {
  return apiFetch<PendingRequestsDTO>("/api/friends/requests");
}

export function sendFriendRequest(
  addresseeId: string,
): Promise<FriendRequestDTO> {
  return apiFetch<FriendRequestDTO>("/api/friends/requests", {
    method: "POST",
    body: JSON.stringify({ addressee_id: addresseeId }),
  });
}

export function acceptFriendRequest(
  requestId: string,
): Promise<FriendRequestDTO> {
  return apiFetch<FriendRequestDTO>(
    `/api/friends/requests/${encodeURIComponent(requestId)}/accept`,
    { method: "POST" },
  );
}

export function rejectFriendRequest(requestId: string): Promise<void> {
  return apiFetch<void>(
    `/api/friends/requests/${encodeURIComponent(requestId)}/reject`,
    { method: "POST" },
  );
}

export function removeFriend(userId: string): Promise<void> {
  return apiFetch<void>(`/api/friends/${encodeURIComponent(userId)}`, {
    method: "DELETE",
  });
}
