import { apiFetch } from "@/api/client";
import type {
  BoundingBox,
  Coordinates,
  NoteDetailDTO,
  NotePinDTO,
  NoteVisibility,
} from "@/types/api";

export interface CreateNotePayload {
  title: string;
  description: string;
  latitude: number;
  longitude: number;
  visibility: NoteVisibility;
  isSneaky: boolean;
  inAppImage?: File | null;
  galleryImages?: File[];
  primaryImageIndex?: number | null;
  audio?: File | null;
}

export interface UpdateNotePayload {
  title: string;
  description: string;
  visibility: NoteVisibility;
  isSneaky: boolean;
  removeImageIds?: string[];
  inAppImage?: File | null;
  galleryImages?: File[];
  primaryImageId?: string | null;
  primaryNewImageIndex?: number | null;
  audio?: File | null;
  removeAudio?: boolean;
}

export function listMapNotes(
  viewport: BoundingBox,
  userLocation: Coordinates,
  signal?: AbortSignal,
): Promise<NotePinDTO[]> {
  const params = new URLSearchParams({
    min_lat: String(viewport.minLat),
    max_lat: String(viewport.maxLat),
    min_lng: String(viewport.minLng),
    max_lng: String(viewport.maxLng),
    user_lat: String(userLocation.latitude),
    user_lng: String(userLocation.longitude),
  });
  return apiFetch<NotePinDTO[]>(`/api/notes/map?${params.toString()}`, {
    signal,
  });
}

export function getNoteDetail(
  noteId: string,
  viewerLocation?: Coordinates,
): Promise<NoteDetailDTO> {
  const params = new URLSearchParams();
  if (viewerLocation) {
    params.set("lat", String(viewerLocation.latitude));
    params.set("lng", String(viewerLocation.longitude));
  }
  const qs = params.toString();
  return apiFetch<NoteDetailDTO>(
    `/api/notes/${encodeURIComponent(noteId)}${qs ? `?${qs}` : ""}`,
  );
}

export function createNote(payload: CreateNotePayload): Promise<NoteDetailDTO> {
  const form = new FormData();
  form.append("title", payload.title.trim());
  form.append("description", payload.description.trim());
  form.append("latitude", String(payload.latitude));
  form.append("longitude", String(payload.longitude));
  form.append("visibility", payload.visibility);
  form.append("is_sneaky", payload.isSneaky ? "true" : "false");

  if (payload.inAppImage) {
    form.append("in_app_image", payload.inAppImage, payload.inAppImage.name || "capture.jpg");
  }
  if (payload.galleryImages && payload.galleryImages.length > 0) {
    for (const file of payload.galleryImages) {
      form.append("gallery_images", file, file.name || "gallery.jpg");
    }
  }
  if (
    payload.primaryImageIndex !== undefined &&
    payload.primaryImageIndex !== null
  ) {
    form.append("primary_image_index", String(payload.primaryImageIndex));
  }
  if (payload.audio) {
    form.append("audio", payload.audio, payload.audio.name || "voice-note.webm");
  }

  return apiFetch<NoteDetailDTO>("/api/notes", {
    method: "POST",
    body: form,
  });
}

/**
 * Updates mutable note fields & media.
 * Strictly NEVER appends `latitude` or `longitude` (backend rejects with 400 IMMUTABLE_COORDINATES).
 */
export function updateNote(
  noteId: string,
  payload: UpdateNotePayload,
): Promise<NoteDetailDTO> {
  const form = new FormData();
  form.append("title", payload.title.trim());
  form.append("description", payload.description.trim());
  form.append("visibility", payload.visibility);
  form.append("is_sneaky", payload.isSneaky ? "true" : "false");

  if (payload.removeImageIds && payload.removeImageIds.length > 0) {
    for (const id of payload.removeImageIds) {
      form.append("remove_image_ids", id);
    }
  }
  if (payload.inAppImage) {
    form.append("in_app_image", payload.inAppImage, payload.inAppImage.name || "capture.jpg");
  }
  if (payload.galleryImages && payload.galleryImages.length > 0) {
    for (const file of payload.galleryImages) {
      form.append("gallery_images", file, file.name || "gallery.jpg");
    }
  }
  if (payload.primaryImageId) {
    form.append("primary_image_id", payload.primaryImageId);
  } else if (
    payload.primaryNewImageIndex !== undefined &&
    payload.primaryNewImageIndex !== null
  ) {
    form.append("primary_new_image_index", String(payload.primaryNewImageIndex));
  }

  if (payload.removeAudio) {
    form.append("remove_audio", "true");
  } else if (payload.audio) {
    form.append("audio", payload.audio, payload.audio.name || "voice-note.webm");
  }

  return apiFetch<NoteDetailDTO>(`/api/notes/${encodeURIComponent(noteId)}`, {
    method: "PUT",
    body: form,
  });
}

export function setPrimaryImage(
  noteId: string,
  imageId: string,
): Promise<NoteDetailDTO> {
  return apiFetch<NoteDetailDTO>(
    `/api/notes/${encodeURIComponent(noteId)}/primary-image`,
    {
      method: "PATCH",
      body: JSON.stringify({ image_id: imageId }),
    },
  );
}

export function deleteNote(noteId: string): Promise<void> {
  return apiFetch<void>(`/api/notes/${encodeURIComponent(noteId)}`, {
    method: "DELETE",
  });
}
