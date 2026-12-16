package repository

import (
	"errors"

	"airnotes/backend/internal/domain"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// whereFriendshipsWithUsers filters friendship rows connecting viewerID with any user in targetIDs in either direction.
func whereFriendshipsWithUsers(q *gorm.DB, viewerID uuid.UUID, targetIDs []uuid.UUID) *gorm.DB {
	return q.Where(
		"((requester_id = ? AND addressee_id IN ?) OR (addressee_id = ? AND requester_id IN ?))",
		viewerID, targetIDs, viewerID, targetIDs,
	)
}

// counterpartID returns the user ID on the other side of this friendship relative to viewerID.
func (m FriendshipModel) counterpartID(viewerID uuid.UUID) uuid.UUID {
	if m.RequesterID == viewerID {
		return m.AddresseeID
	}
	return m.RequesterID
}

// translateGormErr maps GORM sentinel errors (with TranslateError enabled) to domain errors.
func translateGormErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return domain.ErrNotFound
	}
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return domain.ErrConflict
	}
	return err
}

func toDomainUser(m UserModel) domain.User {
	return domain.User{
		ID:           m.ID,
		Username:     m.Username,
		Email:        m.Email,
		PasswordHash: m.PasswordHash,
		DisplayName:  m.DisplayName,
		Bio:          m.Bio,
		CreatedAt:    m.CreatedAt,
		UpdatedAt:    m.UpdatedAt,
	}
}

func toDomainUsers(models []UserModel) []domain.User {
	users := make([]domain.User, 0, len(models))
	for _, m := range models {
		users = append(users, toDomainUser(m))
	}
	return users
}

func toDomainFriendship(m FriendshipModel) domain.Friendship {
	return domain.Friendship{
		ID:          m.ID,
		RequesterID: m.RequesterID,
		AddresseeID: m.AddresseeID,
		Status:      domain.FriendshipStatus(m.Status),
		CreatedAt:   m.CreatedAt,
		UpdatedAt:   m.UpdatedAt,
	}
}

func toDomainNote(m NoteModel) domain.Note {
	return domain.Note{
		ID:              m.ID,
		AuthorID:        m.AuthorID,
		Title:           m.Title,
		Description:     m.Description,
		Latitude:        m.Latitude,
		Longitude:       m.Longitude,
		Visibility:      domain.NoteVisibility(m.Visibility),
		IsSneaky:        m.IsSneaky,
		AudioStorageKey: m.AudioStorageKey,
		AudioMimeType:   m.AudioMimeType,
		AudioSizeBytes:  m.AudioSizeBytes,
		CreatedAt:       m.CreatedAt,
		UpdatedAt:       m.UpdatedAt,
	}
}

func toDomainNoteImage(m NoteImageModel) domain.NoteImage {
	return domain.NoteImage{
		ID:         m.ID,
		NoteID:     m.NoteID,
		StorageKey: m.StorageKey,
		MimeType:   m.MimeType,
		SizeBytes:  m.SizeBytes,
		Origin:     domain.ImageOrigin(m.Origin),
		IsPrimary:  m.IsPrimary,
		SortOrder:  m.SortOrder,
		CreatedAt:  m.CreatedAt,
	}
}

func toDomainNoteDiscovery(m NoteDiscoveryModel) domain.NoteDiscovery {
	return domain.NoteDiscovery{
		UserID:            m.UserID,
		NoteID:            m.NoteID,
		DiscoveredAt:      m.DiscoveredAt,
		ContentUnlockedAt: m.ContentUnlockedAt,
	}
}
