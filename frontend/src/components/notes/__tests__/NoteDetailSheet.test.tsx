import { describe, expect, it, vi, beforeEach } from "vitest";
import { render, screen, fireEvent, waitFor } from "@testing-library/react";
import { NoteDetailSheet } from "@/components/notes/NoteDetailSheet";
import { LockedNoteSheet } from "@/components/notes/LockedNoteSheet";
import * as notesApi from "@/api/notes";
import type { NoteDetailDTO, NotePinDTO } from "@/types/api";

vi.mock("@/hooks/useAuthorizedMediaUrl", () => ({
  useAuthorizedMediaUrl: (url?: string | null) => ({
    objectUrl: url ? `blob:mock:${url}` : null,
    loading: false,
    error: null,
  }),
}));

const sampleNote: NoteDetailDTO = {
  id: "note-1",
  title: "Mirador del Río",
  description: "Vista increíble al atardecer con bancos tranquilos.",
  latitude: -34.6037,
  longitude: -58.3816,
  visibility: "PUBLIC_ONSITE",
  is_sneaky: true,
  is_unlocked: true,
  is_owner: true,
  distance_meters: 42,
  author: {
    id: "user-1",
    username: "maxi",
    display_name: "Maxi",
  },
  images: [
    {
      id: "img-1",
      origin: "in_app",
      is_primary: true,
      sort_order: 0,
      mime_type: "image/jpeg",
      size_bytes: 12000,
      url: "/api/notes/note-1/images/img-1",
    },
    {
      id: "img-2",
      origin: "gallery",
      is_primary: false,
      sort_order: 1,
      mime_type: "image/jpeg",
      size_bytes: 15000,
      url: "/api/notes/note-1/images/img-2",
    },
  ],
  created_at: new Date().toISOString(),
  updated_at: new Date().toISOString(),
};

