package repository

import (
	"context"
	"errors"
	"math"

	"airnotes/backend/internal/domain"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

const (
	acceptedFriendExistsSQL = `EXISTS (
	SELECT 1 FROM friendships f
	WHERE f.status = 'accepted'
	  AND ((f.requester_id = ? AND f.addressee_id = notes.author_id)
	    OR (f.addressee_id = ? AND f.requester_id = notes.author_id))
)`

	publicOrFriendAudienceSQL = `(notes.visibility IN (?, ?) OR (notes.visibility = ? AND ` + acceptedFriendExistsSQL + `))`
)

func orderImagesAsc(db *gorm.DB) *gorm.DB {
	return db.Order("sort_order ASC, created_at ASC")
}

// withNoteRelations preloads a note's Author and deterministic sort_order-ordered Images.
func withNoteRelations(q *gorm.DB) *gorm.DB {
	return q.Preload("Author").Preload("Images", orderImagesAsc)
}

// applyAudienceFilter restricts note queries to rows visible to viewerID (never exposing another user's PRIVATE_TOTAL
// or a non-friend's FRIENDS_ONLY note at the SQL layer).
func applyAudienceFilter(q *gorm.DB, viewerID uuid.UUID, includeOwner bool) *gorm.DB {
	if includeOwner {
		return q.Where(
			"(notes.author_id = ? OR "+publicOrFriendAudienceSQL+")",
			viewerID,
			string(domain.VisibilityPublicGlobal),
			string(domain.VisibilityPublicOnsite),
			string(domain.VisibilityFriendsOnly),
			viewerID, viewerID,
		)
	}
	return q.Where(
		publicOrFriendAudienceSQL,
		string(domain.VisibilityPublicGlobal),
		string(domain.VisibilityPublicOnsite),
		string(domain.VisibilityFriendsOnly),
		viewerID, viewerID,
	)
}

// clearPrimaryImageTx resets is_primary=FALSE on all images of noteID before inserting or promoting a new primary
// so PostgreSQL's partial unique index uq_note_images_one_primary is never transiently violated.
func clearPrimaryImageTx(tx *gorm.DB, noteID uuid.UUID) error {
	return translateGormErr(
		tx.Model(&NoteImageModel{}).
			Where("note_id = ? AND is_primary = TRUE", noteID).
			Update("is_primary", false).Error,
	)
}

// promotePrimaryImageTx marks a single image belonging to noteID as primary, returning domain.ErrInvalidInput if absent.
func promotePrimaryImageTx(tx *gorm.DB, noteID, imageID uuid.UUID) error {
	res := tx.Model(&NoteImageModel{}).
		Where("id = ? AND note_id = ?", imageID, noteID).
		Update("is_primary", true)
	if res.Error != nil {
		return translateGormErr(res.Error)
	}
	if res.RowsAffected == 0 {
		return domain.ErrInvalidInput
	}
	return nil
}

// insertNoteImagesTx persists a batch of note images inside an active transaction, assigning UUIDs and noteID as needed.
// When forceNonPrimary is true, rows are inserted with is_primary=FALSE so the final primary can be promoted afterwards.
func insertNoteImagesTx(tx *gorm.DB, noteID uuid.UUID, images []domain.NoteImage, forceNonPrimary bool) error {
	if len(images) == 0 {
		return nil
	}
	imgModels := make([]NoteImageModel, len(images))
	for i := range images {
		if images[i].ID == uuid.Nil {
			images[i].ID = uuid.New()
		}
		images[i].NoteID = noteID
		imgModels[i] = NoteImageModel{
			ID:         images[i].ID,
			NoteID:     noteID,
			StorageKey: images[i].StorageKey,
			MimeType:   images[i].MimeType,
			SizeBytes:  images[i].SizeBytes,
			Origin:     string(images[i].Origin),
			IsPrimary:  images[i].IsPrimary && !forceNonPrimary,
			SortOrder:  images[i].SortOrder,
			CreatedAt:  images[i].CreatedAt,
		}
	}
	if err := tx.Create(&imgModels).Error; err != nil {
		return translateGormErr(err)
	}
	for i := range imgModels {
		images[i].CreatedAt = imgModels[i].CreatedAt
	}
	return nil
}

// buildNoteUpdateFields constructs an explicit map[string]any so GORM persists zero values (is_sneaky=false)
// and SQL NULLs (audio clearing) while guaranteeing latitude/longitude are never modified.
func buildNoteUpdateFields(in UpdateNoteRepoInput) map[string]any {
	updates := map[string]any{
		"title":       in.Title,
		"description": in.Description,
		"visibility":  string(in.Visibility),
		"is_sneaky":   in.IsSneaky,
		"updated_at":  gorm.Expr("NOW()"),
	}
	if in.UpdateAudio {
		// Assign untyped nil explicitly so GORM emits SQL NULL instead of skipping typed nil pointers.
		if in.AudioStorageKey == nil {
			updates["audio_storage_key"] = nil
		} else {
			updates["audio_storage_key"] = *in.AudioStorageKey
		}
		if in.AudioMimeType == nil {
			updates["audio_mime_type"] = nil
		} else {
			updates["audio_mime_type"] = *in.AudioMimeType
		}
		if in.AudioSizeBytes == nil {
			updates["audio_size_bytes"] = nil
		} else {
			updates["audio_size_bytes"] = *in.AudioSizeBytes
		}
	}
	return updates
}

// deleteRemovedImagesTx deletes the requested images belonging to noteID and returns their storage keys for post-commit cleanup.
func deleteRemovedImagesTx(tx *gorm.DB, noteID uuid.UUID, removeIDs []uuid.UUID) ([]string, error) {
	if len(removeIDs) == 0 {
		return nil, nil
	}
	var toRemove []NoteImageModel
	if err := tx.Where("note_id = ? AND id IN ?", noteID, removeIDs).Find(&toRemove).Error; err != nil {
		return nil, translateGormErr(err)
	}
	keys := make([]string, 0, len(toRemove))
	for _, img := range toRemove {
		keys = append(keys, img.StorageKey)
	}
	if err := tx.Where("note_id = ? AND id IN ?", noteID, removeIDs).Delete(&NoteImageModel{}).Error; err != nil {
		return nil, translateGormErr(err)
	}
	return keys, nil
}

// PGNoteRepository implements NoteRepository backed by PostgreSQL via GORM.
type PGNoteRepository struct {
	db *gorm.DB
}

// NewPGNoteRepository constructs a PGNoteRepository.
func NewPGNoteRepository(db *gorm.DB) *PGNoteRepository {
	return &PGNoteRepository{db: db}
}

// Create atomically inserts a note and its attached images in a single transaction.
func (r *PGNoteRepository) Create(ctx context.Context, note *domain.Note, images []domain.NoteImage) error {
	if note.ID == uuid.Nil {
		note.ID = uuid.New()
	}

	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		noteModel := NoteModel{
			ID:              note.ID,
			AuthorID:        note.AuthorID,
			Title:           note.Title,
			Description:     note.Description,
			Latitude:        note.Latitude,
			Longitude:       note.Longitude,
			Visibility:      string(note.Visibility),
			IsSneaky:        note.IsSneaky,
			AudioStorageKey: note.AudioStorageKey,
			AudioMimeType:   note.AudioMimeType,
			AudioSizeBytes:  note.AudioSizeBytes,
			CreatedAt:       note.CreatedAt,
			UpdatedAt:       note.UpdatedAt,
		}

		if err := tx.Omit("Author", "Images").Create(&noteModel).Error; err != nil {
			return translateGormErr(err)
		}

		note.ID = noteModel.ID
		note.CreatedAt = noteModel.CreatedAt
		note.UpdatedAt = noteModel.UpdatedAt

		return insertNoteImagesTx(tx, note.ID, images, false)
	})
}

