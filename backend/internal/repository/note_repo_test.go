package repository_test

import (
	"context"
	"errors"
	"sort"
	"testing"
	"time"

	"airnotes/backend/internal/domain"
	"airnotes/backend/internal/repository"
	"github.com/google/uuid"
)

func strPtr(s string) *string { return &s }
func i64Ptr(v int64) *int64   { return &v }

func TestPGNoteRepository_CreateGetUpdatePrimaryAndDelete(t *testing.T) {
	resetDB(t)
	ctx := context.Background()
	repo := repository.NewPGNoteRepository(testDB)

	author := seedUser(t, "author1", "author1@example.com", "Author One")
	friend := seedUser(t, "friend1", "friend1@example.com", "Friend One")
	stranger := seedUser(t, "stranger1", "stranger1@example.com", "Stranger One")
	seedAcceptedFriendship(t, author.ID, friend.ID)

	noteID := uuid.New()
	img1ID := uuid.New()
	img2ID := uuid.New()

	note := &domain.Note{
		ID:              noteID,
		AuthorID:        author.ID,
		Title:           "Sunset at Obelisco",
		Description:     "Golden hour",
		Latitude:        -34.603722,
		Longitude:       -58.381592,
		Visibility:      domain.VisibilityPublicOnsite,
		IsSneaky:        false,
		AudioStorageKey: strPtr("notes/" + noteID.String() + "/audio.m4a"),
		AudioMimeType:   strPtr("audio/mp4"),
		AudioSizeBytes:  i64Ptr(4096),
	}
	images := []domain.NoteImage{
		{
			ID:         img2ID,
			NoteID:     noteID,
			StorageKey: "notes/" + noteID.String() + "/images/2.jpg",
			MimeType:   "image/jpeg",
			SizeBytes:  2048,
			Origin:     domain.ImageOriginGallery,
			IsPrimary:  false,
			SortOrder:  2,
		},
		{
			ID:         img1ID,
			NoteID:     noteID,
			StorageKey: "notes/" + noteID.String() + "/images/1.png",
			MimeType:   "image/png",
			SizeBytes:  1024,
			Origin:     domain.ImageOriginInApp,
			IsPrimary:  true,
			SortOrder:  1,
		},
	}

	if err := repo.Create(ctx, note, images); err != nil {
		t.Fatalf("Create failed: %v", err)
	}

	// GetByIDWithMeta for friend
	meta, err := repo.GetByIDWithMeta(ctx, noteID, friend.ID)
	if err != nil {
		t.Fatalf("GetByIDWithMeta failed: %v", err)
	}
	if meta.Note.Title != "Sunset at Obelisco" || meta.Author.Username != "author1" {
		t.Errorf("unexpected note/author: %+v / %+v", meta.Note, meta.Author)
	}
	if !meta.IsFriend {
		t.Errorf("expected IsFriend=true for friend viewer")
	}
	if meta.Discovery != nil {
		t.Errorf("expected nil Discovery initially, got %+v", meta.Discovery)
	}
	if len(meta.Images) != 2 || meta.Images[0].ID != img1ID || meta.Images[1].ID != img2ID {
		t.Fatalf("images not ordered by sort_order ASC: %+v", meta.Images)
	}

	// GetByIDWithMeta for stranger -> IsFriend false
	strangerMeta, err := repo.GetByIDWithMeta(ctx, noteID, stranger.ID)
	if err != nil {
		t.Fatalf("GetByIDWithMeta(stranger) failed: %v", err)
	}
	if strangerMeta.IsFriend {
		t.Errorf("expected IsFriend=false for stranger")
	}

	// Missing note -> ErrNotFound
	if _, err := repo.GetByIDWithMeta(ctx, uuid.New(), author.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("GetByIDWithMeta(missing) err = %v, want ErrNotFound", err)
	}

	// GetImage
	gotImg, err := repo.GetImage(ctx, noteID, img1ID)
	if err != nil || gotImg.StorageKey != images[1].StorageKey {
		t.Fatalf("GetImage got (%+v, %v)", gotImg, err)
	}
	if _, err := repo.GetImage(ctx, uuid.New(), img1ID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("GetImage wrong noteID err = %v, want ErrNotFound", err)
	}

	// SetPrimaryImage switches primary cleanly without violating uq_note_images_one_primary
	time.Sleep(5 * time.Millisecond)
	if err := repo.SetPrimaryImage(ctx, noteID, img2ID); err != nil {
		t.Fatalf("SetPrimaryImage failed: %v", err)
	}
	afterSwitch, err := repo.GetByIDWithMeta(ctx, noteID, author.ID)
	if err != nil {
		t.Fatalf("GetByIDWithMeta after SetPrimaryImage: %v", err)
	}
	if afterSwitch.Images[0].IsPrimary || !afterSwitch.Images[1].IsPrimary {
		t.Errorf("expected img2 to be primary and img1 non-primary, got %+v", afterSwitch.Images)
	}
	if !afterSwitch.Note.UpdatedAt.After(meta.Note.UpdatedAt) {
		t.Errorf("expected notes.updated_at to advance on SetPrimaryImage")
	}

	// SetPrimaryImage with nonexistent imageID -> ErrInvalidInput
	if err := repo.SetPrimaryImage(ctx, noteID, uuid.New()); !errors.Is(err, domain.ErrInvalidInput) {
		t.Errorf("SetPrimaryImage invalid image err = %v, want ErrInvalidInput", err)
	}

	// Update: switch primary to newly added image, remove img1, update mutable fields & audio
	img3ID := uuid.New()
	removedKeys, err := repo.Update(ctx, repository.UpdateNoteRepoInput{
		NoteID:          noteID,
		Title:           "Updated Title",
		Description:     "Updated Description",
		Visibility:      domain.VisibilityFriendsOnly,
		IsSneaky:        true,
		UpdateAudio:     true,
		AudioStorageKey: strPtr("notes/" + noteID.String() + "/audio-v2.m4a"),
		AudioMimeType:   strPtr("audio/mp4"),
		AudioSizeBytes:  i64Ptr(8192),
		RemoveImageIDs:  []uuid.UUID{img1ID},
		AddImages: []domain.NoteImage{
			{
				ID:         img3ID,
				NoteID:     noteID,
				StorageKey: "notes/" + noteID.String() + "/images/3.png",
				MimeType:   "image/png",
				SizeBytes:  3072,
				Origin:     domain.ImageOriginGallery,
				IsPrimary:  false,
				SortOrder:  3,
			},
		},
		PrimaryImageID: &img3ID,
	})
	if err != nil {
		t.Fatalf("Update failed: %v", err)
	}
	if len(removedKeys) != 1 || removedKeys[0] != "notes/"+noteID.String()+"/images/1.png" {
		t.Errorf("removedKeys = %v, want [1.png]", removedKeys)
	}

	updatedMeta, err := repo.GetByIDWithMeta(ctx, noteID, author.ID)
	if err != nil {
		t.Fatalf("GetByIDWithMeta after Update: %v", err)
	}
	if updatedMeta.Note.Title != "Updated Title" || updatedMeta.Note.Description != "Updated Description" {
		t.Errorf("updated text mismatch: %+v", updatedMeta.Note)
	}
	if updatedMeta.Note.Visibility != domain.VisibilityFriendsOnly || !updatedMeta.Note.IsSneaky {
		t.Errorf("updated visibility/sneaky mismatch: %+v", updatedMeta.Note)
	}
	// Coordinates MUST remain immutable
	if updatedMeta.Note.Latitude != -34.603722 || updatedMeta.Note.Longitude != -58.381592 {
		t.Errorf("coordinates mutated: (%v, %v)", updatedMeta.Note.Latitude, updatedMeta.Note.Longitude)
	}
	if updatedMeta.Note.AudioStorageKey == nil || *updatedMeta.Note.AudioStorageKey != "notes/"+noteID.String()+"/audio-v2.m4a" {
		t.Errorf("audio not updated: %+v", updatedMeta.Note.AudioStorageKey)
	}
	if len(updatedMeta.Images) != 2 || updatedMeta.Images[0].ID != img2ID || updatedMeta.Images[0].IsPrimary || updatedMeta.Images[1].ID != img3ID || !updatedMeta.Images[1].IsPrimary {
		t.Errorf("images after update unexpected: %+v", updatedMeta.Images)
	}

	// Update with UpdateAudio=false preserves audio
	_, err = repo.Update(ctx, repository.UpdateNoteRepoInput{
		NoteID:         noteID,
		Title:          "Preserve Audio Title",
		Description:    "Still has audio",
		Visibility:     domain.VisibilityPublicGlobal,
		IsSneaky:       false,
		UpdateAudio:    false,
		PrimaryImageID: &img3ID,
	})
	if err != nil {
		t.Fatalf("Update(UpdateAudio=false) failed: %v", err)
	}
	afterPreserve, err := repo.GetByIDWithMeta(ctx, noteID, author.ID)
	if err != nil {
		t.Fatalf("GetByIDWithMeta after preserve: %v", err)
	}
	if afterPreserve.Note.AudioStorageKey == nil || *afterPreserve.Note.AudioStorageKey != "notes/"+noteID.String()+"/audio-v2.m4a" {
		t.Errorf("UpdateAudio=false unexpectedly modified audio: %v", afterPreserve.Note.AudioStorageKey)
	}

	// Create a second note with unset IDs to verify Create generates IDs/NoteID and to test cross-note RemoveImageIDs isolation
	otherNote := &domain.Note{
		AuthorID:    author.ID,
		Title:       "Other Note",
		Description: "Has protected image",
		Latitude:    10,
		Longitude:   20,
		Visibility:  domain.VisibilityPublicGlobal,
	}
	otherImg := domain.NoteImage{
		StorageKey: "notes/other/img.png",
		MimeType:   "image/png",
		SizeBytes:  512,
		Origin:     domain.ImageOriginInApp,
		IsPrimary:  true,
		SortOrder:  0,
	}
	if err := repo.Create(ctx, otherNote, []domain.NoteImage{otherImg}); err != nil {
		t.Fatalf("Create(otherNote) failed: %v", err)
	}
	if otherNote.ID == uuid.Nil {
		t.Fatalf("expected Create to assign UUID when note.ID is nil")
	}
	otherMeta, err := repo.GetByIDWithMeta(ctx, otherNote.ID, author.ID)
	if err != nil || len(otherMeta.Images) != 1 {
		t.Fatalf("expected otherNote to have 1 image, got (%+v, %v)", otherMeta, err)
	}
	otherImgID := otherMeta.Images[0].ID

	// Update with UpdateAudio=true and nil audio clears audio columns to NULL, and cross-note RemoveImageIDs must NOT delete otherNote's image
	crossRemovedKeys, err := repo.Update(ctx, repository.UpdateNoteRepoInput{
		NoteID:         noteID,
		Title:          "Cleared Audio Title",
		Description:    "Audio removed",
		Visibility:     domain.VisibilityPublicGlobal,
		IsSneaky:       false,
		UpdateAudio:    true,
		RemoveImageIDs: []uuid.UUID{otherImgID},
		PrimaryImageID: &img3ID,
	})
	if err != nil {
		t.Fatalf("Update(clear audio) failed: %v", err)
	}
	if len(crossRemovedKeys) != 0 {
		t.Errorf("cross-note RemoveImageIDs unexpectedly removed keys: %v", crossRemovedKeys)
	}
	afterClear, err := repo.GetByIDWithMeta(ctx, noteID, author.ID)
	if err != nil {
		t.Fatalf("GetByIDWithMeta after clear audio: %v", err)
	}
	if afterClear.Note.AudioStorageKey != nil || afterClear.Note.AudioMimeType != nil || afterClear.Note.AudioSizeBytes != nil {
		t.Errorf("expected audio fields cleared to nil, got key=%v mime=%v size=%v", afterClear.Note.AudioStorageKey, afterClear.Note.AudioMimeType, afterClear.Note.AudioSizeBytes)
	}
	if _, err := repo.GetImage(ctx, otherNote.ID, otherImgID); err != nil {
		t.Errorf("otherNote's image was deleted by cross-note RemoveImageIDs: %v", err)
	}

	// Restore audio on noteID so Delete key-return check verifies both image keys and audio key
	_, err = repo.Update(ctx, repository.UpdateNoteRepoInput{
		NoteID:          noteID,
		Title:           "Preserve Audio Title",
		Description:     "Audio restored for delete test",
		Visibility:      domain.VisibilityPublicGlobal,
		IsSneaky:        false,
		UpdateAudio:     true,
		AudioStorageKey: strPtr("notes/" + noteID.String() + "/audio-v2.m4a"),
		AudioMimeType:   strPtr("audio/mp4"),
		AudioSizeBytes:  i64Ptr(8192),
		PrimaryImageID:  &img3ID,
	})
	if err != nil {
		t.Fatalf("Update(restore audio) failed: %v", err)
	}

	// Update with invalid PrimaryImageID rolls back transaction and returns ErrInvalidInput
	badImgID := uuid.New()
	_, err = repo.Update(ctx, repository.UpdateNoteRepoInput{
		NoteID:         noteID,
		Title:          "Should Rollback",
		Description:    "Should Rollback",
		Visibility:     domain.VisibilityPrivateTotal,
		PrimaryImageID: &badImgID,
	})
	if !errors.Is(err, domain.ErrInvalidInput) {
		t.Errorf("Update with invalid PrimaryImageID err = %v, want ErrInvalidInput", err)
	}
	afterRollback, err := repo.GetByIDWithMeta(ctx, noteID, author.ID)
	if err != nil {
		t.Fatalf("GetByIDWithMeta after rollback: %v", err)
	}
	if afterRollback.Note.Title != "Preserve Audio Title" {
		t.Errorf("expected transaction rollback, got title %q", afterRollback.Note.Title)
	}

	// Update missing note -> ErrNotFound
	if _, err := repo.Update(ctx, repository.UpdateNoteRepoInput{NoteID: uuid.New(), Title: "x", Description: "y", Visibility: domain.VisibilityPublicGlobal}); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("Update missing note err = %v, want ErrNotFound", err)
	}

	// Add discovery row so we can verify Delete cascades note_discoveries as well
	if err := repo.UpsertUnlock(ctx, friend.ID, noteID); err != nil {
		t.Fatalf("UpsertUnlock: %v", err)
	}

	// Delete returns all image keys + audio key and cascades DB rows
	deletedKeys, err := repo.Delete(ctx, noteID)
	if err != nil {
		t.Fatalf("Delete failed: %v", err)
	}
	sort.Strings(deletedKeys)
	wantKeys := []string{
		"notes/" + noteID.String() + "/audio-v2.m4a",
		"notes/" + noteID.String() + "/images/2.jpg",
		"notes/" + noteID.String() + "/images/3.png",
	}
	sort.Strings(wantKeys)
	if len(deletedKeys) != len(wantKeys) {
		t.Fatalf("deletedKeys = %v, want %v", deletedKeys, wantKeys)
	}
	for i := range wantKeys {
		if deletedKeys[i] != wantKeys[i] {
			t.Errorf("deletedKeys[%d] = %q, want %q", i, deletedKeys[i], wantKeys[i])
		}
	}

	if _, err := repo.GetByIDWithMeta(ctx, noteID, author.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("GetByIDWithMeta after Delete err = %v, want ErrNotFound", err)
	}
	if _, err := repo.Delete(ctx, noteID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("Delete second time err = %v, want ErrNotFound", err)
	}
}

