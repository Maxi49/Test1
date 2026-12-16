package service_test

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"testing"

	"airnotes/backend/internal/domain"
	"airnotes/backend/internal/service"
	"github.com/google/uuid"
)

func intPtr(v int) *int       { return &v }
func boolPtr(v bool) *bool    { return &v }

func TestNoteService_CreateValidationAndOrphanCleanup(t *testing.T) {
	ctx := context.Background()
	users := newFakeUserRepo()
	friendships := newFakeFriendshipRepo(users)
	notes := newFakeNoteRepo(users, friendships)
	media := newFakeMediaStorage()
	audioNorm := &fakeAudioNormalizer{}
	svc := service.NewNoteService(notes, users, media, audioNorm, 150)

	author := &domain.User{Username: "creator", Email: "c@example.com", PasswordHash: "h", DisplayName: "Creator"}
	_ = users.Create(ctx, author)
	pngBytes := makeValidPNG()

	t.Run("text-only note trims fields and returns non-nil empty Images slice", func(t *testing.T) {
		detail, err := svc.CreateNote(ctx, author.ID, service.CreateNoteInput{
			Title:       "  My First Note  ",
			Description: "  Peaceful afternoon  ",
			Latitude:    -34.603722,
			Longitude:   -58.381592,
			Visibility:  domain.VisibilityPublicGlobal,
			IsSneaky:    false,
		})
		if err != nil {
			t.Fatalf("CreateNote failed: %v", err)
		}
		if detail.Title != "My First Note" || detail.Description != "Peaceful afternoon" {
			t.Errorf("title/desc not trimmed: %q / %q", detail.Title, detail.Description)
		}
		if !detail.IsOwner || !detail.IsUnlocked {
			t.Errorf("expected IsOwner=true, IsUnlocked=true")
		}
		if detail.Images == nil || len(detail.Images) != 0 {
			t.Errorf("expected non-nil empty Images slice, got %#v", detail.Images)
		}
		if detail.Audio != nil {
			t.Errorf("expected nil Audio")
		}
		if detail.Author.ID != author.ID || detail.Author.Username != "creator" {
			t.Errorf("author not populated: %+v", detail.Author)
		}
	})

	t.Run("in_app + gallery + audio defaults primary to in_app and formats media URLs", func(t *testing.T) {
		detail, err := svc.CreateNote(ctx, author.ID, service.CreateNoteInput{
			Title:       "Photo Note",
			Description: "Captured here",
			Latitude:    0,
			Longitude:   0,
			Visibility:  domain.VisibilityPublicOnsite,
			Images: []service.ImageUpload{
				{Filename: "gal1.png", Origin: domain.ImageOriginGallery, Data: pngBytes},
				{Filename: "cam.png", Origin: domain.ImageOriginInApp, Data: pngBytes},
				{Filename: "gal2.png", Origin: domain.ImageOriginGallery, Data: pngBytes},
			},
			Audio: &service.AudioUpload{Filename: "voice.wav", Data: []byte("raw-audio-bytes")},
		})
		if err != nil {
			t.Fatalf("CreateNote with media failed: %v", err)
		}
		if len(detail.Images) != 3 {
			t.Fatalf("len(Images) = %d, want 3", len(detail.Images))
		}
		if detail.Images[0].IsPrimary || !detail.Images[1].IsPrimary || detail.Images[2].IsPrimary {
			t.Errorf("expected in_app image at index 1 to be primary, got %+v", detail.Images)
		}
		wantImgURL := fmt.Sprintf("/api/notes/%s/images/%s", detail.ID, detail.Images[1].ID)
		if detail.Images[1].URL != wantImgURL {
			t.Errorf("image URL = %q, want %q", detail.Images[1].URL, wantImgURL)
		}
		if detail.Audio == nil || detail.Audio.MimeType != "audio/mp4" || detail.Audio.URL != fmt.Sprintf("/api/notes/%s/audio", detail.ID) {
			t.Errorf("unexpected Audio DTO: %+v", detail.Audio)
		}
	})

	t.Run("explicit primary index overrides in_app default", func(t *testing.T) {
		detail, err := svc.CreateNote(ctx, author.ID, service.CreateNoteInput{
			Title:                "Override",
			Description:          "Gallery primary",
			Latitude:             10,
			Longitude:            20,
			Visibility:           domain.VisibilityPublicGlobal,
			ExplicitPrimaryIndex: intPtr(1),
			Images: []service.ImageUpload{
				{Filename: "cam.png", Origin: domain.ImageOriginInApp, Data: pngBytes},
				{Filename: "gal.png", Origin: domain.ImageOriginGallery, Data: pngBytes},
			},
		})
		if err != nil {
			t.Fatalf("CreateNote failed: %v", err)
		}
		if detail.Images[0].IsPrimary || !detail.Images[1].IsPrimary {
			t.Errorf("expected index 1 to be primary, got %+v", detail.Images)
		}
	})

	t.Run("input and media validation errors", func(t *testing.T) {
		elevenImages := make([]service.ImageUpload, 11)
		for i := range elevenImages {
			elevenImages[i] = service.ImageUpload{Filename: "p.png", Origin: domain.ImageOriginGallery, Data: pngBytes}
		}

		// Oversized media payloads (prefix image with valid PNG header so size check—not MIME check—is exercised)
		oversizedImg := make([]byte, 10*1024*1024+1)
		copy(oversizedImg, pngBytes)
		oversizedAudio := make([]byte, 25*1024*1024+1)

		cases := []struct {
			name    string
			in      service.CreateNoteInput
			wantErr error
		}{
			{"empty title", service.CreateNoteInput{Title: "   ", Description: "ok", Visibility: domain.VisibilityPublicGlobal}, domain.ErrInvalidInput},
			{"overlong title", service.CreateNoteInput{Title: strings.Repeat("t", 201), Description: "ok", Visibility: domain.VisibilityPublicGlobal}, domain.ErrInvalidInput},
			{"empty description", service.CreateNoteInput{Title: "ok", Description: "   ", Visibility: domain.VisibilityPublicGlobal}, domain.ErrInvalidInput},
			{"overlong description", service.CreateNoteInput{Title: "ok", Description: strings.Repeat("d", 10001), Visibility: domain.VisibilityPublicGlobal}, domain.ErrInvalidInput},
			{"invalid latitude", service.CreateNoteInput{Title: "ok", Description: "ok", Latitude: 95, Visibility: domain.VisibilityPublicGlobal}, domain.ErrInvalidInput},
			{"NaN longitude", service.CreateNoteInput{Title: "ok", Description: "ok", Longitude: math.NaN(), Visibility: domain.VisibilityPublicGlobal}, domain.ErrInvalidInput},
			{"invalid visibility", service.CreateNoteInput{Title: "ok", Description: "ok", Visibility: "BOGUS"}, domain.ErrInvalidInput},
			{"too many images", service.CreateNoteInput{Title: "ok", Description: "ok", Visibility: domain.VisibilityPublicGlobal, Images: elevenImages}, domain.ErrInvalidMedia},
			{"empty image bytes", service.CreateNoteInput{Title: "ok", Description: "ok", Visibility: domain.VisibilityPublicGlobal, Images: []service.ImageUpload{{Origin: domain.ImageOriginGallery, Data: nil}}}, domain.ErrInvalidMedia},
			{"oversized image >10MB", service.CreateNoteInput{Title: "ok", Description: "ok", Visibility: domain.VisibilityPublicGlobal, Images: []service.ImageUpload{{Origin: domain.ImageOriginGallery, Data: oversizedImg}}}, domain.ErrInvalidMedia},
			{"non-image MIME", service.CreateNoteInput{Title: "ok", Description: "ok", Visibility: domain.VisibilityPublicGlobal, Images: []service.ImageUpload{{Origin: domain.ImageOriginGallery, Data: []byte("plain text not image")}}}, domain.ErrInvalidMedia},
			{"invalid image origin", service.CreateNoteInput{Title: "ok", Description: "ok", Visibility: domain.VisibilityPublicGlobal, Images: []service.ImageUpload{{Origin: "camera", Data: pngBytes}}}, domain.ErrInvalidInput},
			{"out-of-bounds primary index", service.CreateNoteInput{Title: "ok", Description: "ok", Visibility: domain.VisibilityPublicGlobal, ExplicitPrimaryIndex: intPtr(2), Images: []service.ImageUpload{{Origin: domain.ImageOriginGallery, Data: pngBytes}}}, domain.ErrInvalidInput},
			{"empty audio bytes", service.CreateNoteInput{Title: "ok", Description: "ok", Visibility: domain.VisibilityPublicGlobal, Audio: &service.AudioUpload{Filename: "a.wav", Data: nil}}, domain.ErrInvalidMedia},
			{"oversized audio >25MB", service.CreateNoteInput{Title: "ok", Description: "ok", Visibility: domain.VisibilityPublicGlobal, Audio: &service.AudioUpload{Filename: "big.wav", Data: oversizedAudio}}, domain.ErrInvalidMedia},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				if _, err := svc.CreateNote(ctx, author.ID, tc.in); !errors.Is(err, tc.wantErr) {
					t.Errorf("CreateNote(%s) err = %v, want %v", tc.name, err, tc.wantErr)
				}
			})
		}
	})

	t.Run("cleans up saved media files if repository Create fails", func(t *testing.T) {
		freshMedia := newFakeMediaStorage()
		notes.createErr = errors.New("simulated db failure")
		defer func() { notes.createErr = nil }()

		failSvc := service.NewNoteService(notes, users, freshMedia, audioNorm, 150)
		_, err := failSvc.CreateNote(ctx, author.ID, service.CreateNoteInput{
			Title:       "Fail DB",
			Description: "Should cleanup files",
			Latitude:    1,
			Longitude:   1,
			Visibility:  domain.VisibilityPublicGlobal,
			Images:      []service.ImageUpload{{Filename: "a.png", Origin: domain.ImageOriginInApp, Data: pngBytes}},
			Audio:       &service.AudioUpload{Filename: "a.wav", Data: []byte("audio")},
		})
		if err == nil {
			t.Fatalf("expected error from failing repo Create")
		}
		if len(freshMedia.files) != 0 {
			t.Errorf("expected orphan files to be cleaned up, remaining keys: %v", freshMedia.files)
		}
	})
}

