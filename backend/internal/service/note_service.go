package service

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"strings"
	"unicode/utf8"

	"airnotes/backend/internal/domain"
	"airnotes/backend/internal/repository"
	"airnotes/backend/internal/storage"
	"github.com/google/uuid"
)

const (
	maxImagesPerNote  = 10
	maxImageSizeBytes = 10 * 1024 * 1024 // 10 MB
	maxAudioSizeBytes = 25 * 1024 * 1024 // 25 MB
)

// NoteService orchestrates note creation, editing, deletion, map discovery, profile listing, and proximity unlock.
type NoteService struct {
	notes                 repository.NoteRepository
	users                 repository.UserRepository
	mediaStorage          storage.MediaStorage
	audioNormalizer       storage.AudioNormalizer
	proximityRadiusMeters float64
}

// NewNoteService constructs a NoteService.
func NewNoteService(
	notes repository.NoteRepository,
	users repository.UserRepository,
	mediaStorage storage.MediaStorage,
	audioNormalizer storage.AudioNormalizer,
	proximityRadiusMeters float64,
) *NoteService {
	return &NoteService{
		notes:                 notes,
		users:                 users,
		mediaStorage:          mediaStorage,
		audioNormalizer:       audioNormalizer,
		proximityRadiusMeters: proximityRadiusMeters,
	}
}

type validatedImage struct {
	upload   ImageUpload
	mimeType string
	ext      string
}

type savedAudio struct {
	StorageKey string
	MimeType   string
	SizeBytes  int64
}

type imageUpdatePlan struct {
	dedupRemoveIDs []uuid.UUID
	validatedAdd   []validatedImage
	newImageIDs    []uuid.UUID
	startSortOrder int
	primaryImageID *uuid.UUID
}

func validateNoteTextAndVisibility(title, description string, visibility domain.NoteVisibility) (string, string, error) {
	t := strings.TrimSpace(title)
	d := strings.TrimSpace(description)
	tLen := utf8.RuneCountInString(t)
	dLen := utf8.RuneCountInString(d)
	if tLen < 1 || tLen > 200 || dLen < 1 || dLen > 10000 {
		return "", "", domain.ErrInvalidInput
	}
	if !visibility.IsValid() {
		return "", "", domain.ErrInvalidInput
	}
	return t, d, nil
}

func validateImageUploads(uploads []ImageUpload) ([]validatedImage, error) {
	validated := make([]validatedImage, 0, len(uploads))
	for _, img := range uploads {
		if !img.Origin.IsValid() {
			return nil, domain.ErrInvalidInput
		}
		if len(img.Data) == 0 || len(img.Data) > maxImageSizeBytes {
			return nil, domain.ErrInvalidMedia
		}
		mimeType := http.DetectContentType(img.Data)
		var ext string
		switch mimeType {
		case "image/jpeg":
			ext = ".jpg"
		case "image/png":
			ext = ".png"
		case "image/webp":
			ext = ".webp"
		case "image/gif":
			ext = ".gif"
		default:
			return nil, domain.ErrInvalidMedia
		}
		validated = append(validated, validatedImage{
			upload:   img,
			mimeType: mimeType,
			ext:      ext,
		})
	}
	return validated, nil
}

// validateAndNormalizeAudio validates optional raw audio bytes and normalizes them to MP4/AAC.
// Returns (nil, nil) when audio is nil.
func (s *NoteService) validateAndNormalizeAudio(ctx context.Context, audio *AudioUpload) (*storage.NormalizedAudio, error) {
	if audio == nil {
		return nil, nil
	}
	if len(audio.Data) == 0 || len(audio.Data) > maxAudioSizeBytes {
		return nil, domain.ErrInvalidMedia
	}
	if s.audioNormalizer == nil {
		return nil, domain.ErrInvalidMedia
	}
	norm, err := s.audioNormalizer.NormalizeToM4A(ctx, bytes.NewReader(audio.Data), audio.Filename)
	if err != nil {
		return nil, err
	}
	return &norm, nil
}

func (s *NoteService) cleanupFiles(ctx context.Context, keys []string) {
	if s.mediaStorage == nil || len(keys) == 0 {
		return
	}
	// Detach cancellation so orphan media cleanup still executes if the request context was canceled.
	cleanupCtx := context.WithoutCancel(ctx)
	for _, key := range keys {
		if key != "" {
			_ = s.mediaStorage.Delete(cleanupCtx, key)
		}
	}
}

