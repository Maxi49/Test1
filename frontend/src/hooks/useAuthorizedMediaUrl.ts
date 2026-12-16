import { useEffect, useRef, useState } from "react";
import { getStoredToken } from "@/api/client";

export interface AuthorizedMediaState {
  objectUrl: string | null;
  loading: boolean;
  error: string | null;
}

/**
 * Fetches an authenticated media endpoint (`/api/notes/:id/images/:imageId` or
 * `/api/notes/:id/audio`) using the stored JWT Bearer token and returns a local
 * Blob Object URL. Revokes the Object URL automatically when `url` changes or
 * the component unmounts.
 *
 * `lat`/`lng` are read via refs so live GPS micro-updates never flash already-loaded
 * images or interrupt an actively playing voice note.
 */
export function useAuthorizedMediaUrl(
  url?: string | null,
  lat?: number,
  lng?: number,
): AuthorizedMediaState {
  const [objectUrl, setObjectUrl] = useState<string | null>(null);
  const [loading, setLoading] = useState<boolean>(Boolean(url));
  const [error, setError] = useState<string | null>(null);

  const coordsRef = useRef<{ lat?: number; lng?: number }>({ lat, lng });
  coordsRef.current = { lat, lng };

  useEffect(() => {
    if (!url) {
      setObjectUrl(null);
      setLoading(false);
      setError(null);
      return;
    }

    let cancelled = false;
    let createdUrl: string | null = null;
    const controller = new AbortController();

    async function fetchMedia() {
      setLoading(true);
      setError(null);

      try {
        const token = getStoredToken();
        if (!token) {
          throw new Error("Sesión no iniciada");
        }

        let targetUrl = url!;
        const { lat: currentLat, lng: currentLng } = coordsRef.current;
        if (
          currentLat !== undefined &&
          currentLng !== undefined &&
          !Number.isNaN(currentLat) &&
          !Number.isNaN(currentLng)
        ) {
          const sep = targetUrl.includes("?") ? "&" : "?";
          targetUrl = `${targetUrl}${sep}lat=${encodeURIComponent(String(currentLat))}&lng=${encodeURIComponent(String(currentLng))}`;
        }

        const res = await fetch(targetUrl, {
          headers: {
            Authorization: `Bearer ${token}`,
          },
          signal: controller.signal,
        });

        if (!res.ok) {
          throw new Error(`No se pudo cargar el archivo (${res.status})`);
        }

        const blob = await res.blob();
        if (cancelled) return;

        createdUrl = URL.createObjectURL(blob);
        setObjectUrl(createdUrl);
        setLoading(false);
      } catch (err) {
        if (cancelled || (err instanceof DOMException && err.name === "AbortError")) {
          return;
        }
        setObjectUrl(null);
        setError(err instanceof Error ? err.message : "Error cargando media");
        setLoading(false);
      }
    }

    void fetchMedia();

    return () => {
      cancelled = true;
      controller.abort();
      if (createdUrl) {
        URL.revokeObjectURL(createdUrl);
      }
    };
  }, [url]);

  return { objectUrl, loading, error };
}
