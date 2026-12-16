package repository

import (
	"time"

	"github.com/google/uuid"
)

// UserModel is the GORM persistence model mapped to the "users" table.
type UserModel struct {
	ID           uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey"`
	Username     string    `gorm:"type:text;not null"`
	Email        string    `gorm:"type:text;not null"`
	PasswordHash string    `gorm:"type:text;not null"`
	DisplayName  string    `gorm:"type:text;not null"`
	Bio          string    `gorm:"type:text;not null;default:''"`
	CreatedAt    time.Time `gorm:"not null;default:now()"`
	UpdatedAt    time.Time `gorm:"not null;default:now()"`
}

// TableName returns the PostgreSQL table name for UserModel.
func (UserModel) TableName() string { return "users" }

// FriendshipModel is the GORM persistence model mapped to the "friendships" table.
type FriendshipModel struct {
	ID          uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey"`
	RequesterID uuid.UUID `gorm:"type:uuid;not null;index:idx_friendships_requester,priority:1"`
	AddresseeID uuid.UUID `gorm:"type:uuid;not null;index:idx_friendships_addressee,priority:1"`
	Status      string    `gorm:"type:text;not null;index:idx_friendships_requester,priority:2;index:idx_friendships_addressee,priority:2"`
	CreatedAt   time.Time `gorm:"not null;default:now()"`
	UpdatedAt   time.Time `gorm:"not null;default:now()"`
	Requester   UserModel `gorm:"foreignKey:RequesterID;references:ID;constraint:OnDelete:CASCADE"`
	Addressee   UserModel `gorm:"foreignKey:AddresseeID;references:ID;constraint:OnDelete:CASCADE"`
}

// TableName returns the PostgreSQL table name for FriendshipModel.
func (FriendshipModel) TableName() string { return "friendships" }

// NoteModel is the GORM persistence model mapped to the "notes" table.
type NoteModel struct {
	ID              uuid.UUID        `gorm:"type:uuid;default:gen_random_uuid();primaryKey"`
	AuthorID        uuid.UUID        `gorm:"type:uuid;not null;index:idx_notes_author_created,priority:1"`
	Title           string           `gorm:"type:text;not null"`
	Description     string           `gorm:"type:text;not null"`
	Latitude        float64          `gorm:"type:double precision;not null;index:idx_notes_geo,priority:1"`
	Longitude       float64          `gorm:"type:double precision;not null;index:idx_notes_geo,priority:2"`
	Visibility      string           `gorm:"type:text;not null;index:idx_notes_visibility_sneaky,priority:1"`
	IsSneaky        bool             `gorm:"not null;default:false;index:idx_notes_visibility_sneaky,priority:2"`
	AudioStorageKey *string          `gorm:"type:text"`
	AudioMimeType   *string          `gorm:"type:text"`
	AudioSizeBytes  *int64           `gorm:"type:bigint"`
	CreatedAt       time.Time        `gorm:"not null;default:now();index:idx_notes_author_created,priority:2,sort:desc"`
	UpdatedAt       time.Time        `gorm:"not null;default:now()"`
	Author          UserModel        `gorm:"foreignKey:AuthorID;references:ID;constraint:OnDelete:CASCADE"`
	Images          []NoteImageModel `gorm:"foreignKey:NoteID;references:ID;constraint:OnDelete:CASCADE"`
}

// TableName returns the PostgreSQL table name for NoteModel.
func (NoteModel) TableName() string { return "notes" }

// NoteImageModel is the GORM persistence model mapped to the "note_images" table.
type NoteImageModel struct {
	ID         uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey"`
	NoteID     uuid.UUID `gorm:"type:uuid;not null;index:idx_note_images_note_order,priority:1"`
	StorageKey string    `gorm:"type:text;not null"`
	MimeType   string    `gorm:"type:text;not null"`
	SizeBytes  int64     `gorm:"type:bigint;not null"`
	Origin     string    `gorm:"type:text;not null"`
	IsPrimary  bool      `gorm:"not null;default:false"`
	SortOrder  int       `gorm:"not null;default:0;index:idx_note_images_note_order,priority:2"`
	CreatedAt  time.Time `gorm:"not null;default:now();index:idx_note_images_note_order,priority:3"`
}

// TableName returns the PostgreSQL table name for NoteImageModel.
func (NoteImageModel) TableName() string { return "note_images" }

// NoteDiscoveryModel is the GORM persistence model mapped to the "note_discoveries" table.
type NoteDiscoveryModel struct {
	UserID            uuid.UUID  `gorm:"type:uuid;primaryKey"`
	NoteID            uuid.UUID  `gorm:"type:uuid;primaryKey;index:idx_note_discoveries_note"`
	DiscoveredAt      time.Time  `gorm:"not null;default:now()"`
	ContentUnlockedAt *time.Time `gorm:"type:timestamptz"`
}

// TableName returns the PostgreSQL table name for NoteDiscoveryModel.
func (NoteDiscoveryModel) TableName() string { return "note_discoveries" }
