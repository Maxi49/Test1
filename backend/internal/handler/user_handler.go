package handler

import (
	"airnotes/backend/internal/middleware"
	"airnotes/backend/internal/service"
	"github.com/gofiber/fiber/v3"
)

// UserHandler handles profile retrieval, profile update, and user search endpoints.
type UserHandler struct {
	users *service.UserService
}

// NewUserHandler constructs a UserHandler.
func NewUserHandler(users *service.UserService) *UserHandler {
	return &UserHandler{users: users}
}

// GetMe handles GET /api/users/me and returns the authenticated user's own profile.
func (h *UserHandler) GetMe(c fiber.Ctx) error {
	userID, err := middleware.CurrentUserID(c)
	if err != nil {
		return err
	}

	profile, err := h.users.GetProfile(c.Context(), userID, userID)
	if err != nil {
		return err
	}
	return c.Status(fiber.StatusOK).JSON(profile)
}

// UpdateMe handles PUT /api/users/me and updates the authenticated user's display name and bio.
func (h *UserHandler) UpdateMe(c fiber.Ctx) error {
	userID, err := middleware.CurrentUserID(c)
	if err != nil {
		return err
	}

	var in service.UpdateProfileInput
	if err := c.Bind().JSON(&in); err != nil {
		return err
	}

	profile, err := h.users.UpdateProfile(c.Context(), userID, in)
	if err != nil {
		return err
	}
	return c.Status(fiber.StatusOK).JSON(profile)
}

// GetProfile handles GET /api/users/:id and returns the target user's profile relative to the viewer.
func (h *UserHandler) GetProfile(c fiber.Ctx) error {
	viewerID, err := middleware.CurrentUserID(c)
	if err != nil {
		return err
	}

	targetID, err := parseUUIDParam(c, "id")
	if err != nil {
		return err
	}

	profile, err := h.users.GetProfile(c.Context(), viewerID, targetID)
	if err != nil {
		return err
	}
	return c.Status(fiber.StatusOK).JSON(profile)
}

// SearchUsers handles GET /api/users/search?q=<query> and returns matching users excluding self.
func (h *UserHandler) SearchUsers(c fiber.Ctx) error {
	viewerID, err := middleware.CurrentUserID(c)
	if err != nil {
		return err
	}

	results, err := h.users.SearchUsers(c.Context(), viewerID, c.Query("q"))
	if err != nil {
		return err
	}
	return c.Status(fiber.StatusOK).JSON(results)
}
