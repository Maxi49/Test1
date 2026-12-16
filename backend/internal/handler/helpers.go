package handler

import (
	"math"
	"strconv"
	"strings"

	"airnotes/backend/internal/domain"
	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
)

// parseUUID trims and parses a UUID string, mapping any parse error to domain.ErrInvalidInput.
func parseUUID(raw string) (uuid.UUID, error) {
	id, err := uuid.Parse(strings.TrimSpace(raw))
	if err != nil {
		return uuid.Nil, domain.ErrInvalidInput
	}
	return id, nil
}

func parseUUIDParam(c fiber.Ctx, name string) (uuid.UUID, error) {
	return parseUUID(c.Params(name))
}

// parseFiniteFloat parses a required non-empty, finite float64 string.
func parseFiniteFloat(raw string) (float64, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0, domain.ErrInvalidInput
	}
	val, err := strconv.ParseFloat(trimmed, 64)
	if err != nil || math.IsNaN(val) || math.IsInf(val, 0) {
		return 0, domain.ErrInvalidInput
	}
	return val, nil
}

// parseOptionalLocation parses optional lat/lng query parameters.
// Providing only one of lat/lng or an invalid coordinate returns domain.ErrInvalidInput.
func parseOptionalLocation(c fiber.Ctx) (*domain.Coordinates, error) {
	queries := c.Queries()
	latRaw, hasLat := queries["lat"]
	lngRaw, hasLng := queries["lng"]

	if !hasLat && !hasLng {
		return nil, nil
	}
	if hasLat != hasLng {
		return nil, domain.ErrInvalidInput
	}

	lat, err := parseFiniteFloat(latRaw)
	if err != nil {
		return nil, err
	}
	lng, err := parseFiniteFloat(lngRaw)
	if err != nil {
		return nil, err
	}

	coords := domain.Coordinates{Latitude: lat, Longitude: lng}
	if err := domain.ValidateCoordinates(coords); err != nil {
		return nil, err
	}
	return &coords, nil
}

func parseRequiredFloatQuery(queries map[string]string, key string) (float64, error) {
	raw, ok := queries[key]
	if !ok {
		return 0, domain.ErrInvalidInput
	}
	return parseFiniteFloat(raw)
}
