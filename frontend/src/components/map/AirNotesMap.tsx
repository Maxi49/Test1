import {
  forwardRef,
  useEffect,
  useImperativeHandle,
  useRef,
} from "react";
import maplibregl from "maplibre-gl";
import "maplibre-gl/dist/maplibre-gl.css";
import {
  clampBoundingBox,
  createCircleGeoJSON,
  PROXIMITY_RADIUS_METERS,
} from "@/lib/geo";
import { trace, traceImmediate } from "@/lib/tracer";
import { cn } from "@/lib/utils";
import type { BoundingBox, Coordinates, NotePinDTO } from "@/types/api";

const OPENFREEMAP_STYLE = "https://tiles.openfreemap.org/styles/positron";
const PROXIMITY_SOURCE_ID = "airnotes-proximity-ring";
const PROXIMITY_FILL_LAYER_ID = "airnotes-proximity-fill";
const PROXIMITY_LINE_LAYER_ID = "airnotes-proximity-line";

export interface AirNotesMapHandle {
  flyTo: (coords: Coordinates, zoom?: number) => void;
  getCenter: () => Coordinates | null;
  getBounds: () => BoundingBox | null;
  fitToPins: (pins: NotePinDTO[]) => void;
}

export interface AirNotesMapProps {
  mapId?: string;
  pins: NotePinDTO[];
  pinsLoading?: boolean;
  mapError?: string | null;
  userLocation?: Coordinates;
  showProximityRing?: boolean;
  initialCenter: Coordinates;
  initialZoom?: number;
  pickMode?: boolean;
  onPinClick: (pin: NotePinDTO) => void;
  onViewportChange?: (bounds: BoundingBox, center: Coordinates) => void;
  onMapClick?: (coords: Coordinates) => void;
  className?: string;
}

function buildPinElement(pin: NotePinDTO): HTMLButtonElement {
  const el = document.createElement("button");
  el.type = "button";
  el.setAttribute(
    "aria-label",
    pin.is_unlocked && pin.title
      ? `Nota: ${pin.title}`
      : `Nota bloqueada de ${pin.author.display_name}`,
  );

  // Distinct visual styling per note state
  let bg = "#F2647D";
  let fg = "#FFFFFF";
  let border = "#FFFFFF";
  let iconSvg =
    '<svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M20 10c0 6-8 12-8 12s-8-6-8-12a8 8 0 0 1 16 0Z"/><circle cx="12" cy="10" r="3"/></svg>';

  if (!pin.is_unlocked) {
    bg = "#D8D1F8";
    fg = "#35266B";
    iconSvg =
      '<svg viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><rect width="18" height="11" x="3" y="11" rx="2" ry="2"/><path d="M7 11V7a5 5 0 0 1 10 0v4"/></svg>';
  } else if (pin.is_owner) {
    bg = "#1C1B1F";
    fg = "#FFFFFF";
    border = "#F3ECE4";
    iconSvg =
      '<svg viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 20h9"/><path d="M16.376 3.622a1 1 0 0 1 3.002 3.002L7.368 18.635a2 2 0 0 1-.855.506l-2.872.838a.5.5 0 0 1-.62-.62l.838-2.872a2 2 0 0 1 .506-.854z"/></svg>';
  } else if (pin.visibility === "PUBLIC_GLOBAL") {
    bg = "#B9EAEB";
    fg = "#14474A";
    iconSvg =
      '<svg viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="10"/><path d="M12 2a14.5 14.5 0 0 0 0 20 14.5 14.5 0 0 0 0-20"/><path d="M2 12h20"/></svg>';
  } else if (pin.visibility === "FRIENDS_ONLY") {
    bg = "#F2647D";
    fg = "#FFFFFF";
    iconSvg =
      '<svg viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M16 21v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2"/><circle cx="9" cy="7" r="4"/><path d="M22 21v-2a4 4 0 0 0-3-3.87"/><path d="M16 3.13a4 4 0 0 1 0 7.75"/></svg>';
  }

  el.style.cssText = [
    "position:relative",
    "display:flex",
    "align-items:center",
    "justify-content:center",
    "width:38px",
    "height:38px",
    "border-radius:9999px",
    `background:${bg}`,
    `color:${fg}`,
    `border:2.5px solid ${border}`,
    "box-shadow:0 6px 18px rgba(28,27,31,0.22)",
    "cursor:pointer",
    "transition:transform 160ms ease, box-shadow 160ms ease",
    pin.is_sneaky ? "outline:2px dashed #7C66DC; outline-offset:3px;" : "",
  ].join(";");

  el.innerHTML = iconSvg;

  if (pin.is_sneaky) {
    const dot = document.createElement("span");
    dot.style.cssText =
      "position:absolute;top:-3px;right:-3px;width:11px;height:11px;border-radius:9999px;background:#7C66DC;border:2px solid #FFFFFF;";
    el.appendChild(dot);
  }

  el.addEventListener("mouseenter", () => {
    el.style.transform = "scale(1.12)";
  });
  el.addEventListener("mouseleave", () => {
    el.style.transform = "scale(1)";
  });

  return el;
}

