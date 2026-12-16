import { ArrowUpRight, Compass, Crosshair, Lock, MapPin, X } from "lucide-react";
import { EditorialSheet } from "@/components/ui/sheet";
import { EditorialAvatar } from "@/components/ui/avatar";
import {
  formatCoords,
  formatDistanceShort,
  formatRelativeTime,
  PROXIMITY_RADIUS_METERS,
} from "@/lib/geo";
import { VISIBILITY_META } from "@/lib/note-labels";
import { cn } from "@/lib/utils";
import type { Coordinates, NotePinDTO } from "@/types/api";

export interface LockedNoteSheetProps {
  pin: NotePinDTO | null;
  onClose: () => void;
  onViewProfile: (userId: string) => void;
  onCenterOnMap?: (coords: Coordinates) => void;
}

export function LockedNoteSheet({
  pin,
  onClose,
  onViewProfile,
  onCenterOnMap,
}: LockedNoteSheetProps) {
  const visMeta = pin ? VISIBILITY_META[pin.visibility] : null;
  const distMeters = pin?.distance_meters;

  return (
    <EditorialSheet open={Boolean(pin)} onClose={onClose} zIndexClass="z-50">
      {pin && visMeta && (
        <div className="bg-white">
          {/* Warm Editorial Locked Banner */}
          <div className="relative overflow-hidden bg-gradient-to-br from-[#F3ECE4] via-[#F2ECFA] to-[#E6F6F6] px-5 pt-5 pb-8 text-center">
            <button
              type="button"
              onClick={onClose}
              aria-label="Cerrar"
              className="absolute top-4 right-4 flex size-9 items-center justify-center rounded-full bg-white/90 text-[#1C1B1F] shadow-sm hover:bg-white cursor-pointer"
            >
              <X className="size-4" />
            </button>

            <div className="mx-auto flex size-16 items-center justify-center rounded-full bg-white shadow-md ring-4 ring-[#D8D1F8]/55">
              <Lock className="size-7 text-[#4D3B91]" />
            </div>

            <div className="mt-3 flex items-center justify-center gap-2">
              <span
                className={cn(
                  "rounded-full px-3 py-1 text-xs font-bold",
                  visMeta.pillBg,
                  visMeta.pillText,
                )}
              >
                {visMeta.shortLabel}
              </span>
              <span className="rounded-full bg-[#D8D1F8] px-3 py-1 text-xs font-semibold text-[#35266B]">
                Bloqueada
              </span>
            </div>

            <h2 className="mt-3 font-editorial text-2xl font-semibold text-[#1C1B1F]">
              Nota protegida por proximidad
            </h2>

            <p className="mx-auto mt-2 max-w-xs text-sm leading-relaxed text-[#524E58]">
              {distMeters !== undefined ? (
                <>
                  Estás a{" "}
                  <strong className="font-bold text-[#1C1B1F]">
                    {formatDistanceShort(distMeters)}
                  </strong>{" "}
                  — acercate a menos de{" "}
                  <strong className="font-bold text-[#1C1B1F]">
                    {PROXIMITY_RADIUS_METERS} m
                  </strong>{" "}
                  para desbloquear esta nota.
                </>
              ) : (
                <>
                  Acercate a menos de{" "}
                  <strong className="font-bold text-[#1C1B1F]">
                    {PROXIMITY_RADIUS_METERS} m
                  </strong>{" "}
                  de este lugar para leer el título, fotos y audio de esta nota.
                </>
              )}
            </p>
          </div>

          <div className="px-5 pt-4 pb-6">
            <div className="mb-4 flex items-center justify-between rounded-2xl bg-[#FAF8F5] px-4 py-3 text-xs text-[#6E6A75]">
              <span className="inline-flex items-center gap-1.5 font-medium">
                <MapPin className="size-3.5 text-[#F2647D]" />
                {formatCoords(pin.latitude, pin.longitude)}
              </span>
              <span className="inline-flex items-center gap-1">
                <Compass className="size-3.5" />
                {formatRelativeTime(pin.created_at)}
              </span>
            </div>

            {onCenterOnMap && (
              <button
                type="button"
                onClick={() => {
                  onCenterOnMap({
                    latitude: pin.latitude,
                    longitude: pin.longitude,
                  });
                  onClose();
                }}
                className="mb-4 flex w-full items-center justify-center gap-2 rounded-full border border-[#E5DDD4] bg-white py-2.5 text-xs font-semibold text-[#1C1B1F] hover:bg-[#FAF8F5] cursor-pointer"
              >
                <Crosshair className="size-3.5 text-[#F2647D]" />
                Centrar pin en el mapa
              </button>
            )}

            {/* Bottom Warm-Sand Bar */}
            <div className="pb-safe flex items-center justify-between gap-3 rounded-[28px] bg-[#F3ECE4] p-2.5 pl-3.5">
              <div className="flex min-w-0 items-center gap-2.5">
                <EditorialAvatar
                  name={pin.author.display_name}
                  seed={pin.author.id}
                  size="md"
                />
                <div className="min-w-0 leading-tight">
                  <p className="text-[11px] font-medium text-[#6E6A75]">Autor</p>
                  <p className="truncate text-xs font-bold text-[#1C1B1F]">
                    {pin.author.display_name} (@{pin.author.username})
                  </p>
                </div>
              </div>

              <button
                type="button"
                onClick={() => {
                  onClose();
                  onViewProfile(pin.author.id);
                }}
                className="flex shrink-0 items-center gap-2.5 rounded-full bg-white py-1.5 pr-1.5 pl-4 text-xs font-bold text-[#1C1B1F] shadow-sm cursor-pointer"
              >
                <span>Ver perfil</span>
                <span className="flex size-8 items-center justify-center rounded-full bg-[#F2647D] text-white">
                  <ArrowUpRight className="size-4" />
                </span>
              </button>
            </div>
          </div>
        </div>
      )}
    </EditorialSheet>
  );
}
