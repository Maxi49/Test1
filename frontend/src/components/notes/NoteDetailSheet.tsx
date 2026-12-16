import { useEffect, useMemo, useState } from "react";
import { AnimatePresence, motion } from "motion/react";
import {
  ArrowLeft,
  ArrowUpRight,
  Camera,
  ChevronLeft,
  ChevronRight,
  Compass,
  Crosshair,
  EyeOff,
  Headphones,
  Image as ImageIcon,
  Loader2,
  MapPin,
  Pencil,
  Share2,
  Star,
} from "lucide-react";
import { toast } from "sonner";
import * as notesApi from "@/api/notes";
import { getFriendlyErrorMessage } from "@/api/client";
import { EditorialSheet } from "@/components/ui/sheet";
import { EditorialAvatar } from "@/components/ui/avatar";
import { DeleteButton } from "@/components/rareui/delete-button";
import { AuthorizedImage } from "@/components/media/AuthorizedImage";
import { AuthorizedAudioPlayer } from "@/components/media/AuthorizedAudioPlayer";
import { formatCoords, formatDistance, formatRelativeTime } from "@/lib/geo";
import { VISIBILITY_META } from "@/lib/note-labels";
import { cn } from "@/lib/utils";
import type { Coordinates, NoteDetailDTO, NoteImageDTO } from "@/types/api";

export interface NoteDetailSheetProps {
  note: NoteDetailDTO | null;
  loading?: boolean;
  viewerLocation?: Coordinates;
  onClose: () => void;
  onNoteUpdated: (note: NoteDetailDTO) => void;
  onNoteDeleted: (noteId: string) => void;
  onEdit: (note: NoteDetailDTO) => void;
  onViewProfile: (userId: string) => void;
  onCenterOnMap?: (coords: Coordinates) => void;
}

interface ArcSlot {
  image: NoteImageDTO;
  index: number;
  offset: number; // -2, -1, 0, 1, 2
}

function buildArcSlots(images: NoteImageDTO[], activeIndex: number): ArcSlot[] {
  const n = images.length;
  if (n === 0) return [];
  if (n <= 5) {
    // Place active photo at center (offset 0) and distribute remaining around it
    const slots: ArcSlot[] = [{ image: images[activeIndex], index: activeIndex, offset: 0 }];
    const others = images
      .map((image, index) => ({ image, index }))
      .filter((item) => item.index !== activeIndex);

    // Alternate left (-1), right (+1), left (-2), right (+2) for symmetrical arch balance
    const offsets = [-1, 1, -2, 2];
    others.forEach((item, i) => {
      slots.push({ ...item, offset: offsets[i] });
    });
    return slots.sort((a, b) => a.offset - b.offset);
  }

  // For >5 photos, show a 5-slot circular window centered on activeIndex
  const slots: ArcSlot[] = [];
  for (let offset = -2; offset <= 2; offset++) {
    const idx = (activeIndex + offset + n) % n;
    slots.push({ image: images[idx], index: idx, offset });
  }
  return slots;
}