func TestPGNoteRepository_DiscoveryAndUnlockSeparation(t *testing.T) {
	resetDB(t)
	ctx := context.Background()
	repo := repository.NewPGNoteRepository(testDB)

	author := seedUser(t, "disc_author", "da@example.com", "Author")
	viewer := seedUser(t, "disc_viewer", "dv@example.com", "Viewer")

	note := &domain.Note{
		ID:          uuid.New(),
		AuthorID:    author.ID,
		Title:       "Hidden Gem",
		Description: "Secret spot",
		Latitude:    -34.6,
		Longitude:   -58.4,
		Visibility:  domain.VisibilityPublicOnsite,
		IsSneaky:    true,
	}
	if err := repo.Create(ctx, note, nil); err != nil {
		t.Fatalf("Create failed: %v", err)
	}

	// 1. UpsertDiscovery sets DiscoveredAt and leaves ContentUnlockedAt == nil
	if err := repo.UpsertDiscovery(ctx, viewer.ID, note.ID); err != nil {
		t.Fatalf("UpsertDiscovery failed: %v", err)
	}
	meta1, err := repo.GetByIDWithMeta(ctx, note.ID, viewer.ID)
	if err != nil || meta1.Discovery == nil {
		t.Fatalf("expected Discovery row after UpsertDiscovery, got (%+v, %v)", meta1, err)
	}
	if meta1.Discovery.DiscoveredAt.IsZero() {
		t.Errorf("expected non-zero DiscoveredAt")
	}
	if meta1.Discovery.ContentUnlockedAt != nil {
		t.Errorf("expected ContentUnlockedAt == nil after UpsertDiscovery, got %v", meta1.Discovery.ContentUnlockedAt)
	}
	origDiscoveredAt := meta1.Discovery.DiscoveredAt

	// Calling UpsertDiscovery again is idempotent (DO NOTHING)
	time.Sleep(10 * time.Millisecond)
	if err := repo.UpsertDiscovery(ctx, viewer.ID, note.ID); err != nil {
		t.Fatalf("second UpsertDiscovery failed: %v", err)
	}

	// 2. UpsertUnlock sets ContentUnlockedAt while preserving DiscoveredAt
	if err := repo.UpsertUnlock(ctx, viewer.ID, note.ID); err != nil {
		t.Fatalf("UpsertUnlock failed: %v", err)
	}
	meta2, err := repo.GetByIDWithMeta(ctx, note.ID, viewer.ID)
	if err != nil || meta2.Discovery == nil || meta2.Discovery.ContentUnlockedAt == nil {
		t.Fatalf("expected ContentUnlockedAt set after UpsertUnlock, got %+v (err=%v)", meta2, err)
	}
	if !meta2.Discovery.DiscoveredAt.Equal(origDiscoveredAt) {
		t.Errorf("DiscoveredAt changed from %v to %v", origDiscoveredAt, meta2.Discovery.DiscoveredAt)
	}
	origUnlockedAt := *meta2.Discovery.ContentUnlockedAt

	// 3. Subsequent UpsertDiscovery or UpsertUnlock does NOT erase or overwrite ContentUnlockedAt
	time.Sleep(10 * time.Millisecond)
	if err := repo.UpsertDiscovery(ctx, viewer.ID, note.ID); err != nil {
		t.Fatalf("UpsertDiscovery after unlock failed: %v", err)
	}
	if err := repo.UpsertUnlock(ctx, viewer.ID, note.ID); err != nil {
		t.Fatalf("second UpsertUnlock failed: %v", err)
	}
	meta3, err := repo.GetByIDWithMeta(ctx, note.ID, viewer.ID)
	if err != nil || meta3.Discovery == nil || meta3.Discovery.ContentUnlockedAt == nil {
		t.Fatalf("expected ContentUnlockedAt preserved, got %+v", meta3)
	}
	if !meta3.Discovery.ContentUnlockedAt.Equal(origUnlockedAt) {
		t.Errorf("ContentUnlockedAt mutated from %v to %v", origUnlockedAt, *meta3.Discovery.ContentUnlockedAt)
	}

	// 4. UpsertUnlock directly on a fresh viewer creates both DiscoveredAt and ContentUnlockedAt
	viewer2 := seedUser(t, "disc_viewer2", "dv2@example.com", "Viewer 2")
	if err := repo.UpsertUnlock(ctx, viewer2.ID, note.ID); err != nil {
		t.Fatalf("direct UpsertUnlock failed: %v", err)
	}
	meta4, err := repo.GetByIDWithMeta(ctx, note.ID, viewer2.ID)
	if err != nil || meta4.Discovery == nil || meta4.Discovery.DiscoveredAt.IsZero() || meta4.Discovery.ContentUnlockedAt == nil {
		t.Fatalf("expected both timestamps set on direct UpsertUnlock, got %+v", meta4)
	}
}