function buildUserLocationElement(): HTMLDivElement {
  const wrapper = document.createElement("div");
  wrapper.style.cssText =
    "position:relative;width:24px;height:24px;display:flex;align-items:center;justify-content:center;pointer-events:none;";

  const pulse = document.createElement("span");
  pulse.className = "gps-pulse-ring";
  pulse.style.cssText =
    "position:absolute;inset:0;border-radius:9999px;background:rgba(242,100,125,0.45);";

  const core = document.createElement("span");
  core.style.cssText =
    "position:relative;width:14px;height:14px;border-radius:9999px;background:#F2647D;border:2.5px solid #FFFFFF;box-shadow:0 2px 8px rgba(242,100,125,0.5);";

  wrapper.appendChild(pulse);
  wrapper.appendChild(core);
  return wrapper;
}

function roundCoord(v: number): number {
  return Number.isFinite(v) ? Number(v.toFixed(5)) : v;
}

function roundZoom(v: number): number {
  return Number.isFinite(v) ? Number(v.toFixed(3)) : v;
}

function getZoomDirection(prevZoom: number, nextZoom: number): "in" | "out" | "same" {
  const delta = nextZoom - prevZoom;
  if (delta > 0.005) return "in";
  if (delta < -0.005) return "out";
  return "same";
}

function isMapGlContextLost(
  map: maplibregl.Map,
  fallbackLost: boolean,
): boolean {
  try {
    const gl = (
      map as unknown as {
        painter?: {
          context?: {
            gl?: WebGLRenderingContext | WebGL2RenderingContext;
          };
        };
      }
    ).painter?.context?.gl;
    if (gl && typeof gl.isContextLost === "function") {
      return gl.isContextLost();
    }

    // Fallback directly on the already-initialized MapLibre canvas
    const canvas = map.getCanvas();
    const fallbackGl =
      (canvas.getContext("webgl2") as WebGL2RenderingContext | null) ??
      (canvas.getContext("webgl") as WebGLRenderingContext | null);
    if (fallbackGl && typeof fallbackGl.isContextLost === "function") {
      return fallbackGl.isContextLost();
    }
  } catch {
    // Fall back to tracked DOM event flag
  }
  return fallbackLost;
}

