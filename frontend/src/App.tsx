import { useCallback, useEffect, useRef, useState } from "react";
import { Compass, Loader2, Map as MapIcon, User, Users } from "lucide-react";
import { Toaster, toast } from "sonner";
import * as notesApi from "@/api/notes";
import * as friendsApi from "@/api/friends";
import { ApiError, getFriendlyErrorMessage } from "@/api/client";
import { AuthProvider, useAuth } from "@/context/AuthContext";
import { LocationProvider, useLocation } from "@/context/LocationContext";
import { ErrorBoundary } from "@/components/ErrorBoundary";
import { FloatingDock, type DockItem } from "@/components/rareui/floating-dock";
import { EditorialSheet } from "@/components/ui/sheet";
import { NoteDetailSheet } from "@/components/notes/NoteDetailSheet";
import { LockedNoteSheet } from "@/components/notes/LockedNoteSheet";
import { NoteEditorSheet } from "@/components/notes/NoteEditorSheet";
import { AuthView } from "@/views/AuthView";
import { MapView } from "@/views/MapView";
import { ProfileView } from "@/views/ProfileView";
import { FriendsView } from "@/views/FriendsView";
import { getScreenDomSnapshot, trace } from "@/lib/tracer";
import type { Coordinates, NoteDetailDTO, NotePinDTO } from "@/types/api";

type AppTab = "profile" | "map" | "friends";

