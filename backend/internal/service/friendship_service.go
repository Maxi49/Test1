package service

import (
	"context"
	"errors"

	"airnotes/backend/internal/domain"
	"airnotes/backend/internal/repository"
	"github.com/google/uuid"
)

// FriendshipService manages friend requests and accepted friendships.
type FriendshipService struct {
	users       repository.UserRepository
	friendships repository.FriendshipRepository
}

// NewFriendshipService constructs a FriendshipService.
func NewFriendshipService(users repository.UserRepository, friendships repository.FriendshipRepository) *FriendshipService {
	return &FriendshipService{
		users:       users,
		friendships: friendships,
	}
}

func toFriendRequestDTO(f domain.Friendship, other domain.User) FriendRequestDTO {
	return FriendRequestDTO{
		ID:          f.ID,
		RequesterID: f.RequesterID,
		AddresseeID: f.AddresseeID,
		Status:      f.Status,
		User:        toAuthorSummary(other),
		CreatedAt:   f.CreatedAt,
	}
}

// loadPendingRequest fetches a friendship row by ID and guarantees it is still pending.
func (s *FriendshipService) loadPendingRequest(ctx context.Context, requestID uuid.UUID) (*domain.Friendship, error) {
	req, err := s.friendships.GetByID(ctx, requestID)
	if err != nil {
		return nil, err
	}
	if req.Status != domain.FriendshipStatusPending {
		return nil, domain.ErrConflict
	}
	return req, nil
}

// SendRequest creates a pending friend request from requesterID to addresseeID, rejecting self-requests and duplicates.
func (s *FriendshipService) SendRequest(ctx context.Context, requesterID, addresseeID uuid.UUID) (*FriendRequestDTO, error) {
	if requesterID == addresseeID {
		return nil, domain.ErrInvalidInput
	}

	addressee, err := s.users.GetByID(ctx, addresseeID)
	if err != nil {
		return nil, err
	}

	existing, err := s.friendships.GetBetween(ctx, requesterID, addresseeID)
	if err == nil {
		if existing.Status == domain.FriendshipStatusAccepted {
			return nil, domain.ErrAlreadyFriends
		}
		return nil, domain.ErrFriendRequestExists
	} else if !errors.Is(err, domain.ErrNotFound) {
		return nil, err
	}

	req, err := s.friendships.CreateRequest(ctx, requesterID, addresseeID)
	if err != nil {
		if errors.Is(err, domain.ErrConflict) {
			return nil, domain.ErrFriendRequestExists
		}
		return nil, err
	}

	dto := toFriendRequestDTO(*req, *addressee)
	return &dto, nil
}

// AcceptRequest accepts a pending friend request; only the addressee is permitted to accept.
func (s *FriendshipService) AcceptRequest(ctx context.Context, viewerID, requestID uuid.UUID) (*FriendRequestDTO, error) {
	req, err := s.loadPendingRequest(ctx, requestID)
	if err != nil {
		return nil, err
	}
	if req.AddresseeID != viewerID {
		return nil, domain.ErrForbidden
	}

	accepted, err := s.friendships.Accept(ctx, requestID)
	if err != nil {
		return nil, err
	}

	requester, err := s.users.GetByID(ctx, accepted.RequesterID)
	if err != nil {
		return nil, err
	}

	dto := toFriendRequestDTO(*accepted, *requester)
	return &dto, nil
}

// RejectRequest deletes a pending friend request; allowed for either the addressee (reject) or requester (cancel).
func (s *FriendshipService) RejectRequest(ctx context.Context, viewerID, requestID uuid.UUID) error {
	req, err := s.loadPendingRequest(ctx, requestID)
	if err != nil {
		return err
	}
	if viewerID != req.AddresseeID && viewerID != req.RequesterID {
		return domain.ErrForbidden
	}
	return s.friendships.DeleteByID(ctx, requestID)
}

// RemoveFriend deletes an accepted friendship between viewerID and friendUserID, immediately revoking FRIENDS_ONLY access.
func (s *FriendshipService) RemoveFriend(ctx context.Context, viewerID, friendUserID uuid.UUID) error {
	if viewerID == friendUserID {
		return domain.ErrInvalidInput
	}

	existing, err := s.friendships.GetBetween(ctx, viewerID, friendUserID)
	if err != nil {
		return err
	}
	if existing.Status != domain.FriendshipStatusAccepted {
		return domain.ErrNotFound
	}
	return s.friendships.DeleteBetween(ctx, viewerID, friendUserID)
}

// ListFriends returns all accepted friends of userID ordered by username.
func (s *FriendshipService) ListFriends(ctx context.Context, userID uuid.UUID) ([]FriendDTO, error) {
	friends, err := s.friendships.ListAcceptedFriends(ctx, userID)
	if err != nil {
		return nil, err
	}

	out := make([]FriendDTO, 0, len(friends))
	for _, f := range friends {
		out = append(out, FriendDTO{
			ID:          f.ID,
			Username:    f.Username,
			DisplayName: f.DisplayName,
			Bio:         f.Bio,
			CreatedAt:   f.CreatedAt,
		})
	}
	return out, nil
}

// ListPendingRequests returns all pending friend requests for userID partitioned into incoming and outgoing lists.
func (s *FriendshipService) ListPendingRequests(ctx context.Context, userID uuid.UUID) (*PendingRequestsDTO, error) {
	records, err := s.friendships.ListPendingRequests(ctx, userID)
	if err != nil {
		return nil, err
	}

	res := &PendingRequestsDTO{
		Incoming: make([]FriendRequestDTO, 0),
		Outgoing: make([]FriendRequestDTO, 0),
	}

	for _, rec := range records {
		dto := toFriendRequestDTO(rec.Friendship, rec.OtherUser)
		if rec.Friendship.AddresseeID == userID {
			res.Incoming = append(res.Incoming, dto)
		} else if rec.Friendship.RequesterID == userID {
			res.Outgoing = append(res.Outgoing, dto)
		}
	}

	return res, nil
}