// loadOwnedNote fetches a note and verifies that viewerID is its owner (location-independent).
func (s *NoteService) loadOwnedNote(ctx context.Context, viewerID, noteID uuid.UUID) (*repository.NoteWithMeta, error) {
	meta, err := s.notes.GetByIDWithMeta(ctx, noteID, viewerID)
	if err != nil {
		return nil, err
	}
	if !domain.CanEditOrDelete(domain.NoteAccessInput{IsOwner: meta.Note.AuthorID == viewerID}) {
		return nil, domain.ErrForbidden
	}
	return meta, nil
}

// loadNoteDetail reloads a note with metadata and maps it to a full NoteDetailDTO.
func (s *NoteService) loadNoteDetail(ctx context.Context, viewerID, noteID uuid.UUID) (*NoteDetailDTO, error) {
	updated, err := s.notes.GetByIDWithMeta(ctx, noteID, viewerID)
	if err != nil {
		return nil, err
	}
	return toNoteDetailDTO(updated.Note, updated.Author, updated.Images, viewerID, nil), nil
}

// stageNoteMedia writes validated images and optional normalized audio to MediaStorage under fresh keys.
// On any write error it rolls back all files written so far. Passing primaryIdx < 0 leaves IsPrimary false.
func (s *NoteService) stageNoteMedia(
	ctx context.Context,
	noteID uuid.UUID,
	validated []validatedImage,
	imageIDs []uuid.UUID,
	startSortOrder int,
	primaryIdx int,
	normAudio *storage.NormalizedAudio,
) ([]domain.NoteImage, *savedAudio, []string, error) {
	savedKeys := make([]string, 0, len(validated)+1)
	noteImages := make([]domain.NoteImage, 0, len(validated))

	for i, v := range validated {
		imgID := uuid.New()
		if i < len(imageIDs) && imageIDs[i] != uuid.Nil {
			imgID = imageIDs[i]
		}
		key := fmt.Sprintf("notes/%s/images/%s%s", noteID, imgID, v.ext)
		written, err := s.mediaStorage.Save(ctx, key, bytes.NewReader(v.upload.Data))
		if err != nil {
			s.cleanupFiles(ctx, savedKeys)
			return nil, nil, nil, err
		}
		savedKeys = append(savedKeys, key)
		noteImages = append(noteImages, domain.NoteImage{
			ID:         imgID,
			NoteID:     noteID,
			StorageKey: key,
			MimeType:   v.mimeType,
			SizeBytes:  written,
			Origin:     v.upload.Origin,
			IsPrimary:  i == primaryIdx,
			SortOrder:  startSortOrder + i,
		})
	}

	var audioMeta *savedAudio
	if normAudio != nil {
		// Always allocate a fresh audio key so replacements never overwrite the active file before DB commit.
		audioKey := fmt.Sprintf("notes/%s/audio-%s%s", noteID, uuid.New(), normAudio.Extension)
		written, err := s.mediaStorage.Save(ctx, audioKey, bytes.NewReader(normAudio.Data))
		if err != nil {
			s.cleanupFiles(ctx, savedKeys)
			return nil, nil, nil, err
		}
		savedKeys = append(savedKeys, audioKey)
		audioMeta = &savedAudio{
			StorageKey: audioKey,
			MimeType:   normAudio.MimeType,
			SizeBytes:  written,
		}
	}

	return noteImages, audioMeta, savedKeys, nil
}

// partitionRemainingImages validates that every removeID belongs to existing, deduplicates removeIDs,
// and returns the surviving images alongside the highest existing sort_order.
func partitionRemainingImages(existing []domain.NoteImage, removeIDs []uuid.UUID) ([]domain.NoteImage, []uuid.UUID, int, error) {
	existingByID := make(map[uuid.UUID]domain.NoteImage, len(existing))
	maxSortOrder := -1
	for _, img := range existing {
		existingByID[img.ID] = img
		if img.SortOrder > maxSortOrder {
			maxSortOrder = img.SortOrder
		}
	}

	removeSet := make(map[uuid.UUID]struct{}, len(removeIDs))
	dedupRemoveIDs := make([]uuid.UUID, 0, len(removeIDs))
	for _, id := range removeIDs {
		if _, ok := existingByID[id]; !ok {
			return nil, nil, 0, domain.ErrInvalidInput
		}
		if _, dup := removeSet[id]; !dup {
			removeSet[id] = struct{}{}
			dedupRemoveIDs = append(dedupRemoveIDs, id)
		}
	}

	kept := make([]domain.NoteImage, 0, len(existing))
	for _, img := range existing {
		if _, removed := removeSet[img.ID]; !removed {
			kept = append(kept, img)
		}
	}
	return kept, dedupRemoveIDs, maxSortOrder, nil
}

