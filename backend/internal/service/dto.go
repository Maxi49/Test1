package service

import (
	"io"
	"time"

	"airnotes/backend/internal/domain"
	"github.com/google/uuid"
)

// --- Auth DTOs ---

// RegisterInput carries validated registration payload fields for creating a new user account.
type RegisterInput struct {
	Username    string `json:"username" validate:"required,min=3,max=32"`
	Email       string `json:"email" validate:"required,email,max=255"`
	Password    string `json:"password" validate:"required,min=8,max=72"`
	DisplayName string `json:"display_name" validate:"required,min=1,max=80"`
	Bio         string `json:"bio" validate:"max=500"`
}

// LoginInput carries credentials (username or email plus password) for authentication.
type LoginInput struct {
	Identifier string `json:"identifier" validate:"required"`
	Password   string `json:"password" validate:"required"`
}

// AuthUserDTO exposes the authenticated user's public account fields alongside their email.
type AuthUserDTO struct {
	ID          uuid.UUID `json:"id"`
	Username    string    `json:"username"`
	Email       string    `json:"email"`
	DisplayName string    `json:"display_name"`
	Bio         string    `json:"bio"`
	CreatedAt   time.Time `json:"created_at"`
}

// AuthResponse bundles a newly issued JWT token with the authenticated user summary.
type AuthResponse struct {
	Token string      `json:"token"`
	User  AuthUserDTO `json:"user"`
}

// --- User & Profile DTOs ---

// AuthorSummaryDTO is a compact public user identity embedded in notes and friend requests.
type AuthorSummaryDTO struct {
	ID          uuid.UUID `json:"id"`
	Username    string    `json:"username"`
	DisplayName string    `json:"display_name"`
}

// UserProfileDTO represents a user's profile metrics and relationship status relative to the viewer.
type UserProfileDTO struct {
	ID               uuid.UUID                      `json:"id"`
	Username         string                         `json:"username"`
	DisplayName      string                         `json:"display_name"`
	Bio              string                         `json:"bio"`
	NotesCount       int                            `json:"notes_count"`
	FriendsCount     int                            `json:"friends_count"`
	CreatedAt        time.Time                      `json:"created_at"`
	IsSelf           bool                           `json:"is_self"`
	FriendshipStatus domain.ProfileFriendshipStatus `json:"friendship_status"`
}

// UpdateProfileInput carries mutable profile fields for the authenticated user.
type UpdateProfileInput struct {
	DisplayName string `json:"display_name" validate:"required,min=1,max=80"`
	Bio         string `json:"bio" validate:"max=500"`
}

// UserSearchResultDTO represents a single match in user search results with viewer-relative friendship status.
type UserSearchResultDTO struct {
	ID               uuid.UUID                      `json:"id"`
	Username         string                         `json:"username"`
	DisplayName      string                         `json:"display_name"`
	Bio              string                         `json:"bio"`
	FriendshipStatus domain.ProfileFriendshipStatus `json:"friendship_status"`
}

// --- Friendship DTOs ---

// FriendDTO represents an accepted friend in the authenticated user's friends list.
type FriendDTO struct {
	ID          uuid.UUID `json:"id"`
	Username    string    `json:"username"`
	DisplayName string    `json:"display_name"`
	Bio         string    `json:"bio"`
	CreatedAt   time.Time `json:"created_at"`
}

// FriendRequestDTO represents a friend request together with the counterpart user's summary.
type FriendRequestDTO struct {
	ID          uuid.UUID               `json:"id"`
	RequesterID uuid.UUID               `json:"requester_id"`
	AddresseeID uuid.UUID               `json:"addressee_id"`
	Status      domain.FriendshipStatus `json:"status"`
	User        AuthorSummaryDTO        `json:"user"`
	CreatedAt   time.Time               `json:"created_at"`
}

// PendingRequestsDTO splits a user's pending friend requests into incoming and outgoing lists.
type PendingRequestsDTO struct {
	Incoming []FriendRequestDTO `json:"incoming"`
	Outgoing []FriendRequestDTO `json:"outgoing"`
}

// --- Note & Media DTOs ---

// ImageUpload holds raw uploaded image bytes and origin metadata prior to validation and storage.
type ImageUpload struct {
	Filename string
	Origin   domain.ImageOrigin
	Data     []byte
}

