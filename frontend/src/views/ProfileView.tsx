import { useCallback, useEffect, useRef, useState } from "react";
import {
  ArrowLeft,
  Calendar,
  Check,
  EyeOff,
  Headphones,
  Loader2,
  Lock,
  LogOut,
  MapPin,
  Pencil,
  UserCheck,
  UserMinus,
  UserPlus,
  X,
} from "lucide-react";
import { toast } from "sonner";
import * as usersApi from "@/api/users";
import * as friendsApi from "@/api/friends";
import { getFriendlyErrorMessage } from "@/api/client";
import { useAuth } from "@/context/AuthContext";
import { useLocation } from "@/context/LocationContext";
import { EditorialAvatar } from "@/components/ui/avatar";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import { Label } from "@/components/ui/label";
import { AnimatedCounter } from "@/components/rareui/animated-counter";
import { AuthorizedImage } from "@/components/media/AuthorizedImage";
import {
  AirNotesMap,
  type AirNotesMapHandle,
} from "@/components/map/AirNotesMap";
import {
  formatDistanceShort,
  formatRelativeTime,
  formatTimeOnPlatform,
} from "@/lib/geo";
import { VISIBILITY_META } from "@/lib/note-labels";
import { trace } from "@/lib/tracer";
import { cn } from "@/lib/utils";
import type { NotePinDTO, UserProfileDTO } from "@/types/api";

export interface ProfileViewProps {
  /** If omitted or equal to current user ID, renders own profile. */
  userId?: string;
  refreshVersion: number;
  onOpenPin: (pin: NotePinDTO) => void;
  onCloseOverlay?: () => void;
  onFriendshipChanged?: () => void;
}