// planNoteImageUpdate validates image removals/additions, enforces maxImagesPerNote,
// and resolves the surviving primary image UUID before any files are written to storage.
func planNoteImageUpdate(existing []domain.NoteImage, in UpdateNoteInput) (*imageUpdatePlan, error) {
	keptExisting, dedupRemoveIDs, maxSortOrder, err := partitionRemainingImages(existing, in.RemoveImageIDs)
	if err != nil {
		return nil, err
	}

	if len(keptExisting)+len(in.AddImages) > maxImagesPerNote {
		return nil, domain.ErrInvalidMedia
	}

	validatedAdd, err := validateImageUploads(in.AddImages)
	if err != nil {
		return nil, err
	}

	newImageIDs := make([]uuid.UUID, len(validatedAdd))
	for i := range validatedAdd {
		newImageIDs[i] = uuid.New()
	}

	var explicitPrimaryUUID *uuid.UUID
	if in.ExplicitPrimaryNewImageIndex != nil {
		idx := *in.ExplicitPrimaryNewImageIndex
		if idx < 0 || idx >= len(newImageIDs) {
			return nil, domain.ErrInvalidInput
		}
		id := newImageIDs[idx]
		explicitPrimaryUUID = &id
	} else if in.ExplicitPrimaryImageID != nil {
		id := *in.ExplicitPrimaryImageID
		explicitPrimaryUUID = &id
	}

	startSortOrder := maxSortOrder + 1
	allCandidates := make([]domain.ImageCandidate, 0, len(keptExisting)+len(validatedAdd))
	for _, img := range keptExisting {
		allCandidates = append(allCandidates, domain.ImageCandidate{
			ID:        img.ID,
			Origin:    img.Origin,
			SortOrder: img.SortOrder,
			IsPrimary: img.IsPrimary,
		})
	}
	for i, v := range validatedAdd {
		allCandidates = append(allCandidates, domain.ImageCandidate{
			ID:        newImageIDs[i],
			Origin:    v.upload.Origin,
			SortOrder: startSortOrder + i,
			IsPrimary: false,
		})
	}

	primaryImageID, err := domain.ResolvePrimaryImageOnUpdate(allCandidates, explicitPrimaryUUID)
	if err != nil {
		return nil, err
	}

	return &imageUpdatePlan{
		dedupRemoveIDs: dedupRemoveIDs,
		validatedAdd:   validatedAdd,
		newImageIDs:    newImageIDs,
		startSortOrder: startSortOrder,
		primaryImageID: primaryImageID,
	}, nil
}

// discoverNearbySneakyNotes evaluates and persists sneaky note discovery strictly around userLocation,
// independent of where the user has panned the map viewport.
func (s *NoteService) discoverNearbySneakyNotes(ctx context.Context, viewerID uuid.UUID, userLocation domain.Coordinates) (map[uuid.UUID]bool, error) {
	sneakyCandidates, err := s.notes.ListNearbySneakyCandidates(ctx, viewerID, userLocation, s.proximityRadiusMeters)
	if err != nil {
		return nil, err
	}

	newlyDiscovered := make(map[uuid.UUID]bool)
	for i := range sneakyCandidates {
		accessIn, _ := buildAccessInput(&sneakyCandidates[i], viewerID, &userLocation, s.proximityRadiusMeters, false)
		if domain.ShouldRecordDiscovery(accessIn) {
			if err := s.notes.UpsertDiscovery(ctx, viewerID, sneakyCandidates[i].Note.ID); err != nil {
				return nil, err
			}
			newlyDiscovered[sneakyCandidates[i].Note.ID] = true
		}
	}
	return newlyDiscovered, nil
}