func (r *PGNoteRepository) loadDiscoveriesByNote(ctx context.Context, viewerID uuid.UUID, noteIDs []uuid.UUID) (map[uuid.UUID]*domain.NoteDiscovery, error) {
	var discoveries []NoteDiscoveryModel
	if err := r.db.WithContext(ctx).
		Where("user_id = ? AND note_id IN ?", viewerID, noteIDs).
		Find(&discoveries).Error; err != nil {
		return nil, translateGormErr(err)
	}
	byNote := make(map[uuid.UUID]*domain.NoteDiscovery, len(discoveries))
	for _, d := range discoveries {
		dd := toDomainNoteDiscovery(d)
		byNote[d.NoteID] = &dd
	}
	return byNote, nil
}

func (r *PGNoteRepository) loadFriendAuthorSet(ctx context.Context, viewerID uuid.UUID, authorIDs []uuid.UUID) (map[uuid.UUID]bool, error) {
	friends := make(map[uuid.UUID]bool, len(authorIDs))
	if len(authorIDs) == 0 {
		return friends, nil
	}
	var friendships []FriendshipModel
	q := r.db.WithContext(ctx).Where("status = ?", string(domain.FriendshipStatusAccepted))
	if err := whereFriendshipsWithUsers(q, viewerID, authorIDs).Find(&friendships).Error; err != nil {
		return nil, translateGormErr(err)
	}
	for _, f := range friendships {
		friends[f.counterpartID(viewerID)] = true
	}
	return friends, nil
}