export const AirNotesMap = forwardRef<AirNotesMapHandle, AirNotesMapProps>(
  function AirNotesMap(
    {
      mapId = "main",
      pins,
      pinsLoading = false,
      mapError = null,
      userLocation,
      showProximityRing = true,
      initialCenter,
      initialZoom = 15,
      pickMode = false,
      onPinClick,
      onViewportChange,
      onMapClick,
      className,
    },
    ref,
  ) {
    const containerRef = useRef<HTMLDivElement | null>(null);
    const mapRef = useRef<maplibregl.Map | null>(null);
    const mapLoadedRef = useRef(false);
    const pinMarkersRef = useRef<Map<string, maplibregl.Marker>>(new Map());
    const userMarkerRef = useRef<maplibregl.Marker | null>(null);

    // Keep latest callbacks & telemetry state in refs to avoid re-initializing the WebGL map
    const onPinClickRef = useRef(onPinClick);
    onPinClickRef.current = onPinClick;
    const onViewportChangeRef = useRef(onViewportChange);
    onViewportChangeRef.current = onViewportChange;
    const onMapClickRef = useRef(onMapClick);
    onMapClickRef.current = onMapClick;
    const pickModeRef = useRef(pickMode);
    pickModeRef.current = pickMode;
    const userLocationRef = useRef(userLocation);
    userLocationRef.current = userLocation;
    const showProximityRingRef = useRef(showProximityRing);
    showProximityRingRef.current = showProximityRing;
    const pinsCountRef = useRef(pins.length);
    pinsCountRef.current = pins.length;
    const pinsLoadingRef = useRef(pinsLoading);
    pinsLoadingRef.current = pinsLoading;
    const mapErrorRef = useRef(mapError);
    mapErrorRef.current = mapError;
    const lastMapErrorRef = useRef<string | null>(null);
    const webglContextLostRef = useRef(false);
    const prevZoomRef = useRef<number>(initialZoom);
    const lastCollapsedRef = useRef(false);

    const buildMapSnapshot = (
      map: maplibregl.Map,
      prevZoomOverride?: number,
    ): Record<string, unknown> => {
      try {
        const zoom = map.getZoom();
        const prevZoom = prevZoomOverride ?? prevZoomRef.current;
        const zoomDir = getZoomDirection(prevZoom, zoom);
        const center = map.getCenter();
        const b = map.getBounds();
        const rawBounds = {
          s: roundCoord(b.getSouth()),
          n: roundCoord(b.getNorth()),
          w: roundCoord(b.getWest()),
          e: roundCoord(b.getEast()),
        };
        const clampedBounds = clampBoundingBox({
          minLat: b.getSouth(),
          maxLat: b.getNorth(),
          minLng: b.getWest(),
          maxLng: b.getEast(),
        });
        const canvas = map.getCanvas();
        const canvasRect = canvas.getBoundingClientRect();
        const containerRect = containerRef.current?.getBoundingClientRect();
        const contextLost = isMapGlContextLost(map, webglContextLostRef.current);
        const collapsed =
          canvas.width === 0 ||
          canvas.height === 0 ||
          canvasRect.width === 0 ||
          canvasRect.height === 0 ||
          (containerRect !== undefined &&
            (containerRect.width === 0 || containerRect.height === 0));
        const hasNaN =
          !Number.isFinite(zoom) ||
          !Number.isFinite(center.lat) ||
          !Number.isFinite(center.lng) ||
          !Number.isFinite(b.getSouth()) ||
          !Number.isFinite(b.getNorth()) ||
          !Number.isFinite(b.getWest()) ||
          !Number.isFinite(b.getEast());

        let isStyleLoaded = false;
        try {
          isStyleLoaded = Boolean(map.isStyleLoaded());
        } catch {
          isStyleLoaded = false;
        }

        const snapshot: Record<string, unknown> = {
          mapId,
          zoom: roundZoom(zoom),
          prevZoom: roundZoom(prevZoom),
          zoomDir,
          center: [roundCoord(center.lng), roundCoord(center.lat)],
          rawBounds,
          clampedBounds: {
            minLat: roundCoord(clampedBounds.minLat),
            maxLat: roundCoord(clampedBounds.maxLat),
            minLng: roundCoord(clampedBounds.minLng),
            maxLng: roundCoord(clampedBounds.maxLng),
          },
          canvasWidth: canvas.width,
          canvasHeight: canvas.height,
          canvasClientRect: {
            w: Math.round(canvasRect.width),
            h: Math.round(canvasRect.height),
            top: Math.round(canvasRect.top),
            left: Math.round(canvasRect.left),
          },
          ...(containerRect
            ? {
                containerRect: {
                  w: Math.round(containerRect.width),
                  h: Math.round(containerRect.height),
                },
              }
            : {}),
          isStyleLoaded,
          contextLost,
          collapsed,
          ...(hasNaN ? { hasNaN: true } : {}),
          pinsCount: pinsCountRef.current,
          mapLoading: pinsLoadingRef.current,
          mapError: mapErrorRef.current ?? lastMapErrorRef.current,
        };

        if (collapsed && !lastCollapsedRef.current) {
          lastCollapsedRef.current = true;
          traceImmediate("map:canvas_collapsed", snapshot);
        } else if (!collapsed) {
          lastCollapsedRef.current = false;
        }

        if (contextLost && !webglContextLostRef.current) {
          webglContextLostRef.current = true;
          traceImmediate("map:webglcontextlost", {
            ...snapshot,
            detectedVia: "isContextLost",
          });
        }

        return snapshot;
      } catch (err) {
        return {
          mapId,
          snapshotError: err instanceof Error ? err.message : String(err),
        };
      }
    };

    const emitBounds = () => {
      const map = mapRef.current;
      if (!map || !onViewportChangeRef.current) return;
      const b = map.getBounds();
      const c = map.getCenter();
      onViewportChangeRef.current(
        clampBoundingBox({
          minLat: b.getSouth(),
          maxLat: b.getNorth(),
          minLng: b.getWest(),
          maxLng: b.getEast(),
        }),
        { latitude: c.lat, longitude: c.lng },
      );
    };

    const syncProximityRing = (coords?: Coordinates) => {
      const map = mapRef.current;
      if (!map || !mapLoadedRef.current) return;

      const source = map.getSource(PROXIMITY_SOURCE_ID) as
        | maplibregl.GeoJSONSource
        | undefined;

      if (!coords || !showProximityRingRef.current) {
        if (source) {
          source.setData({ type: "FeatureCollection", features: [] });
        }
        return;
      }

      const circle = createCircleGeoJSON(coords, PROXIMITY_RADIUS_METERS);
      if (source) {
        source.setData(circle);
      } else {
        map.addSource(PROXIMITY_SOURCE_ID, {
          type: "geojson",
          data: circle,
        });
        map.addLayer({
          id: PROXIMITY_FILL_LAYER_ID,
          type: "fill",
          source: PROXIMITY_SOURCE_ID,
          paint: {
            "fill-color": "#F2647D",
            "fill-opacity": 0.1,
          },
        });
        map.addLayer({
          id: PROXIMITY_LINE_LAYER_ID,
          type: "line",
          source: PROXIMITY_SOURCE_ID,
          paint: {
            "line-color": "#F2647D",
            "line-width": 1.75,
            "line-dasharray": [3, 3],
            "line-opacity": 0.65,
          },
        });
      }
    };

    useImperativeHandle(ref, () => ({
      flyTo: (coords, zoom) => {
        const map = mapRef.current;
        if (!map) return;
        const targetZoom = zoom ?? Math.max(map.getZoom(), 15.5);
        trace("map:flyto", {
          mapId,
          center: [roundCoord(coords.longitude), roundCoord(coords.latitude)],
          zoom: roundZoom(targetZoom),
          prevZoom: roundZoom(map.getZoom()),
        });
        map.flyTo({
          center: [coords.longitude, coords.latitude],
          zoom: targetZoom,
          duration: 650,
        });
      },
      getCenter: () => {
        const c = mapRef.current?.getCenter();
        return c ? { latitude: c.lat, longitude: c.lng } : null;
      },
      getBounds: () => {
        const b = mapRef.current?.getBounds();
        if (!b) return null;
        return clampBoundingBox({
          minLat: b.getSouth(),
          maxLat: b.getNorth(),
          minLng: b.getWest(),
          maxLng: b.getEast(),
        });
      },
      fitToPins: (targetPins) => {
        const map = mapRef.current;
        if (!map || targetPins.length === 0) return;
        trace("map:fittopins", { mapId, count: targetPins.length });
        if (targetPins.length === 1) {
          map.flyTo({
            center: [targetPins[0].longitude, targetPins[0].latitude],
            zoom: 14.5,
            duration: 500,
          });
          return;
        }
        const bounds = new maplibregl.LngLatBounds();
        for (const p of targetPins) {
          bounds.extend([p.longitude, p.latitude]);
        }
        map.fitBounds(bounds, { padding: 48, maxZoom: 15, duration: 500 });
      },
    }));

    // Initialize MapLibre instance once
    useEffect(() => {
      if (!containerRef.current) return;

      const initRect = containerRef.current.getBoundingClientRect();
      trace("map:init", {
        mapId,
        center: [
          roundCoord(initialCenter.longitude),
          roundCoord(initialCenter.latitude),
        ],
        zoom: roundZoom(initialZoom),
        containerRect: {
          w: Math.round(initRect.width),
          h: Math.round(initRect.height),
        },
        style: OPENFREEMAP_STYLE,
      });

      let map: maplibregl.Map;
      try {
        map = new maplibregl.Map({
          container: containerRef.current,
          style: OPENFREEMAP_STYLE,
          center: [initialCenter.longitude, initialCenter.latitude],
          zoom: initialZoom,
          attributionControl: { compact: true },
        });
      } catch (err) {
        traceImmediate("map:error", {
          mapId,
          phase: "init",
          message: err instanceof Error ? err.message : String(err),
          stack: err instanceof Error ? err.stack : undefined,
        });
        throw err;
      }

      mapRef.current = map;
      prevZoomRef.current = initialZoom;
      webglContextLostRef.current = false;

      let debounceTimer: number | null = null;
      const scheduleViewportEmit = () => {
        if (debounceTimer !== null) window.clearTimeout(debounceTimer);
        debounceTimer = window.setTimeout(() => {
          emitBounds();
        }, 220);
      };

      // Critical WebGL context loss/restore listeners directly on MapLibre canvas
      const canvas = map.getCanvas();
      const handleWebGlContextLost = (ev: Event) => {
        webglContextLostRef.current = true;
        traceImmediate("map:webglcontextlost", {
          ...buildMapSnapshot(map),
          statusMessage: (ev as WebGLContextEvent).statusMessage || undefined,
        });
      };
      const handleWebGlContextRestored = () => {
        webglContextLostRef.current = false;
        traceImmediate("map:webglcontextrestored", buildMapSnapshot(map));
      };
      canvas.addEventListener("webglcontextlost", handleWebGlContextLost);
      canvas.addEventListener("webglcontextrestored", handleWebGlContextRestored);

      map.on("load", () => {
        mapLoadedRef.current = true;
        lastMapErrorRef.current = null;
        trace("map:load", buildMapSnapshot(map));
        syncProximityRing(userLocationRef.current);
        emitBounds();
      });

      map.on("styledata", (ev) => {
        trace("map:styledata", {
          mapId,
          dataType: ev.dataType,
          zoom: roundZoom(map.getZoom()),
          isStyleLoaded: Boolean(map.isStyleLoaded()),
        });
      });

      let zoomStartValue = initialZoom;
      let moveStartZoom = initialZoom;
      let lastZoomTickMs = 0;
      let lastZoomTickVal = initialZoom;

      map.on("zoomstart", () => {
        zoomStartValue = map.getZoom();
        lastZoomTickVal = zoomStartValue;
        trace("map:zoomstart", {
          mapId,
          zoom: roundZoom(zoomStartValue),
          center: [
            roundCoord(map.getCenter().lng),
            roundCoord(map.getCenter().lat),
          ],
        });
      });

      map.on("zoom", () => {
        const now = Date.now();
        if (now - lastZoomTickMs < 200) return;
        lastZoomTickMs = now;
        const z = map.getZoom();
        const dir = getZoomDirection(lastZoomTickVal, z);
        const prev = lastZoomTickVal;
        lastZoomTickVal = z;
        const c = map.getCenter();
        trace("map:zoom", {
          mapId,
          zoom: roundZoom(z),
          prevZoom: roundZoom(prev),
          zoomDir: dir,
          center: [roundCoord(c.lng), roundCoord(c.lat)],
        });
      });

      map.on("zoomend", () => {
        const snapshot = buildMapSnapshot(map, zoomStartValue);
        prevZoomRef.current = map.getZoom();
        trace("map:zoomend", snapshot);
      });

      map.on("movestart", () => {
        moveStartZoom = map.getZoom();
        const c = map.getCenter();
        trace("map:movestart", {
          mapId,
          zoom: roundZoom(moveStartZoom),
          center: [roundCoord(c.lng), roundCoord(c.lat)],
        });
      });

      map.on("moveend", () => {
        const snapshot = buildMapSnapshot(map, moveStartZoom);
        prevZoomRef.current = map.getZoom();
        trace("map:moveend", snapshot);
        scheduleViewportEmit();
      });

      map.on("dragstart", () => {
        const c = map.getCenter();
        trace("map:dragstart", {
          mapId,
          zoom: roundZoom(map.getZoom()),
          center: [roundCoord(c.lng), roundCoord(c.lat)],
        });
      });

      map.on("dragend", () => {
        const c = map.getCenter();
        trace("map:dragend", {
          mapId,
          zoom: roundZoom(map.getZoom()),
          center: [roundCoord(c.lng), roundCoord(c.lat)],
        });
      });

      map.on("idle", () => {
        trace("map:idle", buildMapSnapshot(map));
      });

      map.on("resize", () => {
        trace("map:resize", buildMapSnapshot(map));
      });

      map.on("error", (ev) => {
        const rawErr = ev.error as unknown;
        const errObj =
          rawErr && typeof rawErr === "object"
            ? (rawErr as {
                name?: string;
                message?: string;
                stack?: string;
                status?: number;
                url?: string;
              })
            : undefined;
        const evAny = ev as unknown as {
          sourceId?: string;
          sourceDataType?: string;
          tile?: {
            state?: string;
            tileID?: { canonical?: unknown; wrap?: number };
          };
        };
        const message =
          errObj?.message ??
          (typeof rawErr === "string" && rawErr.trim()
            ? rawErr
            : "Unknown MapLibre error");
        lastMapErrorRef.current = message;
        if (import.meta.env.DEV) {
          console.error(`[AirNotesMap:${mapId}] error:`, rawErr ?? ev);
        }
        traceImmediate("map:error", {
          ...buildMapSnapshot(map),
          message,
          name: errObj?.name,
          stack: errObj?.stack,
          status: errObj?.status,
          url: errObj?.url,
          sourceId: evAny.sourceId,
          sourceDataType: evAny.sourceDataType,
          tile: evAny.tile?.tileID
            ? {
                canonical: evAny.tile.tileID.canonical,
                wrap: evAny.tile.tileID.wrap,
                state: evAny.tile.state,
              }
            : undefined,
        });
      });

      map.on("remove", () => {
        trace("map:remove", { mapId });
      });

      map.on("click", (ev) => {
        trace("map:click", {
          mapId,
          lngLat: [roundCoord(ev.lngLat.lng), roundCoord(ev.lngLat.lat)],
          point: [Math.round(ev.point.x), Math.round(ev.point.y)],
          pickMode: pickModeRef.current,
        });
        if (pickModeRef.current && onMapClickRef.current) {
          onMapClickRef.current({
            latitude: ev.lngLat.lat,
            longitude: ev.lngLat.lng,
          });
        }
      });

      return () => {
        if (debounceTimer !== null) window.clearTimeout(debounceTimer);
        canvas.removeEventListener("webglcontextlost", handleWebGlContextLost);
        canvas.removeEventListener(
          "webglcontextrestored",
          handleWebGlContextRestored,
        );
        mapLoadedRef.current = false;
        pinMarkersRef.current.forEach((m) => m.remove());
        pinMarkersRef.current.clear();
        userMarkerRef.current?.remove();
        userMarkerRef.current = null;
        map.remove();
        mapRef.current = null;
      };
      // eslint-disable-next-line react-hooks/exhaustive-deps
    }, []);

    // Update cursor when pickMode toggles
    useEffect(() => {
      const canvas = mapRef.current?.getCanvas();
      if (!canvas) return;
      canvas.style.cursor = pickMode ? "crosshair" : "";
    }, [pickMode]);

    // Update user location marker & 150m proximity circle
    useEffect(() => {
      const map = mapRef.current;
      if (!map) return;

      if (!userLocation) {
        userMarkerRef.current?.remove();
        userMarkerRef.current = null;
        syncProximityRing(undefined);
        return;
      }

      if (!userMarkerRef.current) {
        userMarkerRef.current = new maplibregl.Marker({
          element: buildUserLocationElement(),
          anchor: "center",
        })
          .setLngLat([userLocation.longitude, userLocation.latitude])
          .addTo(map);
      } else {
        userMarkerRef.current.setLngLat([
          userLocation.longitude,
          userLocation.latitude,
        ]);
      }

      syncProximityRing(userLocation);
    }, [userLocation, showProximityRing]);

    // Sync note markers cleanly on pin updates
    useEffect(() => {
      const map = mapRef.current;
      if (!map) return;

      // Recreate markers when pin list/state changes so unlock/sneaky/owner visuals stay 100% fresh
      pinMarkersRef.current.forEach((marker) => marker.remove());
      pinMarkersRef.current.clear();

      for (const pin of pins) {
        const el = buildPinElement(pin);
        el.addEventListener("click", (e) => {
          e.stopPropagation();
          trace("map:pin_click", {
            mapId,
            pinId: pin.id,
            isUnlocked: pin.is_unlocked,
            visibility: pin.visibility,
            pickMode: pickModeRef.current,
          });
          // While picking simulated GPS on the map, tapping a pin snaps GPS directly to that pin
          if (pickModeRef.current && onMapClickRef.current) {
            onMapClickRef.current({
              latitude: pin.latitude,
              longitude: pin.longitude,
            });
            return;
          }
          onPinClickRef.current(pin);
        });

        const marker = new maplibregl.Marker({
          element: el,
          anchor: "center",
        })
          .setLngLat([pin.longitude, pin.latitude])
          .addTo(map);

        pinMarkersRef.current.set(pin.id, marker);
      }
    }, [pins]);

    return (
      <div
        ref={containerRef}
        className={cn("h-full w-full bg-[#F3ECE4]", className)}
      />
    );
  },
);
