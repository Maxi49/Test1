package repository

import (
	"context"

	"airnotes/backend/internal/domain"
	"github.com/google/uuid"
)

// PendingFriendshipRecord pairs a pending Friendship row with the other user's summary details.
type PendingFriendshipRecord struct {
	Friendship domain.Friendship
	OtherUser  domain.User
}

// NoteWithMeta bundles a Note with its Author, ordered Images, viewer Discovery row (if any), and friendship status.
type NoteWithMeta struct {
	Note      domain.Note
	Author    domain.User
	Images    []domain.NoteImage
	Discovery *domain.NoteDiscovery
	IsFriend  bool
}

// UpdateNoteRepoInput encapsulates an atomic note update (mutable fields, image diffs, primary switch, and optional audio change).
type UpdateNoteRepoInput struct {
	NoteID          uuid.UUID
	Title           string
	Description     string
	Visibility      domain.NoteVisibility
	IsSneaky        bool
	UpdateAudio     bool
	AudioStorageKey *string
	AudioMimeType   *string
	AudioSizeBytes  *int64
	RemoveImageIDs  []uuid.UUID
	AddImages       []domain.NoteImage
	PrimaryImageID  *uuid.UUID
}

// UserRepository manages persistence for user accounts.
type UserRepository interface {
	Create(ctx context.Context, user *domain.User) error
	GetByID(ctx context.Context, id uuid.UUID) (*domain.User, error)
	GetByUsernameOrEmail(ctx context.Context, identifier string) (*domain.User, error)
	UpdateProfile(ctx context.Context, id uuid.UUID, displayName, bio string) (*domain.User, error)
	Search(ctx context.Context, query string, excludeUserID uuid.UUID, limit int) ([]domain.User, error)
}

// FriendshipRepository manages persistence for friend requests and accepted friendships.
type FriendshipRepository interface {
	CreateRequest(ctx context.Context, requesterID, addresseeID uuid.UUID) (*domain.Friendship, error)
	GetByID(ctx context.Context, id uuid.UUID) (*domain.Friendship, error)
	GetBetween(ctx context.Context, userA, userB uuid.UUID) (*domain.Friendship, error)
	Accept(ctx context.Context, id uuid.UUID) (*domain.Friendship, error)
	DeleteByID(ctx context.Context, id uuid.UUID) error
	DeleteBetween(ctx context.Context, userA, userB uuid.UUID) error
	AreFriends(ctx context.Context, userA, userB uuid.UUID) (bool, error)
	CountAccepted(ctx context.Context, userID uuid.UUID) (int, error)
	ListAcceptedFriends(ctx context.Context, userID uuid.UUID) ([]domain.User, error)
	ListPendingRequests(ctx context.Context, userID uuid.UUID) ([]PendingFriendshipRecord, error)
	GetStatusesWithUsers(ctx context.Context, viewerID uuid.UUID, targetIDs []uuid.UUID) (map[uuid.UUID]domain.ProfileFriendshipStatus, error)
}

// NoteRepository manages persistence for notes, images, and persistent discovery/unlock records.
type NoteRepository interface {
	Create(ctx context.Context, note *domain.Note, images []domain.NoteImage) error
	GetByIDWithMeta(ctx context.Context, noteID, viewerID uuid.UUID) (*NoteWithMeta, error)
	Update(ctx context.Context, in UpdateNoteRepoInput) (removedStorageKeys []string, err error)
	SetPrimaryImage(ctx context.Context, noteID, imageID uuid.UUID) error
	Delete(ctx context.Context, noteID uuid.UUID) (removedStorageKeys []string, err error)
	ListMapCandidates(ctx context.Context, viewerID uuid.UUID, box domain.BoundingBox) ([]NoteWithMeta, error)
	ListNearbySneakyCandidates(ctx context.Context, viewerID uuid.UUID, center domain.Coordinates, radiusMeters float64) ([]NoteWithMeta, error)
	ListByAuthorWithMeta(ctx context.Context, authorID, viewerID uuid.UUID) ([]NoteWithMeta, error)
	CountVisibleForProfile(ctx context.Context, authorID, viewerID uuid.UUID) (int, error)
	UpsertDiscovery(ctx context.Context, userID, noteID uuid.UUID) error
	UpsertUnlock(ctx context.Context, userID, noteID uuid.UUID) error
	GetImage(ctx context.Context, noteID, imageID uuid.UUID) (*domain.NoteImage, error)
}
