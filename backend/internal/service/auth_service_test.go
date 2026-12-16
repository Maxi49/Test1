package service_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"airnotes/backend/internal/domain"
	"airnotes/backend/internal/service"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

func TestAuthService_RegisterAndLogin(t *testing.T) {
	ctx := context.Background()
	users := newFakeUserRepo()
	svc := service.NewAuthService(users, "super-secret-test-key", 24*time.Hour)

	t.Run("happy path trims fields, lowercases email, hashes password, returns valid JWT", func(t *testing.T) {
		resp, err := svc.Register(ctx, service.RegisterInput{
			Username:    "  Alice_01  ",
			Email:       "  Alice@Example.COM ",
			Password:    "strongpass123",
			DisplayName: "  Alice Smith  ",
			Bio:         "  Traveler  ",
		})
		if err != nil {
			t.Fatalf("Register failed: %v", err)
		}
		if resp.Token == "" {
			t.Fatalf("expected non-empty JWT token")
		}
		if resp.User.Username != "Alice_01" {
			t.Errorf("Username = %q, want %q", resp.User.Username, "Alice_01")
		}
		if resp.User.Email != "alice@example.com" {
			t.Errorf("Email = %q, want %q", resp.User.Email, "alice@example.com")
		}
		if resp.User.DisplayName != "Alice Smith" || resp.User.Bio != "Traveler" {
			t.Errorf("DisplayName/Bio = (%q, %q), want trimmed", resp.User.DisplayName, resp.User.Bio)
		}

		// Verify token parses back to user ID
		parsedID, err := svc.ParseToken(resp.Token)
		if err != nil || parsedID != resp.User.ID {
			t.Errorf("ParseToken got (%v, %v), want (%v, nil)", parsedID, err, resp.User.ID)
		}

		// Verify stored password is NOT plaintext
		stored, _ := users.GetByID(ctx, resp.User.ID)
		if stored.PasswordHash == "strongpass123" || !strings.HasPrefix(stored.PasswordHash, "$2") {
			t.Errorf("expected bcrypt hash, got %q", stored.PasswordHash)
		}

		// Duplicate username or email returns ErrConflict
		_, err = svc.Register(ctx, service.RegisterInput{
			Username:    "alice_01",
			Email:       "other@example.com",
			Password:    "strongpass123",
			DisplayName: "Other",
		})
		if !errors.Is(err, domain.ErrConflict) {
			t.Errorf("duplicate username err = %v, want ErrConflict", err)
		}
	})

	t.Run("bcrypt 72-byte password boundary and no password trimming", func(t *testing.T) {
		// Exactly 72 bytes MUST succeed
		pass72 := strings.Repeat("a", 72)
		resp, err := svc.Register(ctx, service.RegisterInput{
			Username:    "pass72user",
			Email:       "pass72@example.com",
			Password:    pass72,
			DisplayName: "Pass 72",
		})
		if err != nil {
			t.Fatalf("72-byte password failed: %v", err)
		}
		if _, err := svc.Login(ctx, service.LoginInput{Identifier: "pass72user", Password: pass72}); err != nil {
			t.Fatalf("login with 72-byte password failed: %v", err)
		}
		_ = resp

		// 73 bytes MUST fail with ErrInvalidInput
		pass73 := strings.Repeat("a", 73)
		if _, err := svc.Register(ctx, service.RegisterInput{
			Username:    "pass73user",
			Email:       "pass73@example.com",
			Password:    pass73,
			DisplayName: "Pass 73",
		}); !errors.Is(err, domain.ErrInvalidInput) {
			t.Errorf("73-byte password err = %v, want ErrInvalidInput", err)
		}

		// Multi-byte UTF-8 exceeding 72 bytes (e.g. 25 3-byte runes = 75 bytes) MUST fail
		passUTF8TooLong := strings.Repeat("€", 25)
		if _, err := svc.Register(ctx, service.RegisterInput{
			Username:    "passutf8",
			Email:       "passutf8@example.com",
			Password:    passUTF8TooLong,
			DisplayName: "Pass UTF8",
		}); !errors.Is(err, domain.ErrInvalidInput) {
			t.Errorf("75-byte UTF-8 password err = %v, want ErrInvalidInput", err)
		}

		// Leading/trailing spaces in password are NOT trimmed
		spacedPass := "  123456"
		if _, err := svc.Register(ctx, service.RegisterInput{
			Username:    "spacedpass",
			Email:       "spaced@example.com",
			Password:    spacedPass,
			DisplayName: "Spaced",
		}); err != nil {
			t.Fatalf("spaced password register failed: %v", err)
		}
		if _, err := svc.Login(ctx, service.LoginInput{Identifier: "spacedpass", Password: "123456"}); !errors.Is(err, domain.ErrInvalidCredentials) {
			t.Errorf("expected trimmed password login to fail, got err=%v", err)
		}
		if _, err := svc.Login(ctx, service.LoginInput{Identifier: "spacedpass", Password: spacedPass}); err != nil {
			t.Errorf("expected exact spaced password login to succeed, got err=%v", err)
		}
	})

	t.Run("validation failures return ErrInvalidInput", func(t *testing.T) {
		cases := []struct {
			name string
			in   service.RegisterInput
		}{
			{"short username", service.RegisterInput{Username: "ab", Email: "a@b.com", Password: "password1", DisplayName: "A"}},
			{"long username", service.RegisterInput{Username: strings.Repeat("u", 33), Email: "a@b.com", Password: "password1", DisplayName: "A"}},
			{"invalid chars in username", service.RegisterInput{Username: "bad user!", Email: "a@b.com", Password: "password1", DisplayName: "A"}},
			{"non-ASCII chars in username", service.RegisterInput{Username: "üsername", Email: "a@b.com", Password: "password1", DisplayName: "A"}},
			{"invalid email", service.RegisterInput{Username: "valid_u", Email: "not-an-email", Password: "password1", DisplayName: "A"}},
			{"overlong email >255", service.RegisterInput{Username: "valid_u", Email: strings.Repeat("a", 246) + "@example.com", Password: "password1", DisplayName: "A"}},
			{"short password", service.RegisterInput{Username: "valid_u", Email: "v@b.com", Password: "1234567", DisplayName: "A"}},
			{"whitespace display name", service.RegisterInput{Username: "valid_u", Email: "v@b.com", Password: "password1", DisplayName: "   "}},
			{"overlong display name", service.RegisterInput{Username: "valid_u", Email: "v@b.com", Password: "password1", DisplayName: strings.Repeat("d", 81)}},
			{"overlong bio", service.RegisterInput{Username: "valid_u", Email: "v@b.com", Password: "password1", DisplayName: "Valid", Bio: strings.Repeat("b", 501)}},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				if _, err := svc.Register(ctx, tc.in); !errors.Is(err, domain.ErrInvalidInput) {
					t.Errorf("Register(%s) err = %v, want ErrInvalidInput", tc.name, err)
				}
			})
		}

		// Allowed username punctuation: ASCII letters, digits, _, ., -
		if _, err := svc.Register(ctx, service.RegisterInput{
			Username:    "a.b-c_1",
			Email:       "punct@example.com",
			Password:    "password1",
			DisplayName: "Punct User",
		}); err != nil {
			t.Errorf("expected username with . - _ to be accepted, got %v", err)
		}
	})

	t.Run("Login by username or email and invalid credential cases", func(t *testing.T) {
		if _, err := svc.Login(ctx, service.LoginInput{Identifier: "  alice_01 ", Password: "strongpass123"}); err != nil {
			t.Errorf("Login by username failed: %v", err)
		}
		if _, err := svc.Login(ctx, service.LoginInput{Identifier: "ALICE@EXAMPLE.COM", Password: "strongpass123"}); err != nil {
			t.Errorf("Login by email failed: %v", err)
		}
		if _, err := svc.Login(ctx, service.LoginInput{Identifier: "alice_01", Password: "wrong"}); !errors.Is(err, domain.ErrInvalidCredentials) {
			t.Errorf("wrong password err = %v, want ErrInvalidCredentials", err)
		}
		if _, err := svc.Login(ctx, service.LoginInput{Identifier: "nonexistent", Password: "strongpass123"}); !errors.Is(err, domain.ErrInvalidCredentials) {
			t.Errorf("missing user err = %v, want ErrInvalidCredentials", err)
		}
		if _, err := svc.Login(ctx, service.LoginInput{Identifier: "   ", Password: "strongpass123"}); !errors.Is(err, domain.ErrInvalidCredentials) {
			t.Errorf("empty identifier err = %v, want ErrInvalidCredentials", err)
		}
		if _, err := svc.Login(ctx, service.LoginInput{Identifier: "alice_01", Password: ""}); !errors.Is(err, domain.ErrInvalidCredentials) {
			t.Errorf("empty password err = %v, want ErrInvalidCredentials", err)
		}
	})
}

