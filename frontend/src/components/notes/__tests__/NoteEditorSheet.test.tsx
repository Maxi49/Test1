import { describe, expect, it, vi, beforeEach, afterEach } from "vitest";
import { render, screen, fireEvent, waitFor } from "@testing-library/react";
import { NoteEditorSheet } from "@/components/notes/NoteEditorSheet";
import { EditorialSheet } from "@/components/ui/sheet";
import * as notesApi from "@/api/notes";
import type { NoteDetailDTO } from "@/types/api";

vi.mock("@/hooks/useAuthorizedMediaUrl", () => ({
  useAuthorizedMediaUrl: (url?: string | null) => ({
    objectUrl: url ? `blob:mock:${url}` : null,
    loading: false,
    error: null,
  }),
}));

describe("NoteEditorSheet & EditorialSheet regressions", () => {
  const createObjectURLMock = vi.fn();
  const revokeObjectURLMock = vi.fn();

  beforeEach(() => {
    vi.restoreAllMocks();
    let counter = 0;
    createObjectURLMock.mockImplementation(() => `blob:staged-${++counter}`);
    revokeObjectURLMock.mockReset();
    vi.stubGlobal("URL", {
      ...URL,
      createObjectURL: createObjectURLMock,
      revokeObjectURL: revokeObjectURLMock,
    });
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("keeps earlier staged photo preview URLs alive when adding more gallery photos", async () => {
    const { container, unmount } = render(
      <NoteEditorSheet
        open
        mode="create"
        location={{ latitude: -34.6037, longitude: -58.3816 }}
        onClose={vi.fn()}
        onSaved={vi.fn()}
      />,
    );

    const fileInput = container.querySelector(
      'input[type="file"][multiple]',
    ) as HTMLInputElement;
    expect(fileInput).toBeTruthy();

    const file1 = new File(["img1"], "first.jpg", { type: "image/jpeg" });
    fireEvent.change(fileInput, { target: { files: [file1] } });
    expect(createObjectURLMock).toHaveBeenCalledTimes(1);

    const file2 = new File(["img2"], "second.jpg", { type: "image/jpeg" });
    fireEvent.change(fileInput, { target: { files: [file2] } });
    expect(createObjectURLMock).toHaveBeenCalledTimes(2);

    // Crucial regression guard: adding file2 must NOT revoke file1's Object URL!
    expect(revokeObjectURLMock).not.toHaveBeenCalled();

    // Removing one photo revokes ONLY that photo's URL
    const removeButtons = screen.getAllByRole("button", {
      name: /quitar foto nueva/i,
    });
    fireEvent.click(removeButtons[0]);
    expect(revokeObjectURLMock).toHaveBeenCalledTimes(1);
    expect(revokeObjectURLMock).toHaveBeenCalledWith("blob:staged-1");

    // Unmounting revokes the remaining staged URL
    unmount();
    expect(revokeObjectURLMock).toHaveBeenCalledWith("blob:staged-2");
  });

  it("submits edit note with removeImageIds and removeAudio without coordinates", async () => {
    const existingNote: NoteDetailDTO = {
      id: "note-edit-1",
      title: "Título viejo",
      description: "Desc vieja",
      latitude: -34.6037,
      longitude: -58.3816,
      visibility: "PUBLIC_ONSITE",
      is_sneaky: false,
      is_unlocked: true,
      is_owner: true,
      author: { id: "u1", username: "maxi", display_name: "Maxi" },
      images: [
        {
          id: "img-a",
          origin: "in_app",
          is_primary: true,
          sort_order: 0,
          mime_type: "image/jpeg",
          size_bytes: 5000,
          url: "/api/notes/note-edit-1/images/img-a",
        },
      ],
      audio: {
        mime_type: "audio/mp4",
        size_bytes: 8000,
        url: "/api/notes/note-edit-1/audio",
      },
      created_at: new Date().toISOString(),
      updated_at: new Date().toISOString(),
    };

    const updateSpy = vi
      .spyOn(notesApi, "updateNote")
      .mockResolvedValueOnce({ ...existingNote, title: "Título editado" });
    const onSaved = vi.fn();

    render(
      <NoteEditorSheet
        open
        mode="edit"
        initialNote={existingNote}
        location={{ latitude: -34.6037, longitude: -58.3816 }}
        onClose={vi.fn()}
        onSaved={onSaved}
      />,
    );

    fireEvent.change(screen.getByLabelText(/título/i), {
      target: { value: "Título editado" },
    });
    fireEvent.click(screen.getByRole("button", { name: /^quitar foto$/i }));
    fireEvent.click(screen.getByRole("button", { name: /quitar audio/i }));
    fireEvent.click(screen.getByRole("button", { name: /guardar cambios/i }));

    await waitFor(() => {
      expect(updateSpy).toHaveBeenCalledWith(
        "note-edit-1",
        expect.objectContaining({
          title: "Título editado",
          removeImageIds: ["img-a"],
          removeAudio: true,
        }),
      );
      expect(onSaved).toHaveBeenCalledTimes(1);
    });
  });

  it("EditorialSheet Escape key closes only the topmost stacked sheet", () => {
    const onCloseBottom = vi.fn();
    const onCloseTop = vi.fn();

    render(
      <>
        <EditorialSheet open onClose={onCloseBottom}>
          <div>Bottom sheet</div>
        </EditorialSheet>
        <EditorialSheet open onClose={onCloseTop}>
          <div>Top sheet</div>
        </EditorialSheet>
      </>,
    );

    fireEvent.keyDown(window, { key: "Escape" });
    expect(onCloseTop).toHaveBeenCalledTimes(1);
    expect(onCloseBottom).not.toHaveBeenCalled();
  });
});
