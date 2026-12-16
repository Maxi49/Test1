import { useCallback, useEffect, useRef, useState } from "react";
import { motion } from "motion/react";
import { Loader2, LocateFixed, MapPin, Plus, X } from "lucide-react";
import { toast } from "sonner";
import * as notesApi from "@/api/notes";
import { getFriendlyErrorMessage } from "@/api/client";
import { useLocation } from "@/context/LocationContext";
import {
  AirNotesMap,
  type AirNotesMapHandle,
} from "@/components/map/AirNotesMap";
import { GpsControlPopover } from "@/components/map/GpsControlPopover";
import { trace } from "@/lib/tracer";
import type { BoundingBox, Coordinates, NotePinDTO } from "@/types/api";

export interface MapViewProps {
  refreshVersion: number;
  focusTarget: { coords: Coordinates; nonce: number } | null;
  onOpenPin: (pin: NotePinDTO) => void;
  onCreateNote: () => void;
}

export function MapView({
  refreshVersion,
  focusTarget,
  onOpenPin,
  onCreateNote,
}: MapViewProps) {
  const {
    mode,
    location,
    realLocation,
    pickOnMapMode,
    setPickOnMapMode,
    setSimulatedLocation,
  } = useLocation();

  const mapRef = useRef<AirNotesMapHandle | null>(null);
  const hasCenteredOnRealGps = useRef(false);

  const [viewport, setViewport] = useState<BoundingBox | null>(null);
  const [pins, setPins] = useState<NotePinDTO[]>([]);
  const [loadingPins, setLoadingPins] = useState(false);
  const [mapError, setMapError] = useState<string | null>(null);

  // Fly smoothly to user's initial real GPS once geolocation actually resolves
  useEffect(() => {
    if (
      realLocation &&
      mode === "real" &&
      !hasCenteredOnRealGps.current &&
      mapRef.current
    ) {
      mapRef.current.flyTo(realLocation, 15.5);
      hasCenteredOnRealGps.current = true;
    }
  }, [realLocation, mode]);

  // Fly to externally requested coordinates ("Centrar en el mapa")
  useEffect(() => {
    if (focusTarget && mapRef.current) {
      mapRef.current.flyTo(focusTarget.coords, 16);
    }
  }, [focusTarget]);

  // Fetch map notes whenever viewport, user GPS, or refreshVersion changes
  useEffect(() => {
    if (!viewport) return;
    const controller = new AbortController();
    setLoadingPins(true);

    notesApi
      .listMapNotes(viewport, location, controller.signal)
      .then((data) => {
        setPins(data);
        setMapError(null);
        trace("map:pins_loaded", {
          pinsCount: data.length,
          viewport,
        });
      })
      .catch((err) => {
        if (err instanceof DOMException && err.name === "AbortError") return;
        const msg = getFriendlyErrorMessage(err);
        setMapError(msg);
        trace("map:pins_error", { message: msg, viewport });
        toast.error(msg);
      })
      .finally(() => {
        if (!controller.signal.aborted) {
          setLoadingPins(false);
        }
      });

    return () => controller.abort();
  }, [viewport, location, refreshVersion]);

  const handleViewportChange = useCallback((bounds: BoundingBox) => {
    setViewport(bounds);
  }, []);

  const handleMoveGpsToMapCenter = useCallback(() => {
    const center = mapRef.current?.getCenter();
    if (!center) return;
    trace("gps:action", { action: "move_to_map_center", center });
    setSimulatedLocation(center, true);
    toast.success("GPS simulado movido al centro del mapa");
  }, [setSimulatedLocation]);

  const handleRecenterToGps = useCallback(() => {
    trace("gps:action", { action: "recenter_to_gps", location });
    mapRef.current?.flyTo(location, 16);
  }, [location]);

  const handleMapClick = useCallback(
    (coords: Coordinates) => {
      if (!pickOnMapMode) return;
      trace("gps:action", { action: "pick_on_map", coords });
      setSimulatedLocation(coords, true);
      toast.success("GPS simulado fijado en el punto elegido");
    },
    [pickOnMapMode, setSimulatedLocation],
  );

  return (
    <div className="relative h-full w-full overflow-hidden">
      <AirNotesMap
        ref={mapRef}
        mapId="main"
        pins={pins}
        pinsLoading={loadingPins}
        mapError={mapError}
        userLocation={location}
        showProximityRing
        initialCenter={location}
        initialZoom={15}
        pickMode={pickOnMapMode}
        onPinClick={onOpenPin}
        onViewportChange={handleViewportChange}
        onMapClick={handleMapClick}
      />

      {/* Top Floating Controls */}
      <div className="pt-safe pointer-events-none absolute inset-x-0 top-0 z-20 flex items-start justify-between gap-2 px-4 py-3">
        <div className="pointer-events-auto">
          <GpsControlPopover
            onMoveGpsToMapCenter={handleMoveGpsToMapCenter}
            onRecenterToGps={handleRecenterToGps}
          />
        </div>

        <div className="pointer-events-auto flex items-center gap-2">
          <div className="flex items-center gap-1.5 rounded-full border border-[#E8E1D9]/90 bg-white/95 px-3 py-2 text-xs font-semibold text-[#1C1B1F] shadow-md backdrop-blur-md">
            {loadingPins ? (
              <Loader2 className="size-3.5 animate-spin text-[#F2647D]" />
            ) : (
              <MapPin className="size-3.5 text-[#F2647D]" />
            )}
            <span>
              {pins.length} {pins.length === 1 ? "nota" : "notas"}
            </span>
          </div>

          <button
            type="button"
            onClick={handleRecenterToGps}
            aria-label="Centrar en mi ubicación"
            title="Centrar en mi ubicación"
            className="flex size-9 items-center justify-center rounded-full border border-[#E8E1D9]/90 bg-white/95 text-[#1C1B1F] shadow-md backdrop-blur-md hover:bg-white cursor-pointer"
          >
            <LocateFixed className="size-4" />
          </button>
        </div>
      </div>

      {/* Pick-on-Map Instruction Banner */}
      {pickOnMapMode && (
        <div className="pointer-events-none absolute inset-x-4 top-20 z-20 flex justify-center">
          <div className="pointer-events-auto flex items-center gap-2.5 rounded-full bg-[#1C1B1F] py-2 pr-2.5 pl-4 text-xs font-semibold text-white shadow-xl">
            <span>Tocá cualquier lugar del mapa para mover el GPS</span>
            <button
              type="button"
              onClick={() => setPickOnMapMode(false)}
              className="flex size-6 items-center justify-center rounded-full bg-white/15 hover:bg-white/25 cursor-pointer"
              aria-label="Cancelar"
            >
              <X className="size-3.5" />
            </button>
          </div>
        </div>
      )}

      {/* Compact Map Legend Pill (bottom-left above dock) */}
      <div className="pointer-events-none absolute bottom-24 left-4 z-10 hidden sm:flex items-center gap-3 rounded-full border border-[#E8E1D9]/80 bg-white/90 px-3.5 py-1.5 text-[11px] font-medium text-[#524E58] shadow-sm backdrop-blur-md">
        <span className="inline-flex items-center gap-1.5">
          <span className="size-2.5 rounded-full bg-[#1C1B1F]" /> Tuya
        </span>
        <span className="inline-flex items-center gap-1.5">
          <span className="size-2.5 rounded-full bg-[#B9EAEB] ring-1 ring-[#14474A]/30" /> Global
        </span>
        <span className="inline-flex items-center gap-1.5">
          <span className="size-2.5 rounded-full bg-[#F2647D]" /> Abierta
        </span>
        <span className="inline-flex items-center gap-1.5">
          <span className="size-2.5 rounded-full bg-[#D8D1F8] ring-1 ring-[#35266B]/30" /> Bloqueada
        </span>
      </div>

      {/* Floating Coral-Rose Create Note FAB */}
      <motion.button
        type="button"
        whileHover={{ scale: 1.05 }}
        whileTap={{ scale: 0.94 }}
        onClick={onCreateNote}
        aria-label="Crear nueva nota"
        className="absolute right-4 bottom-24 z-20 flex h-14 items-center gap-2 rounded-full bg-[#F2647D] px-5 text-sm font-bold text-white shadow-[0_12px_30px_rgba(242,100,125,0.42)] hover:bg-[#E04F69] cursor-pointer"
      >
        <Plus className="size-5 stroke-[2.5]" />
        <span>Nueva nota</span>
      </motion.button>
    </div>
  );
}
