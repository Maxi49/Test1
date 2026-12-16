package service

import (
	"context"

	"airnotes/backend/internal/domain"
	"airnotes/backend/internal/repository"
	"airnotes/backend/internal/storage"
	"github.com/google/uuid"
)

// MediaService enforces note content authorization before opening stored image or audio files.
type MediaService struct {
	notes                 repository.NoteRepository
	mediaStorage          storage.MediaStorage
	proximityRadiusMeters float64
}

// NewMediaService constructs a MediaService.
func NewMediaService(
	notes repository.NoteRepository,
	mediaStorage storage.MediaStorage,
	proximityRadiusMeters float64,
) *MediaService {
	return &MediaService{
		notes:                 notes,
		mediaStorage:          mediaStorage,
		proximityRadiusMeters: proximityRadiusMeters,
	}
}

// GetImage authorizes note read access, records unlock/discovery if applicable, and opens the requested image stream.
func (s *MediaService) GetImage(ctx context.Context, viewerID, noteID, imageID uuid.UUID, viewerLocation *domain.Coordinates) (*MediaStream, error) {
	meta, decision, _, err := authorizeNoteRead(ctx, s.notes, viewerID, noteID, viewerLocation, s.proximityRadiusMeters)
	if err != nil {
		return nil, err
	}

	var target *domain.NoteImage
	for i := range meta.Images {
		if meta.Images[i].ID == imageID {
			target = &meta.Images[i]
			break
		}
	}
	if target == nil {
		return nil, domain.ErrNotFound
	}

	if err := persistAccessState(ctx, s.notes, viewerID, noteID, decision); err != nil {
		return nil, err
	}

	reader, err := s.mediaStorage.Open(ctx, target.StorageKey)
	if err != nil {
		return nil, err
	}

	return &MediaStream{
		Reader:    reader,
		MimeType:  target.MimeType,
		SizeBytes: target.SizeBytes,
	}, nil
}

// GetAudio authorizes note read access, records unlock/discovery if applicable, and opens the note's audio stream.
func (s *MediaService) GetAudio(ctx context.Context, viewerID, noteID uuid.UUID, viewerLocation *domain.Coordinates) (*MediaStream, error) {
	meta, decision, _, err := authorizeNoteRead(ctx, s.notes, viewerID, noteID, viewerLocation, s.proximityRadiusMeters)
	if err != nil {
		return nil, err
	}

	if !hasAudioAttachment(meta.Note) {
		return nil, domain.ErrNotFound
	}

	if err := persistAccessState(ctx, s.notes, viewerID, noteID, decision); err != nil {
		return nil, err
	}

	reader, err := s.mediaStorage.Open(ctx, *meta.Note.AudioStorageKey)
	if err != nil {
		return nil, err
	}

	return &MediaStream{
		Reader:    reader,
		MimeType:  *meta.Note.AudioMimeType,
		SizeBytes: *meta.Note.AudioSizeBytes,
	}, nil
}