func TestPGNoteRepository_MapViewportProfileAndNearbySneakyQueries(t *testing.T) {
	resetDB(t)
	ctx := context.Background()
	repo := repository.NewPGNoteRepository(testDB)

	owner := seedUser(t, "owner_q", "oq@example.com", "Owner")
	friend := seedUser(t, "friend_q", "fq@example.com", "Friend")
	reverseFriend := seedUser(t, "rev_friend_q", "rfq@example.com", "Reverse Friend")
	pendingUser := seedUser(t, "pending_q", "pq@example.com", "Pending")
	stranger := seedUser(t, "stranger_q", "sq@example.com", "Stranger")
	seedAcceptedFriendship(t, owner.ID, friend.ID)
	seedAcceptedFriendship(t, reverseFriend.ID, owner.ID)
	seedPendingFriendship(t, pendingUser.ID, owner.ID)

	createNote := func(authorID uuid.UUID, title string, lat, lng float64, vis domain.NoteVisibility, sneaky bool) uuid.UUID {
		t.Helper()
		n := &domain.Note{
			ID:          uuid.New(),
			AuthorID:    authorID,
			Title:       title,
			Description: "desc for " + title,
			Latitude:    lat,
			Longitude:   lng,
			Visibility:  vis,
			IsSneaky:    sneaky,
		}
		if err := repo.Create(ctx, n, nil); err != nil {
			t.Fatalf("create note %q: %v", title, err)
		}
		time.Sleep(2 * time.Millisecond)
		return n.ID
	}

	// Inside viewport [-35..-34, -59..-58]
	idPubGlobal := createNote(owner.ID, "pub_global", -34.60, -58.38, domain.VisibilityPublicGlobal, false)
	idPubOnsite := createNote(owner.ID, "pub_onsite", -34.60, -58.38, domain.VisibilityPublicOnsite, false)
	idFriends := createNote(owner.ID, "friends_only", -34.60, -58.38, domain.VisibilityFriendsOnly, false)
	idPrivate := createNote(owner.ID, "private_total", -34.60, -58.38, domain.VisibilityPrivateTotal, false)
	idSneakyPub := createNote(owner.ID, "sneaky_pub", -34.60, -58.38, domain.VisibilityPublicOnsite, true)
	idSneakyFriends := createNote(owner.ID, "sneaky_friends", -34.60, -58.38, domain.VisibilityFriendsOnly, true)
	idSneakyPrivate := createNote(owner.ID, "sneaky_private", -34.60, -58.38, domain.VisibilityPrivateTotal, true)
	// Outside viewport
	_ = createNote(owner.ID, "outside_box", 40.71, -74.00, domain.VisibilityPublicGlobal, false)

	// Attach 2 images (inserted in reverse sort order) to idPubGlobal to verify list queries hydrate ordered images
	if _, err := repo.Update(ctx, repository.UpdateNoteRepoInput{
		NoteID:      idPubGlobal,
		Title:       "pub_global",
		Description: "desc for pub_global",
		Visibility:  domain.VisibilityPublicGlobal,
		AddImages: []domain.NoteImage{
			{ID: uuid.New(), NoteID: idPubGlobal, StorageKey: "k/2.png", MimeType: "image/png", SizeBytes: 20, Origin: domain.ImageOriginGallery, SortOrder: 2},
			{ID: uuid.New(), NoteID: idPubGlobal, StorageKey: "k/1.png", MimeType: "image/png", SizeBytes: 10, Origin: domain.ImageOriginInApp, SortOrder: 1},
		},
	}); err != nil {
		t.Fatalf("attach images to pub_global: %v", err)
	}

	box := domain.BoundingBox{MinLat: -35, MaxLat: -34, MinLng: -59, MaxLng: -58}

	t.Run("ListMapCandidates enforces viewport, ordering, hydration, and SQL visibility filters", func(t *testing.T) {
		// Owner sees all 7 notes inside box, ordered created_at DESC, with Author and ordered Images hydrated
		ownerRes, err := repo.ListMapCandidates(ctx, owner.ID, box)
		if err != nil {
			t.Fatalf("ListMapCandidates(owner): %v", err)
		}
		if len(ownerRes) != 7 {
			t.Fatalf("owner candidates = %d, want 7", len(ownerRes))
		}
		for i := 1; i < len(ownerRes); i++ {
			if ownerRes[i-1].Note.CreatedAt.Before(ownerRes[i].Note.CreatedAt) {
				t.Errorf("ListMapCandidates not ordered created_at DESC at index %d", i)
			}
		}
		for _, m := range ownerRes {
			if m.Author.Username != "owner_q" {
				t.Errorf("expected hydrated Author username owner_q, got %q", m.Author.Username)
			}
			if m.Note.ID == idPubGlobal {
				if len(m.Images) != 2 || m.Images[0].SortOrder != 1 || m.Images[1].SortOrder != 2 {
					t.Errorf("expected pub_global images ordered by sort_order ASC, got %+v", m.Images)
				}
			}
		}

		// Friend and reverseFriend see pub_global, pub_onsite, friends_only, sneaky_pub, sneaky_friends (5) with IsFriend=true — NEVER private_total or sneaky_private
		for _, viewer := range []domain.User{friend, reverseFriend} {
			friendRes, err := repo.ListMapCandidates(ctx, viewer.ID, box)
			if err != nil {
				t.Fatalf("ListMapCandidates(%s): %v", viewer.Username, err)
			}
			gotIDs := map[uuid.UUID]bool{}
			for _, m := range friendRes {
				gotIDs[m.Note.ID] = true
				if !m.IsFriend {
					t.Errorf("%s expected IsFriend=true on %q", viewer.Username, m.Note.Title)
				}
			}
			if gotIDs[idPrivate] || gotIDs[idSneakyPrivate] {
				t.Errorf("%s candidates leaked PRIVATE_TOTAL note!", viewer.Username)
			}
			for _, wantID := range []uuid.UUID{idPubGlobal, idPubOnsite, idFriends, idSneakyPub, idSneakyFriends} {
				if !gotIDs[wantID] {
					t.Errorf("%s candidates missing expected note %v", viewer.Username, wantID)
				}
			}
		}

		// Stranger AND pendingUser see ONLY pub_global, pub_onsite, sneaky_pub (3) with IsFriend=false — pending friendship MUST NEVER leak FRIENDS_ONLY
		for _, viewer := range []domain.User{stranger, pendingUser} {
			res, err := repo.ListMapCandidates(ctx, viewer.ID, box)
			if err != nil {
				t.Fatalf("ListMapCandidates(%s): %v", viewer.Username, err)
			}
			if len(res) != 3 {
				t.Fatalf("%s candidates = %d, want 3", viewer.Username, len(res))
			}
			for _, m := range res {
				if m.IsFriend {
					t.Errorf("%s unexpectedly has IsFriend=true", viewer.Username)
				}
				if m.Note.ID == idFriends || m.Note.ID == idSneakyFriends || m.Note.ID == idPrivate || m.Note.ID == idSneakyPrivate {
					t.Errorf("%s candidates leaked restricted note %q", viewer.Username, m.Note.Title)
				}
			}
		}
	})

	t.Run("ListByAuthorWithMeta and CountVisibleForProfile strictly filter sneaky and private notes", func(t *testing.T) {
		// Owner sees ALL 8 own notes
		ownerList, err := repo.ListByAuthorWithMeta(ctx, owner.ID, owner.ID)
		if err != nil {
			t.Fatalf("ListByAuthorWithMeta(owner): %v", err)
		}
		ownerCount, err := repo.CountVisibleForProfile(ctx, owner.ID, owner.ID)
		if err != nil {
			t.Fatalf("CountVisibleForProfile(owner): %v", err)
		}
		if len(ownerList) != 8 || ownerCount != 8 {
			t.Errorf("owner profile list=%d count=%d, want 8", len(ownerList), ownerCount)
		}

		// Friend sees non-sneaky PUBLIC_GLOBAL (2, including outside_box), PUBLIC_ONSITE (1), FRIENDS_ONLY (1) = 4
		friendList, err := repo.ListByAuthorWithMeta(ctx, owner.ID, friend.ID)
		if err != nil {
			t.Fatalf("ListByAuthorWithMeta(friend): %v", err)
		}
		friendCount, err := repo.CountVisibleForProfile(ctx, owner.ID, friend.ID)
		if err != nil {
			t.Fatalf("CountVisibleForProfile(friend): %v", err)
		}
		if len(friendList) != 4 || friendCount != 4 {
			t.Errorf("friend profile list=%d count=%d, want 4", len(friendList), friendCount)
		}
		for _, m := range friendList {
			if m.Note.IsSneaky || m.Note.Visibility == domain.VisibilityPrivateTotal {
				t.Errorf("friend profile leaked sneaky/private note %q", m.Note.Title)
			}
		}

		// Stranger AND pendingUser see non-sneaky PUBLIC_GLOBAL (2) + PUBLIC_ONSITE (1) = 3 (pending friendship never grants FRIENDS_ONLY)
		for _, viewer := range []domain.User{stranger, pendingUser} {
			list, err := repo.ListByAuthorWithMeta(ctx, owner.ID, viewer.ID)
			if err != nil {
				t.Fatalf("ListByAuthorWithMeta(%s): %v", viewer.Username, err)
			}
			count, err := repo.CountVisibleForProfile(ctx, owner.ID, viewer.ID)
			if err != nil {
				t.Fatalf("CountVisibleForProfile(%s): %v", viewer.Username, err)
			}
			if len(list) != 3 || count != 3 {
				t.Errorf("%s profile list=%d count=%d, want 3", viewer.Username, len(list), count)
			}
			for i := 1; i < len(list); i++ {
				if list[i-1].Note.CreatedAt.Before(list[i].Note.CreatedAt) {
					t.Errorf("ListByAuthorWithMeta not ordered created_at DESC at index %d", i)
				}
			}
			for _, m := range list {
				if m.Author.Username != "owner_q" || m.IsFriend {
					t.Errorf("unexpected meta hydration for %s: author=%q isFriend=%v", viewer.Username, m.Author.Username, m.IsFriend)
				}
				if m.Note.IsSneaky || m.Note.Visibility == domain.VisibilityPrivateTotal || m.Note.Visibility == domain.VisibilityFriendsOnly {
					t.Errorf("%s profile leaked restricted note %q", viewer.Username, m.Note.Title)
				}
			}
		}
	})

	t.Run("ListNearbySneakyCandidates returns undiscovered nearby sneaky notes, handles antimeridian and poles", func(t *testing.T) {
		center := domain.Coordinates{Latitude: -34.60, Longitude: -58.38}

		// Owner never gets own sneaky notes
		ownNearby, err := repo.ListNearbySneakyCandidates(ctx, owner.ID, center, 150)
		if err != nil {
			t.Fatalf("ListNearbySneakyCandidates(owner): %v", err)
		}
		if len(ownNearby) != 0 {
			t.Errorf("expected 0 nearby sneaky notes for owner, got %d", len(ownNearby))
		}

		// Friend gets sneaky_pub and sneaky_friends (2), NOT sneaky_private
		friendNearby, err := repo.ListNearbySneakyCandidates(ctx, friend.ID, center, 150)
		if err != nil {
			t.Fatalf("ListNearbySneakyCandidates(friend): %v", err)
		}
		if len(friendNearby) != 2 {
			t.Fatalf("friend nearby sneaky = %d, want 2", len(friendNearby))
		}

		// After friend discovers sneaky_pub, it is no longer returned by ListNearbySneakyCandidates
		if err := repo.UpsertDiscovery(ctx, friend.ID, idSneakyPub); err != nil {
			t.Fatalf("UpsertDiscovery: %v", err)
		}
		friendNearbyAfter, err := repo.ListNearbySneakyCandidates(ctx, friend.ID, center, 150)
		if err != nil {
			t.Fatalf("ListNearbySneakyCandidates(friend after discovery): %v", err)
		}
		if len(friendNearbyAfter) != 1 || friendNearbyAfter[0].Note.ID != idSneakyFriends {
			t.Errorf("expected only sneaky_friends remaining, got %+v", friendNearbyAfter)
		}

		// Stranger AND pendingUser get ONLY sneaky_pub (1) — pending friendship never exposes sneaky FRIENDS_ONLY
		for _, viewer := range []domain.User{stranger, pendingUser} {
			nearby, err := repo.ListNearbySneakyCandidates(ctx, viewer.ID, center, 150)
			if err != nil {
				t.Fatalf("ListNearbySneakyCandidates(%s): %v", viewer.Username, err)
			}
			if len(nearby) != 1 || nearby[0].Note.ID != idSneakyPub {
				t.Errorf("%s nearby sneaky = %+v, want only sneaky_pub", viewer.Username, nearby)
			}
		}

		// Hydrated Discovery check on ListMapCandidates after friend discovered idSneakyPub
		friendMapAfterDisc, err := repo.ListMapCandidates(ctx, friend.ID, box)
		if err != nil {
			t.Fatalf("ListMapCandidates(friend after discovery): %v", err)
		}
		foundDisc := false
		for _, m := range friendMapAfterDisc {
			if m.Note.ID == idSneakyPub {
				foundDisc = m.Discovery != nil && !m.Discovery.DiscoveredAt.IsZero() && m.Discovery.ContentUnlockedAt == nil
			}
		}
		if !foundDisc {
			t.Errorf("expected ListMapCandidates to hydrate Discovery row for discovered sneaky_pub")
		}

		// Even after friend discovers idSneakyPub, ListByAuthorWithMeta and CountVisibleForProfile MUST still exclude it
		friendProfAfterDisc, err := repo.ListByAuthorWithMeta(ctx, owner.ID, friend.ID)
		if err != nil {
			t.Fatalf("ListByAuthorWithMeta(friend after discovery): %v", err)
		}
		for _, m := range friendProfAfterDisc {
			if m.Note.ID == idSneakyPub {
				t.Errorf("discovered sneaky_pub leaked into ListByAuthorWithMeta!")
			}
		}

		// Antimeridian crossing: note at (0, -179.9995), viewer at (0, 179.9995) (~111m apart)
		idAnti := createNote(owner.ID, "antimeridian_sneaky", 0.0, -179.9995, domain.VisibilityPublicGlobal, true)
		antiNearby, err := repo.ListNearbySneakyCandidates(ctx, stranger.ID, domain.Coordinates{Latitude: 0.0, Longitude: 179.9995}, 150)
		if err != nil {
			t.Fatalf("ListNearbySneakyCandidates(antimeridian): %v", err)
		}
		foundAnti := false
		for _, m := range antiNearby {
			if m.Note.ID == idAnti {
				foundAnti = true
			}
		}
		if !foundAnti {
			t.Errorf("antimeridian sneaky note was missed by ListNearbySneakyCandidates")
		}

		// Near-pole wrap: note at (89.9995, 170), viewer at (89.9995, -10) (~111m apart across pole)
		idPole := createNote(owner.ID, "pole_sneaky", 89.9995, 170.0, domain.VisibilityPublicGlobal, true)
		poleNearby, err := repo.ListNearbySneakyCandidates(ctx, stranger.ID, domain.Coordinates{Latitude: 89.9995, Longitude: -10.0}, 150)
		if err != nil {
			t.Fatalf("ListNearbySneakyCandidates(pole): %v", err)
		}
		foundPole := false
		for _, m := range poleNearby {
			if m.Note.ID == idPole {
				foundPole = true
			}
		}
		if !foundPole {
			t.Errorf("near-pole sneaky note was missed by ListNearbySneakyCandidates")
		}
	})
}
