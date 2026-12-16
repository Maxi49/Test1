import { useEffect, useRef, useState } from "react";
import { AnimatePresence, motion } from "motion/react";
import {
  ChevronDown,
  Crosshair,
  LocateFixed,
  MapPin,
  Radio,
  SlidersHorizontal,
} from "lucide-react";
import { useLocation } from "@/context/LocationContext";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { formatCoords, PROXIMITY_RADIUS_METERS } from "@/lib/geo";
import { trace } from "@/lib/tracer";
import { cn } from "@/lib/utils";

export interface GpsControlPopoverProps {
  onMoveGpsToMapCenter: () => void;
  onRecenterToGps: () => void;
}

export function GpsControlPopover({
  onMoveGpsToMapCenter,
  onRecenterToGps,
}: GpsControlPopoverProps) {
  const {
    mode,
    setMode,
    location,
    gpsStatus,
    gpsError,
    pickOnMapMode,
    setPickOnMapMode,
    setSimulatedLocation,
    requestRealGps,
  } = useLocation();

  const [open, setOpen] = useState(false);
  const [latInput, setLatInput] = useState(location.latitude.toFixed(6));
  const [lngInput, setLngInput] = useState(location.longitude.toFixed(6));
  const [coordError, setCoordError] = useState<string | null>(null);
  const prevOpenRef = useRef(false);

  useEffect(() => {
    if (prevOpenRef.current === open) return;
    prevOpenRef.current = open;
    trace("sheet:gps_popover", { open, mode });
  }, [open, mode]);

  useEffect(() => {
    setLatInput(location.latitude.toFixed(6));
    setLngInput(location.longitude.toFixed(6));
    setCoordError(null);
  }, [location.latitude, location.longitude]);

  const handleApplyManual = (e: React.FormEvent) => {
    e.preventDefault();
    const lat = Number.parseFloat(latInput);
    const lng = Number.parseFloat(lngInput);
    if (
      Number.isNaN(lat) ||
      Number.isNaN(lng) ||
      lat < -90 ||
      lat > 90 ||
      lng < -180 ||
      lng > 180
    ) {
      setCoordError("Ingresá latitud (-90 a 90) y longitud (-180 a 180) válidas.");
      return;
    }
    setCoordError(null);
    setSimulatedLocation({ latitude: lat, longitude: lng }, true);
    setOpen(false);
  };

  return (
    <div className="relative z-20">
      {/* Compact Floating Trigger Pill */}
      <button
        type="button"
        onClick={() => setOpen((v) => !v)}
        className={cn(
          "flex items-center gap-2 rounded-full border border-[#E8E1D9]/90 bg-white/95 py-2 pr-3 pl-3 text-xs font-semibold text-[#1C1B1F] shadow-md backdrop-blur-md transition-all hover:bg-white cursor-pointer",
          pickOnMapMode && "border-[#F2647D] ring-2 ring-[#F2647D]/30",
        )}
      >
        <span
          className={cn(
            "size-2.5 rounded-full",
            mode === "simulated"
              ? "bg-[#F2647D]"
              : gpsStatus === "ready"
                ? "bg-emerald-500"
                : "bg-amber-400",
          )}
        />
        <span>{mode === "simulated" ? "Simulador GPS" : "GPS Real"}</span>
        <span className="hidden font-mono text-[11px] font-medium text-[#6E6A75] sm:inline">
          {formatCoords(location.latitude, location.longitude)}
        </span>
        <ChevronDown
          className={cn(
            "size-3.5 text-[#6E6A75] transition-transform",
            open && "rotate-180",
          )}
        />
      </button>

      {/* Expandable Control Panel */}
      <AnimatePresence>
        {open && (
          <motion.div
            initial={{ opacity: 0, y: -8, scale: 0.97 }}
            animate={{ opacity: 1, y: 0, scale: 1 }}
            exit={{ opacity: 0, y: -6, scale: 0.97 }}
            transition={{ duration: 0.18 }}
            className="mt-2 w-[310px] max-w-[calc(100vw-2rem)] rounded-[26px] border border-[#E8E1D9] bg-white/98 p-4 shadow-xl backdrop-blur-md"
          >
            {/* Mode Toggle */}
            <div className="grid grid-cols-2 gap-1.5 rounded-full bg-[#F3ECE4] p-1">
              <button
                type="button"
                onClick={() => {
                  setMode("real");
                  setPickOnMapMode(false);
                  requestRealGps();
                }}
                className={cn(
                  "flex items-center justify-center gap-1.5 rounded-full py-1.5 text-xs font-bold transition-colors cursor-pointer",
                  mode === "real"
                    ? "bg-white text-[#1C1B1F] shadow-xs"
                    : "text-[#6E6A75] hover:text-[#1C1B1F]",
                )}
              >
                <Radio className="size-3.5 text-emerald-600" />
                GPS Real
              </button>
              <button
                type="button"
                onClick={() => setMode("simulated")}
                className={cn(
                  "flex items-center justify-center gap-1.5 rounded-full py-1.5 text-xs font-bold transition-colors cursor-pointer",
                  mode === "simulated"
                    ? "bg-white text-[#1C1B1F] shadow-xs"
                    : "text-[#6E6A75] hover:text-[#1C1B1F]",
                )}
              >
                <SlidersHorizontal className="size-3.5 text-[#F2647D]" />
                Simulador
              </button>
            </div>

            {mode === "real" && gpsError && (
              <p className="mt-2.5 rounded-xl bg-[#FAF8F5] px-3 py-2 text-[11px] leading-snug text-[#6E6A75]">
                {gpsError}
              </p>
            )}

            {/* Quick Simulator Actions */}
            <div className="mt-3 space-y-2">
              <Button
                type="button"
                variant="sand"
                size="sm"
                onClick={() => {
                  onMoveGpsToMapCenter();
                  setOpen(false);
                }}
                className="w-full justify-start rounded-2xl"
              >
                <Crosshair className="size-3.5 text-[#F2647D]" />
                Mover GPS al centro del mapa
              </Button>

              <Button
                type="button"
                variant={pickOnMapMode ? "coral" : "outline"}
                size="sm"
                onClick={() => {
                  const next = !pickOnMapMode;
                  setPickOnMapMode(next);
                  if (next) setOpen(false);
                }}
                className="w-full justify-start rounded-2xl"
              >
                <MapPin className="size-3.5" />
                {pickOnMapMode
                  ? "Cancelar selección en mapa"
                  : "Tocar mapa para fijar GPS"}
              </Button>

              <Button
                type="button"
                variant="ghost"
                size="sm"
                onClick={() => {
                  onRecenterToGps();
                  setOpen(false);
                }}
                className="w-full justify-start rounded-2xl"
              >
                <LocateFixed className="size-3.5 text-[#1C1B1F]" />
                Centrar mapa en mi GPS
              </Button>
            </div>

            {/* Manual Lat/Lng Inputs */}
            <form onSubmit={handleApplyManual} className="mt-3 space-y-2 border-t border-[#EFE8E0] pt-3">
              <p className="text-[11px] font-semibold uppercase tracking-wider text-[#6E6A75]">
                Coordenadas manuales
              </p>
              <div className="grid grid-cols-2 gap-2">
                <Input
                  value={latInput}
                  onChange={(e) => setLatInput(e.target.value)}
                  placeholder="Latitud"
                  inputMode="decimal"
                  className="h-9 rounded-xl px-3 text-xs font-mono"
                  aria-label="Latitud"
                />
                <Input
                  value={lngInput}
                  onChange={(e) => setLngInput(e.target.value)}
                  placeholder="Longitud"
                  inputMode="decimal"
                  className="h-9 rounded-xl px-3 text-xs font-mono"
                  aria-label="Longitud"
                />
              </div>
              {coordError && (
                <p className="text-[11px] font-medium text-[#C82E4C]">
                  {coordError}
                </p>
              )}
              <Button type="submit" size="sm" variant="default" className="w-full">
                Fijar ubicación simulada
              </Button>
            </form>

            <p className="mt-2.5 text-center text-[11px] text-[#6E6A75]">
              Radio de desbloqueo y sneaky: <strong>{PROXIMITY_RADIUS_METERS} m</strong>
            </p>
          </motion.div>
        )}
      </AnimatePresence>
    </div>
  );
}
