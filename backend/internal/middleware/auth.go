package middleware

import (
	"airnotes/backend/internal/domain"
	jwtware "github.com/gofiber/contrib/v3/jwt"
	"github.com/gofiber/fiber/v3"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

// JWTAuth returns a Fiber v3 middleware backed by github.com/gofiber/contrib/v3/jwt.
// Missing, malformed, invalid, or expired tokens MUST return HTTP 401 Unauthorized.
func JWTAuth(secret string) fiber.Handler {
	return jwtware.New(jwtware.Config{
		SigningKey: jwtware.SigningKey{
			// Pin HS256 to match AuthService.ParseToken and prevent algorithm-confusion attacks.
			JWTAlg: jwt.SigningMethodHS256.Alg(),
			Key:    []byte(secret),
		},
		// Override fiber-jwt's default handler so missing/malformed headers always return 401 JSON (not 400 plain text).
		ErrorHandler: func(c fiber.Ctx, err error) error {
			return c.Status(fiber.StatusUnauthorized).JSON(ErrorResponse{
				Error: domain.ErrUnauthorized.Error(),
				Code:  "UNAUTHORIZED",
			})
		},
	})
}

// CurrentUserID extracts the authenticated user's UUID from the validated JWT claims in context.
func CurrentUserID(c fiber.Ctx) (uuid.UUID, error) {
	token := jwtware.FromContext(c)
	if token == nil || token.Claims == nil {
		return uuid.Nil, domain.ErrUnauthorized
	}

	sub, err := token.Claims.GetSubject()
	if err != nil || sub == "" {
		return uuid.Nil, domain.ErrUnauthorized
	}

	userID, err := uuid.Parse(sub)
	if err != nil {
		return uuid.Nil, domain.ErrUnauthorized
	}
	return userID, nil
}