function AirNotesShell() {
  const { user, bootstrapping, refreshUser } = useAuth();
  const { location } = useLocation();

  const [activeTab, setActiveTab] = useState<AppTab>("map");
  const [refreshVersion, setRefreshVersion] = useState(0);
  const [pendingIncomingCount, setPendingIncomingCount] = useState(0);

  // Active detail / locked / editor / profile overlays
  const [selectedNote, setSelectedNote] = useState<NoteDetailDTO | null>(null);
  const [loadingNoteDetail, setLoadingNoteDetail] = useState(false);
  const [lockedPin, setLockedPin] = useState<NotePinDTO | null>(null);

  const [editorState, setEditorState] = useState<{
    open: boolean;
    mode: "create" | "edit";
    note?: NoteDetailDTO | null;
  }>({ open: false, mode: "create" });

  const [viewingUserId, setViewingUserId] = useState<string | null>(null);
  const [focusTarget, setFocusTarget] = useState<{
    coords: Coordinates;
    nonce: number;
  } | null>(null);

  const bumpRefresh = useCallback(() => {
    setRefreshVersion((v) => v + 1);
  }, []);

  const handleTabChange = useCallback((nextTab: AppTab) => {
    setActiveTab(nextTab);
  }, []);

  // Track tab, screen state & sheet open/close transitions with DOM/canvas health snapshot
  const prevTabRef = useRef<AppTab>(activeTab);
  const prevSheetsRef = useRef({
    noteDetail: false,
    lockedNote: false,
    noteEditor: false,
    userProfile: false,
  });

  useEffect(() => {
    if (prevTabRef.current !== activeTab) {
      trace("ui:tab_change", { from: prevTabRef.current, to: activeTab });
      prevTabRef.current = activeTab;
    }

    const noteDetailOpen = Boolean(selectedNote || loadingNoteDetail);
    const lockedNoteOpen = Boolean(lockedPin);
    const noteEditorOpen = editorState.open;
    const userProfileOpen = Boolean(viewingUserId);

    const prev = prevSheetsRef.current;
    if (prev.noteDetail !== noteDetailOpen) {
      trace("sheet:note_detail", {
        open: noteDetailOpen,
        noteId: selectedNote?.id ?? null,
        loading: loadingNoteDetail,
      });
    }
    if (prev.lockedNote !== lockedNoteOpen) {
      trace("sheet:locked_note", {
        open: lockedNoteOpen,
        pinId: lockedPin?.id ?? null,
      });
    }
    if (prev.noteEditor !== noteEditorOpen) {
      trace("sheet:note_editor", {
        open: noteEditorOpen,
        mode: editorState.mode,
        noteId: editorState.note?.id ?? null,
      });
    }
    if (prev.userProfile !== userProfileOpen) {
      trace("sheet:user_profile", {
        open: userProfileOpen,
        targetUserId: viewingUserId,
      });
    }
    prevSheetsRef.current = {
      noteDetail: noteDetailOpen,
      lockedNote: lockedNoteOpen,
      noteEditor: noteEditorOpen,
      userProfile: userProfileOpen,
    };

    const screen = bootstrapping
      ? "bootstrapping"
      : !user
        ? "auth"
        : activeTab;

    trace("screen:state", {
      screen,
      activeTab,
      authenticated: Boolean(user),
      userId: user?.id ?? null,
      sheets: {
        noteDetail: noteDetailOpen,
        lockedNote: lockedNoteOpen,
        noteEditor: noteEditorOpen,
        userProfile: userProfileOpen,
      },
      dom: getScreenDomSnapshot(),
    });
  }, [
    bootstrapping,
    user,
    activeTab,
    selectedNote,
    loadingNoteDetail,
    lockedPin,
    editorState.open,
    editorState.mode,
    editorState.note,
    viewingUserId,
  ]);

  // Load pending friend requests count on login so the dock badge is always live
  useEffect(() => {
    if (!user) {
      setPendingIncomingCount(0);
      return;
    }
    friendsApi
      .listPendingRequests()
      .then((res) => setPendingIncomingCount(res.incoming.length))
      .catch(() => {
        // Non-fatal badge fetch
      });
  }, [user, refreshVersion]);

  const handleOpenPin = useCallback(
    async (pin: NotePinDTO) => {
      if (!pin.is_unlocked) {
        setLockedPin(pin);
        return;
      }

      setLoadingNoteDetail(true);
      setSelectedNote(null);
      try {
        // Calling GET /api/notes/:id?lat=...&lng=... persists content_unlocked_at when within proximity
        const detail = await notesApi.getNoteDetail(pin.id, location);
        setSelectedNote(detail);
      } catch (err) {
        if (err instanceof ApiError && err.code === "NOTE_LOCKED") {
          setLockedPin(pin);
        } else {
          toast.error(getFriendlyErrorMessage(err));
        }
      } finally {
        setLoadingNoteDetail(false);
      }
    },
    [location],
  );

  const handleOpenUserProfile = useCallback(
    (targetId: string) => {
      setSelectedNote(null);
      setLockedPin(null);
      if (targetId === user?.id) {
        setViewingUserId(null);
        setActiveTab("profile");
      } else {
        setViewingUserId(targetId);
      }
    },
    [user?.id],
  );

  const handleCenterOnMap = useCallback((coords: Coordinates) => {
    trace("ui:center_on_map", { coords });
    setViewingUserId(null);
    setActiveTab("map");
    setFocusTarget({ coords, nonce: Date.now() });
  }, []);

  if (bootstrapping) {
    return (
      <div className="flex h-[100dvh] flex-col items-center justify-center gap-3 bg-[#FAF7F3]">
        <div className="flex size-14 items-center justify-center rounded-full bg-white shadow-md ring-1 ring-[#E8DDD0]">
          <Compass className="size-7 text-[#F2647D]" />
        </div>
        <div className="flex items-center gap-2 text-xs font-semibold text-[#6E6A75]">
          <Loader2 className="size-3.5 animate-spin text-[#F2647D]" />
          Preparando AirNotes...
        </div>
      </div>
    );
  }

  if (!user) {
    return <AuthView />;
  }

  const dockItems: DockItem<AppTab>[] = [
    {
      id: "profile",
      label: "Perfil",
      icon: <User className="size-4" />,
    },
    {
      id: "map",
      label: "Mapa",
      icon: <MapIcon className="size-4" />,
    },
    {
      id: "friends",
      label: "Amigos",
      icon: <Users className="size-4" />,
      badge: pendingIncomingCount,
    },
  ];

  return (
    <div className="relative h-[100dvh] w-full overflow-hidden bg-white">
      {/* Persistent Map Base Layer (keeps WebGL state & tiles warm across tabs) */}
      <div className="absolute inset-0 z-0">
        <MapView
          refreshVersion={refreshVersion}
          focusTarget={focusTarget}
          onOpenPin={(pin) => void handleOpenPin(pin)}
          onCreateNote={() => setEditorState({ open: true, mode: "create" })}
        />
      </div>

      {/* Left Tab: Own Profile */}
      {activeTab === "profile" && (
        <div className="absolute inset-0 z-10 bg-[#FAF8F5]">
          <ProfileView
            refreshVersion={refreshVersion}
            onOpenPin={(pin) => void handleOpenPin(pin)}
            onFriendshipChanged={() => {
              bumpRefresh();
              void refreshUser();
            }}
          />
        </div>
      )}

      {/* Right Tab: Friends */}
      {activeTab === "friends" && (
        <div className="absolute inset-0 z-10 bg-[#FAF8F5]">
          <FriendsView
            refreshVersion={refreshVersion}
            onOpenUserProfile={handleOpenUserProfile}
            onPendingCountChange={setPendingIncomingCount}
            onFriendshipChanged={() => {
              bumpRefresh();
              void refreshUser();
            }}
          />
        </div>
      )}

      {/* Persistent Mobile-First Bottom Dock */}
      <div className="pb-safe pointer-events-none fixed inset-x-0 bottom-0 z-30 flex justify-center px-4">
        <FloatingDock
          items={dockItems}
          activeId={activeTab}
          onChange={handleTabChange}
        />
      </div>

      {/* Other User Profile Overlay Sheet */}
      <EditorialSheet
        open={Boolean(viewingUserId)}
        onClose={() => setViewingUserId(null)}
        fullScreen
        zIndexClass="z-40"
      >
        {viewingUserId && (
          <ProfileView
            userId={viewingUserId}
            refreshVersion={refreshVersion}
            onOpenPin={(pin) => void handleOpenPin(pin)}
            onCloseOverlay={() => setViewingUserId(null)}
            onFriendshipChanged={() => {
              bumpRefresh();
              void refreshUser();
            }}
          />
        )}
      </EditorialSheet>

      {/* Editorial Note Detail View (Hero Photo + Curved Arch + Circular Thumbnail Arc) */}
      <NoteDetailSheet
        note={selectedNote}
        loading={loadingNoteDetail}
        viewerLocation={location}
        onClose={() => {
          setSelectedNote(null);
          setLoadingNoteDetail(false);
        }}
        onNoteUpdated={(updated) => {
          setSelectedNote(updated);
          bumpRefresh();
        }}
        onNoteDeleted={() => {
          setSelectedNote(null);
          bumpRefresh();
          void refreshUser();
        }}
        onEdit={(noteToEdit) => {
          setEditorState({ open: true, mode: "edit", note: noteToEdit });
        }}
        onViewProfile={handleOpenUserProfile}
        onCenterOnMap={handleCenterOnMap}
      />

      {/* Locked Note Sheet (No leaked content!) */}
      <LockedNoteSheet
        pin={lockedPin}
        onClose={() => setLockedPin(null)}
        onViewProfile={handleOpenUserProfile}
        onCenterOnMap={handleCenterOnMap}
      />

      {/* Create / Edit Note Sheet */}
      <NoteEditorSheet
        open={editorState.open}
        mode={editorState.mode}
        initialNote={editorState.note}
        location={location}
        onClose={() => setEditorState((prev) => ({ ...prev, open: false }))}
        onSaved={(saved) => {
          setSelectedNote(saved);
          bumpRefresh();
          void refreshUser();
        }}
      />
    </div>
  );
}

export default function App() {
  return (
    <ErrorBoundary>
      <AuthProvider>
        <LocationProvider>
          <AirNotesShell />
          <Toaster
            position="top-center"
            toastOptions={{
              style: {
                borderRadius: "20px",
                border: "1px solid #EAE2D8",
                background: "#FFFFFF",
                color: "#1C1B1F",
                fontFamily: "Plus Jakarta Sans, sans-serif",
              },
            }}
          />
        </LocationProvider>
      </AuthProvider>
    </ErrorBoundary>
  );
}