// hydrateNotesWithMeta batch-loads viewer discovery state and accepted friendship flags for a slice of preloaded notes.
func (r *PGNoteRepository) hydrateNotesWithMeta(ctx context.Context, viewerID uuid.UUID, models []NoteModel) ([]NoteWithMeta, error) {
	result := make([]NoteWithMeta, 0, len(models))
	if len(models) == 0 {
		return result, nil
	}

	noteIDs := make([]uuid.UUID, 0, len(models))
	authorSet := make(map[uuid.UUID]struct{}, len(models))
	authorIDs := make([]uuid.UUID, 0, len(models))
	for _, m := range models {
		noteIDs = append(noteIDs, m.ID)
		if m.AuthorID != viewerID {
			if _, seen := authorSet[m.AuthorID]; !seen {
				authorSet[m.AuthorID] = struct{}{}
				authorIDs = append(authorIDs, m.AuthorID)
			}
		}
	}

	discoveryByNote, err := r.loadDiscoveriesByNote(ctx, viewerID, noteIDs)
	if err != nil {
		return nil, err
	}
	friendAuthors, err := r.loadFriendAuthorSet(ctx, viewerID, authorIDs)
	if err != nil {
		return nil, err
	}

	for _, m := range models {
		imgs := make([]domain.NoteImage, 0, len(m.Images))
		for _, im := range m.Images {
			imgs = append(imgs, toDomainNoteImage(im))
		}
		result = append(result, NoteWithMeta{
			Note:      toDomainNote(m),
			Author:    toDomainUser(m.Author),
			Images:    imgs,
			Discovery: discoveryByNote[m.ID],
			IsFriend:  friendAuthors[m.AuthorID],
		})
	}
	return result, nil
}

// GetByIDWithMeta loads a note with its author, ordered images, viewer discovery state, and friendship flag.
func (r *PGNoteRepository) GetByIDWithMeta(ctx context.Context, noteID, viewerID uuid.UUID) (*NoteWithMeta, error) {
	var model NoteModel
	err := withNoteRelations(r.db.WithContext(ctx)).
		Where("id = ?", noteID).
		First(&model).Error
	if err != nil {
		return nil, translateGormErr(err)
	}

	hydrated, err := r.hydrateNotesWithMeta(ctx, viewerID, []NoteModel{model})
	if err != nil {
		return nil, err
	}
	return &hydrated[0], nil
}

// Update atomically updates a note's mutable fields, removes/adds images, switches primary image, and returns deleted storage keys.
func (r *PGNoteRepository) Update(ctx context.Context, in UpdateNoteRepoInput) ([]string, error) {
	var removedStorageKeys []string

	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var existing NoteModel
		if err := tx.Select("id").Where("id = ?", in.NoteID).First(&existing).Error; err != nil {
			return translateGormErr(err)
		}

		if err := tx.Model(&NoteModel{}).Where("id = ?", in.NoteID).Updates(buildNoteUpdateFields(in)).Error; err != nil {
			return translateGormErr(err)
		}

		var delErr error
		removedStorageKeys, delErr = deleteRemovedImagesTx(tx, in.NoteID, in.RemoveImageIDs)
		if delErr != nil {
			return delErr
		}

		if err := clearPrimaryImageTx(tx, in.NoteID); err != nil {
			return err
		}

		if err := insertNoteImagesTx(tx, in.NoteID, in.AddImages, true); err != nil {
			return err
		}

		if in.PrimaryImageID != nil {
			if err := promotePrimaryImageTx(tx, in.NoteID, *in.PrimaryImageID); err != nil {
				return err
			}
		}

		return nil
	})
	if err != nil {
		return nil, err
	}
	return removedStorageKeys, nil
}

