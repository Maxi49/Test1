package middleware_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"airnotes/backend/internal/domain"
	"airnotes/backend/internal/middleware"
	"airnotes/backend/internal/validation"
	"github.com/gofiber/fiber/v3"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

func TestErrorHandler_StatusAndCodeMappings(t *testing.T) {
	type payload struct {
		Username string `json:"username" validate:"required,min=3"`
	}

	app := fiber.New(fiber.Config{
		StructValidator: validation.NewStructValidator(),
		ErrorHandler:    middleware.ErrorHandler,
	})

	routes := map[string]error{
		"/invalid-input":        domain.ErrInvalidInput,
		"/immutable-coords":     domain.ErrImmutableCoordinates,
		"/invalid-media":        domain.ErrInvalidMedia,
		"/unauthorized":         domain.ErrUnauthorized,
		"/invalid-credentials":  domain.ErrInvalidCredentials,
		"/forbidden":            domain.ErrForbidden,
		"/note-locked":          fmt.Errorf("wrapped: %w", domain.ErrNoteLocked),
		"/not-found":            domain.ErrNotFound,
		"/conflict":             domain.ErrConflict,
		"/already-friends":      domain.ErrAlreadyFriends,
		"/friend-req-exists":    domain.ErrFriendRequestExists,
		"/fiber-error":          fiber.NewError(fiber.StatusTeapot, "short and stout"),
		"/unexpected-internal":  errors.New("raw database connection string leaked"),
	}
	for path, routeErr := range routes {
		errToReturn := routeErr
		app.Get(path, func(c fiber.Ctx) error {
			return errToReturn
		})
	}
	app.Post("/bind", func(c fiber.Ctx) error {
		var p payload
		if err := c.Bind().Body(&p); err != nil {
			return err
		}
		return c.SendStatus(fiber.StatusOK)
	})

	tests := []struct {
		name       string
		method     string
		path       string
		body       string
		wantStatus int
		wantCode   string
		checkBody  func(t *testing.T, resp middleware.ErrorResponse)
	}{
		{"ErrInvalidInput", http.MethodGet, "/invalid-input", "", 400, "INVALID_INPUT", nil},
		{"ErrImmutableCoordinates", http.MethodGet, "/immutable-coords", "", 400, "IMMUTABLE_COORDINATES", nil},
		{"ErrInvalidMedia", http.MethodGet, "/invalid-media", "", 400, "INVALID_MEDIA", nil},
		{"ErrUnauthorized", http.MethodGet, "/unauthorized", "", 401, "UNAUTHORIZED", nil},
		{"ErrInvalidCredentials", http.MethodGet, "/invalid-credentials", "", 401, "INVALID_CREDENTIALS", nil},
		{"ErrForbidden", http.MethodGet, "/forbidden", "", 403, "FORBIDDEN", nil},
		{"wrapped ErrNoteLocked", http.MethodGet, "/note-locked", "", 403, "NOTE_LOCKED", nil},
		{"ErrNotFound", http.MethodGet, "/not-found", "", 404, "NOT_FOUND", nil},
		{"ErrConflict", http.MethodGet, "/conflict", "", 409, "CONFLICT", nil},
		{"ErrAlreadyFriends", http.MethodGet, "/already-friends", "", 409, "ALREADY_FRIENDS", nil},
		{"ErrFriendRequestExists", http.MethodGet, "/friend-req-exists", "", 409, "FRIEND_REQUEST_EXISTS", nil},
		{"fiber.Error", http.MethodGet, "/fiber-error", "", 418, "HTTP_ERROR", nil},
		{"unexpected error hides raw message", http.MethodGet, "/unexpected-internal", "", 500, "INTERNAL_ERROR", func(t *testing.T, resp middleware.ErrorResponse) {
			if resp.Error != "internal server error" {
				t.Errorf("500 error message = %q, want %q", resp.Error, "internal server error")
			}
		}},
		{"validator.ValidationErrors includes JSON field details", http.MethodPost, "/bind", `{"username":"a"}`, 400, "INVALID_INPUT", func(t *testing.T, resp middleware.ErrorResponse) {
			if len(resp.Details) == 0 || resp.Details["username"] == "" {
				t.Errorf("expected details['username'] to be populated, got %+v", resp.Details)
			}
		}},
		{"malformed JSON bind error", http.MethodPost, "/bind", `{not-json`, 400, "INVALID_INPUT", nil},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, bytes.NewBufferString(tc.body))
			if tc.body != "" {
				req.Header.Set("Content-Type", "application/json")
			}
			resp, err := app.Test(req, fiber.TestConfig{Timeout: 5 * time.Second})
			if err != nil {
				t.Fatalf("app.Test failed: %v", err)
			}
			defer resp.Body.Close()

			if resp.StatusCode != tc.wantStatus {
				t.Fatalf("status = %d, want %d", resp.StatusCode, tc.wantStatus)
			}
			var errResp middleware.ErrorResponse
			if err := json.NewDecoder(resp.Body).Decode(&errResp); err != nil {
				t.Fatalf("decode JSON error response: %v", err)
			}
			if errResp.Code != tc.wantCode {
				t.Errorf("code = %q, want %q", errResp.Code, tc.wantCode)
			}
			if tc.checkBody != nil {
				tc.checkBody(t, errResp)
			}
		})
	}
}