func toNoteImageDTOs(noteID uuid.UUID, images []domain.NoteImage) []NoteImageDTO {
	out := make([]NoteImageDTO, 0, len(images))
	for _, img := range images {
		out = append(out, NoteImageDTO{
			ID:        img.ID,
			Origin:    img.Origin,
			IsPrimary: img.IsPrimary,
			SortOrder: img.SortOrder,
			MimeType:  img.MimeType,
			SizeBytes: img.SizeBytes,
			URL:       fmt.Sprintf("/api/notes/%s/images/%s", noteID, img.ID),
		})
	}
	return out
}

func toNoteAudioDTO(note domain.Note) *NoteAudioDTO {
	if !hasAudioAttachment(note) {
		return nil
	}
	return &NoteAudioDTO{
		MimeType:  *note.AudioMimeType,
		SizeBytes: *note.AudioSizeBytes,
		URL:       fmt.Sprintf("/api/notes/%s/audio", note.ID),
	}
}

func toNoteDetailDTO(note domain.Note, author domain.User, images []domain.NoteImage, viewerID uuid.UUID, distPtr *float64) *NoteDetailDTO {
	return &NoteDetailDTO{
		ID:             note.ID,
		Title:          note.Title,
		Description:    note.Description,
		Latitude:       note.Latitude,
		Longitude:      note.Longitude,
		Visibility:     note.Visibility,
		IsSneaky:       note.IsSneaky,
		IsUnlocked:     true,
		IsOwner:        note.AuthorID == viewerID,
		DistanceMeters: distPtr,
		Author:         toAuthorSummary(author),
		Images:         toNoteImageDTOs(note.ID, images),
		Audio:          toNoteAudioDTO(note),
		CreatedAt:      note.CreatedAt,
		UpdatedAt:      note.UpdatedAt,
	}
}

func toNotePinDTO(meta *repository.NoteWithMeta, viewerID uuid.UUID, distPtr *float64, canReadContent bool) NotePinDTO {
	pin := NotePinDTO{
		ID:             meta.Note.ID,
		Latitude:       meta.Note.Latitude,
		Longitude:      meta.Note.Longitude,
		Visibility:     meta.Note.Visibility,
		IsSneaky:       meta.Note.IsSneaky,
		IsUnlocked:     canReadContent,
		IsOwner:        meta.Note.AuthorID == viewerID,
		DistanceMeters: distPtr,
		Author:         toAuthorSummary(meta.Author),
		CreatedAt:      meta.Note.CreatedAt,
	}

	// Strictly omit Title, Description, Images, Audio, and UpdatedAt when locked.
	if canReadContent {
		title := meta.Note.Title
		desc := meta.Note.Description
		imgs := toNoteImageDTOs(meta.Note.ID, meta.Images)
		updatedAt := meta.Note.UpdatedAt

		pin.Title = &title
		pin.Description = &desc
		pin.Images = &imgs
		pin.Audio = toNoteAudioDTO(meta.Note)
		pin.UpdatedAt = &updatedAt
	}

	return pin
}

