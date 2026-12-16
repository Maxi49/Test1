export type NoteVisibility =
  | "PUBLIC_GLOBAL"
  | "PUBLIC_ONSITE"
  | "FRIENDS_ONLY"
  | "PRIVATE_TOTAL";

export type ImageOrigin = "in_app" | "gallery";

export type FriendshipStatus = "pending" | "accepted";

export type ProfileFriendshipStatus =
  | "none"
  | "pending_sent"
  | "pending_received"
  | "accepted";

export interface Coordinates {
  latitude: number;
  longitude: number;
}

export interface BoundingBox {
  minLat: number;
  maxLat: number;
  minLng: number;
  maxLng: number;
}

export interface AuthUserDTO {
  id: string;
  username: string;
  email: string;
  display_name: string;
  bio: string;
  created_at: string;
}

export interface AuthResponse {
  token: string;
  user: AuthUserDTO;
}

export interface AuthorSummaryDTO {
  id: string;
  username: string;
  display_name: string;
}

export interface UserProfileDTO {
  id: string;
  username: string;
  display_name: string;
  bio: string;
  notes_count: number;
  friends_count: number;
  created_at: string;
  is_self: boolean;
  friendship_status: ProfileFriendshipStatus;
}

export interface UserSearchResultDTO {
  id: string;
  username: string;
  display_name: string;
  bio: string;
  friendship_status: ProfileFriendshipStatus;
}

export interface FriendDTO {
  id: string;
  username: string;
  display_name: string;
  bio: string;
  created_at: string;
}

export interface FriendRequestDTO {
  id: string;
  requester_id: string;
  addressee_id: string;
  status: FriendshipStatus;
  user: AuthorSummaryDTO;
  created_at: string;
}

export interface PendingRequestsDTO {
  incoming: FriendRequestDTO[];
  outgoing: FriendRequestDTO[];
}

export interface NoteImageDTO {
  id: string;
  origin: ImageOrigin;
  is_primary: boolean;
  sort_order: number;
  mime_type: string;
  size_bytes: number;
  url: string;
}

export interface NoteAudioDTO {
  mime_type: string;
  size_bytes: number;
  url: string;
}

export interface NotePinDTO {
  id: string;
  latitude: number;
  longitude: number;
  visibility: NoteVisibility;
  is_sneaky: boolean;
  is_unlocked: boolean;
  is_owner: boolean;
  distance_meters?: number;
  author: AuthorSummaryDTO;
  created_at: string;
  title?: string;
  description?: string;
  images?: NoteImageDTO[];
  audio?: NoteAudioDTO;
  updated_at?: string;
}

export interface NoteDetailDTO {
  id: string;
  title: string;
  description: string;
  latitude: number;
  longitude: number;
  visibility: NoteVisibility;
  is_sneaky: boolean;
  is_unlocked: boolean;
  is_owner: boolean;
  distance_meters?: number;
  author: AuthorSummaryDTO;
  images: NoteImageDTO[];
  audio?: NoteAudioDTO;
  created_at: string;
  updated_at: string;
}

export interface ErrorResponse {
  error: string;
  code: string;
  details?: Record<string, string>;
}
