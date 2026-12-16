package handler

import (
	"airnotes/backend/internal/middleware"
	"airnotes/backend/internal/service"
	"github.com/gofiber/fiber/v3"
)

// FriendshipHandler handles friend lists, pending requests, sending, accepting, rejecting, and removing friends.
type FriendshipHandler struct {
	friendships *service.FriendshipService
}

// NewFriendshipHandler constructs a FriendshipHandler.
func NewFriendshipHandler(friendships *service.FriendshipService) *FriendshipHandler {
	return &FriendshipHandler{friendships: friendships}
}

type sendFriendRequestBody struct {
	AddresseeID string `json:"addressee_id" validate:"required"`
}

// ListFriends handles GET /api/friends and returns the authenticated user's accepted friends.
func (h *FriendshipHandler) ListFriends(c fiber.Ctx) error {
	userID, err := middleware.CurrentUserID(c)
	if err != nil {
		return err
	}

	friends, err := h.friendships.ListFriends(c.Context(), userID)
	if err != nil {
		return err
	}
	return c.Status(fiber.StatusOK).JSON(friends)
}

// ListPendingRequests handles GET /api/friends/requests and returns incoming and outgoing pending requests.
func (h *FriendshipHandler) ListPendingRequests(c fiber.Ctx) error {
	userID, err := middleware.CurrentUserID(c)
	if err != nil {
		return err
	}

	pending, err := h.friendships.ListPendingRequests(c.Context(), userID)
	if err != nil {
		return err
	}
	return c.Status(fiber.StatusOK).JSON(pending)
}

// SendRequest handles POST /api/friends/requests and creates a pending friend request.
func (h *FriendshipHandler) SendRequest(c fiber.Ctx) error {
	viewerID, err := middleware.CurrentUserID(c)
	if err != nil {
		return err
	}

	var body sendFriendRequestBody
	if err := c.Bind().JSON(&body); err != nil {
		return err
	}

	addresseeID, err := parseUUID(body.AddresseeID)
	if err != nil {
		return err
	}

	req, err := h.friendships.SendRequest(c.Context(), viewerID, addresseeID)
	if err != nil {
		return err
	}
	return c.Status(fiber.StatusCreated).JSON(req)
}

// AcceptRequest handles POST /api/friends/requests/:id/accept for an incoming pending request.
func (h *FriendshipHandler) AcceptRequest(c fiber.Ctx) error {
	viewerID, err := middleware.CurrentUserID(c)
	if err != nil {
		return err
	}

	requestID, err := parseUUIDParam(c, "id")
	if err != nil {
		return err
	}

	accepted, err := h.friendships.AcceptRequest(c.Context(), viewerID, requestID)
	if err != nil {
		return err
	}
	return c.Status(fiber.StatusOK).JSON(accepted)
}

// RejectRequest handles POST /api/friends/requests/:id/reject to reject an incoming or cancel an outgoing request.
func (h *FriendshipHandler) RejectRequest(c fiber.Ctx) error {
	viewerID, err := middleware.CurrentUserID(c)
	if err != nil {
		return err
	}

	requestID, err := parseUUIDParam(c, "id")
	if err != nil {
		return err
	}

	if err := h.friendships.RejectRequest(c.Context(), viewerID, requestID); err != nil {
		return err
	}
	return c.SendStatus(fiber.StatusNoContent)
}

// RemoveFriend handles DELETE /api/friends/:userId and removes an accepted friendship.
func (h *FriendshipHandler) RemoveFriend(c fiber.Ctx) error {
	viewerID, err := middleware.CurrentUserID(c)
	if err != nil {
		return err
	}

	friendUserID, err := parseUUIDParam(c, "userId")
	if err != nil {
		return err
	}

	if err := h.friendships.RemoveFriend(c.Context(), viewerID, friendUserID); err != nil {
		return err
	}
	return c.SendStatus(fiber.StatusNoContent)
}
