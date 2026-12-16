import { useEffect, useMemo, useRef, useState } from "react";
import {
  Camera,
  EyeOff,
  ImagePlus,
  Loader2,
  Lock,
  MapPin,
  Star,
  Trash2,
  X,
} from "lucide-react";
import { toast } from "sonner";
import * as notesApi from "@/api/notes";
import { getFriendlyErrorMessage } from "@/api/client";
import { EditorialSheet } from "@/components/ui/sheet";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import { Label } from "@/components/ui/label";
import { Switch } from "@/components/ui/switch";
import { AuthorizedImage } from "@/components/media/AuthorizedImage";
import { InAppCameraCapture } from "@/components/media/InAppCameraCapture";
import { AudioRecorder } from "@/components/media/AudioRecorder";
import { VISIBILITY_OPTIONS } from "@/lib/note-labels";
import { formatCoords } from "@/lib/geo";
import { cn } from "@/lib/utils";
import type {
  Coordinates,
  NoteDetailDTO,
  NoteImageDTO,
  NoteVisibility,
} from "@/types/api";

export interface NoteEditorSheetProps {
  open: boolean;
  mode: "create" | "edit";
  initialNote?: NoteDetailDTO | null;
  location: Coordinates;
  onClose: () => void;
  onSaved: (note: NoteDetailDTO) => void;
}

interface StagedNewImage {
  localId: string;
  file: File;
  previewUrl: string;
  origin: "in_app" | "gallery";
}

type PrimarySelection =
  | { kind: "auto" }
  | { kind: "existing"; id: string }
  | { kind: "new"; localId: string };

const MAX_IMAGES = 10;