// AudioUpload holds raw uploaded audio bytes prior to validation and FFmpeg normalization.
type AudioUpload struct {
	Filename string
	Data     []byte
}

// CreateNoteInput encapsulates all fields and optional media for creating a geo-anchored note.
type CreateNoteInput struct {
	Title                string
	Description          string
	Latitude             float64
	Longitude            float64
	Visibility           domain.NoteVisibility
	IsSneaky             bool
	Images               []ImageUpload
	ExplicitPrimaryIndex *int
	Audio                *AudioUpload
}

// UpdateNoteInput encapsulates mutable fields, image diffs, primary selection, and audio updates for editing a note.
type UpdateNoteInput struct {
	Title                        string
	Description                  string
	Visibility                   domain.NoteVisibility
	IsSneaky                     *bool
	RemoveImageIDs               []uuid.UUID
	AddImages                    []ImageUpload
	ExplicitPrimaryImageID       *uuid.UUID
	ExplicitPrimaryNewImageIndex *int
	Audio                        *AudioUpload
	RemoveAudio                  bool
}

// MapQueryInput pairs the requested map viewport bounding box with the viewer's physical coordinates.
type MapQueryInput struct {
	Viewport     domain.BoundingBox
	UserLocation domain.Coordinates
}

// NoteImageDTO exposes metadata and the authenticated streaming URL for an image attached to a note.
type NoteImageDTO struct {
	ID        uuid.UUID          `json:"id"`
	Origin    domain.ImageOrigin `json:"origin"`
	IsPrimary bool               `json:"is_primary"`
	SortOrder int                `json:"sort_order"`
	MimeType  string             `json:"mime_type"`
	SizeBytes int64              `json:"size_bytes"`
	URL       string             `json:"url"`
}

// NoteAudioDTO exposes metadata and the authenticated streaming URL for a note's normalized audio clip.
type NoteAudioDTO struct {
	MimeType  string `json:"mime_type"`
	SizeBytes int64  `json:"size_bytes"`
	URL       string `json:"url"`
}

// NotePinDTO represents a note returned in map and profile list endpoints.
// When IsUnlocked is false, Title, Description, Images, Audio, and UpdatedAt MUST be nil (omitted from JSON).
type NotePinDTO struct {
	ID             uuid.UUID             `json:"id"`
	Latitude       float64               `json:"latitude"`
	Longitude      float64               `json:"longitude"`
	Visibility     domain.NoteVisibility `json:"visibility"`
	IsSneaky       bool                  `json:"is_sneaky"`
	IsUnlocked     bool                  `json:"is_unlocked"`
	IsOwner        bool                  `json:"is_owner"`
	DistanceMeters *float64              `json:"distance_meters,omitempty"`
	Author         AuthorSummaryDTO      `json:"author"`
	CreatedAt      time.Time             `json:"created_at"`
	Title          *string               `json:"title,omitempty"`
	Description    *string               `json:"description,omitempty"`
	Images         *[]NoteImageDTO       `json:"images,omitempty"`
	Audio          *NoteAudioDTO         `json:"audio,omitempty"`
	UpdatedAt      *time.Time            `json:"updated_at,omitempty"`
}

// NoteDetailDTO represents full readable note content returned on Create, Get (when authorized), Update, and SetPrimaryImage.
type NoteDetailDTO struct {
	ID             uuid.UUID             `json:"id"`
	Title          string                `json:"title"`
	Description    string                `json:"description"`
	Latitude       float64               `json:"latitude"`
	Longitude      float64               `json:"longitude"`
	Visibility     domain.NoteVisibility `json:"visibility"`
	IsSneaky       bool                  `json:"is_sneaky"`
	IsUnlocked     bool                  `json:"is_unlocked"`
	IsOwner        bool                  `json:"is_owner"`
	DistanceMeters *float64              `json:"distance_meters,omitempty"`
	Author         AuthorSummaryDTO      `json:"author"`
	Images         []NoteImageDTO        `json:"images"`
	Audio          *NoteAudioDTO         `json:"audio,omitempty"`
	CreatedAt      time.Time             `json:"created_at"`
	UpdatedAt      time.Time             `json:"updated_at"`
}

// MediaStream holds an authorized media byte stream and its metadata.
type MediaStream struct {
	Reader    io.ReadCloser
	MimeType  string
	SizeBytes int64
}
