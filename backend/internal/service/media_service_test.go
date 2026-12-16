package service_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"testing"

	"airnotes/backend/internal/domain"
	"airnotes/backend/internal/service"
	"github.com/google/uuid"
)

func TestMediaService_AuthorizationAndPersistence(t *testing.T) {
	ctx := context.Background()
	users := newFakeUserRepo()
	friendships := newFakeFriendshipRepo(users)
	notes := newFakeNoteRepo(users, friendships)
	media := newFakeMediaStorage()
	audioNorm := &fakeAudioNormalizer{}

	noteSvc := service.NewNoteService(notes, users, media, audioNorm, 150)
	mediaSvc := service.NewMediaService(notes, media, 150)

	owner := &domain.User{Username: "m_owner", Email: "mo@example.com", PasswordHash: "h", DisplayName: "Owner"}
	viewer := &domain.User{Username: "m_viewer", Email: "mv@example.com", PasswordHash: "h", DisplayName: "Viewer"}
	_ = users.Create(ctx, owner)
	_ = users.Create(ctx, viewer)

	pngBytes := makeValidPNG()
	noteLoc := domain.Coordinates{Latitude: -34.60, Longitude: -58.38}
	nearLoc := domain.Coordinates{Latitude: -34.60, Longitude: -58.38}
	farLoc := domain.Coordinates{Latitude: 51.50, Longitude: -0.12}

	onsite, err := noteSvc.CreateNote(ctx, owner.ID, service.CreateNoteInput{
		Title:       "Media Onsite",
		Description: "Protected media",
		Latitude:    noteLoc.Latitude,
		Longitude:   noteLoc.Longitude,
		Visibility:  domain.VisibilityPublicOnsite,
		Images:      []service.ImageUpload{{Filename: "pic.png", Origin: domain.ImageOriginInApp, Data: pngBytes}},
		Audio:       &service.AudioUpload{Filename: "clip.wav", Data: []byte("wav-payload")},
	})
	if err != nil {
		t.Fatalf("CreateNote(onsite): %v", err)
	}
	imgID := onsite.Images[0].ID

	privateNote, err := noteSvc.CreateNote(ctx, owner.ID, service.CreateNoteInput{
		Title:       "Media Private",
		Description: "Secret media",
		Latitude:    noteLoc.Latitude,
		Longitude:   noteLoc.Longitude,
		Visibility:  domain.VisibilityPrivateTotal,
		Images:      []service.ImageUpload{{Filename: "priv.png", Origin: domain.ImageOriginInApp, Data: pngBytes}},
		Audio:       &service.AudioUpload{Filename: "priv.wav", Data: []byte("priv-audio")},
	})
	if err != nil {
		t.Fatalf("CreateNote(private): %v", err)
	}

	noAudioNote, err := noteSvc.CreateNote(ctx, owner.ID, service.CreateNoteInput{
		Title:       "No Audio",
		Description: "Text only",
		Latitude:    noteLoc.Latitude,
		Longitude:   noteLoc.Longitude,
		Visibility:  domain.VisibilityPublicGlobal,
	})
	if err != nil {
		t.Fatalf("CreateNote(noAudio): %v", err)
	}

	t.Run("locked viewer gets ErrNoteLocked and storage.Open is NEVER called", func(t *testing.T) {
		media.openCalls = 0
		if _, err := mediaSvc.GetImage(ctx, viewer.ID, onsite.ID, imgID, &farLoc); !errors.Is(err, domain.ErrNoteLocked) {
			t.Errorf("GetImage(far) err = %v, want ErrNoteLocked", err)
		}
		if _, err := mediaSvc.GetAudio(ctx, viewer.ID, onsite.ID, &farLoc); !errors.Is(err, domain.ErrNoteLocked) {
			t.Errorf("GetAudio(far) err = %v, want ErrNoteLocked", err)
		}
		if media.openCalls != 0 {
			t.Errorf("storage.Open called %d times on locked note, want 0", media.openCalls)
		}
	})

	t.Run("PRIVATE_TOTAL viewer gets ErrNotFound and storage.Open is NEVER called", func(t *testing.T) {
		media.openCalls = 0
		if _, err := mediaSvc.GetImage(ctx, viewer.ID, privateNote.ID, privateNote.Images[0].ID, &nearLoc); !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("GetImage(private) err = %v, want ErrNotFound", err)
		}
		if _, err := mediaSvc.GetAudio(ctx, viewer.ID, privateNote.ID, &nearLoc); !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("GetAudio(private) err = %v, want ErrNotFound", err)
		}
		if media.openCalls != 0 {
			t.Errorf("storage.Open called %d times on private note, want 0", media.openCalls)
		}
	})

	t.Run("owner reads private image and audio remotely without location", func(t *testing.T) {
		imgStream, err := mediaSvc.GetImage(ctx, owner.ID, privateNote.ID, privateNote.Images[0].ID, nil)
		if err != nil {
			t.Fatalf("owner GetImage failed: %v", err)
		}
		gotImg, _ := io.ReadAll(imgStream.Reader)
		_ = imgStream.Reader.Close()
		if !bytes.Equal(gotImg, pngBytes) || imgStream.MimeType != "image/png" {
			t.Errorf("unexpected image stream: mime=%q len=%d", imgStream.MimeType, len(gotImg))
		}

		audStream, err := mediaSvc.GetAudio(ctx, owner.ID, privateNote.ID, nil)
		if err != nil {
			t.Fatalf("owner GetAudio failed: %v", err)
		}
		gotAud, _ := io.ReadAll(audStream.Reader)
		_ = audStream.Reader.Close()
		if len(gotAud) == 0 || audStream.MimeType != "audio/mp4" {
			t.Errorf("unexpected audio stream: mime=%q len=%d", audStream.MimeType, len(gotAud))
		}
	})

	t.Run("near viewer unlocks via GetImage, persists unlock, then reads audio from afar", func(t *testing.T) {
		stream, err := mediaSvc.GetImage(ctx, viewer.ID, onsite.ID, imgID, &nearLoc)
		if err != nil {
			t.Fatalf("GetImage(near) failed: %v", err)
		}
		_ = stream.Reader.Close()

		// Now viewer is far away — persistent unlock allows GetAudio without location!
		audStream, err := mediaSvc.GetAudio(ctx, viewer.ID, onsite.ID, &farLoc)
		if err != nil {
			t.Fatalf("GetAudio(far after unlock) failed: %v", err)
		}
		_ = audStream.Reader.Close()
	})

	t.Run("missing image, missing audio, and invalid coordinates", func(t *testing.T) {
		if _, err := mediaSvc.GetImage(ctx, owner.ID, onsite.ID, uuid.New(), nil); !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("missing imageID err = %v, want ErrNotFound", err)
		}
		if _, err := mediaSvc.GetAudio(ctx, owner.ID, noAudioNote.ID, nil); !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("note without audio err = %v, want ErrNotFound", err)
		}
		badLoc := domain.Coordinates{Latitude: 99, Longitude: 0}
		if _, err := mediaSvc.GetImage(ctx, owner.ID, onsite.ID, imgID, &badLoc); !errors.Is(err, domain.ErrInvalidInput) {
			t.Errorf("invalid coords err = %v, want ErrInvalidInput", err)
		}
		if _, err := mediaSvc.GetAudio(ctx, owner.ID, onsite.ID, &badLoc); !errors.Is(err, domain.ErrInvalidInput) {
			t.Errorf("invalid coords audio err = %v, want ErrInvalidInput", err)
		}
	})
}
