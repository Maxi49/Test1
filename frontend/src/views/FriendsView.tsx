import { useCallback, useEffect, useState } from "react";
import {
  Check,
  Clock,
  Loader2,
  Search,
  UserCheck,
  UserPlus,
  Users,
  X,
} from "lucide-react";
import { toast } from "sonner";
import * as usersApi from "@/api/users";
import * as friendsApi from "@/api/friends";
import { getFriendlyErrorMessage } from "@/api/client";
import { EditorialAvatar } from "@/components/ui/avatar";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { DeleteButton } from "@/components/rareui/delete-button";
import { trace } from "@/lib/tracer";
import type {
  FriendDTO,
  PendingRequestsDTO,
  UserSearchResultDTO,
} from "@/types/api";

export interface FriendsViewProps {
  refreshVersion: number;
  onOpenUserProfile: (userId: string) => void;
  onPendingCountChange: (count: number) => void;
  onFriendshipChanged: () => void;
}

export function FriendsView({
  refreshVersion,
  onOpenUserProfile,
  onPendingCountChange,
  onFriendshipChanged,
}: FriendsViewProps) {
  const [query, setQuery] = useState("");
  const [searching, setSearching] = useState(false);
  const [results, setResults] = useState<UserSearchResultDTO[]>([]);

  const [friends, setFriends] = useState<FriendDTO[]>([]);
  const [pending, setPending] = useState<PendingRequestsDTO>({
    incoming: [],
    outgoing: [],
  });
  const [loadingLists, setLoadingLists] = useState(true);
  const [busyId, setBusyId] = useState<string | null>(null);

  useEffect(() => {
    trace("screen:friends_mount");
    return () => {
      trace("screen:friends_unmount");
    };
  }, []);

  const loadFriendsAndRequests = useCallback(async () => {
    setLoadingLists(true);
    try {
      const [friendList, pendingData] = await Promise.all([
        friendsApi.listFriends(),
        friendsApi.listPendingRequests(),
      ]);
      setFriends(friendList);
      setPending(pendingData);
      onPendingCountChange(pendingData.incoming.length);
      trace("screen:friends_loaded", {
        friendsCount: friendList.length,
        incomingCount: pendingData.incoming.length,
        outgoingCount: pendingData.outgoing.length,
      });
    } catch (err) {
      toast.error(getFriendlyErrorMessage(err));
    } finally {
      setLoadingLists(false);
    }
  }, [onPendingCountChange]);

  useEffect(() => {
    void loadFriendsAndRequests();
  }, [loadFriendsAndRequests, refreshVersion]);

  // Debounced user search with cancellation guard against out-of-order responses
  useEffect(() => {
    const trimmed = query.trim();
    if (!trimmed) {
      setResults([]);
      setSearching(false);
      return;
    }

    let cancelled = false;
    setSearching(true);
    const timer = window.setTimeout(() => {
      usersApi
        .searchUsers(trimmed)
        .then((res) => {
          if (!cancelled) setResults(res);
        })
        .catch((err) => {
          if (!cancelled) toast.error(getFriendlyErrorMessage(err));
        })
        .finally(() => {
          if (!cancelled) setSearching(false);
        });
    }, 300);

    return () => {
      cancelled = true;
      window.clearTimeout(timer);
    };
  }, [query]);

  const refreshSearchIfActive = async () => {
    const trimmed = query.trim();
    if (!trimmed) return;
    try {
      const res = await usersApi.searchUsers(trimmed);
      setResults(res);
    } catch {
      // Ignore silent refresh failure
    }
  };

  const handleSendRequest = async (targetUser: UserSearchResultDTO) => {
    setBusyId(targetUser.id);
    try {
      await friendsApi.sendFriendRequest(targetUser.id);
      toast.success(`Solicitud enviada a @${targetUser.username}`);
      await Promise.all([loadFriendsAndRequests(), refreshSearchIfActive()]);
      onFriendshipChanged();
    } catch (err) {
      toast.error(getFriendlyErrorMessage(err));
    } finally {
      setBusyId(null);
    }
  };

  const handleAccept = async (requestId: string, username: string) => {
    setBusyId(requestId);
    try {
      await friendsApi.acceptFriendRequest(requestId);
      toast.success(`¡Ahora sos amigo de @${username}!`);
      await Promise.all([loadFriendsAndRequests(), refreshSearchIfActive()]);
      onFriendshipChanged();
    } catch (err) {
      toast.error(getFriendlyErrorMessage(err));
    } finally {
      setBusyId(null);
    }
  };

  const handleReject = async (requestId: string, isOutgoing: boolean) => {
    setBusyId(requestId);
    try {
      await friendsApi.rejectFriendRequest(requestId);
      toast.success(isOutgoing ? "Solicitud cancelada" : "Solicitud rechazada");
      await Promise.all([loadFriendsAndRequests(), refreshSearchIfActive()]);
      onFriendshipChanged();
    } catch (err) {
      toast.error(getFriendlyErrorMessage(err));
    } finally {
      setBusyId(null);
    }
  };

  const handleRemoveFriend = async (friend: FriendDTO) => {
    try {
      await friendsApi.removeFriend(friend.id);
      toast.success(`@${friend.username} ya no está en tus amigos`);
      await Promise.all([loadFriendsAndRequests(), refreshSearchIfActive()]);
      onFriendshipChanged();
    } catch (err) {
      toast.error(getFriendlyErrorMessage(err));
    }
  };

  const resolveIncomingRequestId = async (
    targetUserId: string,
  ): Promise<string | null> => {
    const existing = pending.incoming.find((r) => r.requester_id === targetUserId);
    if (existing) return existing.id;
    try {
      const latest = await friendsApi.listPendingRequests();
      setPending(latest);
      onPendingCountChange(latest.incoming.length);
      return latest.incoming.find((r) => r.requester_id === targetUserId)?.id ?? null;
    } catch {
      return null;
    }
  };

  const handleAcceptFromSearch = async (targetUserId: string, username: string) => {
    setBusyId(targetUserId);
    try {
      const requestId = await resolveIncomingRequestId(targetUserId);
      if (!requestId) {
        onOpenUserProfile(targetUserId);
        return;
      }
      await friendsApi.acceptFriendRequest(requestId);
      toast.success(`¡Ahora sos amigo de @${username}!`);
      await Promise.all([loadFriendsAndRequests(), refreshSearchIfActive()]);
      onFriendshipChanged();
    } catch (err) {
      toast.error(getFriendlyErrorMessage(err));
    } finally {
      setBusyId(null);
    }
  };

  const handleRejectFromSearch = async (targetUserId: string) => {
    setBusyId(targetUserId);
    try {
      const requestId = await resolveIncomingRequestId(targetUserId);
      if (!requestId) {
        onOpenUserProfile(targetUserId);
        return;
      }
      await friendsApi.rejectFriendRequest(requestId);
      toast.success("Solicitud rechazada");
      await Promise.all([loadFriendsAndRequests(), refreshSearchIfActive()]);
      onFriendshipChanged();
    } catch (err) {
      toast.error(getFriendlyErrorMessage(err));
    } finally {
      setBusyId(null);
    }
  };

  return (
    <div className="flex h-full flex-col bg-[#FAF8F5]">
      {/* Sticky Header */}
      <div className="pt-safe border-b border-[#EFE8E0] bg-white/95 px-5 py-3.5 backdrop-blur-md">
        <p className="text-[11px] font-semibold uppercase tracking-wider text-[#6E6A75]">
          Comunidad
        </p>
        <h1 className="font-editorial text-2xl font-semibold text-[#1C1B1F]">
          Amigos
        </h1>

        {/* Search Input */}
        <div className="relative mt-3">
          <Search className="pointer-events-none absolute top-1/2 left-3.5 size-4 -translate-y-1/2 text-[#9A949E]" />
          <Input
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="Buscar por nombre o @usuario..."
            className="pl-10 pr-10"
          />
          {query && (
            <button
              type="button"
              onClick={() => setQuery("")}
              aria-label="Limpiar búsqueda"
              className="absolute top-1/2 right-3 -translate-y-1/2 text-[#9A949E] hover:text-[#1C1B1F] cursor-pointer"
            >
              <X className="size-4" />
            </button>
          )}
        </div>
      </div>

      {/* Scrollable Body */}
      <div className="flex-1 overflow-y-auto px-5 pt-4 pb-28">
        <div className="mx-auto max-w-[560px] space-y-6">
          {/* Search Results */}
          {query.trim().length > 0 && (
            <section className="space-y-2.5">
              <div className="flex items-center justify-between px-1">
                <h2 className="font-editorial text-lg font-semibold text-[#1C1B1F]">
                  Resultados
                </h2>
                {searching && (
                  <Loader2 className="size-4 animate-spin text-[#F2647D]" />
                )}
              </div>

              {!searching && results.length === 0 ? (
                <div className="rounded-[22px] border border-dashed border-[#DDD3C7] bg-white px-5 py-6 text-center text-xs text-[#6E6A75]">
                  No encontramos usuarios para «{query.trim()}».
                </div>
              ) : (
                <div className="space-y-2">
                  {results.map((u) => (
                    <div
                      key={u.id}
                      className="flex items-center justify-between gap-3 rounded-[22px] border border-[#EAE2D8] bg-white p-3 shadow-xs"
                    >
                      <button
                        type="button"
                        onClick={() => onOpenUserProfile(u.id)}
                        className="flex min-w-0 flex-1 items-center gap-3 text-left cursor-pointer"
                      >
                        <EditorialAvatar
                          name={u.display_name}
                          seed={u.id}
                          size="md"
                        />
                        <div className="min-w-0">
                          <p className="truncate text-sm font-bold text-[#1C1B1F]">
                            {u.display_name}
                          </p>
                          <p className="truncate text-xs text-[#6E6A75]">
                            @{u.username}
                          </p>
                        </div>
                      </button>

                      {u.friendship_status === "none" && (
                        <Button
                          type="button"
                          size="sm"
                          variant="coral"
                          disabled={busyId === u.id}
                          onClick={() => void handleSendRequest(u)}
                        >
                          <UserPlus className="size-3.5" />
                          Agregar
                        </Button>
                      )}

                      {u.friendship_status === "pending_sent" && (
                        <span className="inline-flex items-center gap-1 rounded-full bg-[#F3ECE4] px-3 py-1.5 text-xs font-semibold text-[#6E6A75]">
                          <Clock className="size-3" />
                          Pendiente
                        </span>
                      )}

                      {u.friendship_status === "pending_received" && (
                        <div className="flex shrink-0 items-center gap-1.5">
                          <Button
                            type="button"
                            size="sm"
                            variant="mint"
                            disabled={busyId === u.id}
                            onClick={() =>
                              void handleAcceptFromSearch(u.id, u.username)
                            }
                          >
                            <Check className="size-3.5" />
                            Aceptar
                          </Button>
                          <Button
                            type="button"
                            size="icon-sm"
                            variant="sand"
                            disabled={busyId === u.id}
                            aria-label={`Rechazar solicitud de ${u.username}`}
                            onClick={() => void handleRejectFromSearch(u.id)}
                          >
                            <X className="size-4" />
                          </Button>
                        </div>
                      )}

                      {u.friendship_status === "accepted" && (
                        <span className="inline-flex items-center gap-1 rounded-full bg-[#B9EAEB]/70 px-3 py-1.5 text-xs font-bold text-[#14474A]">
                          <UserCheck className="size-3.5" />
                          Amigos
                        </span>
                      )}
                    </div>
                  ))}
                </div>
              )}
            </section>
          )}

          {/* Pending Requests (Incoming & Outgoing) */}
          {(pending.incoming.length > 0 || pending.outgoing.length > 0) && (
            <section className="space-y-3">
              <h2 className="px-1 font-editorial text-lg font-semibold text-[#1C1B1F]">
                Solicitudes pendientes
              </h2>

              {pending.incoming.length > 0 && (
                <div className="space-y-2">
                  <p className="px-1 text-[11px] font-bold uppercase tracking-wider text-[#F2647D]">
                    Recibidas ({pending.incoming.length})
                  </p>
                  {pending.incoming.map((req) => (
                    <div
                      key={req.id}
                      className="flex items-center justify-between gap-2.5 rounded-[22px] border border-[#F2647D]/25 bg-white p-3 shadow-xs"
                    >
                      <button
                        type="button"
                        onClick={() => onOpenUserProfile(req.user.id)}
                        className="flex min-w-0 flex-1 items-center gap-3 text-left cursor-pointer"
                      >
                        <EditorialAvatar
                          name={req.user.display_name}
                          seed={req.user.id}
                          size="md"
                        />
                        <div className="min-w-0">
                          <p className="truncate text-sm font-bold text-[#1C1B1F]">
                            {req.user.display_name}
                          </p>
                          <p className="truncate text-xs text-[#6E6A75]">
                            @{req.user.username}
                          </p>
                        </div>
                      </button>

                      <div className="flex shrink-0 items-center gap-1.5">
                        <Button
                          type="button"
                          size="sm"
                          variant="coral"
                          disabled={busyId === req.id}
                          onClick={() =>
                            void handleAccept(req.id, req.user.username)
                          }
                        >
                          <Check className="size-3.5" />
                          Aceptar
                        </Button>
                        <Button
                          type="button"
                          size="icon-sm"
                          variant="sand"
                          disabled={busyId === req.id}
                          aria-label="Rechazar solicitud"
                          onClick={() => void handleReject(req.id, false)}
                        >
                          <X className="size-4" />
                        </Button>
                      </div>
                    </div>
                  ))}
                </div>
              )}

              {pending.outgoing.length > 0 && (
                <div className="space-y-2">
                  <p className="px-1 text-[11px] font-bold uppercase tracking-wider text-[#6E6A75]">
                    Enviadas ({pending.outgoing.length})
                  </p>
                  {pending.outgoing.map((req) => (
                    <div
                      key={req.id}
                      className="flex items-center justify-between gap-3 rounded-[22px] border border-[#EAE2D8] bg-white p-3 shadow-xs"
                    >
                      <button
                        type="button"
                        onClick={() => onOpenUserProfile(req.user.id)}
                        className="flex min-w-0 flex-1 items-center gap-3 text-left cursor-pointer"
                      >
                        <EditorialAvatar
                          name={req.user.display_name}
                          seed={req.user.id}
                          size="md"
                        />
                        <div className="min-w-0">
                          <p className="truncate text-sm font-bold text-[#1C1B1F]">
                            {req.user.display_name}
                          </p>
                          <p className="truncate text-xs text-[#6E6A75]">
                            @{req.user.username}
                          </p>
                        </div>
                      </button>

                      <Button
                        type="button"
                        size="sm"
                        variant="outline"
                        disabled={busyId === req.id}
                        onClick={() => void handleReject(req.id, true)}
                      >
                        Cancelar
                      </Button>
                    </div>
                  ))}
                </div>
              )}
            </section>
          )}

          {/* Accepted Friends List */}
          <section className="space-y-2.5">
            <div className="flex items-center justify-between px-1">
              <h2 className="font-editorial text-lg font-semibold text-[#1C1B1F]">
                Tus amigos
              </h2>
              <span className="rounded-full bg-[#D8D1F8]/70 px-2.5 py-0.5 text-xs font-bold text-[#35266B]">
                {friends.length}
              </span>
            </div>

            {loadingLists ? (
              <div className="flex justify-center py-10">
                <Loader2 className="size-6 animate-spin text-[#F2647D]" />
              </div>
            ) : friends.length === 0 ? (
              <div className="rounded-[24px] border border-dashed border-[#DDD3C7] bg-white px-6 py-10 text-center">
                <Users className="mx-auto mb-2 size-7 text-[#9B8CE8]" />
                <p className="font-editorial text-base font-semibold text-[#1C1B1F]">
                  Todavía no agregaste amigos
                </p>
                <p className="mt-1 text-xs text-[#6E6A75]">
                  Buscá usuarios arriba para compartir y descubrir notas «Solo amigos».
                </p>
              </div>
            ) : (
              <div className="space-y-2">
                {friends.map((friend) => (
                  <div
                    key={friend.id}
                    className="flex items-center justify-between gap-3 rounded-[22px] border border-[#EAE2D8] bg-white p-3 shadow-xs transition-colors hover:border-[#D6C9B8]"
                  >
                    <button
                      type="button"
                      onClick={() => onOpenUserProfile(friend.id)}
                      className="flex min-w-0 flex-1 items-center gap-3 text-left cursor-pointer"
                    >
                      <EditorialAvatar
                        name={friend.display_name}
                        seed={friend.id}
                        size="md"
                      />
                      <div className="min-w-0">
                        <p className="truncate text-sm font-bold text-[#1C1B1F]">
                          {friend.display_name}
                        </p>
                        <p className="truncate text-xs text-[#6E6A75]">
                          @{friend.username}
                        </p>
                      </div>
                    </button>

                    <DeleteButton
                      onConfirm={() => void handleRemoveFriend(friend)}
                      aria-label={`Eliminar amigo ${friend.username}`}
                    />
                  </div>
                ))}
              </div>
            )}
          </section>
        </div>
      </div>
    </div>
  );
}
