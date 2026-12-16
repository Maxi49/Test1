package repository

import (
	"context"

	"airnotes/backend/internal/domain"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// PGFriendshipRepository implements FriendshipRepository backed by PostgreSQL via GORM.
type PGFriendshipRepository struct {
	db *gorm.DB
}

// NewPGFriendshipRepository constructs a PGFriendshipRepository.
func NewPGFriendshipRepository(db *gorm.DB) *PGFriendshipRepository {
	return &PGFriendshipRepository{db: db}
}

// CreateRequest inserts a new pending friendship row from requesterID to addresseeID.
func (r *PGFriendshipRepository) CreateRequest(ctx context.Context, requesterID, addresseeID uuid.UUID) (*domain.Friendship, error) {
	model := FriendshipModel{
		ID:          uuid.New(),
		RequesterID: requesterID,
		AddresseeID: addresseeID,
		Status:      string(domain.FriendshipStatusPending),
	}
	if err := r.db.WithContext(ctx).Omit("Requester", "Addressee").Create(&model).Error; err != nil {
		return nil, translateGormErr(err)
	}
	f := toDomainFriendship(model)
	return &f, nil
}

// GetByID loads a friendship row by primary key or returns domain.ErrNotFound.
func (r *PGFriendshipRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.Friendship, error) {
	var model FriendshipModel
	if err := r.db.WithContext(ctx).Where("id = ?", id).First(&model).Error; err != nil {
		return nil, translateGormErr(err)
	}
	f := toDomainFriendship(model)
	return &f, nil
}

// whereFriendshipPair filters friendships matching an unordered pair of users in either direction.
func whereFriendshipPair(q *gorm.DB, userA, userB uuid.UUID) *gorm.DB {
	return q.Where(
		"((requester_id = ? AND addressee_id = ?) OR (requester_id = ? AND addressee_id = ?))",
		userA, userB, userB, userA,
	)
}

// GetBetween loads the friendship row between userA and userB in either direction, or returns domain.ErrNotFound.
func (r *PGFriendshipRepository) GetBetween(ctx context.Context, userA, userB uuid.UUID) (*domain.Friendship, error) {
	var model FriendshipModel
	err := whereFriendshipPair(r.db.WithContext(ctx), userA, userB).
		First(&model).Error
	if err != nil {
		return nil, translateGormErr(err)
	}
	f := toDomainFriendship(model)
	return &f, nil
}

// Accept transitions a friendship row to accepted status and returns the updated row.
func (r *PGFriendshipRepository) Accept(ctx context.Context, id uuid.UUID) (*domain.Friendship, error) {
	res := r.db.WithContext(ctx).
		Model(&FriendshipModel{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"status":     string(domain.FriendshipStatusAccepted),
			"updated_at": gorm.Expr("NOW()"),
		})
	if res.Error != nil {
		return nil, translateGormErr(res.Error)
	}
	if res.RowsAffected == 0 {
		return nil, domain.ErrNotFound
	}
	return r.GetByID(ctx, id)
}

// DeleteByID removes a friendship row by primary key or returns domain.ErrNotFound if absent.
func (r *PGFriendshipRepository) DeleteByID(ctx context.Context, id uuid.UUID) error {
	res := r.db.WithContext(ctx).Where("id = ?", id).Delete(&FriendshipModel{})
	if res.Error != nil {
		return translateGormErr(res.Error)
	}
	if res.RowsAffected == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// DeleteBetween removes the friendship row between userA and userB in either direction.
func (r *PGFriendshipRepository) DeleteBetween(ctx context.Context, userA, userB uuid.UUID) error {
	res := whereFriendshipPair(r.db.WithContext(ctx), userA, userB).
		Delete(&FriendshipModel{})
	if res.Error != nil {
		return translateGormErr(res.Error)
	}
	if res.RowsAffected == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// AreFriends reports whether an accepted friendship exists between userA and userB.
func (r *PGFriendshipRepository) AreFriends(ctx context.Context, userA, userB uuid.UUID) (bool, error) {
	var count int64
	err := whereFriendshipPair(
		r.db.WithContext(ctx).Model(&FriendshipModel{}).Where("status = ?", string(domain.FriendshipStatusAccepted)),
		userA, userB,
	).Count(&count).Error
	if err != nil {
		return false, translateGormErr(err)
	}
	return count > 0, nil
}

// CountAccepted returns the number of accepted friendships involving userID.
func (r *PGFriendshipRepository) CountAccepted(ctx context.Context, userID uuid.UUID) (int, error) {
	var count int64
	err := r.db.WithContext(ctx).
		Model(&FriendshipModel{}).
		Where("status = ? AND (requester_id = ? OR addressee_id = ?)", string(domain.FriendshipStatusAccepted), userID, userID).
		Count(&count).Error
	if err != nil {
		return 0, translateGormErr(err)
	}
	return int(count), nil
}

// ListAcceptedFriends returns all accepted friends of userID ordered alphabetically by username.
func (r *PGFriendshipRepository) ListAcceptedFriends(ctx context.Context, userID uuid.UUID) ([]domain.User, error) {
	var models []UserModel
	err := r.db.WithContext(ctx).
		Table("users").
		Select("users.*").
		Joins(
			`INNER JOIN friendships f
				ON f.status = ?
				AND ((f.requester_id = ? AND f.addressee_id = users.id)
				  OR (f.addressee_id = ? AND f.requester_id = users.id))`,
			string(domain.FriendshipStatusAccepted), userID, userID,
		).
		Order("users.username ASC").
		Find(&models).Error
	if err != nil {
		return nil, translateGormErr(err)
	}

	return toDomainUsers(models), nil
}

// ListPendingRequests returns all pending friend requests involving userID paired with the other user, newest first.
func (r *PGFriendshipRepository) ListPendingRequests(ctx context.Context, userID uuid.UUID) ([]PendingFriendshipRecord, error) {
	var models []FriendshipModel
	err := r.db.WithContext(ctx).
		Preload("Requester").
		Preload("Addressee").
		Where("status = ? AND (requester_id = ? OR addressee_id = ?)", string(domain.FriendshipStatusPending), userID, userID).
		Order("created_at DESC").
		Find(&models).Error
	if err != nil {
		return nil, translateGormErr(err)
	}

	records := make([]PendingFriendshipRecord, 0, len(models))
	for _, m := range models {
		other := m.Requester
		if m.RequesterID == userID {
			other = m.Addressee
		}
		records = append(records, PendingFriendshipRecord{
			Friendship: toDomainFriendship(m),
			OtherUser:  toDomainUser(other),
		})
	}
	return records, nil
}

// GetStatusesWithUsers batch-loads viewerID's friendship status relative to each user in targetIDs.
func (r *PGFriendshipRepository) GetStatusesWithUsers(ctx context.Context, viewerID uuid.UUID, targetIDs []uuid.UUID) (map[uuid.UUID]domain.ProfileFriendshipStatus, error) {
	statuses := make(map[uuid.UUID]domain.ProfileFriendshipStatus, len(targetIDs))
	if len(targetIDs) == 0 {
		return statuses, nil
	}

	var models []FriendshipModel
	err := whereFriendshipsWithUsers(r.db.WithContext(ctx), viewerID, targetIDs).
		Find(&models).Error
	if err != nil {
		return nil, translateGormErr(err)
	}

	for _, m := range models {
		otherID := m.counterpartID(viewerID)
		if status := toDomainFriendship(m).ProfileStatusFor(viewerID); status != domain.ProfileFriendshipNone {
			statuses[otherID] = status
		}
	}
	return statuses, nil
}
