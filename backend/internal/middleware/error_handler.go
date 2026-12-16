package middleware

import (
	"errors"
	"fmt"

	"airnotes/backend/internal/domain"
	"github.com/go-playground/validator/v10"
	"github.com/gofiber/fiber/v3"
)

// ErrorResponse is the standard JSON error envelope returned by the API.
type ErrorResponse struct {
	Error   string            `json:"error"`
	Code    string            `json:"code"`
	Details map[string]string `json:"details,omitempty"`
}

type domainErrorMapping struct {
	target error
	status int
	code   string
}

var domainErrorMappings = []domainErrorMapping{
	{domain.ErrInvalidInput, fiber.StatusBadRequest, "INVALID_INPUT"},
	{domain.ErrImmutableCoordinates, fiber.StatusBadRequest, "IMMUTABLE_COORDINATES"},
	{domain.ErrInvalidMedia, fiber.StatusBadRequest, "INVALID_MEDIA"},
	{domain.ErrUnauthorized, fiber.StatusUnauthorized, "UNAUTHORIZED"},
	{domain.ErrInvalidCredentials, fiber.StatusUnauthorized, "INVALID_CREDENTIALS"},
	{domain.ErrForbidden, fiber.StatusForbidden, "FORBIDDEN"},
	{domain.ErrNoteLocked, fiber.StatusForbidden, "NOTE_LOCKED"},
	{domain.ErrNotFound, fiber.StatusNotFound, "NOT_FOUND"},
	{domain.ErrConflict, fiber.StatusConflict, "CONFLICT"},
	{domain.ErrAlreadyFriends, fiber.StatusConflict, "ALREADY_FRIENDS"},
	{domain.ErrFriendRequestExists, fiber.StatusConflict, "FRIEND_REQUEST_EXISTS"},
}

func formatFieldValidationMessage(fe validator.FieldError) string {
	if fe.Param() != "" {
		return fmt.Sprintf("failed %s=%s validation", fe.Tag(), fe.Param())
	}
	return fmt.Sprintf("failed %s validation", fe.Tag())
}

// ErrorHandler translates domain sentinel errors, validation errors, Fiber bind errors, and unexpected errors into JSON HTTP responses.
func ErrorHandler(c fiber.Ctx, err error) error {
	if err == nil {
		return nil
	}

	for _, m := range domainErrorMappings {
		if errors.Is(err, m.target) {
			return c.Status(m.status).JSON(ErrorResponse{
				Error: err.Error(),
				Code:  m.code,
			})
		}
	}

	// Fiber v3 wraps StructValidator failures inside *fiber.BindError; inspect validator.ValidationErrors first
	// so field-level validation details are preserved instead of falling into the generic BindError branch.
	var valErrs validator.ValidationErrors
	if errors.As(err, &valErrs) {
		details := make(map[string]string, len(valErrs))
		for _, fe := range valErrs {
			details[fe.Field()] = formatFieldValidationMessage(fe)
		}
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{
			Error:   "validation failed",
			Code:    "INVALID_INPUT",
			Details: details,
		})
	}

	var bindErr *fiber.BindError
	if errors.As(err, &bindErr) {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{
			Error: "invalid request payload",
			Code:  "INVALID_INPUT",
		})
	}

	var fiberErr *fiber.Error
	if errors.As(err, &fiberErr) {
		return c.Status(fiberErr.Code).JSON(ErrorResponse{
			Error: fiberErr.Message,
			Code:  "HTTP_ERROR",
		})
	}

	return c.Status(fiber.StatusInternalServerError).JSON(ErrorResponse{
		Error: "internal server error",
		Code:  "INTERNAL_ERROR",
	})
}
