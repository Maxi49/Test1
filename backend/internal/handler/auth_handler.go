package handler

import (
	"airnotes/backend/internal/service"
	"github.com/gofiber/fiber/v3"
)

// AuthHandler handles registration and login endpoints.
type AuthHandler struct {
	auth *service.AuthService
}

// NewAuthHandler constructs an AuthHandler.
func NewAuthHandler(auth *service.AuthService) *AuthHandler {
	return &AuthHandler{auth: auth}
}

// Register handles POST /api/auth/register and returns 201 Created with a JWT and user profile.
func (h *AuthHandler) Register(c fiber.Ctx) error {
	var in service.RegisterInput
	if err := c.Bind().JSON(&in); err != nil {
		return err
	}

	res, err := h.auth.Register(c.Context(), in)
	if err != nil {
		return err
	}
	return c.Status(fiber.StatusCreated).JSON(res)
}

// Login handles POST /api/auth/login and returns 200 OK with a JWT and user profile.
func (h *AuthHandler) Login(c fiber.Ctx) error {
	var in service.LoginInput
	if err := c.Bind().JSON(&in); err != nil {
		return err
	}

	res, err := h.auth.Login(c.Context(), in)
	if err != nil {
		return err
	}
	return c.Status(fiber.StatusOK).JSON(res)
}