export function ProfileView({
  userId,
  refreshVersion,
  onOpenPin,
  onCloseOverlay,
  onFriendshipChanged,
}: ProfileViewProps) {
  const { user: authUser, logout, refreshUser } = useAuth();
  const { location } = useLocation();
  const mapRef = useRef<AirNotesMapHandle | null>(null);

  const isOwnProfile = !userId || userId === authUser?.id;
  const targetUserId = isOwnProfile ? authUser?.id : userId;

  const [profile, setProfile] = useState<UserProfileDTO | null>(
    isOwnProfile ? authUser : null,
  );
  const [notes, setNotes] = useState<NotePinDTO[]>([]);
  const [loading, setLoading] = useState(true);
  const [friendBusy, setFriendBusy] = useState(false);

  // Edit profile state (own profile)
  const [editing, setEditing] = useState(false);
  const [displayName, setDisplayName] = useState("");
  const [bio, setBio] = useState("");
  const [savingProfile, setSavingProfile] = useState(false);
  const lastFittedNoteIdsRef = useRef<string>("");

  useEffect(() => {
    trace("screen:profile_mount", {
      isOwnProfile,
      targetUserId: targetUserId ?? null,
    });
    return () => {
      trace("screen:profile_unmount", {
        isOwnProfile,
        targetUserId: targetUserId ?? null,
      });
    };
  }, [isOwnProfile, targetUserId]);

  const loadProfileData = useCallback(async () => {
    if (!targetUserId) return;
    setLoading(true);
    try {
      const [loadedProfile, loadedNotes] = await Promise.all([
        isOwnProfile ? usersApi.getMe() : usersApi.getUserProfile(targetUserId),
        usersApi.getUserNotes(targetUserId, location),
      ]);
      setProfile(loadedProfile);
      setNotes(loadedNotes);
      trace("screen:profile_loaded", {
        isOwnProfile,
        targetUserId,
        notesCount: loadedNotes.length,
        friendsCount: loadedProfile.friends_count,
      });
    } catch (err) {
      toast.error(getFriendlyErrorMessage(err));
    } finally {
      setLoading(false);
    }
  }, [targetUserId, isOwnProfile, location]);

  useEffect(() => {
    void loadProfileData();
  }, [loadProfileData, refreshVersion]);

  useEffect(() => {
    const signature = notes.map((n) => n.id).join(",");
    if (notes.length > 0 && mapRef.current && signature !== lastFittedNoteIdsRef.current) {
      lastFittedNoteIdsRef.current = signature;
      const timer = window.setTimeout(() => {
        mapRef.current?.fitToPins(notes);
      }, 280);
      return () => window.clearTimeout(timer);
    }
  }, [notes]);

  const handleSaveProfile = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!displayName.trim()) {
      toast.error("El nombre visible es obligatorio.");
      return;
    }
    setSavingProfile(true);
    try {
      const updated = await usersApi.updateMe({
        display_name: displayName.trim(),
        bio: bio.trim(),
      });
      setProfile(updated);
      await refreshUser();
      setEditing(false);
      toast.success("Perfil actualizado");
    } catch (err) {
      toast.error(getFriendlyErrorMessage(err));
    } finally {
      setSavingProfile(false);
    }
  };

  const handleFriendAction = async (overrideAction?: "reject_incoming") => {
    if (!profile || profile.is_self || friendBusy) return;
    setFriendBusy(true);
    try {
      if (overrideAction === "reject_incoming") {
        const pending = await friendsApi.listPendingRequests();
        const req = pending.incoming.find((r) => r.requester_id === profile.id);
        if (req) {
          await friendsApi.rejectFriendRequest(req.id);
          toast.success("Solicitud rechazada");
        }
      } else if (profile.friendship_status === "none") {
        await friendsApi.sendFriendRequest(profile.id);
        toast.success(`Solicitud enviada a @${profile.username}`);
      } else if (profile.friendship_status === "pending_received") {
        const pending = await friendsApi.listPendingRequests();
        const req = pending.incoming.find((r) => r.requester_id === profile.id);
        if (req) {
          await friendsApi.acceptFriendRequest(req.id);
          toast.success(`Ahora son amigos con @${profile.username}`);
        }
      } else if (profile.friendship_status === "pending_sent") {
        const pending = await friendsApi.listPendingRequests();
        const req = pending.outgoing.find((r) => r.addressee_id === profile.id);
        if (req) {
          await friendsApi.rejectFriendRequest(req.id);
          toast.success("Solicitud cancelada");
        }
      } else if (profile.friendship_status === "accepted") {
        await friendsApi.removeFriend(profile.id);
        toast.success(`Dejaste de ser amigo de @${profile.username}`);
      }
      await loadProfileData();
      onFriendshipChanged?.();
    } catch (err) {
      toast.error(getFriendlyErrorMessage(err));
    } finally {
      setFriendBusy(false);
    }
  };

  return (
    <div className="flex h-full flex-col bg-[#FAF8F5]">
      {/* Sticky Top Bar */}
      <div className="pt-safe flex items-center justify-between border-b border-[#EFE8E0] bg-white/95 px-5 py-3.5 backdrop-blur-md">
        <div className="flex items-center gap-3">
          {onCloseOverlay && (
            <button
              type="button"
              onClick={onCloseOverlay}
              aria-label="Volver"
              className="flex size-9 items-center justify-center rounded-full bg-[#F3ECE4] text-[#1C1B1F] hover:bg-[#E8DDD0] cursor-pointer"
            >
              <ArrowLeft className="size-4" />
            </button>
          )}
          <div>
            <p className="text-[11px] font-semibold uppercase tracking-wider text-[#6E6A75]">
              {isOwnProfile ? "Tu espacio" : "Perfil de explorador"}
            </p>
            <h1 className="font-editorial text-xl font-semibold text-[#1C1B1F]">
              {profile ? `@${profile.username}` : "Perfil"}
            </h1>
          </div>
        </div>

        {isOwnProfile && (
          <div className="flex items-center gap-2">
            <button
              type="button"
              onClick={() => {
                if (!editing && profile) {
                  setDisplayName(profile.display_name);
                  setBio(profile.bio);
                }
                setEditing((v) => !v);
              }}
              aria-label="Editar perfil"
              className="flex size-9 items-center justify-center rounded-full bg-[#F3ECE4] text-[#1C1B1F] hover:bg-[#E8DDD0] cursor-pointer"
            >
              {editing ? <X className="size-4" /> : <Pencil className="size-4" />}
            </button>
            <button
              type="button"
              onClick={logout}
              aria-label="Cerrar sesión"
              title="Cerrar sesión"
              className="flex size-9 items-center justify-center rounded-full bg-[#FFF2F5] text-[#D63F5B] hover:bg-[#FCE3E8] cursor-pointer"
            >
              <LogOut className="size-4" />
            </button>
          </div>
        )}
      </div>

      {/* Scrollable Content */}
      <div
        className={cn(
          "flex-1 overflow-y-auto px-5 pt-5",
          onCloseOverlay ? "pb-10" : "pb-28",
        )}
      >
        {loading && !profile ? (
          <div className="flex flex-col items-center justify-center py-20 gap-3">
            <Loader2 className="size-7 animate-spin text-[#F2647D]" />
            <p className="text-xs font-medium text-[#6E6A75]">
              Cargando perfil...
            </p>
          </div>
        ) : profile ? (
          <div className="mx-auto max-w-[560px] space-y-5">
            {/* Editorial Identity Card */}
            <div className="rounded-[28px] border border-[#EAE2D8] bg-white p-5 shadow-xs">
              <div className="flex items-start gap-4">
                <EditorialAvatar
                  name={profile.display_name}
                  seed={profile.id}
                  size="lg"
                />
                <div className="min-w-0 flex-1">
                  <h2 className="font-editorial text-2xl leading-tight font-semibold text-[#1C1B1F] truncate">
                    {profile.display_name}
                  </h2>
                  <p className="text-xs font-semibold text-[#6E6A75]">
                    @{profile.username}
                  </p>
                  {profile.bio && !editing && (
                    <p className="mt-2 text-sm leading-relaxed text-[#524E58] whitespace-pre-wrap">
                      {profile.bio}
                    </p>
                  )}
                </div>
              </div>

              {/* Other-User Friendship CTA */}
              {!profile.is_self && (
                <div className="mt-4 flex items-center gap-2">
                  <Button
                    type="button"
                    disabled={friendBusy}
                    onClick={() => void handleFriendAction()}
                    variant={
                      profile.friendship_status === "none" ||
                      profile.friendship_status === "pending_received"
                        ? "coral"
                        : profile.friendship_status === "accepted"
                          ? "sand"
                          : "outline"
                    }
                    size="sm"
                    className="flex-1"
                  >
                    {friendBusy ? (
                      <Loader2 className="size-4 animate-spin" />
                    ) : profile.friendship_status === "none" ? (
                      <>
                        <UserPlus className="size-4" />
                        Agregar amigo
                      </>
                    ) : profile.friendship_status === "pending_sent" ? (
                      <>
                        <X className="size-4" />
                        Solicitud enviada (cancelar)
                      </>
                    ) : profile.friendship_status === "pending_received" ? (
                      <>
                        <Check className="size-4" />
                        Aceptar solicitud
                      </>
                    ) : (
                      <>
                        <UserCheck className="size-4 text-[#14474A]" />
                        Amigos · Quitar amistad
                        <UserMinus className="ml-1 size-3.5 text-[#6E6A75]" />
                      </>
                    )}
                  </Button>

                  {profile.friendship_status === "pending_received" && (
                    <Button
                      type="button"
                      disabled={friendBusy}
                      variant="sand"
                      size="sm"
                      onClick={() => void handleFriendAction("reject_incoming")}
                    >
                      <X className="size-4" />
                      Rechazar
                    </Button>
                  )}
                </div>
              )}

              {/* Inline Edit Profile Form */}
              {editing && isOwnProfile && (
                <form
                  onSubmit={(e) => void handleSaveProfile(e)}
                  className="mt-4 space-y-3 border-t border-[#EFE8E0] pt-4"
                >
                  <div className="space-y-1">
                    <Label htmlFor="edit-display-name">Nombre visible</Label>
                    <Input
                      id="edit-display-name"
                      value={displayName}
                      onChange={(e) => setDisplayName(e.target.value)}
                      maxLength={80}
                      required
                    />
                  </div>
                  <div className="space-y-1">
                    <Label htmlFor="edit-bio">Bio</Label>
                    <Textarea
                      id="edit-bio"
                      value={bio}
                      onChange={(e) => setBio(e.target.value)}
                      maxLength={500}
                      rows={3}
                      placeholder="Contá un poco sobre vos..."
                    />
                  </div>
                  <div className="flex justify-end gap-2">
                    <Button
                      type="button"
                      variant="ghost"
                      size="sm"
                      onClick={() => setEditing(false)}
                    >
                      Cancelar
                    </Button>
                    <Button
                      type="submit"
                      variant="coral"
                      size="sm"
                      disabled={savingProfile}
                    >
                      {savingProfile && (
                        <Loader2 className="size-3.5 animate-spin" />
                      )}
                      Guardar cambios
                    </Button>
                  </div>
                </form>
              )}

              {/* Stats Row with RareUI AnimatedCounter */}
              <div className="mt-5 grid grid-cols-3 gap-2.5">
                <div className="rounded-2xl bg-[#B9EAEB]/45 px-3 py-3 text-center">
                  <div className="text-xl font-extrabold text-[#14474A]">
                    <AnimatedCounter value={profile.notes_count} />
                  </div>
                  <p className="mt-0.5 text-[11px] font-semibold text-[#14474A]/80">
                    Notas
                  </p>
                </div>

                <div className="rounded-2xl bg-[#D8D1F8]/55 px-3 py-3 text-center">
                  <div className="text-xl font-extrabold text-[#35266B]">
                    <AnimatedCounter value={profile.friends_count} />
                  </div>
                  <p className="mt-0.5 text-[11px] font-semibold text-[#35266B]/80">
                    Amigos
                  </p>
                </div>

                <div className="rounded-2xl bg-[#F3ECE4] px-3 py-3 text-center">
                  <div className="flex items-center justify-center gap-1 text-sm font-extrabold text-[#4D4137] h-7">
                    <Calendar className="size-3.5 text-[#F2647D]" />
                    <span className="truncate">
                      {formatTimeOnPlatform(profile.created_at)}
                    </span>
                  </div>
                  <p className="mt-0.5 text-[11px] font-semibold text-[#6E6A75]">
                    En AirNotes
                  </p>
                </div>
              </div>
            </div>

            {/* Embedded Profile Map */}
            <div className="space-y-2">
              <div className="flex items-center justify-between px-1">
                <h3 className="font-editorial text-lg font-semibold text-[#1C1B1F]">
                  Mapa de notas
                </h3>
                <span className="text-xs font-medium text-[#6E6A75]">
                  {notes.length} {notes.length === 1 ? "pin" : "pines"}
                </span>
              </div>

              <div className="h-[220px] w-full overflow-hidden rounded-[26px] border border-[#E8E1D9] bg-[#F3ECE4] shadow-xs">
                <AirNotesMap
                  ref={mapRef}
                  mapId={isOwnProfile ? "profile-own" : "profile-other"}
                  pins={notes}
                  userLocation={location}
                  showProximityRing={false}
                  initialCenter={
                    notes[0]
                      ? {
                          latitude: notes[0].latitude,
                          longitude: notes[0].longitude,
                        }
                      : location
                  }
                  initialZoom={12}
                  onPinClick={onOpenPin}
                />
              </div>
            </div>

            {/* Notes List */}
            <div className="space-y-2.5">
              <h3 className="px-1 font-editorial text-lg font-semibold text-[#1C1B1F]">
                {isOwnProfile ? "Todas tus notas" : "Notas visibles"}
              </h3>

              {notes.length === 0 ? (
                <div className="rounded-[24px] border border-dashed border-[#DDD3C7] bg-white px-6 py-10 text-center">
                  <MapPin className="mx-auto mb-2 size-7 text-[#F2647D]/70" />
                  <p className="font-editorial text-base font-semibold text-[#1C1B1F]">
                    {isOwnProfile
                      ? "Todavía no dejaste ninguna nota"
                      : "Sin notas visibles por ahora"}
                  </p>
                  <p className="mt-1 text-xs text-[#6E6A75]">
                    {isOwnProfile
                      ? "Volvé al mapa y tocá «Nueva nota» para fijar tu primer recuerdo."
                      : "Las notas privadas y sneaky nunca aparecen en perfiles ajenos."}
                  </p>
                </div>
              ) : (
                <div className="space-y-2.5">
                  {notes.map((pin) => {
                    const vis = VISIBILITY_META[pin.visibility];
                    const primaryImg =
                      pin.images?.find((i) => i.is_primary) ?? pin.images?.[0];

                    return (
                      <button
                        key={pin.id}
                        type="button"
                        onClick={() => onOpenPin(pin)}
                        className="flex w-full items-center gap-3.5 rounded-[24px] border border-[#EAE2D8] bg-white p-3 text-left shadow-xs transition-all hover:border-[#D6C9B8] hover:shadow-sm active:scale-[0.99] cursor-pointer"
                      >
                        {/* Thumbnail or Lock Badge */}
                        <div className="relative size-16 shrink-0 overflow-hidden rounded-2xl bg-[#F3ECE4]">
                          {!pin.is_unlocked ? (
                            <div className="flex h-full w-full items-center justify-center bg-[#D8D1F8]/65 text-[#35266B]">
                              <Lock className="size-6" />
                            </div>
                          ) : primaryImg ? (
                            <AuthorizedImage
                              url={primaryImg.url}
                              lat={location.latitude}
                              lng={location.longitude}
                              alt={pin.title ?? "Nota"}
                              className="h-full w-full"
                            />
                          ) : (
                            <div className="flex h-full w-full items-center justify-center bg-gradient-to-br from-[#F3ECE4] to-[#B9EAEB]/60 text-[#1C1B1F]">
                              <MapPin className="size-5 text-[#F2647D]" />
                            </div>
                          )}
                        </div>

                        <div className="min-w-0 flex-1">
                          <div className="flex items-center gap-1.5 flex-wrap">
                            <span
                              className={cn(
                                "rounded-full px-2 py-0.5 text-[10px] font-bold",
                                vis.pillBg,
                                vis.pillText,
                              )}
                            >
                              {vis.shortLabel}
                            </span>
                            {pin.is_sneaky && (
                              <span className="inline-flex items-center gap-0.5 rounded-full bg-[#D8D1F8] px-2 py-0.5 text-[10px] font-bold text-[#35266B]">
                                <EyeOff className="size-2.5" />
                                Sneaky
                              </span>
                            )}
                            {pin.is_unlocked && pin.audio && (
                              <span className="inline-flex items-center gap-0.5 rounded-full bg-[#F3ECE4] px-2 py-0.5 text-[10px] font-semibold text-[#4D4137]">
                                <Headphones className="size-2.5 text-[#F2647D]" />
                                Audio
                              </span>
                            )}
                          </div>

                          <p className="mt-1 truncate font-editorial text-base font-semibold text-[#1C1B1F]">
                            {pin.is_unlocked
                              ? pin.title
                              : "Nota bloqueada por distancia"}
                          </p>

                          <p className="mt-0.5 text-[11px] text-[#6E6A75]">
                            {pin.distance_meters !== undefined
                              ? `${formatDistanceShort(pin.distance_meters)} · `
                              : ""}
                            {formatRelativeTime(pin.created_at)}
                          </p>
                        </div>
                      </button>
                    );
                  })}
                </div>
              )}
            </div>
          </div>
        ) : null}
      </div>
    </div>
  );
}
