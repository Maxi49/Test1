package service

import (
	"context"
	"errors"
	"strings"

	"airnotes/backend/internal/domain"
	"airnotes/backend/internal/repository"
	"github.com/google/uuid"
)

// UserService manages user profiles and user search.
type UserService struct {
	users       repository.UserRepository
	friendships repository.FriendshipRepository
	notes       repository.NoteRepository
}

// NewUserService constructs a UserService.
func NewUserService(
	users repository.UserRepository,
	friendships repository.FriendshipRepository,
	notes repository.NoteRepository,
) *UserService {
	return &UserService{
		users:       users,
		friendships: friendships,
		notes:       notes,
	}
}

// GetProfile loads targetUserID's profile metrics and friendship status relative to viewerID.
func (s *UserService) GetProfile(ctx context.Context, viewerID, targetUserID uuid.UUID) (*UserProfileDTO, error) {
	target, err := s.users.GetByID(ctx, targetUserID)
	if err != nil {
		return nil, err
	}

	notesCount, err := s.notes.CountVisibleForProfile(ctx, targetUserID, viewerID)
	if err != nil {
		return nil, err
	}

	friendsCount, err := s.friendships.CountAccepted(ctx, targetUserID)
	if err != nil {
		return nil, err
	}

	isSelf := viewerID == targetUserID
	friendshipStatus := domain.ProfileFriendshipNone
	if !isSelf {
		f, err := s.friendships.GetBetween(ctx, viewerID, targetUserID)
		if err == nil {
			friendshipStatus = f.ProfileStatusFor(viewerID)
		} else if !errors.Is(err, domain.ErrNotFound) {
			return nil, err
		}
	}

	return &UserProfileDTO{
		ID:               target.ID,
		Username:         target.Username,
		DisplayName:      target.DisplayName,
		Bio:              target.Bio,
		NotesCount:       notesCount,
		FriendsCount:     friendsCount,
		CreatedAt:        target.CreatedAt,
		IsSelf:           isSelf,
		FriendshipStatus: friendshipStatus,
	}, nil
}

// UpdateProfile validates and persists display_name and bio for userID and returns the updated profile.
func (s *UserService) UpdateProfile(ctx context.Context, userID uuid.UUID, in UpdateProfileInput) (*UserProfileDTO, error) {
	displayName, bio, err := normalizeAndValidateProfileFields(in.DisplayName, in.Bio)
	if err != nil {
		return nil, err
	}

	if _, err := s.users.UpdateProfile(ctx, userID, displayName, bio); err != nil {
		return nil, err
	}
	return s.GetProfile(ctx, userID, userID)
}

// SearchUsers searches users by username or display_name excluding viewerID, annotated with friendship status.
func (s *UserService) SearchUsers(ctx context.Context, viewerID uuid.UUID, query string) ([]UserSearchResultDTO, error) {
	trimmed := strings.TrimSpace(query)
	if trimmed == "" {
		return []UserSearchResultDTO{}, nil
	}

	users, err := s.users.Search(ctx, trimmed, viewerID, 20)
	if err != nil {
		return nil, err
	}
	if len(users) == 0 {
		return []UserSearchResultDTO{}, nil
	}

	targetIDs := make([]uuid.UUID, 0, len(users))
	for _, u := range users {
		targetIDs = append(targetIDs, u.ID)
	}

	statuses, err := s.friendships.GetStatusesWithUsers(ctx, viewerID, targetIDs)
	if err != nil {
		return nil, err
	}

	results := make([]UserSearchResultDTO, 0, len(users))
	for _, u := range users {
		status, ok := statuses[u.ID]
		if !ok || status == "" {
			status = domain.ProfileFriendshipNone
		}
		results = append(results, UserSearchResultDTO{
			ID:               u.ID,
			Username:         u.Username,
			DisplayName:      u.DisplayName,
			Bio:              u.Bio,
			FriendshipStatus: status,
		})
	}
	return results, nil
}
