package service

import (
	"context"
	"errors"
	"net/mail"
	"strings"
	"time"

	"airnotes/backend/internal/domain"
	"airnotes/backend/internal/repository"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

// AuthService handles user registration, login, password hashing, and JWT issuance/parsing.
type AuthService struct {
	users     repository.UserRepository
	jwtSecret string
	jwtExpiry time.Duration
}

// NewAuthService constructs an AuthService.
func NewAuthService(users repository.UserRepository, jwtSecret string, jwtExpiry time.Duration) *AuthService {
	return &AuthService{
		users:     users,
		jwtSecret: jwtSecret,
		jwtExpiry: jwtExpiry,
	}
}

func isValidUsername(username string) bool {
	if len(username) < 3 || len(username) > 32 {
		return false
	}
	for i := 0; i < len(username); i++ {
		ch := username[i]
		isLetter := (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z')
		isDigit := ch >= '0' && ch <= '9'
		isAllowedPunct := ch == '_' || ch == '.' || ch == '-'
		if !isLetter && !isDigit && !isAllowedPunct {
			return false
		}
	}
	return true
}

func isValidEmail(email string) bool {
	if email == "" || len(email) > 255 || strings.ContainsAny(email, " \t\r\n") {
		return false
	}
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email {
		return false
	}
	parts := strings.Split(email, "@")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return false
	}
	domainPart := parts[1]
	if !strings.Contains(domainPart, ".") ||
		strings.HasPrefix(domainPart, ".") ||
		strings.HasSuffix(domainPart, ".") ||
		strings.Contains(domainPart, "..") {
		return false
	}
	return true
}

func toAuthUserDTO(u domain.User) AuthUserDTO {
	return AuthUserDTO{
		ID:          u.ID,
		Username:    u.Username,
		Email:       u.Email,
		DisplayName: u.DisplayName,
		Bio:         u.Bio,
		CreatedAt:   u.CreatedAt,
	}
}

// Register validates account fields, hashes the password with bcrypt, persists the user, and returns a signed JWT.
func (s *AuthService) Register(ctx context.Context, in RegisterInput) (*AuthResponse, error) {
	username := strings.TrimSpace(in.Username)
	email := strings.TrimSpace(in.Email)

	if !isValidUsername(username) || !isValidEmail(email) {
		return nil, domain.ErrInvalidInput
	}
	// Enforce bcrypt's 72-byte password limit without trimming password whitespace.
	if len(in.Password) < 8 || len(in.Password) > 72 {
		return nil, domain.ErrInvalidInput
	}
	displayName, bio, err := normalizeAndValidateProfileFields(in.DisplayName, in.Bio)
	if err != nil {
		return nil, err
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}

	user := domain.User{
		ID:           uuid.New(),
		Username:     username,
		Email:        strings.ToLower(email),
		PasswordHash: string(hash),
		DisplayName:  displayName,
		Bio:          bio,
	}

	if err := s.users.Create(ctx, &user); err != nil {
		return nil, err
	}

	token, err := s.GenerateToken(user.ID)
	if err != nil {
		return nil, err
	}

	return &AuthResponse{
		Token: token,
		User:  toAuthUserDTO(user),
	}, nil
}

// Login authenticates a user by username or email plus password and returns a signed JWT.
func (s *AuthService) Login(ctx context.Context, in LoginInput) (*AuthResponse, error) {
	identifier := strings.TrimSpace(in.Identifier)
	if identifier == "" || in.Password == "" {
		return nil, domain.ErrInvalidCredentials
	}

	user, err := s.users.GetByUsernameOrEmail(ctx, identifier)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.ErrInvalidCredentials
		}
		return nil, err
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(in.Password)); err != nil {
		return nil, domain.ErrInvalidCredentials
	}

	token, err := s.GenerateToken(user.ID)
	if err != nil {
		return nil, err
	}

	return &AuthResponse{
		Token: token,
		User:  toAuthUserDTO(*user),
	}, nil
}

// GenerateToken signs an HS256 JWT whose subject is userID.
func (s *AuthService) GenerateToken(userID uuid.UUID) (string, error) {
	now := time.Now().UTC()
	claims := jwt.RegisteredClaims{
		Subject:   userID.String(),
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(s.jwtExpiry)),
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(s.jwtSecret))
}

// ParseToken verifies an HS256 JWT signature and expiration and returns the subject user UUID.
func (s *AuthService) ParseToken(tokenString string) (uuid.UUID, error) {
	if strings.TrimSpace(tokenString) == "" {
		return uuid.Nil, domain.ErrUnauthorized
	}

	// Pin HS256 explicitly to prevent JWT algorithm-confusion attacks (e.g., alg=none or asymmetric key confusion).
	var claims jwt.RegisteredClaims
	token, err := jwt.ParseWithClaims(
		tokenString,
		&claims,
		func(t *jwt.Token) (any, error) {
			return []byte(s.jwtSecret), nil
		},
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
	)
	if err != nil || token == nil || !token.Valid {
		return uuid.Nil, domain.ErrUnauthorized
	}

	userID, err := uuid.Parse(claims.Subject)
	if err != nil {
		return uuid.Nil, domain.ErrUnauthorized
	}
	return userID, nil
}
