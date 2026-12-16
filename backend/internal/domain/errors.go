package domain

import "errors"

var (
	// ErrInvalidInput indicates malformed or semantically invalid caller input (HTTP 400).
	ErrInvalidInput = errors.New("invalid input")

	// ErrImmutableCoordinates indicates an attempt to modify a note's latitude or longitude after creation (HTTP 400).
	ErrImmutableCoordinates = errors.New("note coordinates are immutable after creation")

	// ErrInvalidMedia indicates an unsupported, empty, oversized, or corrupted image/audio upload (HTTP 400).
	ErrInvalidMedia = errors.New("invalid media upload")

	// ErrUnauthorized indicates missing, malformed, invalid, or expired authentication credentials (HTTP 401).
	ErrUnauthorized = errors.New("unauthorized")

	// ErrInvalidCredentials indicates wrong username/email or password on login (HTTP 401).
	ErrInvalidCredentials = errors.New("invalid credentials")

	// ErrForbidden indicates the authenticated user lacks permission for an action (HTTP 403).
	ErrForbidden = errors.New("forbidden")

	// ErrNoteLocked indicates the viewer can see the note pin, but content is locked until proximity unlock (HTTP 403).
	ErrNoteLocked = errors.New("note content is locked")

	// ErrNotFound indicates the requested resource does not exist or is strictly invisible to the viewer (HTTP 404).
	ErrNotFound = errors.New("not found")

	// ErrConflict indicates a uniqueness or state conflict such as duplicate username/email (HTTP 409).
	ErrConflict = errors.New("conflict")

	// ErrAlreadyFriends indicates two users are already accepted friends (HTTP 409).
	ErrAlreadyFriends = errors.New("users are already friends")

	// ErrFriendRequestExists indicates a pending friend request already exists between the two users (HTTP 409).
	ErrFriendRequestExists = errors.New("friend request already exists")
)