export function NoteDetailSheet({
  note,
  loading = false,
  viewerLocation,
  onClose,
  onNoteUpdated,
  onNoteDeleted,
  onEdit,
  onViewProfile,
  onCenterOnMap,
}: NoteDetailSheetProps) {
  const [activeImageId, setActiveImageId] = useState<string | null>(null);
  const [settingPrimary, setSettingPrimary] = useState(false);
  const [deleting, setDeleting] = useState(false);

  // Default to the primary image and reset action flags whenever a new note opens
  useEffect(() => {
    setDeleting(false);
    setSettingPrimary(false);
    if (!note) {
      setActiveImageId(null);
      return;
    }
    const primary = note.images.find((img) => img.is_primary) ?? note.images[0];
    setActiveImageId(primary?.id ?? null);
  }, [note?.id]);

  // If the previously selected image was deleted on edit (or all images removed), snap cleanly
  useEffect(() => {
    if (!note) return;
    if (note.images.length === 0) {
      if (activeImageId !== null) setActiveImageId(null);
      return;
    }
    if (!note.images.some((img) => img.id === activeImageId)) {
      const primary = note.images.find((img) => img.is_primary) ?? note.images[0];
      setActiveImageId(primary?.id ?? null);
    }
  }, [note, activeImageId]);

  const activeIndex = useMemo(() => {
    if (!note || note.images.length === 0) return 0;
    const found = note.images.findIndex((img) => img.id === activeImageId);
    return found >= 0 ? found : 0;
  }, [note, activeImageId]);

  const activeImage = note?.images[activeIndex] ?? null;

  const arcSlots = useMemo(
    () => (note ? buildArcSlots(note.images, activeIndex) : []),
    [note, activeIndex],
  );

  const handleSetPrimary = async () => {
    if (!note || !activeImage || activeImage.is_primary || settingPrimary) return;
    setSettingPrimary(true);
    try {
      const updated = await notesApi.setPrimaryImage(note.id, activeImage.id);
      onNoteUpdated(updated);
      toast.success("Foto principal actualizada");
    } catch (err) {
      toast.error(getFriendlyErrorMessage(err));
    } finally {
      setSettingPrimary(false);
    }
  };

  const handleDelete = async () => {
    if (!note || deleting) return;
    setDeleting(true);
    try {
      await notesApi.deleteNote(note.id);
      toast.success("Nota eliminada");
      onNoteDeleted(note.id);
    } catch (err) {
      toast.error(getFriendlyErrorMessage(err));
    } finally {
      setDeleting(false);
    }
  };

  const handleShareLocation = async () => {
    if (!note) return;
    const summary = `${note.title} — ${formatCoords(note.latitude, note.longitude)} (AirNotes)`;
    try {
      if (typeof navigator !== "undefined" && navigator.share) {
        await navigator.share({ title: note.title, text: summary });
        return;
      }
      if (typeof navigator !== "undefined" && navigator.clipboard) {
        await navigator.clipboard.writeText(summary);
        toast.success("Ubicación copiada al portapapeles");
        return;
      }
    } catch {
      // User canceled native share sheet or clipboard unavailable
      return;
    }
    toast.info(summary);
  };

  const stepPhoto = (delta: number) => {
    if (!note || note.images.length <= 1) return;
    const nextIdx = (activeIndex + delta + note.images.length) % note.images.length;
    setActiveImageId(note.images[nextIdx].id);
  };

  const visMeta = note ? VISIBILITY_META[note.visibility] : null;
  const open = Boolean(note) || loading;

  return (
    <EditorialSheet open={open} onClose={onClose} fullScreen zIndexClass="z-50">
      {loading && !note ? (
        <div className="flex h-full flex-col items-center justify-center gap-3 bg-white">
          <Loader2 className="size-8 animate-spin text-[#F2647D]" />
          <p className="text-sm font-medium text-[#6E6A75]">Abriendo nota...</p>
        </div>
      ) : note ? (
        <div className="relative flex h-full flex-col bg-white">
          {/* Scrollable Editorial Body */}
          <div className="flex-1 overflow-y-auto pb-28">
            {/* Hero Image Header (~44% viewport height) */}
            <div className="relative h-[44dvh] min-h-[290px] max-h-[430px] w-full overflow-hidden bg-[#F3ECE4]">
              <AnimatePresence mode="wait">
                {activeImage ? (
                  <motion.div
                    key={activeImage.id}
                    initial={{ opacity: 0.4, scale: 1.03 }}
                    animate={{ opacity: 1, scale: 1 }}
                    exit={{ opacity: 0.4 }}
                    transition={{ duration: 0.28, ease: [0.22, 1, 0.36, 1] }}
                    className="h-full w-full"
                  >
                    <AuthorizedImage
                      url={activeImage.url}
                      lat={viewerLocation?.latitude}
                      lng={viewerLocation?.longitude}
                      alt={note.title}
                      className="h-full w-full"
                    />
                  </motion.div>
                ) : (
                  <div className="relative flex h-full w-full flex-col items-center justify-center overflow-hidden bg-gradient-to-br from-[#F3ECE4] via-[#EFE7DC] to-[#E2F2F2] px-8 text-center">
                    <div className="pointer-events-none absolute -top-12 -right-12 size-48 rounded-full bg-[#B9EAEB]/40 blur-2xl" />
                    <div className="pointer-events-none absolute -bottom-10 -left-10 size-44 rounded-full bg-[#D8D1F8]/40 blur-2xl" />
                    <div className="relative flex size-18 items-center justify-center rounded-full bg-white/85 shadow-sm ring-1 ring-[#E8DDD0]">
                      <Compass className="size-8 text-[#F2647D]" />
                    </div>
                    <p className="relative mt-3 font-editorial text-sm italic text-[#6E6A75]">
                      {formatCoords(note.latitude, note.longitude)}
                    </p>
                  </div>
                )}
              </AnimatePresence>

              {/* Soft top vignette so floating white buttons pop cleanly */}
              <div className="pointer-events-none absolute inset-x-0 top-0 h-24 bg-gradient-to-b from-black/28 to-transparent" />

              {/* Floating Top Circular Controls */}
              <div className="pt-safe absolute inset-x-0 top-0 z-20 flex items-center justify-between px-4 py-3">
                <button
                  type="button"
                  onClick={onClose}
                  aria-label="Volver"
                  className="flex size-10 items-center justify-center rounded-full bg-white/95 text-[#1C1B1F] shadow-md transition-transform active:scale-95 hover:bg-white cursor-pointer"
                >
                  <ArrowLeft className="size-4.5" />
                </button>

                <div className="flex items-center gap-2">
                  {onCenterOnMap && (
                    <button
                      type="button"
                      onClick={() => {
                        onCenterOnMap({
                          latitude: note.latitude,
                          longitude: note.longitude,
                        });
                        onClose();
                      }}
                      aria-label="Centrar en el mapa"
                      title="Centrar en el mapa"
                      className="flex size-10 items-center justify-center rounded-full bg-white/95 text-[#1C1B1F] shadow-md transition-transform active:scale-95 hover:bg-white cursor-pointer"
                    >
                      <Crosshair className="size-4.5" />
                    </button>
                  )}

                  {note.is_owner ? (
                    <button
                      type="button"
                      onClick={() => onEdit(note)}
                      aria-label="Editar nota"
                      title="Editar nota"
                      className="flex size-10 items-center justify-center rounded-full bg-white/95 text-[#1C1B1F] shadow-md transition-transform active:scale-95 hover:bg-white cursor-pointer"
                    >
                      <Pencil className="size-4" />
                    </button>
                  ) : (
                    <button
                      type="button"
                      onClick={() => void handleShareLocation()}
                      aria-label="Compartir ubicación"
                      title="Compartir ubicación"
                      className="flex size-10 items-center justify-center rounded-full bg-white/95 text-[#1C1B1F] shadow-md transition-transform active:scale-95 hover:bg-white cursor-pointer"
                    >
                      <Share2 className="size-4" />
                    </button>
                  )}
                </div>
              </div>

              {/* Curved Upward White Arch Transition */}
              <svg
                viewBox="0 0 390 48"
                preserveAspectRatio="none"
                aria-hidden="true"
                className="pointer-events-none absolute -bottom-px left-0 z-10 h-11 w-full"
              >
                <path
                  d="M0,48 Q195,-14 390,48 L390,48 L0,48 Z"
                  fill="#FFFFFF"
                />
              </svg>
            </div>

            {/* Signature Overlapping Circular Photo Arc */}
            {note.images.length > 0 && (
              <div className="relative z-20 -mt-12 mb-2 flex flex-col items-center px-2">
                <div className="flex max-w-full items-center justify-center gap-1.5 sm:gap-3">
                  {note.images.length > 5 && (
                    <button
                      type="button"
                      onClick={() => stepPhoto(-1)}
                      aria-label="Foto anterior"
                      className="mt-5 flex size-6 sm:size-7 shrink-0 items-center justify-center rounded-full bg-[#F3ECE4] text-[#4D4137] shadow-xs hover:bg-[#E8DDD0] cursor-pointer"
                    >
                      <ChevronLeft className="size-3.5 sm:size-4" />
                    </button>
                  )}

                  {arcSlots.map(({ image, offset }) => {
                    const isActive = offset === 0;
                    const abs = Math.abs(offset);
                    const sizeClass =
                      abs === 0
                        ? "size-[68px] sm:size-[76px]"
                        : abs === 1
                          ? "size-[50px] sm:size-[56px]"
                          : "size-[38px] sm:size-[42px]";
                    const yOffset =
                      abs === 0 ? -8 : abs === 1 ? 8 : 20;

                    return (
                      <motion.button
                        key={image.id}
                        type="button"
                        layout
                        onClick={() => setActiveImageId(image.id)}
                        animate={{
                          y: yOffset,
                          scale: isActive ? 1.04 : 0.96,
                        }}
                        transition={{
                          type: "spring",
                          stiffness: 380,
                          damping: 26,
                        }}
                        aria-label={`Ver foto ${image.origin === "in_app" ? "en app" : "de galería"}`}
                        className={cn(
                          "relative shrink-0 overflow-hidden rounded-full bg-[#F3ECE4] shadow-md cursor-pointer transition-shadow",
                          sizeClass,
                          isActive
                            ? "z-20 ring-[3px] ring-[#F2647D] ring-offset-2 ring-offset-white shadow-lg"
                            : "z-10 ring-[2.5px] ring-white opacity-95 hover:opacity-100",
                        )}
                      >
                        <AuthorizedImage
                          url={image.url}
                          lat={viewerLocation?.latitude}
                          lng={viewerLocation?.longitude}
                          alt={note.title}
                          className="h-full w-full"
                        />
                        {image.is_primary && (
                          <span
                            title="Foto principal"
                            className="absolute right-0.5 bottom-0.5 flex size-4 items-center justify-center rounded-full bg-[#F2647D] text-white shadow"
                          >
                            <Star className="size-2.5 fill-current" />
                          </span>
                        )}
                      </motion.button>
                    );
                  })}

                  {/* Balance spacer for even counts (2 or 4) so active photo stays centered at the arch apex */}
                  {note.images.length === 2 && (
                    <span aria-hidden="true" className="size-[50px] sm:size-[56px] shrink-0" />
                  )}
                  {note.images.length === 4 && (
                    <span aria-hidden="true" className="size-[38px] sm:size-[42px] shrink-0" />
                  )}

                  {note.images.length > 5 && (
                    <button
                      type="button"
                      onClick={() => stepPhoto(1)}
                      aria-label="Foto siguiente"
                      className="mt-5 flex size-6 sm:size-7 shrink-0 items-center justify-center rounded-full bg-[#F3ECE4] text-[#4D4137] shadow-xs hover:bg-[#E8DDD0] cursor-pointer"
                    >
                      <ChevronRight className="size-3.5 sm:size-4" />
                    </button>
                  )}
                </div>

                {note.images.length > 1 && (
                  <span className="mt-6 text-[11px] font-medium text-[#6E6A75]">
                    Foto {activeIndex + 1} de {note.images.length}
                  </span>
                )}
              </div>
            )}

            {/* Main Content Sheet */}
            <div className="px-5 pt-3">
              {/* Two-Column Title & Pastel Metadata Pills (NO price, NO reviews!) */}
              <div className="flex items-start justify-between gap-3">
                <div className="min-w-0 flex-1">
                  <div className="mb-1.5 flex items-center gap-1.5 text-xs font-semibold text-[#6E6A75]">
                    <span className="flex size-5 items-center justify-center rounded-full bg-[#F3ECE4] text-[#F2647D]">
                      <MapPin className="size-3" />
                    </span>
                    <span className="truncate">
                      {note.distance_meters !== undefined
                        ? formatDistance(note.distance_meters)
                        : formatCoords(note.latitude, note.longitude)}
                    </span>
                  </div>

                  <h1 className="font-editorial text-[26px] leading-[1.16] font-semibold tracking-tight text-[#1C1B1F] break-words">
                    {note.title}
                  </h1>

                  <p className="mt-1.5 text-xs text-[#6E6A75]">
                    Por{" "}
                    <button
                      type="button"
                      onClick={() => onViewProfile(note.author.id)}
                      className="font-semibold text-[#1C1B1F] hover:text-[#F2647D] hover:underline cursor-pointer"
                    >
                      {note.author.display_name}
                    </button>{" "}
                    <span>(@{note.author.username})</span>
                    {note.created_at && (
                      <span> · {formatRelativeTime(note.created_at)}</span>
                    )}
                  </p>
                </div>

                {/* Stacked Signature Mint-Aqua + Soft Lavender Pills */}
                {visMeta && (
                  <div className="flex shrink-0 flex-col items-center pt-0.5">
                    <span
                      className={cn(
                        "rounded-[18px] px-3.5 py-2 text-center text-xs font-extrabold tracking-tight shadow-xs",
                        visMeta.pillBg,
                        visMeta.pillText,
                      )}
                    >
                      {visMeta.shortLabel}
                    </span>
                    <span className="-mt-1.5 rounded-xl bg-[#D8D1F8] px-3 py-1 text-[11px] font-semibold text-[#35266B] shadow-xs">
                      {note.is_sneaky
                        ? "Sneaky"
                        : note.is_owner
                          ? "Tuya"
                          : "Desbloqueada"}
                    </span>
                  </div>
                )}
              </div>

              {/* Outlined Editorial Attribute Pills Row */}
              <div className="mt-4 flex flex-wrap items-center gap-2">
                {activeImage && (
                  <span className="inline-flex items-center gap-1.5 rounded-full border border-[#E5DDD4] bg-white px-3 py-1 text-xs font-medium text-[#1C1B1F]">
                    {activeImage.origin === "in_app" ? (
                      <>
                        <Camera className="size-3.5 text-[#F2647D]" />
                        En app
                      </>
                    ) : (
                      <>
                        <ImageIcon className="size-3.5 text-[#6E6A75]" />
                        Galería
                      </>
                    )}
                  </span>
                )}

                {activeImage?.is_primary && (
                  <span className="inline-flex items-center gap-1 rounded-full border border-[#F2647D]/35 bg-[#FFF4F6] px-3 py-1 text-xs font-semibold text-[#D63F5B]">
                    <Star className="size-3 fill-current" />
                    Principal
                  </span>
                )}

                {note.is_owner && activeImage && !activeImage.is_primary && (
                  <button
                    type="button"
                    disabled={settingPrimary}
                    onClick={() => void handleSetPrimary()}
                    className="inline-flex items-center gap-1.5 rounded-full border border-[#F2647D] bg-white px-3 py-1 text-xs font-semibold text-[#F2647D] transition-colors hover:bg-[#F2647D] hover:text-white disabled:opacity-50 cursor-pointer"
                  >
                    {settingPrimary ? (
                      <Loader2 className="size-3 animate-spin" />
                    ) : (
                      <Star className="size-3" />
                    )}
                    Usar como principal
                  </button>
                )}

                {note.audio && (
                  <span className="inline-flex items-center gap-1.5 rounded-full border border-[#E5DDD4] bg-white px-3 py-1 text-xs font-medium text-[#1C1B1F]">
                    <Headphones className="size-3.5 text-[#F2647D]" />
                    Audio
                  </span>
                )}

                {note.is_sneaky && (
                  <span className="inline-flex items-center gap-1.5 rounded-full border border-[#D8D1F8] bg-[#F5F2FE] px-3 py-1 text-xs font-medium text-[#35266B]">
                    <EyeOff className="size-3.5" />
                    Oculta en mapa
                  </span>
                )}
              </div>

              {/* Description Section */}
              <div className="mt-6">
                <h2 className="font-editorial text-[19px] font-semibold text-[#1C1B1F]">
                  Detalles de la nota
                </h2>
                <p className="mt-2 whitespace-pre-wrap text-[14px] leading-[1.68] text-[#524E58]">
                  {note.description}
                </p>
              </div>

              {/* Authenticated Audio Player */}
              {note.audio && (
                <div className="mt-5">
                  <AuthorizedAudioPlayer
                    url={note.audio.url}
                    lat={viewerLocation?.latitude}
                    lng={viewerLocation?.longitude}
                    sizeBytes={note.audio.size_bytes}
                  />
                </div>
              )}

              {/* Coordinates Footnote */}
              <div className="mt-5 flex items-center justify-between rounded-2xl bg-[#FAF8F5] px-3.5 py-2.5 text-[11px] text-[#6E6A75]">
                <span>Coordenadas fijas</span>
                <span className="font-mono font-medium text-[#1C1B1F]">
                  {formatCoords(note.latitude, note.longitude)}
                </span>
              </div>
            </div>
          </div>

          {/* Pinned Bottom Warm-Sand Action Bar (faithful to mockup's bottom bar!) */}
          <div className="pb-safe pointer-events-none absolute inset-x-0 bottom-0 z-30 bg-gradient-to-t from-white via-white/95 to-transparent px-4 pt-4">
            <div className="pointer-events-auto flex items-center justify-between gap-3 rounded-[28px] bg-[#F3ECE4] p-2.5 pl-3.5 shadow-[0_10px_30px_rgba(28,27,31,0.08)]">
              {note.is_owner ? (
                <div className="flex items-center gap-2.5">
                  <DeleteButton
                    onConfirm={() => void handleDelete()}
                    aria-label="Eliminar nota"
                  />
                  <div className="leading-tight">
                    <p className="text-[11px] font-medium text-[#6E6A75]">
                      Tu nota
                    </p>
                    <p className="text-xs font-bold text-[#1C1B1F]">
                      @{note.author.username}
                    </p>
                  </div>
                </div>
              ) : (
                <button
                  type="button"
                  onClick={() => onViewProfile(note.author.id)}
                  className="flex min-w-0 items-center gap-2.5 text-left cursor-pointer"
                >
                  <EditorialAvatar
                    name={note.author.display_name}
                    seed={note.author.id}
                    size="md"
                  />
                  <div className="min-w-0 leading-tight">
                    <p className="text-[11px] font-medium text-[#6E6A75]">
                      Autor
                    </p>
                    <p className="truncate text-xs font-bold text-[#1C1B1F]">
                      @{note.author.username}
                    </p>
                  </div>
                </button>
              )}

              <button
                type="button"
                onClick={() =>
                  note.is_owner ? onEdit(note) : onViewProfile(note.author.id)
                }
                className="flex shrink-0 items-center gap-3 rounded-full bg-white py-1.5 pr-1.5 pl-4 text-xs font-bold text-[#1C1B1F] shadow-sm transition-transform active:scale-97 hover:bg-[#FFFDFB] cursor-pointer"
              >
                <span>{note.is_owner ? "Editar nota" : "Ver perfil"}</span>
                <span className="flex size-9 items-center justify-center rounded-full bg-[#F2647D] text-white shadow-sm">
                  <ArrowUpRight className="size-4" />
                </span>
              </button>
            </div>
          </div>
        </div>
      ) : null}
    </EditorialSheet>
  );
}