// CreateNote validates text, coordinates, images, and optional audio, stages media to storage, and persists a new note.
func (s *NoteService) CreateNote(ctx context.Context, authorID uuid.UUID, in CreateNoteInput) (*NoteDetailDTO, error) {
	title, description, err := validateNoteTextAndVisibility(in.Title, in.Description, in.Visibility)
	if err != nil {
		return nil, err
	}
	if err := domain.ValidateCoordinates(domain.Coordinates{Latitude: in.Latitude, Longitude: in.Longitude}); err != nil {
		return nil, err
	}
	if len(in.Images) > maxImagesPerNote {
		return nil, domain.ErrInvalidMedia
	}

	validatedImgs, err := validateImageUploads(in.Images)
	if err != nil {
		return nil, err
	}

	candidates := make([]domain.ImageCandidate, len(validatedImgs))
	for i, v := range validatedImgs {
		candidates[i] = domain.ImageCandidate{
			Origin:    v.upload.Origin,
			SortOrder: i,
		}
	}
	primaryIdx, err := domain.ResolvePrimaryImageOnCreate(candidates, in.ExplicitPrimaryIndex)
	if err != nil {
		return nil, err
	}

	normAudio, err := s.validateAndNormalizeAudio(ctx, in.Audio)
	if err != nil {
		return nil, err
	}

	author, err := s.users.GetByID(ctx, authorID)
	if err != nil {
		return nil, err
	}

	noteID := uuid.New()
	noteImages, audioMeta, savedKeys, err := s.stageNoteMedia(ctx, noteID, validatedImgs, nil, 0, primaryIdx, normAudio)
	if err != nil {
		return nil, err
	}

	note := domain.Note{
		ID:          noteID,
		AuthorID:    authorID,
		Title:       title,
		Description: description,
		Latitude:    in.Latitude,
		Longitude:   in.Longitude,
		Visibility:  in.Visibility,
		IsSneaky:    in.IsSneaky,
	}
	if audioMeta != nil {
		note.AudioStorageKey = &audioMeta.StorageKey
		note.AudioMimeType = &audioMeta.MimeType
		note.AudioSizeBytes = &audioMeta.SizeBytes
	}

	if err := s.notes.Create(ctx, &note, noteImages); err != nil {
		s.cleanupFiles(ctx, savedKeys)
		return nil, err
	}

	return toNoteDetailDTO(note, *author, noteImages, authorID, nil), nil
}

// GetNote authorizes read access to a note (404 when invisible, 403 NOTE_LOCKED when out of range),
// persists unlock/discovery state when eligible, and returns full note content.
func (s *NoteService) GetNote(ctx context.Context, viewerID, noteID uuid.UUID, viewerLocation *domain.Coordinates) (*NoteDetailDTO, error) {
	meta, decision, distPtr, err := authorizeNoteRead(ctx, s.notes, viewerID, noteID, viewerLocation, s.proximityRadiusMeters)
	if err != nil {
		return nil, err
	}

	if err := persistAccessState(ctx, s.notes, viewerID, noteID, decision); err != nil {
		return nil, err
	}

	return toNoteDetailDTO(meta.Note, meta.Author, meta.Images, viewerID, distPtr), nil
}

// UpdateNote allows the owner to edit a note's text, visibility, sneaky state, images, and audio from anywhere.
func (s *NoteService) UpdateNote(ctx context.Context, viewerID, noteID uuid.UUID, in UpdateNoteInput) (*NoteDetailDTO, error) {
	meta, err := s.loadOwnedNote(ctx, viewerID, noteID)
	if err != nil {
		return nil, err
	}

	title, description, err := validateNoteTextAndVisibility(in.Title, in.Description, in.Visibility)
	if err != nil {
		return nil, err
	}

	isSneaky := meta.Note.IsSneaky
	if in.IsSneaky != nil {
		isSneaky = *in.IsSneaky
	}

	if in.ExplicitPrimaryImageID != nil && in.ExplicitPrimaryNewImageIndex != nil {
		return nil, domain.ErrInvalidInput
	}
	if in.Audio != nil && in.RemoveAudio {
		return nil, domain.ErrInvalidInput
	}

	imgPlan, err := planNoteImageUpdate(meta.Images, in)
	if err != nil {
		return nil, err
	}

	normAudio, err := s.validateAndNormalizeAudio(ctx, in.Audio)
	if err != nil {
		return nil, err
	}

	addNoteImages, audioMeta, savedKeys, err := s.stageNoteMedia(
		ctx, noteID, imgPlan.validatedAdd, imgPlan.newImageIDs, imgPlan.startSortOrder, -1, normAudio,
	)
	if err != nil {
		return nil, err
	}

	repoInput := repository.UpdateNoteRepoInput{
		NoteID:         noteID,
		Title:          title,
		Description:    description,
		Visibility:     in.Visibility,
		IsSneaky:       isSneaky,
		RemoveImageIDs: imgPlan.dedupRemoveIDs,
		AddImages:      addNoteImages,
		PrimaryImageID: imgPlan.primaryImageID,
	}
	if audioMeta != nil {
		repoInput.UpdateAudio = true
		repoInput.AudioStorageKey = &audioMeta.StorageKey
		repoInput.AudioMimeType = &audioMeta.MimeType
		repoInput.AudioSizeBytes = &audioMeta.SizeBytes
	} else if in.RemoveAudio {
		repoInput.UpdateAudio = true
	}

	removedStorageKeys, err := s.notes.Update(ctx, repoInput)
	if err != nil {
		s.cleanupFiles(ctx, savedKeys)
		return nil, err
	}

	// Best-effort delete obsolete media only after the DB transaction commits.
	s.cleanupFiles(ctx, removedStorageKeys)
	if repoInput.UpdateAudio && meta.Note.AudioStorageKey != nil {
		s.cleanupFiles(ctx, []string{*meta.Note.AudioStorageKey})
	}

	return s.loadNoteDetail(ctx, viewerID, noteID)
}