func TestAuthService_JWTAlgorithmPinningAndValidation(t *testing.T) {
	const secret = "jwt-pinning-secret"
	svc := service.NewAuthService(newFakeUserRepo(), secret, time.Hour)
	userID := uuid.New()

	token, err := svc.GenerateToken(userID)
	if err != nil {
		t.Fatalf("GenerateToken failed: %v", err)
	}
	parsedTok, _, err := jwt.NewParser().ParseUnverified(token, &jwt.RegisteredClaims{})
	if err != nil {
		t.Fatalf("ParseUnverified failed: %v", err)
	}
	if parsedTok.Method.Alg() != jwt.SigningMethodHS256.Alg() {
		t.Errorf("token alg = %q, want HS256", parsedTok.Method.Alg())
	}
	gotID, err := svc.ParseToken(token)
	if err != nil || gotID != userID {
		t.Fatalf("ParseToken valid token = (%v, %v), want (%v, nil)", gotID, err, userID)
	}

	makeSignedToken := func(method jwt.SigningMethod, key any, sub string, exp time.Time) string {
		t.Helper()
		claims := jwt.RegisteredClaims{
			Subject:   sub,
			IssuedAt:  jwt.NewNumericDate(time.Now().Add(-time.Minute)),
			ExpiresAt: jwt.NewNumericDate(exp),
		}
		tok, err := jwt.NewWithClaims(method, claims).SignedString(key)
		if err != nil {
			t.Fatalf("sign token (%s): %v", method.Alg(), err)
		}
		return tok
	}

	invalidTokens := []struct {
		name  string
		token string
	}{
		{"empty token", ""},
		{"malformed token", "not.a.jwt"},
		{"expired HS256 token", makeSignedToken(jwt.SigningMethodHS256, []byte(secret), userID.String(), time.Now().Add(-time.Minute))},
		{"wrong secret HS256 token", makeSignedToken(jwt.SigningMethodHS256, []byte("wrong-secret"), userID.String(), time.Now().Add(time.Hour))},
		{"HS384 token rejected", makeSignedToken(jwt.SigningMethodHS384, []byte(secret), userID.String(), time.Now().Add(time.Hour))},
		{"HS512 token rejected", makeSignedToken(jwt.SigningMethodHS512, []byte(secret), userID.String(), time.Now().Add(time.Hour))},
		{"none alg token rejected", makeSignedToken(jwt.SigningMethodNone, jwt.UnsafeAllowNoneSignatureType, userID.String(), time.Now().Add(time.Hour))},
		{"non-UUID subject rejected", makeSignedToken(jwt.SigningMethodHS256, []byte(secret), "not-a-uuid", time.Now().Add(time.Hour))},
		{"tampered token rejected", token + "x"},
	}

	for _, tc := range invalidTokens {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := svc.ParseToken(tc.token); !errors.Is(err, domain.ErrUnauthorized) {
				t.Errorf("ParseToken(%s) err = %v, want ErrUnauthorized", tc.name, err)
			}
		})
	}
}