func TestJWTAuth_AndCurrentUserID(t *testing.T) {
	const secret = "middleware-jwt-secret"
	userID := uuid.New()

	app := fiber.New(fiber.Config{
		ErrorHandler: middleware.ErrorHandler,
	})
	app.Get("/protected", middleware.JWTAuth(secret), func(c fiber.Ctx) error {
		id, err := middleware.CurrentUserID(c)
		if err != nil {
			return err
		}
		return c.JSON(fiber.Map{"user_id": id.String()})
	})
	app.Get("/no-jwt-middleware", func(c fiber.Ctx) error {
		_, err := middleware.CurrentUserID(c)
		if err != nil {
			return err
		}
		return c.SendStatus(fiber.StatusOK)
	})

	sign := func(method jwt.SigningMethod, key any, sub string, exp time.Time) string {
		t.Helper()
		claims := jwt.RegisteredClaims{
			Subject:   sub,
			IssuedAt:  jwt.NewNumericDate(time.Now().Add(-time.Minute)),
			ExpiresAt: jwt.NewNumericDate(exp),
		}
		tok, err := jwt.NewWithClaims(method, claims).SignedString(key)
		if err != nil {
			t.Fatalf("sign: %v", err)
		}
		return tok
	}

	t.Run("valid HS256 token passes and CurrentUserID returns UUID", func(t *testing.T) {
		tok := sign(jwt.SigningMethodHS256, []byte(secret), userID.String(), time.Now().Add(time.Hour))
		req := httptest.NewRequest(http.MethodGet, "/protected", nil)
		req.Header.Set("Authorization", "Bearer "+tok)

		resp, err := app.Test(req, fiber.TestConfig{Timeout: 5 * time.Second})
		if err != nil {
			t.Fatalf("app.Test: %v", err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			t.Fatalf("status = %d, want 200", resp.StatusCode)
		}
		var body struct {
			UserID string `json:"user_id"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if body.UserID != userID.String() {
			t.Errorf("user_id = %q, want %q", body.UserID, userID.String())
		}
	})

	rejectedHeaders := []struct {
		name   string
		header string
	}{
		{"missing Authorization header", ""},
		{"malformed scheme", "Basic abcdef"},
		{"empty bearer token", "Bearer "},
		{"garbage bearer token", "Bearer not.a.jwt"},
		{"expired HS256 token", "Bearer " + sign(jwt.SigningMethodHS256, []byte(secret), userID.String(), time.Now().Add(-time.Minute))},
		{"wrong secret", "Bearer " + sign(jwt.SigningMethodHS256, []byte("wrong-secret"), userID.String(), time.Now().Add(time.Hour))},
		{"HS384 token rejected", "Bearer " + sign(jwt.SigningMethodHS384, []byte(secret), userID.String(), time.Now().Add(time.Hour))},
		{"HS512 token rejected", "Bearer " + sign(jwt.SigningMethodHS512, []byte(secret), userID.String(), time.Now().Add(time.Hour))},
		{"alg none token rejected", "Bearer " + sign(jwt.SigningMethodNone, jwt.UnsafeAllowNoneSignatureType, userID.String(), time.Now().Add(time.Hour))},
		{"non-UUID subject rejected by CurrentUserID", "Bearer " + sign(jwt.SigningMethodHS256, []byte(secret), "not-a-uuid", time.Now().Add(time.Hour))},
	}

	t.Run("CurrentUserID without JWTAuth middleware returns 401 UNAUTHORIZED", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/no-jwt-middleware", nil)
		resp, err := app.Test(req, fiber.TestConfig{Timeout: 5 * time.Second})
		if err != nil {
			t.Fatalf("app.Test: %v", err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("status = %d, want 401", resp.StatusCode)
		}
		var errResp middleware.ErrorResponse
		if err := json.NewDecoder(resp.Body).Decode(&errResp); err != nil {
			t.Fatalf("decode error response: %v", err)
		}
		if errResp.Code != "UNAUTHORIZED" {
			t.Errorf("code = %q, want UNAUTHORIZED", errResp.Code)
		}
	})

	for _, tc := range rejectedHeaders {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/protected", nil)
			if tc.header != "" {
				req.Header.Set("Authorization", tc.header)
			}
			resp, err := app.Test(req, fiber.TestConfig{Timeout: 5 * time.Second})
			if err != nil {
				t.Fatalf("app.Test: %v", err)
			}
			defer resp.Body.Close()

			if resp.StatusCode != http.StatusUnauthorized {
				t.Fatalf("status = %d, want 401", resp.StatusCode)
			}
			var errResp middleware.ErrorResponse
			if err := json.NewDecoder(resp.Body).Decode(&errResp); err != nil {
				t.Fatalf("decode error response: %v", err)
			}
			if errResp.Code != "UNAUTHORIZED" {
				t.Errorf("code = %q, want UNAUTHORIZED", errResp.Code)
			}
		})
	}
}