describe("NoteDetailSheet & LockedNoteSheet", () => {
  beforeEach(() => {
    vi.restoreAllMocks();
  });

  it("renders editorial NoteDetailSheet without price/reviews and allows owner to switch primary photo", async () => {
    const updatedNote: NoteDetailDTO = {
      ...sampleNote,
      images: [
        { ...sampleNote.images[0], is_primary: false },
        { ...sampleNote.images[1], is_primary: true },
      ],
    };
    const setPrimarySpy = vi
      .spyOn(notesApi, "setPrimaryImage")
      .mockResolvedValueOnce(updatedNote);
    const onNoteUpdated = vi.fn();

    render(
      <NoteDetailSheet
        note={sampleNote}
        onClose={vi.fn()}
        onNoteUpdated={onNoteUpdated}
        onNoteDeleted={vi.fn()}
        onEdit={vi.fn()}
        onViewProfile={vi.fn()}
      />,
    );

    expect(screen.getByText("Mirador del Río")).toBeInTheDocument();
    expect(screen.getByText("Detalles de la nota")).toBeInTheDocument();
    expect(screen.getByText("En sitio")).toBeInTheDocument();
    expect(screen.getByText("Sneaky")).toBeInTheDocument();
    expect(screen.getByText("A 42 m de vos")).toBeInTheDocument();
    expect(screen.queryByText(/\$\d+/)).not.toBeInTheDocument();
    expect(screen.queryByText(/reviews/i)).not.toBeInTheDocument();

    // Tap gallery thumbnail to focus it
    const galleryThumb = screen.getByRole("button", {
      name: /ver foto de galería/i,
    });
    fireEvent.click(galleryThumb);

    // Now owner sees "Usar como principal" button
    const makePrimaryBtn = screen.getByRole("button", {
      name: /usar como principal/i,
    });
    fireEvent.click(makePrimaryBtn);

    await waitFor(() => {
      expect(setPrimarySpy).toHaveBeenCalledWith("note-1", "img-2");
      expect(onNoteUpdated).toHaveBeenCalledWith(updatedNote);
    });
  });

  it("renders LockedNoteSheet with exact distance and zero leaked content", () => {
    const lockedPin: NotePinDTO = {
      id: "note-locked",
      latitude: -34.61,
      longitude: -58.39,
      visibility: "PUBLIC_ONSITE",
      is_sneaky: false,
      is_unlocked: false,
      is_owner: false,
      distance_meters: 420,
      author: {
        id: "user-2",
        username: "sofia",
        display_name: "Sofía",
      },
      created_at: new Date().toISOString(),
    };

    render(
      <LockedNoteSheet
        pin={lockedPin}
        onClose={vi.fn()}
        onViewProfile={vi.fn()}
      />,
    );

    expect(screen.getByText(/420 m/i)).toBeInTheDocument();
    expect(screen.getByText(/150 m/i)).toBeInTheDocument();
    expect(screen.getByText(/Sofía/)).toBeInTheDocument();
  });

  it("resets deleting state so an owner can delete a second note in the same session", async () => {
    const deleteSpy = vi
      .spyOn(notesApi, "deleteNote")
      .mockResolvedValue(undefined);
    const onNoteDeleted = vi.fn();

    const noteB: NoteDetailDTO = {
      ...sampleNote,
      id: "note-2",
      title: "Segunda Nota",
    };

    const { rerender } = render(
      <NoteDetailSheet
        note={sampleNote}
        onClose={vi.fn()}
        onNoteUpdated={vi.fn()}
        onNoteDeleted={onNoteDeleted}
        onEdit={vi.fn()}
        onViewProfile={vi.fn()}
      />,
    );

    // Delete first note via RareUI DeleteButton (open -> confirm)
    fireEvent.click(screen.getByRole("button", { name: /^eliminar$/i }));
    fireEvent.click(
      screen.getByRole("button", { name: /confirmar eliminación/i }),
    );
    await waitFor(() => {
      expect(deleteSpy).toHaveBeenCalledWith("note-1");
      expect(onNoteDeleted).toHaveBeenCalledWith("note-1");
    });

    // Close and open a second note while NoteDetailSheet stays mounted
    rerender(
      <NoteDetailSheet
        note={null}
        onClose={vi.fn()}
        onNoteUpdated={vi.fn()}
        onNoteDeleted={onNoteDeleted}
        onEdit={vi.fn()}
        onViewProfile={vi.fn()}
      />,
    );
    rerender(
      <NoteDetailSheet
        note={noteB}
        onClose={vi.fn()}
        onNoteUpdated={vi.fn()}
        onNoteDeleted={onNoteDeleted}
        onEdit={vi.fn()}
        onViewProfile={vi.fn()}
      />,
    );

    fireEvent.click(screen.getByRole("button", { name: /^eliminar$/i }));
    fireEvent.click(
      screen.getByRole("button", { name: /confirmar eliminación/i }),
    );
    await waitFor(() => {
      expect(deleteSpy).toHaveBeenCalledWith("note-2");
      expect(onNoteDeleted).toHaveBeenCalledWith("note-2");
    });
  });

  it("steps through >5 photos cleanly in the circular thumbnail arc", () => {
    const sixPhotosNote: NoteDetailDTO = {
      ...sampleNote,
      images: Array.from({ length: 6 }, (_, i) => ({
        id: `img-${i + 1}`,
        origin: i === 0 ? "in_app" : "gallery",
        is_primary: i === 0,
        sort_order: i,
        mime_type: "image/jpeg",
        size_bytes: 10000,
        url: `/api/notes/note-1/images/img-${i + 1}`,
      })),
    };

    render(
      <NoteDetailSheet
        note={sixPhotosNote}
        onClose={vi.fn()}
        onNoteUpdated={vi.fn()}
        onNoteDeleted={vi.fn()}
        onEdit={vi.fn()}
        onViewProfile={vi.fn()}
      />,
    );

    expect(screen.getByText("Foto 1 de 6")).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: /foto siguiente/i }));
    expect(screen.getByText("Foto 2 de 6")).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: /foto anterior/i }));
    expect(screen.getByText("Foto 1 de 6")).toBeInTheDocument();
  });
});
