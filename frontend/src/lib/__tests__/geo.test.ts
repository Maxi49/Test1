import { describe, expect, it } from "vitest";
import {
  clampBoundingBox,
  createCircleGeoJSON,
  formatDistance,
  formatTimeOnPlatform,
  haversineMeters,
} from "@/lib/geo";

describe("geo utilities", () => {
  it("computes symmetric Haversine distances accurately", () => {
    const a = { latitude: -34.6037, longitude: -58.3816 };
    const b = { latitude: -34.605, longitude: -58.3816 };

    expect(haversineMeters(a, a)).toBe(0);
    const d1 = haversineMeters(a, b);
    const d2 = haversineMeters(b, a);
    expect(d1).toBeCloseTo(d2, 6);
    expect(d1).toBeGreaterThan(140);
    expect(d1).toBeLessThan(150);
  });

  it("builds a closed GeoJSON Polygon for the 150m proximity circle", () => {
    const circle = createCircleGeoJSON(
      { latitude: -34.6037, longitude: -58.3816 },
      150,
      32,
    );
    expect(circle.geometry.type).toBe("Polygon");
    const ring = circle.geometry.coordinates[0];
    expect(ring).toHaveLength(33);
    expect(ring[0][0]).toBeCloseTo(ring[ring.length - 1][0], 8);
    expect(ring[0][1]).toBeCloseTo(ring[ring.length - 1][1], 8);
  });

  it("formats distances and member tenure cleanly in Spanish", () => {
    expect(formatDistance(undefined)).toBe("Ubicación desconocida");
    expect(formatDistance(4)).toBe("Justo aquí");
    expect(formatDistance(42)).toBe("A 42 m de vos");
    expect(formatDistance(1540)).toBe("A 1,5 km de vos");
    expect(formatTimeOnPlatform(new Date().toISOString())).toBe("Hoy");
  });

  it("clamps zoomed-out MapLibre bounding boxes into valid WGS84 coordinates", () => {
    const worldZoomOut = clampBoundingBox({
      minLat: -95,
      maxLat: 95,
      minLng: -220,
      maxLng: 210,
    });
    expect(worldZoomOut).toEqual({
      minLat: -90,
      maxLat: 90,
      minLng: -180,
      maxLng: 180,
    });

    const partialClamp = clampBoundingBox({
      minLat: -34.7,
      maxLat: -34.5,
      minLng: -190,
      maxLng: -150,
    });
    expect(partialClamp).toEqual({
      minLat: -34.7,
      maxLat: -34.5,
      minLng: -180,
      maxLng: -150,
    });
  });
});