func TestNoteService_AccessSneakyLifecycleRevocationAndRemoteEditDelete(t *testing.T) {
	ctx := context.Background()
	users := newFakeUserRepo()
	friendships := newFakeFriendshipRepo(users)
	notes := newFakeNoteRepo(users, friendships)
	media := newFakeMediaStorage()
	audioNorm := &fakeAudioNormalizer{}
	svc := service.NewNoteService(notes, users, media, audioNorm, 150)

	owner := &domain.User{Username: "owner", Email: "o@example.com", PasswordHash: "h", DisplayName: "Owner"}
	friend := &domain.User{Username: "friend", Email: "f@example.com", PasswordHash: "h", DisplayName: "Friend"}
	stranger := &domain.User{Username: "stranger", Email: "s@example.com", PasswordHash: "h", DisplayName: "Stranger"}
	for _, u := range []*domain.User{owner, friend, stranger} {
		_ = users.Create(ctx, u)
	}
	fReq, _ := friendships.CreateRequest(ctx, owner.ID, friend.ID)
	_, _ = friendships.Accept(ctx, fReq.ID)

	noteLoc := domain.Coordinates{Latitude: -34.603722, Longitude: -58.381592}
	nearLoc := domain.Coordinates{Latitude: -34.603700, Longitude: -58.381592} // ~2.4m away
	farLoc := domain.Coordinates{Latitude: 40.712776, Longitude: -74.005974}   // NYC (~8500km away)
	buenosAiresBox := domain.BoundingBox{MinLat: -34.7, MaxLat: -34.5, MinLng: -58.5, MaxLng: -58.2}
	pngBytes := makeValidPNG()

	// Create a sneaky FRIENDS_ONLY note with image and audio
	sneakyFriendNote, err := svc.CreateNote(ctx, owner.ID, service.CreateNoteInput{
		Title:       "Secret Club",
		Description: "Friends only secret",
		Latitude:    noteLoc.Latitude,
		Longitude:   noteLoc.Longitude,
		Visibility:  domain.VisibilityFriendsOnly,
		IsSneaky:    true,
		Images:      []service.ImageUpload{{Filename: "1.png", Origin: domain.ImageOriginInApp, Data: pngBytes}},
		Audio:       &service.AudioUpload{Filename: "1.wav", Data: []byte("audio1")},
	})
	if err != nil {
		t.Fatalf("CreateNote(sneakyFriendNote): %v", err)
	}

	// Create a non-sneaky PUBLIC_ONSITE note
	onsiteNote, err := svc.CreateNote(ctx, owner.ID, service.CreateNoteInput{
		Title:       "Public Onsite",
		Description: "Unlock in person",
		Latitude:    noteLoc.Latitude,
		Longitude:   noteLoc.Longitude,
		Visibility:  domain.VisibilityPublicOnsite,
		IsSneaky:    false,
	})
	if err != nil {
		t.Fatalf("CreateNote(onsiteNote): %v", err)
	}

	t.Run("ListMapNotes persists sneaky discovery ONLY (never unlock) and never leaks locked content", func(t *testing.T) {
		// Friend far away: sneakyFriendNote absent; onsiteNote present as LOCKED pin
		pinsFar, err := svc.ListMapNotes(ctx, friend.ID, service.MapQueryInput{
			Viewport:     buenosAiresBox,
			UserLocation: farLoc,
		})
		if err != nil {
			t.Fatalf("ListMapNotes(far): %v", err)
		}
		if len(pinsFar) != 1 || pinsFar[0].ID != onsiteNote.ID {
			t.Fatalf("expected only onsiteNote when far, got %+v", pinsFar)
		}
		locked := pinsFar[0]
		if locked.IsUnlocked || locked.Title != nil || locked.Description != nil || locked.Images != nil || locked.Audio != nil || locked.UpdatedAt != nil {
			t.Errorf("LOCKED pin leaked content fields: %+v", locked)
		}

		// Friend enters proximity -> ListMapNotes records discovery ONLY, NOT unlock
		notes.discoveryCalls = 0
		notes.unlockCalls = 0
		pinsNear, err := svc.ListMapNotes(ctx, friend.ID, service.MapQueryInput{
			Viewport:     buenosAiresBox,
			UserLocation: nearLoc,
		})
		if err != nil {
			t.Fatalf("ListMapNotes(near): %v", err)
		}
		if len(pinsNear) != 2 {
			t.Fatalf("expected 2 pins when near, got %d", len(pinsNear))
		}
		if notes.discoveryCalls == 0 {
			t.Errorf("expected UpsertDiscovery to be called when near sneaky note")
		}
		if notes.unlockCalls != 0 {
			t.Errorf("ListMapNotes MUST NOT call UpsertUnlock, got %d calls", notes.unlockCalls)
		}

		// Friend walks away WITHOUT calling GetNote -> sneakyFriendNote STILL appears on map, but LOCKED!
		pinsAfterWalkAway, err := svc.ListMapNotes(ctx, friend.ID, service.MapQueryInput{
			Viewport:     buenosAiresBox,
			UserLocation: farLoc,
		})
		if err != nil {
			t.Fatalf("ListMapNotes(after walk away): %v", err)
		}
		if len(pinsAfterWalkAway) != 2 {
			t.Fatalf("expected discovered sneaky note to persist on map after walking away, got %d pins", len(pinsAfterWalkAway))
		}
		for _, p := range pinsAfterWalkAway {
			if p.IsUnlocked || p.Title != nil || p.Description != nil || p.Images != nil || p.Audio != nil {
				t.Errorf("expected pin %v to be locked after walking away without GetNote, got %+v", p.ID, p)
			}
		}
	})

	t.Run("ListProfileNotes hides sneaky even after discovery and is strictly read-only", func(t *testing.T) {
		notes.discoveryCalls = 0
		notes.unlockCalls = 0

		// Friend near the note views owner's profile: sneakyFriendNote MUST still be hidden!
		profilePins, err := svc.ListProfileNotes(ctx, friend.ID, owner.ID, &nearLoc)
		if err != nil {
			t.Fatalf("ListProfileNotes failed: %v", err)
		}
		if len(profilePins) != 1 || profilePins[0].ID != onsiteNote.ID {
			t.Fatalf("expected only non-sneaky onsiteNote on profile, got %+v", profilePins)
		}
		if notes.discoveryCalls != 0 || notes.unlockCalls != 0 {
			t.Errorf("ListProfileNotes MUST be read-only (discovery=%d unlock=%d)", notes.discoveryCalls, notes.unlockCalls)
		}

		// Stranger viewing owner's profile far away sees onsiteNote locked (no content leaked)
		strangerProfile, err := svc.ListProfileNotes(ctx, stranger.ID, owner.ID, &farLoc)
		if err != nil {
			t.Fatalf("ListProfileNotes(stranger): %v", err)
		}
		if len(strangerProfile) != 1 || strangerProfile[0].IsUnlocked || strangerProfile[0].Title != nil {
			t.Errorf("expected locked onsiteNote for stranger on profile, got %+v", strangerProfile)
		}
	})

	t.Run("GetNote proximity unlock persists, then immediate revocation on unfriend and PRIVATE_TOTAL", func(t *testing.T) {
		// Friend far away before unlock -> ErrNoteLocked (since already discovered)
		if _, err := svc.GetNote(ctx, friend.ID, sneakyFriendNote.ID, &farLoc); !errors.Is(err, domain.ErrNoteLocked) {
			t.Errorf("GetNote(friend far before unlock) err = %v, want ErrNoteLocked", err)
		}

		// Stranger far or near -> ErrNotFound (not a friend)
		if _, err := svc.GetNote(ctx, stranger.ID, sneakyFriendNote.ID, &nearLoc); !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("GetNote(stranger on FRIENDS_ONLY) err = %v, want ErrNotFound", err)
		}

		// Friend near -> unlocks & persists
		detail, err := svc.GetNote(ctx, friend.ID, sneakyFriendNote.ID, &nearLoc)
		if err != nil {
			t.Fatalf("GetNote(friend near) failed: %v", err)
		}
		if detail.Title != "Secret Club" || !detail.IsUnlocked || detail.IsOwner {
			t.Errorf("unexpected detail: %+v", detail)
		}

		// Friend walks away (nil location) -> STILL unlocked!
		detailRemote, err := svc.GetNote(ctx, friend.ID, sneakyFriendNote.ID, nil)
		if err != nil || detailRemote.Title != "Secret Club" {
			t.Fatalf("expected persistent unlock after walking away, got (%+v, %v)", detailRemote, err)
		}

		// Unfriend -> IMMEDIATE revocation!
		if err := friendships.DeleteBetween(ctx, owner.ID, friend.ID); err != nil {
			t.Fatalf("DeleteBetween: %v", err)
		}
		if _, err := svc.GetNote(ctx, friend.ID, sneakyFriendNote.ID, &nearLoc); !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("expected immediate ErrNotFound after unfriend, got %v", err)
		}

		// Unlock onsiteNote as stranger, then owner switches it to PRIVATE_TOTAL -> IMMEDIATE revocation!
		if _, err := svc.GetNote(ctx, stranger.ID, onsiteNote.ID, &nearLoc); err != nil {
			t.Fatalf("stranger unlock onsiteNote: %v", err)
		}
		if _, err := svc.UpdateNote(ctx, owner.ID, onsiteNote.ID, service.UpdateNoteInput{
			Title:       "Now Private",
			Description: "Only for me",
			Visibility:  domain.VisibilityPrivateTotal,
		}); err != nil {
			t.Fatalf("owner switch to PRIVATE_TOTAL: %v", err)
		}
		if _, err := svc.GetNote(ctx, stranger.ID, onsiteNote.ID, &nearLoc); !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("expected immediate ErrNotFound after switching to PRIVATE_TOTAL, got %v", err)
		}
	})

	t.Run("UpdateNote remote edit, primary image change, audio removal, and DeleteNote media cleanup", func(t *testing.T) {
		// Non-owner cannot update, set primary image, or delete
		if _, err := svc.UpdateNote(ctx, stranger.ID, sneakyFriendNote.ID, service.UpdateNoteInput{
			Title: "Hack", Description: "Hack", Visibility: domain.VisibilityPublicGlobal,
		}); !errors.Is(err, domain.ErrForbidden) {
			t.Errorf("non-owner UpdateNote err = %v, want ErrForbidden", err)
		}
		if _, err := svc.SetPrimaryImage(ctx, stranger.ID, sneakyFriendNote.ID, sneakyFriendNote.Images[0].ID); !errors.Is(err, domain.ErrForbidden) {
			t.Errorf("non-owner SetPrimaryImage err = %v, want ErrForbidden", err)
		}
		if err := svc.DeleteNote(ctx, stranger.ID, sneakyFriendNote.ID); !errors.Is(err, domain.ErrForbidden) {
			t.Errorf("non-owner DeleteNote err = %v, want ErrForbidden", err)
		}

		// Conflicting update flags -> ErrInvalidInput
		existingImgID := sneakyFriendNote.Images[0].ID
		if _, err := svc.UpdateNote(ctx, owner.ID, sneakyFriendNote.ID, service.UpdateNoteInput{
			Title:                        "Conflict",
			Description:                  "Conflict",
			Visibility:                   domain.VisibilityPublicGlobal,
			ExplicitPrimaryImageID:       &existingImgID,
			ExplicitPrimaryNewImageIndex: intPtr(0),
			AddImages:                    []service.ImageUpload{{Filename: "2.png", Origin: domain.ImageOriginGallery, Data: pngBytes}},
		}); !errors.Is(err, domain.ErrInvalidInput) {
			t.Errorf("conflicting primary selectors err = %v, want ErrInvalidInput", err)
		}
		if _, err := svc.UpdateNote(ctx, owner.ID, sneakyFriendNote.ID, service.UpdateNoteInput{
			Title:       "Conflict",
			Description: "Conflict",
			Visibility:  domain.VisibilityPublicGlobal,
			Audio:       &service.AudioUpload{Filename: "new.wav", Data: []byte("a")},
			RemoveAudio: true,
		}); !errors.Is(err, domain.ErrInvalidInput) {
			t.Errorf("Audio + RemoveAudio err = %v, want ErrInvalidInput", err)
		}

		// Owner updates: preserves IsSneaky when nil, adds new gallery image and sets it primary, removes audio
		updated, err := svc.UpdateNote(ctx, owner.ID, sneakyFriendNote.ID, service.UpdateNoteInput{
			Title:                        "Edited Remotely",
			Description:                  "Still sneaky",
			Visibility:                   domain.VisibilityPublicGlobal,
			IsSneaky:                     nil, // preserve true
			AddImages:                    []service.ImageUpload{{Filename: "2.png", Origin: domain.ImageOriginGallery, Data: pngBytes}},
			ExplicitPrimaryNewImageIndex: intPtr(0),
			RemoveAudio:                  true,
		})
		if err != nil {
			t.Fatalf("UpdateNote failed: %v", err)
		}
		if !updated.IsSneaky {
			t.Errorf("expected IsSneaky to be preserved as true when nil")
		}
		if updated.Audio != nil {
			t.Errorf("expected Audio to be nil after RemoveAudio=true")
		}
		if len(updated.Images) != 2 || updated.Images[0].IsPrimary || !updated.Images[1].IsPrimary {
			t.Errorf("expected newly added image to become primary, got %+v", updated.Images)
		}

		// Owner flips IsSneaky to false and deletes primary image -> promotes remaining image
		updated2, err := svc.UpdateNote(ctx, owner.ID, sneakyFriendNote.ID, service.UpdateNoteInput{
			Title:          "Not Sneaky",
			Description:    "Primary deleted",
			Visibility:     domain.VisibilityPublicGlobal,
			IsSneaky:       boolPtr(false),
			RemoveImageIDs: []uuid.UUID{updated.Images[1].ID},
		})
		if err != nil {
			t.Fatalf("UpdateNote #2 failed: %v", err)
		}
		if updated2.IsSneaky {
			t.Errorf("expected IsSneaky=false")
		}
		if len(updated2.Images) != 1 || !updated2.Images[0].IsPrimary {
			t.Errorf("expected remaining image promoted to primary, got %+v", updated2.Images)
		}

		// Owner deletes note remotely -> all media files cleaned up from storage
		if err := svc.DeleteNote(ctx, owner.ID, sneakyFriendNote.ID); err != nil {
			t.Fatalf("DeleteNote failed: %v", err)
		}
		if _, err := svc.GetNote(ctx, owner.ID, sneakyFriendNote.ID, nil); !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("GetNote after delete err = %v, want ErrNotFound", err)
		}
		if len(media.files) != 0 {
			t.Errorf("expected all media files for deleted notes to be removed from storage, left: %v", media.files)
		}
	})
}

