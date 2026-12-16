package domain

import (
	"time"

	"github.com/google/uuid"
)

// NoteVisibility defines who can see a note and whether reading content requires physical proximity.
type NoteVisibility string

const (
	VisibilityPublicGlobal NoteVisibility = "PUBLIC_GLOBAL"
	VisibilityPublicOnsite NoteVisibility = "PUBLIC_ONSITE"
	VisibilityFriendsOnly  NoteVisibility = "FRIENDS_ONLY"
	VisibilityPrivateTotal NoteVisibility = "PRIVATE_TOTAL"
)

// IsValid reports whether v is one of the four defined NoteVisibility values.
func (v NoteVisibility) IsValid() bool {
	switch v {
	case VisibilityPublicGlobal, VisibilityPublicOnsite, VisibilityFriendsOnly, VisibilityPrivateTotal:
		return true
	default:
		return false
	}
}

// ImageOrigin distinguishes photos captured directly in the app from photos uploaded from the gallery.
type ImageOrigin string

const (
	ImageOriginInApp   ImageOrigin = "in_app"
	ImageOriginGallery ImageOrigin = "gallery"
)

// IsValid reports whether o is a valid ImageOrigin value.
func (o ImageOrigin) IsValid() bool {
	return o == ImageOriginInApp || o == ImageOriginGallery
}

// FriendshipStatus represents the persisted state of a friendship row.
type FriendshipStatus string

const (
	FriendshipStatusPending  FriendshipStatus = "pending"
	FriendshipStatusAccepted FriendshipStatus = "accepted"
)

// ProfileFriendshipStatus represents the viewer-relative friendship relationship shown on profiles and user search.
type ProfileFriendshipStatus string

const (
	ProfileFriendshipNone            ProfileFriendshipStatus = "none"
	ProfileFriendshipPendingSent     ProfileFriendshipStatus = "pending_sent"
	ProfileFriendshipPendingReceived ProfileFriendshipStatus = "pending_received"
	ProfileFriendshipAccepted        ProfileFriendshipStatus = "accepted"
)

// Coordinates represents a WGS84 latitude/longitude pair.
type Coordinates struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

// BoundingBox represents a geographic map viewport.
type BoundingBox struct {
	MinLat float64
	MaxLat float64
	MinLng float64
	MaxLng float64
}

// User represents a registered AirNotes account.
type User struct {
	ID           uuid.UUID
	Username     string
	Email        string
	PasswordHash string
	DisplayName  string
	Bio          string
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// Friendship represents a directed friend request or accepted friendship between two users.
type Friendship struct {
	ID          uuid.UUID
	RequesterID uuid.UUID
	AddresseeID uuid.UUID
	Status      FriendshipStatus
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// ProfileStatusFor returns the viewer-relative friendship status represented by this friendship row.
// Returns ProfileFriendshipNone if viewerID is not a participant in the friendship.
func (f Friendship) ProfileStatusFor(viewerID uuid.UUID) ProfileFriendshipStatus {
	if f.RequesterID != viewerID && f.AddresseeID != viewerID {
		return ProfileFriendshipNone
	}
	switch f.Status {
	case FriendshipStatusAccepted:
		return ProfileFriendshipAccepted
	case FriendshipStatusPending:
		if f.RequesterID == viewerID {
			return ProfileFriendshipPendingSent
		}
		return ProfileFriendshipPendingReceived
	default:
		return ProfileFriendshipNone
	}
}

// Note represents a geo-anchored note created by a user.
type Note struct {
	ID              uuid.UUID
	AuthorID        uuid.UUID
	Title           string
	Description     string
	Latitude        float64
	Longitude       float64
	Visibility      NoteVisibility
	IsSneaky        bool
	AudioStorageKey *string
	AudioMimeType   *string
	AudioSizeBytes  *int64
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

// NoteImage represents an image attached to a note.
type NoteImage struct {
	ID         uuid.UUID
	NoteID     uuid.UUID
	StorageKey string
	MimeType   string
	SizeBytes  int64
	Origin     ImageOrigin
	IsPrimary  bool
	SortOrder  int
	CreatedAt  time.Time
}

// NoteDiscovery tracks persistent sneaky pin discovery and persistent content unlock for a viewer on a note.
type NoteDiscovery struct {
	UserID            uuid.UUID
	NoteID            uuid.UUID
	DiscoveredAt      time.Time
	ContentUnlockedAt *time.Time
}
