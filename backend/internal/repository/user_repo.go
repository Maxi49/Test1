package repository

import (
	"context"
	"strings"

	"airnotes/backend/internal/domain"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// PGUserRepository implements UserRepository backed by PostgreSQL via GORM.
type PGUserRepository struct {
	db *gorm.DB
}

// NewPGUserRepository constructs a PGUserRepository.
func NewPGUserRepository(db *gorm.DB) *PGUserRepository {
	return &PGUserRepository{db: db}
}

// Create inserts a new user row, populating ID, CreatedAt, and UpdatedAt on user.
func (r *PGUserRepository) Create(ctx context.Context, user *domain.User) error {
	if user.ID == uuid.Nil {
		user.ID = uuid.New()
	}

	model := UserModel{
		ID:           user.ID,
		Username:     user.Username,
		Email:        user.Email,
		PasswordHash: user.PasswordHash,
		DisplayName:  user.DisplayName,
		Bio:          user.Bio,
		CreatedAt:    user.CreatedAt,
		UpdatedAt:    user.UpdatedAt,
	}

	if err := r.db.WithContext(ctx).Create(&model).Error; err != nil {
		return translateGormErr(err)
	}

	user.ID = model.ID
	user.CreatedAt = model.CreatedAt
	user.UpdatedAt = model.UpdatedAt
	return nil
}

// GetByID loads a user by primary key or returns domain.ErrNotFound.
func (r *PGUserRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.User, error) {
	var model UserModel
	if err := r.db.WithContext(ctx).Where("id = ?", id).First(&model).Error; err != nil {
		return nil, translateGormErr(err)
	}
	u := toDomainUser(model)
	return &u, nil
}

// GetByUsernameOrEmail looks up a user case-insensitively by username or email.
func (r *PGUserRepository) GetByUsernameOrEmail(ctx context.Context, identifier string) (*domain.User, error) {
	var model UserModel
	err := r.db.WithContext(ctx).
		Where("LOWER(username) = LOWER(?) OR LOWER(email) = LOWER(?)", identifier, identifier).
		First(&model).Error
	if err != nil {
		return nil, translateGormErr(err)
	}
	u := toDomainUser(model)
	return &u, nil
}

// UpdateProfile updates a user's display name and bio and returns the refreshed user.
func (r *PGUserRepository) UpdateProfile(ctx context.Context, id uuid.UUID, displayName, bio string) (*domain.User, error) {
	// Use explicit map updates so clearing bio to "" is persisted rather than skipped as a zero value.
	res := r.db.WithContext(ctx).
		Model(&UserModel{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"display_name": displayName,
			"bio":          bio,
			"updated_at":   gorm.Expr("NOW()"),
		})
	if res.Error != nil {
		return nil, translateGormErr(res.Error)
	}
	if res.RowsAffected == 0 {
		return nil, domain.ErrNotFound
	}
	return r.GetByID(ctx, id)
}

// Escape SQL LIKE metacharacters so user search terms are matched literally rather than as wildcards.
var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// Search performs a case-insensitive substring search on username and display_name excluding excludeUserID.
func (r *PGUserRepository) Search(ctx context.Context, query string, excludeUserID uuid.UUID, limit int) ([]domain.User, error) {
	if limit <= 0 {
		limit = 20
	}

	pattern := "%" + likeEscaper.Replace(query) + "%"
	var models []UserModel
	err := r.db.WithContext(ctx).
		Where("id <> ? AND (username ILIKE ? ESCAPE '\\' OR display_name ILIKE ? ESCAPE '\\')", excludeUserID, pattern, pattern).
		Order("username ASC").
		Limit(limit).
		Find(&models).Error
	if err != nil {
		return nil, translateGormErr(err)
	}

	return toDomainUsers(models), nil
}