func TestNoteService_UpdateEdgeCasesAndViewportSeparation(t *testing.T) {
	ctx := context.Background()
	users := newFakeUserRepo()
	friendships := newFakeFriendshipRepo(users)
	notes := newFakeNoteRepo(users, friendships)
	media := newFakeMediaStorage()
	audioNorm := &fakeAudioNormalizer{}
	svc := service.NewNoteService(notes, users, media, audioNorm, 150)

	owner := &domain.User{Username: "u_owner", Email: "uo@example.com", PasswordHash: "h", DisplayName: "Owner"}
	viewer := &domain.User{Username: "u_viewer", Email: "uv@example.com", PasswordHash: "h", DisplayName: "Viewer"}
	_ = users.Create(ctx, owner)
	_ = users.Create(ctx, viewer)

	pngBytes := makeValidPNG()
	baLoc := domain.Coordinates{Latitude: -34.603722, Longitude: -58.381592}
	farLoc := domain.Coordinates{Latitude: 40.712776, Longitude: -74.005974}
	baBox := domain.BoundingBox{MinLat: -34.7, MaxLat: -34.5, MinLng: -58.5, MaxLng: -58.2}
	tokyoBox := domain.BoundingBox{MinLat: 35.0, MaxLat: 36.0, MinLng: 139.0, MaxLng: 140.0}

	t.Run("ListMapNotes separates viewport from physical GPS for sneaky discovery and validates inputs", func(t *testing.T) {
		// Invalid viewport and invalid user location -> ErrInvalidInput
		if _, err := svc.ListMapNotes(ctx, viewer.ID, service.MapQueryInput{
			Viewport:     domain.BoundingBox{MinLat: 10, MaxLat: 5, MinLng: 0, MaxLng: 1},
			UserLocation: baLoc,
		}); !errors.Is(err, domain.ErrInvalidInput) {
			t.Errorf("invalid viewport err = %v, want ErrInvalidInput", err)
		}
		if _, err := svc.ListMapNotes(ctx, viewer.ID, service.MapQueryInput{
			Viewport:     baBox,
			UserLocation: domain.Coordinates{Latitude: 95, Longitude: 0},
		}); !errors.Is(err, domain.ErrInvalidInput) {
			t.Errorf("invalid user location err = %v, want ErrInvalidInput", err)
		}

		// Empty result returns non-nil empty slice
		emptyPins, err := svc.ListMapNotes(ctx, viewer.ID, service.MapQueryInput{Viewport: tokyoBox, UserLocation: farLoc})
		if err != nil || emptyPins == nil || len(emptyPins) != 0 {
			t.Fatalf("expected non-nil empty slice, got (%#v, %v)", emptyPins, err)
		}

		// Create a PUBLIC_GLOBAL sneaky note in Buenos Aires
		globalSneaky, err := svc.CreateNote(ctx, owner.ID, service.CreateNoteInput{
			Title:       "Global Secret",
			Description: "Discover nearby, read forever",
			Latitude:    baLoc.Latitude,
			Longitude:   baLoc.Longitude,
			Visibility:  domain.VisibilityPublicGlobal,
			IsSneaky:    true,
		})
		if err != nil {
			t.Fatalf("CreateNote: %v", err)
		}

		// Viewer physically in BA while viewport is panned to Tokyo: returns 0 pins (Tokyo is empty),
		// MUST still persist discovery via ListNearbySneakyCandidates!
		notes.discoveryCalls = 0
		notes.unlockCalls = 0
		tokyoPins, err := svc.ListMapNotes(ctx, viewer.ID, service.MapQueryInput{
			Viewport:     tokyoBox,
			UserLocation: baLoc,
		})
		if err != nil {
			t.Fatalf("ListMapNotes(tokyo): %v", err)
		}
		if len(tokyoPins) != 0 {
			t.Errorf("expected 0 pins in Tokyo viewport, got %d", len(tokyoPins))
		}
		if notes.discoveryCalls == 0 || notes.unlockCalls != 0 {
			t.Errorf("expected discoveryCalls>0 and unlockCalls==0, got d=%d u=%d", notes.discoveryCalls, notes.unlockCalls)
		}

		// Viewer walks away to NYC and pans map back to BA -> PUBLIC_GLOBAL sneaky note is visible AND unlocked!
		baPins, err := svc.ListMapNotes(ctx, viewer.ID, service.MapQueryInput{
			Viewport:     baBox,
			UserLocation: farLoc,
		})
		if err != nil {
			t.Fatalf("ListMapNotes(ba after walk): %v", err)
		}
		if len(baPins) != 1 || baPins[0].ID != globalSneaky.ID || !baPins[0].IsUnlocked || baPins[0].Title == nil {
			t.Errorf("expected discovered PUBLIC_GLOBAL sneaky note unlocked on map, got %+v", baPins)
		}

		// GetNote with invalid coordinates -> ErrInvalidInput
		badLoc := domain.Coordinates{Latitude: -91, Longitude: 0}
		if _, err := svc.GetNote(ctx, viewer.ID, globalSneaky.ID, &badLoc); !errors.Is(err, domain.ErrInvalidInput) {
			t.Errorf("GetNote invalid coords err = %v, want ErrInvalidInput", err)
		}

		// ListProfileNotes error cases + empty non-nil slice
		if _, err := svc.ListProfileNotes(ctx, viewer.ID, uuid.New(), nil); !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("ListProfileNotes missing user err = %v, want ErrNotFound", err)
		}
		if _, err := svc.ListProfileNotes(ctx, viewer.ID, owner.ID, &badLoc); !errors.Is(err, domain.ErrInvalidInput) {
			t.Errorf("ListProfileNotes invalid coords err = %v, want ErrInvalidInput", err)
		}
		emptyProf, err := svc.ListProfileNotes(ctx, viewer.ID, owner.ID, nil)
		if err != nil || emptyProf == nil || len(emptyProf) != 0 {
			t.Errorf("expected non-nil empty profile slice (only sneaky note exists), got (%#v, %v)", emptyProf, err)
		}
	})

	t.Run("UpdateNote validates bounds, continues SortOrder, replaces audio cleanly, and rolls back files on DB error", func(t *testing.T) {
		note, err := svc.CreateNote(ctx, owner.ID, service.CreateNoteInput{
			Title:       "Base Note",
			Description: "Two images and audio",
			Latitude:    1,
			Longitude:   2,
			Visibility:  domain.VisibilityPublicGlobal,
			Images: []service.ImageUpload{
				{Filename: "img0.png", Origin: domain.ImageOriginGallery, Data: pngBytes},
				{Filename: "img1.png", Origin: domain.ImageOriginGallery, Data: pngBytes},
			},
			Audio: &service.AudioUpload{Filename: "v1.wav", Data: []byte("audio-v1")},
		})
		if err != nil {
			t.Fatalf("CreateNote: %v", err)
		}
		origFilesCount := len(media.files)

		// RemoveImageIDs containing non-member UUID -> ErrInvalidInput
		if _, err := svc.UpdateNote(ctx, owner.ID, note.ID, service.UpdateNoteInput{
			Title: "T", Description: "D", Visibility: domain.VisibilityPublicGlobal,
			RemoveImageIDs: []uuid.UUID{uuid.New()},
		}); !errors.Is(err, domain.ErrInvalidInput) {
			t.Errorf("unknown RemoveImageID err = %v, want ErrInvalidInput", err)
		}

		// ExplicitPrimaryNewImageIndex out of bounds -> ErrInvalidInput
		if _, err := svc.UpdateNote(ctx, owner.ID, note.ID, service.UpdateNoteInput{
			Title: "T", Description: "D", Visibility: domain.VisibilityPublicGlobal,
			AddImages:                    []service.ImageUpload{{Filename: "x.png", Origin: domain.ImageOriginGallery, Data: pngBytes}},
			ExplicitPrimaryNewImageIndex: intPtr(3),
		}); !errors.Is(err, domain.ErrInvalidInput) {
			t.Errorf("out-of-bounds ExplicitPrimaryNewImageIndex err = %v, want ErrInvalidInput", err)
		}

		// Exceeding 10 total images -> ErrInvalidMedia (2 kept + 9 added = 11)
		nineImgs := make([]service.ImageUpload, 9)
		for i := range nineImgs {
			nineImgs[i] = service.ImageUpload{Filename: "extra.png", Origin: domain.ImageOriginGallery, Data: pngBytes}
		}
		if _, err := svc.UpdateNote(ctx, owner.ID, note.ID, service.UpdateNoteInput{
			Title: "T", Description: "D", Visibility: domain.VisibilityPublicGlobal,
			AddImages: nineImgs,
		}); !errors.Is(err, domain.ErrInvalidMedia) {
			t.Errorf(">10 total images on update err = %v, want ErrInvalidMedia", err)
		}

		// Oversized audio on UpdateNote -> ErrInvalidMedia
		if _, err := svc.UpdateNote(ctx, owner.ID, note.ID, service.UpdateNoteInput{
			Title: "T", Description: "D", Visibility: domain.VisibilityPublicGlobal,
			Audio: &service.AudioUpload{Filename: "huge.wav", Data: make([]byte, 25*1024*1024+1)},
		}); !errors.Is(err, domain.ErrInvalidMedia) {
			t.Errorf("oversized audio on update err = %v, want ErrInvalidMedia", err)
		}

		// DB failure during UpdateNote cleans up newly saved image & audio while preserving existing files
		notes.updateErr = errors.New("simulated update db error")
		_, err = svc.UpdateNote(ctx, owner.ID, note.ID, service.UpdateNoteInput{
			Title: "Fail", Description: "Fail", Visibility: domain.VisibilityPublicGlobal,
			AddImages: []service.ImageUpload{{Filename: "orphan.png", Origin: domain.ImageOriginGallery, Data: pngBytes}},
			Audio:     &service.AudioUpload{Filename: "orphan.wav", Data: []byte("orphan-audio")},
		})
		notes.updateErr = nil
		if err == nil {
			t.Fatalf("expected error on failing repo Update")
		}
		if len(media.files) != origFilesCount {
			t.Errorf("expected orphan files cleaned up on DB failure: had %d, now have %d", origFilesCount, len(media.files))
		}

		// Remove first image (sort_order 0), add a new image, and replace audio:
		// new image MUST continue from maxExistingSortOrder+1 (i.e. > images[1].SortOrder),
		// and old audio file + removed image MUST be deleted after commit!
		prevMaxSort := note.Images[1].SortOrder
		updated, err := svc.UpdateNote(ctx, owner.ID, note.ID, service.UpdateNoteInput{
			Title:          "Replaced Audio & Added Img",
			Description:    "Sort order continues",
			Visibility:     domain.VisibilityPublicGlobal,
			RemoveImageIDs: []uuid.UUID{note.Images[0].ID},
			AddImages:      []service.ImageUpload{{Filename: "img2.png", Origin: domain.ImageOriginGallery, Data: pngBytes}},
			Audio:          &service.AudioUpload{Filename: "v2.wav", Data: []byte("audio-v2-longer-payload")},
		})
		if err != nil {
			t.Fatalf("UpdateNote replace audio/image failed: %v", err)
		}
		if len(updated.Images) != 2 {
			t.Fatalf("expected 2 images after remove 1 + add 1, got %d", len(updated.Images))
		}
		if updated.Images[1].SortOrder <= prevMaxSort {
			t.Errorf("expected new image SortOrder > %d, got %d", prevMaxSort, updated.Images[1].SortOrder)
		}
		if updated.Audio == nil || updated.Audio.SizeBytes == note.Audio.SizeBytes {
			t.Errorf("expected replaced audio with updated size, got %+v (old %+v)", updated.Audio, note.Audio)
		}
		// Exactly 2 images + 1 audio should remain in storage (old image and old audio deleted)
		if len(media.files) != 3 {
			t.Errorf("expected exactly 3 files in storage after replacing 1 image + 1 audio, got %d", len(media.files))
		}
	})
}