export function NoteEditorSheet({
  open,
  mode,
  initialNote,
  location,
  onClose,
  onSaved,
}: NoteEditorSheetProps) {
  const galleryInputRef = useRef<HTMLInputElement | null>(null);

  const [title, setTitle] = useState("");
  const [description, setDescription] = useState("");
  const [visibility, setVisibility] = useState<NoteVisibility>("PUBLIC_ONSITE");
  const [isSneaky, setIsSneaky] = useState(false);

  const [removedExistingIds, setRemovedExistingIds] = useState<string[]>([]);
  const [newInApp, setNewInApp] = useState<StagedNewImage | null>(null);
  const [newGallery, setNewGallery] = useState<StagedNewImage[]>([]);
  const [primarySelection, setPrimarySelection] = useState<PrimarySelection>({
    kind: "auto",
  });

  const [audioFile, setAudioFile] = useState<File | null>(null);
  const [removeExistingAudio, setRemoveExistingAudio] = useState(false);

  const [cameraOpen, setCameraOpen] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  // Track active staged URLs in a ref so we revoke ONLY on explicit removal, form reset, or unmount
  // (never when appending additional gallery/in-app photos!)
  const stagedPreviewUrlsRef = useRef<Set<string>>(new Set());

  const revokeAllStagedPreviews = () => {
    for (const url of stagedPreviewUrlsRef.current) {
      URL.revokeObjectURL(url);
    }
    stagedPreviewUrlsRef.current.clear();
  };

  // Reset form when opening
  useEffect(() => {
    if (!open) return;

    setError(null);
    setSubmitting(false);
    setCameraOpen(false);
    setAudioFile(null);
    setRemoveExistingAudio(false);
    setRemovedExistingIds([]);

    revokeAllStagedPreviews();
    setNewInApp(null);
    setNewGallery([]);

    if (mode === "edit" && initialNote) {
      setTitle(initialNote.title);
      setDescription(initialNote.description);
      setVisibility(initialNote.visibility);
      setIsSneaky(initialNote.is_sneaky);
      const currentPrimary = initialNote.images.find((i) => i.is_primary);
      setPrimarySelection(
        currentPrimary
          ? { kind: "existing", id: currentPrimary.id }
          : { kind: "auto" },
      );
    } else {
      setTitle("");
      setDescription("");
      setVisibility("PUBLIC_ONSITE");
      setIsSneaky(false);
      setPrimarySelection({ kind: "auto" });
    }
  }, [open, mode, initialNote]);

  // Revoke any remaining staged preview URLs strictly on component unmount
  useEffect(() => {
    return () => {
      revokeAllStagedPreviews();
    };
  }, []);

  const keptExistingImages = useMemo<NoteImageDTO[]>(() => {
    if (mode !== "edit" || !initialNote) return [];
    return initialNote.images.filter(
      (img) => !removedExistingIds.includes(img.id),
    );
  }, [mode, initialNote, removedExistingIds]);

  const orderedNewImages = useMemo<StagedNewImage[]>(() => {
    return [...(newInApp ? [newInApp] : []), ...newGallery];
  }, [newInApp, newGallery]);

  const totalImagesCount = keptExistingImages.length + orderedNewImages.length;

  // Determine which image is effectively primary right now (mirrors backend policy)
  const effectivePrimaryKey = useMemo<string | null>(() => {
    if (primarySelection.kind === "existing") {
      if (keptExistingImages.some((i) => i.id === primarySelection.id)) {
        return `existing:${primarySelection.id}`;
      }
    }
    if (primarySelection.kind === "new") {
      if (orderedNewImages.some((i) => i.localId === primarySelection.localId)) {
        return `new:${primarySelection.localId}`;
      }
    }

    // Auto fallback matching backend:
    // 1. Existing primary if still kept
    const existingPrimary = keptExistingImages.find((i) => i.is_primary);
    if (existingPrimary) return `existing:${existingPrimary.id}`;
    // 2. Any in_app photo (existing first, then new in_app)
    const existingInApp = keptExistingImages.find((i) => i.origin === "in_app");
    if (existingInApp) return `existing:${existingInApp.id}`;
    if (newInApp) return `new:${newInApp.localId}`;
    // 3. First remaining image
    if (keptExistingImages[0]) return `existing:${keptExistingImages[0].id}`;
    if (newGallery[0]) return `new:${newGallery[0].localId}`;
    return null;
  }, [primarySelection, keptExistingImages, orderedNewImages, newInApp, newGallery]);

  const handleCameraCaptured = (file: File) => {
    setCameraOpen(false);
    const nextTotal = totalImagesCount - (newInApp ? 1 : 0) + 1;
    if (nextTotal > MAX_IMAGES) {
      toast.error(`Máximo ${MAX_IMAGES} fotos por nota.`);
      return;
    }
    if (newInApp) {
      URL.revokeObjectURL(newInApp.previewUrl);
      stagedPreviewUrlsRef.current.delete(newInApp.previewUrl);
    }
    const previewUrl = URL.createObjectURL(file);
    stagedPreviewUrlsRef.current.add(previewUrl);
    const staged: StagedNewImage = {
      localId: `inapp-${Date.now()}`,
      file,
      previewUrl,
      origin: "in_app",
    };
    setNewInApp(staged);
    // In create mode, default behavior promotes in_app unless user manually chose something else
  };

  const handleGallerySelected = (e: React.ChangeEvent<HTMLInputElement>) => {
    const files = Array.from(e.target.files ?? []);
    e.target.value = "";
    if (files.length === 0) return;

    const remainingSlots = MAX_IMAGES - totalImagesCount;
    if (remainingSlots <= 0) {
      toast.error(`Ya alcanzaste el límite de ${MAX_IMAGES} fotos.`);
      return;
    }

    const accepted = files.slice(0, remainingSlots);
    if (accepted.length < files.length) {
      toast.warning(`Solo se agregaron ${accepted.length} fotos (máx. ${MAX_IMAGES}).`);
    }

    const staged: StagedNewImage[] = accepted.map((file, idx) => {
      const previewUrl = URL.createObjectURL(file);
      stagedPreviewUrlsRef.current.add(previewUrl);
      return {
        localId: `gal-${Date.now()}-${idx}-${Math.random().toString(36).slice(2, 6)}`,
        file,
        previewUrl,
        origin: "gallery",
      };
    });

    setNewGallery((prev) => [...prev, ...staged]);
  };

  const removeExistingImage = (id: string) => {
    setRemovedExistingIds((prev) => [...prev, id]);
    if (primarySelection.kind === "existing" && primarySelection.id === id) {
      setPrimarySelection({ kind: "auto" });
    }
  };

  const removeNewImage = (localId: string) => {
    if (newInApp?.localId === localId) {
      URL.revokeObjectURL(newInApp.previewUrl);
      stagedPreviewUrlsRef.current.delete(newInApp.previewUrl);
      setNewInApp(null);
    } else {
      setNewGallery((prev) => {
        const target = prev.find((i) => i.localId === localId);
        if (target) {
          URL.revokeObjectURL(target.previewUrl);
          stagedPreviewUrlsRef.current.delete(target.previewUrl);
        }
        return prev.filter((i) => i.localId !== localId);
      });
    }
    if (primarySelection.kind === "new" && primarySelection.localId === localId) {
      setPrimarySelection({ kind: "auto" });
    }
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);

    const trimmedTitle = title.trim();
    const trimmedDesc = description.trim();
    if (!trimmedTitle || !trimmedDesc) {
      setError("El título y la descripción son obligatorios.");
      return;
    }

    setSubmitting(true);
    try {
      let saved: NoteDetailDTO;

      if (mode === "create") {
        let primaryImageIndex: number | null = null;
        if (primarySelection.kind === "new") {
          const idx = orderedNewImages.findIndex(
            (img) => img.localId === primarySelection.localId,
          );
          if (idx >= 0) primaryImageIndex = idx;
        }

        saved = await notesApi.createNote({
          title: trimmedTitle,
          description: trimmedDesc,
          latitude: location.latitude,
          longitude: location.longitude,
          visibility,
          isSneaky,
          inAppImage: newInApp?.file ?? null,
          galleryImages: newGallery.map((g) => g.file),
          primaryImageIndex,
          audio: audioFile,
        });
        toast.success("Nota publicada en tu ubicación");
      } else if (initialNote) {
        let primaryImageId: string | null = null;
        let primaryNewImageIndex: number | null = null;

        if (
          primarySelection.kind === "existing" &&
          keptExistingImages.some((i) => i.id === primarySelection.id)
        ) {
          primaryImageId = primarySelection.id;
        } else if (primarySelection.kind === "new") {
          const idx = orderedNewImages.findIndex(
            (img) => img.localId === primarySelection.localId,
          );
          if (idx >= 0) primaryNewImageIndex = idx;
        }

        // NOTE: updateNote NEVER sends latitude or longitude per SPEC.md
        saved = await notesApi.updateNote(initialNote.id, {
          title: trimmedTitle,
          description: trimmedDesc,
          visibility,
          isSneaky,
          removeImageIds: removedExistingIds,
          inAppImage: newInApp?.file ?? null,
          galleryImages: newGallery.map((g) => g.file),
          primaryImageId,
          primaryNewImageIndex,
          audio: audioFile,
          removeAudio: removeExistingAudio && !audioFile,
        });
        toast.success("Nota actualizada");
      } else {
        return;
      }

      onSaved(saved);
      onClose();
    } catch (err) {
      setError(getFriendlyErrorMessage(err));
    } finally {
      setSubmitting(false);
    }
  };

  const noteCoords =
    mode === "edit" && initialNote
      ? { latitude: initialNote.latitude, longitude: initialNote.longitude }
      : location;

  const hasExistingAudio =
    mode === "edit" && Boolean(initialNote?.audio) && !removeExistingAudio;

  return (
    <>
      <EditorialSheet open={open} onClose={onClose} fullScreen zIndexClass="z-[60]">
        <form
          onSubmit={(e) => void handleSubmit(e)}
          className="flex h-full flex-col bg-white"
        >
          {/* Sticky Header */}
          <div className="pt-safe flex items-center justify-between border-b border-[#EFE8E0] px-5 py-3.5">
            <div>
              <h2 className="font-editorial text-xl font-semibold text-[#1C1B1F]">
                {mode === "create" ? "Nueva nota aquí" : "Editar nota"}
              </h2>
              <p className="mt-0.5 inline-flex items-center gap-1 text-[11px] font-medium text-[#6E6A75]">
                {mode === "edit" ? (
                  <>
                    <Lock className="size-3 text-[#6E6A75]" />
                    Ubicación fija · {formatCoords(noteCoords.latitude, noteCoords.longitude)}
                  </>
                ) : (
                  <>
                    <MapPin className="size-3 text-[#F2647D]" />
                    {formatCoords(noteCoords.latitude, noteCoords.longitude)}
                  </>
                )}
              </p>
            </div>

            <button
              type="button"
              onClick={onClose}
              aria-label="Cerrar"
              className="flex size-9 items-center justify-center rounded-full bg-[#F3ECE4] text-[#1C1B1F] hover:bg-[#E8DDD0] cursor-pointer"
            >
              <X className="size-4" />
            </button>
          </div>

          {/* Scrollable Form Fields */}
          <div className="flex-1 space-y-5 overflow-y-auto px-5 py-5">
            {error && (
              <div className="rounded-2xl border border-[#F2647D]/30 bg-[#FFF2F5] px-4 py-3 text-xs font-semibold text-[#C82E4C]">
                {error}
              </div>
            )}

            {/* Title */}
            <div className="space-y-1.5">
              <Label htmlFor="note-title">Título *</Label>
              <Input
                id="note-title"
                value={title}
                onChange={(e) => setTitle(e.target.value)}
                placeholder="Ej. Café escondido en la esquina"
                maxLength={200}
                required
              />
            </div>

            {/* Description */}
            <div className="space-y-1.5">
              <Label htmlFor="note-desc">Descripción *</Label>
              <Textarea
                id="note-desc"
                value={description}
                onChange={(e) => setDescription(e.target.value)}
                placeholder="Contá qué descubriste, un recuerdo o una pista para quien pase por acá..."
                maxLength={10000}
                rows={4}
                required
              />
            </div>

            {/* Visibility Selector */}
            <div className="space-y-2">
              <Label>Visibilidad</Label>
              <div className="grid grid-cols-2 gap-2.5">
                {VISIBILITY_OPTIONS.map((opt) => {
                  const selected = visibility === opt.value;
                  return (
                    <button
                      key={opt.value}
                      type="button"
                      onClick={() => setVisibility(opt.value)}
                      className={cn(
                        "rounded-[20px] border p-3 text-left transition-all cursor-pointer",
                        selected
                          ? "border-[#1C1B1F] bg-[#FAF7F3] ring-2 ring-[#1C1B1F]/10"
                          : "border-[#E8E1D9] bg-white hover:bg-[#FAF8F5]",
                      )}
                    >
                      <span
                        className={cn(
                          "inline-block rounded-full px-2.5 py-0.5 text-[11px] font-bold",
                          opt.pillBg,
                          opt.pillText,
                        )}
                      >
                        {opt.shortLabel}
                      </span>
                      <p className="mt-1.5 text-[11px] leading-snug text-[#6E6A75]">
                        {opt.description}
                      </p>
                    </button>
                  );
                })}
              </div>
            </div>

            {/* Sneaky Switch */}
            <div className="flex items-center justify-between gap-4 rounded-[22px] bg-[#F5F2FE] px-4 py-3.5 border border-[#D8D1F8]/70">
              <div className="space-y-0.5">
                <p className="inline-flex items-center gap-1.5 text-sm font-bold text-[#35266B]">
                  <EyeOff className="size-4" />
                  Modo Sneaky
                </p>
                <p className="text-xs leading-snug text-[#5C4E8E]">
                  Oculta el pin a otros usuarios hasta que pasen a menos de 150 m. Nunca aparece en tu perfil público.
                </p>
              </div>
              <Switch
                checked={isSneaky}
                onCheckedChange={setIsSneaky}
                aria-label="Activar modo sneaky"
              />
            </div>

            {/* Photos Section: In-App Camera + Gallery + Primary Selector */}
            <div className="space-y-3">
              <div className="flex items-center justify-between">
                <Label>Fotos ({totalImagesCount}/{MAX_IMAGES})</Label>
                <span className="text-[11px] text-[#6E6A75]">
                  Tocá una foto para elegirla principal
                </span>
              </div>

              <div className="grid grid-cols-2 gap-2.5">
                <Button
                  type="button"
                  variant="sand"
                  size="sm"
                  disabled={totalImagesCount >= MAX_IMAGES && !newInApp}
                  onClick={() => setCameraOpen(true)}
                  className="h-11 rounded-2xl"
                >
                  <Camera className="size-4 text-[#F2647D]" />
                  {newInApp ? "Reemplazar en app" : "Cámara en app"}
                </Button>

                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  disabled={totalImagesCount >= MAX_IMAGES}
                  onClick={() => galleryInputRef.current?.click()}
                  className="h-11 rounded-2xl"
                >
                  <ImagePlus className="size-4 text-[#1C1B1F]" />
                  Galería (múltiple)
                </Button>
              </div>

              <input
                ref={galleryInputRef}
                type="file"
                accept="image/jpeg,image/png,image/webp,image/gif,image/*"
                multiple
                className="hidden"
                onChange={handleGallerySelected}
              />

              {/* Staged & Existing Photos Grid */}
              {totalImagesCount > 0 && (
                <div className="grid grid-cols-3 gap-2.5 pt-1">
                  {keptExistingImages.map((img) => {
                    const isPrimary = effectivePrimaryKey === `existing:${img.id}`;
                    return (
                      <div
                        key={img.id}
                        className={cn(
                          "group relative aspect-square overflow-hidden rounded-2xl border-2 bg-[#F3ECE4]",
                          isPrimary ? "border-[#F2647D]" : "border-transparent",
                        )}
                      >
                        <button
                          type="button"
                          onClick={() =>
                            setPrimarySelection({ kind: "existing", id: img.id })
                          }
                          className="h-full w-full cursor-pointer"
                          title="Elegir como foto principal"
                        >
                          <AuthorizedImage
                            url={img.url}
                            alt="Foto de la nota"
                            className="h-full w-full"
                          />
                        </button>

                        <span className="pointer-events-none absolute bottom-1.5 left-1.5 rounded-full bg-black/65 px-2 py-0.5 text-[10px] font-semibold text-white backdrop-blur-xs">
                          {img.origin === "in_app" ? "En app" : "Galería"}
                        </span>

                        {isPrimary && (
                          <span className="pointer-events-none absolute top-1.5 left-1.5 inline-flex items-center gap-0.5 rounded-full bg-[#F2647D] px-2 py-0.5 text-[10px] font-bold text-white shadow">
                            <Star className="size-2.5 fill-current" />
                            Principal
                          </span>
                        )}

                        <button
                          type="button"
                          onClick={() => removeExistingImage(img.id)}
                          aria-label="Quitar foto"
                          className="absolute top-1.5 right-1.5 flex size-6 items-center justify-center rounded-full bg-black/65 text-white hover:bg-red-500 cursor-pointer"
                        >
                          <Trash2 className="size-3" />
                        </button>
                      </div>
                    );
                  })}

                  {orderedNewImages.map((img) => {
                    const isPrimary = effectivePrimaryKey === `new:${img.localId}`;
                    return (
                      <div
                        key={img.localId}
                        className={cn(
                          "group relative aspect-square overflow-hidden rounded-2xl border-2 bg-[#F3ECE4]",
                          isPrimary ? "border-[#F2647D]" : "border-transparent",
                        )}
                      >
                        <button
                          type="button"
                          onClick={() =>
                            setPrimarySelection({
                              kind: "new",
                              localId: img.localId,
                            })
                          }
                          className="h-full w-full cursor-pointer"
                          title="Elegir como foto principal"
                        >
                          <img
                            src={img.previewUrl}
                            alt="Vista previa"
                            className="h-full w-full object-cover"
                          />
                        </button>

                        <span className="pointer-events-none absolute bottom-1.5 left-1.5 rounded-full bg-black/65 px-2 py-0.5 text-[10px] font-semibold text-white backdrop-blur-xs">
                          {img.origin === "in_app" ? "En app" : "Galería"}
                        </span>

                        {isPrimary && (
                          <span className="pointer-events-none absolute top-1.5 left-1.5 inline-flex items-center gap-0.5 rounded-full bg-[#F2647D] px-2 py-0.5 text-[10px] font-bold text-white shadow">
                            <Star className="size-2.5 fill-current" />
                            Principal
                          </span>
                        )}

                        <button
                          type="button"
                          onClick={() => removeNewImage(img.localId)}
                          aria-label="Quitar foto nueva"
                          className="absolute top-1.5 right-1.5 flex size-6 items-center justify-center rounded-full bg-black/65 text-white hover:bg-red-500 cursor-pointer"
                        >
                          <Trash2 className="size-3" />
                        </button>
                      </div>
                    );
                  })}
                </div>
              )}
            </div>

            {/* Audio Recorder */}
            <AudioRecorder
              audioFile={audioFile}
              onChange={(file) => {
                setAudioFile(file);
                if (file) setRemoveExistingAudio(false);
              }}
              existingAudioLabel={
                hasExistingAudio ? "Audio actual adjunto (.m4a)" : null
              }
              onRemoveExisting={
                hasExistingAudio
                  ? () => setRemoveExistingAudio(true)
                  : undefined
              }
            />
          </div>

          {/* Sticky Submit Footer */}
          <div className="pb-safe border-t border-[#EFE8E0] bg-white px-5 pt-3">
            <Button
              type="submit"
              variant="coral"
              size="lg"
              disabled={submitting}
              className="w-full"
            >
              {submitting && <Loader2 className="size-4 animate-spin" />}
              {mode === "create" ? "Publicar nota" : "Guardar cambios"}
            </Button>
          </div>
        </form>
      </EditorialSheet>

      {cameraOpen && (
        <InAppCameraCapture
          onCapture={handleCameraCaptured}
          onClose={() => setCameraOpen(false)}
        />
      )}
    </>
  );
}