// SetPrimaryImage atomically promotes imageID as the sole primary image of noteID and bumps updated_at.
func (r *PGNoteRepository) SetPrimaryImage(ctx context.Context, noteID, imageID uuid.UUID) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var img NoteImageModel
		if err := tx.Select("id").Where("id = ? AND note_id = ?", imageID, noteID).First(&img).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return domain.ErrInvalidInput
			}
			return translateGormErr(err)
		}

		if err := clearPrimaryImageTx(tx, noteID); err != nil {
			return err
		}

		if err := promotePrimaryImageTx(tx, noteID, imageID); err != nil {
			return err
		}

		if err := tx.Model(&NoteModel{}).
			Where("id = ?", noteID).
			Update("updated_at", gorm.Expr("NOW()")).Error; err != nil {
			return translateGormErr(err)
		}

		return nil
	})
}

// Delete removes a note (cascading images and discoveries) and returns all associated media storage keys.
func (r *PGNoteRepository) Delete(ctx context.Context, noteID uuid.UUID) ([]string, error) {
	var keys []string

	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var note NoteModel
		if err := tx.Where("id = ?", noteID).First(&note).Error; err != nil {
			return translateGormErr(err)
		}

		var imgs []NoteImageModel
		if err := tx.Where("note_id = ?", noteID).Find(&imgs).Error; err != nil {
			return translateGormErr(err)
		}

		keys = make([]string, 0, len(imgs)+1)
		for _, img := range imgs {
			keys = append(keys, img.StorageKey)
		}
		if note.AudioStorageKey != nil && *note.AudioStorageKey != "" {
			keys = append(keys, *note.AudioStorageKey)
		}

		if err := tx.Where("id = ?", noteID).Delete(&NoteModel{}).Error; err != nil {
			return translateGormErr(err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return keys, nil
}

// ListMapCandidates loads audience-eligible notes within the viewport bounding box, newest first.
func (r *PGNoteRepository) ListMapCandidates(ctx context.Context, viewerID uuid.UUID, box domain.BoundingBox) ([]NoteWithMeta, error) {
	var models []NoteModel
	q := withNoteRelations(r.db.WithContext(ctx)).
		Where(
			"notes.latitude >= ? AND notes.latitude <= ? AND notes.longitude >= ? AND notes.longitude <= ?",
			box.MinLat, box.MaxLat, box.MinLng, box.MaxLng,
		)
	err := applyAudienceFilter(q, viewerID, true).
		Order("notes.created_at DESC").
		Find(&models).Error
	if err != nil {
		return nil, translateGormErr(err)
	}
	return r.hydrateNotesWithMeta(ctx, viewerID, models)
}

// ListNearbySneakyCandidates loads undiscovered sneaky notes near center using a conservative degree box before exact Haversine filtering.
func (r *PGNoteRepository) ListNearbySneakyCandidates(ctx context.Context, viewerID uuid.UUID, center domain.Coordinates, radiusMeters float64) ([]NoteWithMeta, error) {
	if radiusMeters < 0 || math.IsNaN(radiusMeters) || math.IsInf(radiusMeters, 0) {
		return []NoteWithMeta{}, nil
	}

	// Over-approximate the latitude window (~111,320 m/deg + 20% + 0.001 deg margin) so exact Haversine filtering never misses edge notes.
	latDelta := (radiusMeters/111320.0)*1.2 + 0.001
	minLat := math.Max(-90.0, center.Latitude-latDelta)
	maxLat := math.Min(90.0, center.Latitude+latDelta)

	q := withNoteRelations(r.db.WithContext(ctx)).
		Where("notes.is_sneaky = TRUE AND notes.author_id <> ?", viewerID).
		Where("notes.latitude >= ? AND notes.latitude <= ?", minLat, maxLat)

	// Widen longitude to full [-180, 180] near poles or across the antimeridian so nearby sneaky notes are never missed.
	// Use the highest absolute latitude in the [minLat, maxLat] band so cos(lat) never underestimates lngDelta.
	maxAbsLat := math.Max(math.Abs(minLat), math.Abs(maxLat))
	if maxAbsLat < 89.5 {
		cosLat := math.Cos(maxAbsLat * math.Pi / 180.0)
		if cosLat < 0.01 {
			cosLat = 0.01
		}
		lngDelta := latDelta / cosLat
		minLng := center.Longitude - lngDelta
		maxLng := center.Longitude + lngDelta
		if minLng >= -180.0 && maxLng <= 180.0 {
			q = q.Where("notes.longitude >= ? AND notes.longitude <= ?", minLng, maxLng)
		}
	}

	var models []NoteModel
	q = q.Where("NOT EXISTS (SELECT 1 FROM note_discoveries nd WHERE nd.user_id = ? AND nd.note_id = notes.id)", viewerID)
	err := applyAudienceFilter(q, viewerID, false).
		Order("notes.created_at DESC").
		Find(&models).Error
	if err != nil {
		return nil, translateGormErr(err)
	}
	return r.hydrateNotesWithMeta(ctx, viewerID, models)
}

func (r *PGNoteRepository) profileNotesQuery(ctx context.Context, authorID, viewerID uuid.UUID) *gorm.DB {
	q := r.db.WithContext(ctx).Model(&NoteModel{}).Where("notes.author_id = ?", authorID)
	if authorID != viewerID {
		q = applyAudienceFilter(q.Where("notes.is_sneaky = FALSE"), viewerID, false)
	}
	return q
}

// ListByAuthorWithMeta loads all profile-visible notes of authorID for viewerID, newest first.
func (r *PGNoteRepository) ListByAuthorWithMeta(ctx context.Context, authorID, viewerID uuid.UUID) ([]NoteWithMeta, error) {
	var models []NoteModel
	err := withNoteRelations(r.profileNotesQuery(ctx, authorID, viewerID)).
		Order("notes.created_at DESC").
		Find(&models).Error
	if err != nil {
		return nil, translateGormErr(err)
	}
	return r.hydrateNotesWithMeta(ctx, viewerID, models)
}

// CountVisibleForProfile counts the exact number of authorID's notes visible to viewerID on the profile.
func (r *PGNoteRepository) CountVisibleForProfile(ctx context.Context, authorID, viewerID uuid.UUID) (int, error) {
	var count int64
	if err := r.profileNotesQuery(ctx, authorID, viewerID).Count(&count).Error; err != nil {
		return 0, translateGormErr(err)
	}
	return int(count), nil
}

// UpsertDiscovery idempotently records that userID has discovered a sneaky note without unlocking its content.
func (r *PGNoteRepository) UpsertDiscovery(ctx context.Context, userID, noteID uuid.UUID) error {
	err := r.db.WithContext(ctx).Exec(
		`INSERT INTO note_discoveries (user_id, note_id, discovered_at, content_unlocked_at)
		 VALUES (?, ?, NOW(), NULL)
		 ON CONFLICT (user_id, note_id) DO NOTHING`,
		userID, noteID,
	).Error
	return translateGormErr(err)
}

// UpsertUnlock idempotently records that userID has unlocked location-restricted note content, preserving the first unlock timestamp.
func (r *PGNoteRepository) UpsertUnlock(ctx context.Context, userID, noteID uuid.UUID) error {
	// COALESCE preserves an existing content_unlocked_at while upgrading a discovery-only row to unlocked.
	err := r.db.WithContext(ctx).Exec(
		`INSERT INTO note_discoveries (user_id, note_id, discovered_at, content_unlocked_at)
		 VALUES (?, ?, NOW(), NOW())
		 ON CONFLICT (user_id, note_id) DO UPDATE
		 SET content_unlocked_at = COALESCE(note_discoveries.content_unlocked_at, EXCLUDED.content_unlocked_at)`,
		userID, noteID,
	).Error
	return translateGormErr(err)
}

// GetImage loads a single image row belonging to noteID or returns domain.ErrNotFound.
func (r *PGNoteRepository) GetImage(ctx context.Context, noteID, imageID uuid.UUID) (*domain.NoteImage, error) {
	var model NoteImageModel
	if err := r.db.WithContext(ctx).Where("id = ? AND note_id = ?", imageID, noteID).First(&model).Error; err != nil {
		return nil, translateGormErr(err)
	}
	img := toDomainNoteImage(model)
	return &img, nil
}
