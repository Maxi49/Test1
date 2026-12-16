package service

import (
	"context"
	"strings"
	"unicode/utf8"

	"airnotes/backend/internal/domain"
	"airnotes/backend/internal/repository"
	"github.com/google/uuid"
)

func toAuthorSummary(u domain.User) AuthorSummaryDTO {
	return AuthorSummaryDTO{
		ID:          u.ID,
		Username:    u.Username,
		DisplayName: u.DisplayName,
	}
}

// normalizeAndValidateProfileFields trims and validates display_name (1..80 runes) and bio (<=500 runes).
func normalizeAndValidateProfileFields(displayName, bio string) (string, string, error) {
	dn := strings.TrimSpace(displayName)
	b := strings.TrimSpace(bio)
	dnLen := utf8.RuneCountInString(dn)
	if dnLen < 1 || dnLen > 80 || utf8.RuneCountInString(b) > 500 {
		return "", "", domain.ErrInvalidInput
	}
	return dn, b, nil
}

// validateOptionalLocation validates viewer coordinates when present.
func validateOptionalLocation(loc *domain.Coordinates) error {
	if loc == nil {
		return nil
	}
	return domain.ValidateCoordinates(*loc)
}

// hasAudioAttachment reports whether a note has complete persisted audio metadata.
func hasAudioAttachment(note domain.Note) bool {
	return note.AudioStorageKey != nil &&
		*note.AudioStorageKey != "" &&
		note.AudioMimeType != nil &&
		note.AudioSizeBytes != nil
}

// buildAccessInput constructs the NoteAccessInput for a hydrated note and returns the computed distance (if viewerLocation != nil).
func buildAccessInput(
	meta *repository.NoteWithMeta,
	viewerID uuid.UUID,
	viewerLocation *domain.Coordinates,
	proximityRadiusMeters float64,
	discoveredOverride bool,
) (domain.NoteAccessInput, *float64) {
	var distPtr *float64
	distanceMeters := 0.0
	hasViewerLocation := viewerLocation != nil
	if hasViewerLocation {
		distanceMeters = domain.HaversineMeters(
			*viewerLocation,
			domain.Coordinates{
				Latitude:  meta.Note.Latitude,
				Longitude: meta.Note.Longitude,
			},
		)
		d := distanceMeters
		distPtr = &d
	}

	hasDiscovered := discoveredOverride || meta.Discovery != nil
	hasUnlocked := meta.Discovery != nil && meta.Discovery.ContentUnlockedAt != nil

	return domain.NoteAccessInput{
		Visibility:            meta.Note.Visibility,
		IsSneaky:              meta.Note.IsSneaky,
		IsOwner:               meta.Note.AuthorID == viewerID,
		IsFriend:              meta.IsFriend,
		HasDiscovered:         hasDiscovered,
		HasUnlockedContent:    hasUnlocked,
		HasViewerLocation:     hasViewerLocation,
		DistanceMeters:        distanceMeters,
		ProximityRadiusMeters: proximityRadiusMeters,
	}, distPtr
}

// authorizeNoteRead validates optional viewer coordinates, loads the note, and enforces map visibility (404)
// and content readability (403 NOTE_LOCKED) before callers expose note content or stream media.
func authorizeNoteRead(
	ctx context.Context,
	notes repository.NoteRepository,
	viewerID, noteID uuid.UUID,
	viewerLocation *domain.Coordinates,
	proximityRadiusMeters float64,
) (*repository.NoteWithMeta, domain.NoteAccessDecision, *float64, error) {
	if err := validateOptionalLocation(viewerLocation); err != nil {
		return nil, domain.NoteAccessDecision{}, nil, err
	}

	meta, err := notes.GetByIDWithMeta(ctx, noteID, viewerID)
	if err != nil {
		return nil, domain.NoteAccessDecision{}, nil, err
	}

	accessIn, distPtr := buildAccessInput(meta, viewerID, viewerLocation, proximityRadiusMeters, false)
	decision := domain.EvaluateNoteAccess(accessIn)

	// Return 404 for strictly invisible notes (PRIVATE_TOTAL, non-friend FRIENDS_ONLY, undiscovered sneaky)
	// so their existence is never leaked; return 403 NOTE_LOCKED only when the pin is visible.
	if !decision.CanSeeOnMap {
		return nil, decision, distPtr, domain.ErrNotFound
	}
	if !decision.CanReadContent {
		return nil, decision, distPtr, domain.ErrNoteLocked
	}
	return meta, decision, distPtr, nil
}

// persistAccessState records persistent unlock or sneaky discovery when authorized content is accessed.
func persistAccessState(
	ctx context.Context,
	notes repository.NoteRepository,
	viewerID, noteID uuid.UUID,
	decision domain.NoteAccessDecision,
) error {
	if decision.ShouldRecordUnlock {
		return notes.UpsertUnlock(ctx, viewerID, noteID)
	}
	if decision.ShouldRecordDiscovery {
		return notes.UpsertDiscovery(ctx, viewerID, noteID)
	}
	return nil
}