// SetPrimaryImage allows the note owner to change which attached image is primary.
func (s *NoteService) SetPrimaryImage(ctx context.Context, viewerID, noteID, imageID uuid.UUID) (*NoteDetailDTO, error) {
	if _, err := s.loadOwnedNote(ctx, viewerID, noteID); err != nil {
		return nil, err
	}

	if err := s.notes.SetPrimaryImage(ctx, noteID, imageID); err != nil {
		return nil, err
	}

	return s.loadNoteDetail(ctx, viewerID, noteID)
}

// DeleteNote allows the note owner to delete a note and its stored media from anywhere.
func (s *NoteService) DeleteNote(ctx context.Context, viewerID, noteID uuid.UUID) error {
	if _, err := s.loadOwnedNote(ctx, viewerID, noteID); err != nil {
		return err
	}

	keys, err := s.notes.Delete(ctx, noteID)
	if err != nil {
		return err
	}
	s.cleanupFiles(ctx, keys)
	return nil
}

// ListMapNotes discovers nearby sneaky notes relative to UserLocation and returns visible viewport pins
// with locked-note content strictly omitted.
func (s *NoteService) ListMapNotes(ctx context.Context, viewerID uuid.UUID, query MapQueryInput) ([]NotePinDTO, error) {
	if err := domain.ValidateBoundingBox(query.Viewport); err != nil {
		return nil, err
	}
	if err := domain.ValidateCoordinates(query.UserLocation); err != nil {
		return nil, err
	}

	newlyDiscovered, err := s.discoverNearbySneakyNotes(ctx, viewerID, query.UserLocation)
	if err != nil {
		return nil, err
	}

	candidates, err := s.notes.ListMapCandidates(ctx, viewerID, query.Viewport)
	if err != nil {
		return nil, err
	}

	pins := make([]NotePinDTO, 0, len(candidates))
	for i := range candidates {
		meta := &candidates[i]
		accessIn, distPtr := buildAccessInput(meta, viewerID, &query.UserLocation, s.proximityRadiusMeters, newlyDiscovered[meta.Note.ID])
		decision := domain.EvaluateNoteAccess(accessIn)

		// Map listing persists sneaky discovery ONLY — never content unlock.
		if decision.ShouldRecordDiscovery {
			if err := s.notes.UpsertDiscovery(ctx, viewerID, meta.Note.ID); err != nil {
				return nil, err
			}
		}

		if !decision.CanSeeOnMap {
			continue
		}

		pins = append(pins, toNotePinDTO(meta, viewerID, distPtr, decision.CanReadContent))
	}

	return pins, nil
}

// ListProfileNotes returns profile-visible notes for targetUserID without mutating discovery or unlock state.
func (s *NoteService) ListProfileNotes(ctx context.Context, viewerID, targetUserID uuid.UUID, viewerLocation *domain.Coordinates) ([]NotePinDTO, error) {
	if err := validateOptionalLocation(viewerLocation); err != nil {
		return nil, err
	}

	if _, err := s.users.GetByID(ctx, targetUserID); err != nil {
		return nil, err
	}

	list, err := s.notes.ListByAuthorWithMeta(ctx, targetUserID, viewerID)
	if err != nil {
		return nil, err
	}

	pins := make([]NotePinDTO, 0, len(list))
	for i := range list {
		meta := &list[i]
		accessIn, distPtr := buildAccessInput(meta, viewerID, viewerLocation, s.proximityRadiusMeters, false)
		decision := domain.EvaluateNoteAccess(accessIn)

		if !decision.CanSeeOnProfile {
			continue
		}

		pins = append(pins, toNotePinDTO(meta, viewerID, distPtr, decision.CanReadContent))
	}

	return pins, nil
}
