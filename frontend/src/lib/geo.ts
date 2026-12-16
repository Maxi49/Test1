import type { BoundingBox, Coordinates } from "@/types/api";

export const EARTH_RADIUS_METERS = 6371000;
export const PROXIMITY_RADIUS_METERS = 150;

/**
 * Clamps MapLibre viewport bounds into valid WGS84 ranges (`[-90, 90]`, `[-180, 180]`)
 * so zoomed-out or antimeridian-crossing pans never fail backend `ValidateBoundingBox`.
 */
export function clampBoundingBox(bounds: BoundingBox): BoundingBox {
  const clampLat = (v: number) => Math.max(-90, Math.min(90, v));
  const clampLng = (v: number) => Math.max(-180, Math.min(180, v));

  let minLat = clampLat(bounds.minLat);
  let maxLat = clampLat(bounds.maxLat);
  if (minLat > maxLat) {
    [minLat, maxLat] = [maxLat, minLat];
  }

  let minLng: number;
  let maxLng: number;
  if (bounds.maxLng - bounds.minLng >= 360) {
    minLng = -180;
    maxLng = 180;
  } else {
    minLng = clampLng(bounds.minLng);
    maxLng = clampLng(bounds.maxLng);
    if (minLng > maxLng) {
      [minLng, maxLng] = [maxLng, minLng];
    }
  }

  return { minLat, maxLat, minLng, maxLng };
}

export const DEFAULT_COORDINATES: Coordinates = {
  latitude: -34.603722,
  longitude: -58.381592,
};

export function haversineMeters(a: Coordinates, b: Coordinates): number {
  const toRad = (deg: number) => (deg * Math.PI) / 180;
  const dLat = toRad(b.latitude - a.latitude);
  const dLng = toRad(b.longitude - a.longitude);
  const lat1 = toRad(a.latitude);
  const lat2 = toRad(b.latitude);

  const sinDLat = Math.sin(dLat / 2);
  const sinDLng = Math.sin(dLng / 2);
  const h =
    sinDLat * sinDLat +
    Math.cos(lat1) * Math.cos(lat2) * sinDLng * sinDLng;
  return 2 * EARTH_RADIUS_METERS * Math.asin(Math.min(1, Math.sqrt(h)));
}

export function formatDistance(meters?: number): string {
  if (meters === undefined || Number.isNaN(meters)) {
    return "Ubicación desconocida";
  }
  if (meters < 10) {
    return "Justo aquí";
  }
  if (meters < 1000) {
    return `A ${Math.round(meters)} m de vos`;
  }
  const km = meters / 1000;
  if (km < 10) {
    return `A ${km.toFixed(1).replace(".", ",")} km de vos`;
  }
  return `A ${Math.round(km)} km de vos`;
}

export function formatDistanceShort(meters?: number): string {
  if (meters === undefined || Number.isNaN(meters)) return "—";
  if (meters < 1000) return `${Math.round(meters)} m`;
  return `${(meters / 1000).toFixed(1).replace(".", ",")} km`;
}

export function formatCoords(lat: number, lng: number): string {
  return `${lat.toFixed(4)}, ${lng.toFixed(4)}`;
}

export function formatRelativeTime(isoDate: string): string {
  const date = new Date(isoDate);
  if (Number.isNaN(date.getTime())) return "";
  const diffSec = Math.max(0, Math.floor((Date.now() - date.getTime()) / 1000));

  if (diffSec < 60) return "Hace un momento";
  const diffMin = Math.floor(diffSec / 60);
  if (diffMin < 60) return `Hace ${diffMin} min`;
  const diffHr = Math.floor(diffMin / 60);
  if (diffHr < 24) return `Hace ${diffHr} h`;
  const diffDays = Math.floor(diffHr / 24);
  if (diffDays < 30) return `Hace ${diffDays} ${diffDays === 1 ? "día" : "días"}`;
  const diffMonths = Math.floor(diffDays / 30);
  if (diffMonths < 12) {
    return `Hace ${diffMonths} ${diffMonths === 1 ? "mes" : "meses"}`;
  }
  const diffYears = Math.floor(diffMonths / 12);
  return `Hace ${diffYears} ${diffYears === 1 ? "año" : "años"}`;
}

export function formatTimeOnPlatform(isoDate: string): string {
  const date = new Date(isoDate);
  if (Number.isNaN(date.getTime())) return "Nuevo";
  const diffDays = Math.max(
    0,
    Math.floor((Date.now() - date.getTime()) / (1000 * 60 * 60 * 24)),
  );

  if (diffDays === 0) return "Hoy";
  if (diffDays < 30) return `${diffDays} ${diffDays === 1 ? "día" : "días"}`;
  const months = Math.floor(diffDays / 30);
  if (months < 12) return `${months} ${months === 1 ? "mes" : "meses"}`;
  const years = Math.floor(months / 12);
  return `${years} ${years === 1 ? "año" : "años"}`;
}

/**
 * Creates a GeoJSON Polygon approximating a circle of `radiusMeters` around `center`
 * so MapLibre GL can render the 150m proximity unlock ring smoothly on the map.
 */
export function createCircleGeoJSON(
  center: Coordinates,
  radiusMeters = PROXIMITY_RADIUS_METERS,
  points = 64,
): GeoJSON.Feature<GeoJSON.Polygon> {
  const coords: [number, number][] = [];
  const latRad = (center.latitude * Math.PI) / 180;
  const latDelta = (radiusMeters / EARTH_RADIUS_METERS) * (180 / Math.PI);
  const lngDelta = latDelta / Math.max(0.01, Math.cos(latRad));

  for (let i = 0; i <= points; i++) {
    const angle = (i / points) * Math.PI * 2;
    const lng = center.longitude + lngDelta * Math.cos(angle);
    const lat = center.latitude + latDelta * Math.sin(angle);
    coords.push([lng, lat]);
  }

  return {
    type: "Feature",
    properties: {},
    geometry: {
      type: "Polygon",
      coordinates: [coords],
    },
  };
}
