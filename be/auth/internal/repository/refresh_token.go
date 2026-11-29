package repository

import (
	"context"
	"fmt"
	"time"

	"gorm.io/gorm"
	"tiketku/auth/internal/model"
)

type RefreshTokenRepository struct{ db *gorm.DB }

func NewRefreshTokenRepository(db *gorm.DB) *RefreshTokenRepository {
	return &RefreshTokenRepository{db: db}
}

func (r *RefreshTokenRepository) Create(ctx context.Context, t *model.RefreshToken) error {
	if err := r.db.WithContext(ctx).Create(t).Error; err != nil {
		return fmt.Errorf("create refresh token: %w", err)
	}
	return nil
}

// Revoke marks an active token revoked (logout). It returns false when the token was unknown,
// expired, or already revoked.
func (r *RefreshTokenRepository) Revoke(ctx context.Context, id string) (bool, error) {
	return r.revoke(ctx, id, map[string]any{"revoked_at": time.Now().UTC()})
}

// Rotate revokes an active token because it is being exchanged for a new one. False means the token
// was not active, which is how a replayed token is detected.
func (r *RefreshTokenRepository) Rotate(ctx context.Context, id string) (bool, error) {
	now := time.Now().UTC()
	return r.revoke(ctx, id, map[string]any{"revoked_at": now, "rotated_at": now})
}

// RotatedWithin reports whether the token was rotated (not logged out) less than `window` ago.
func (r *RefreshTokenRepository) RotatedWithin(ctx context.Context, id string, window time.Duration) (bool, error) {
	var n int64
	now := time.Now().UTC()
	err := r.db.WithContext(ctx).Model(&model.RefreshToken{}).
		Where("id = ? AND rotated_at > ? AND expires_at > ?", id, now.Add(-window), now).Count(&n).Error
	if err != nil {
		return false, fmt.Errorf("check rotated refresh token: %w", err)
	}
	return n == 1, nil
}

func (r *RefreshTokenRepository) revoke(ctx context.Context, id string, set map[string]any) (bool, error) {
	res := r.db.WithContext(ctx).Model(&model.RefreshToken{}).
		Where("id = ? AND revoked_at IS NULL AND expires_at > ?", id, time.Now().UTC()).Updates(set)
	if res.Error != nil {
		return false, fmt.Errorf("revoke refresh token: %w", res.Error)
	}
	return res.RowsAffected == 1, nil
}

func (r *RefreshTokenRepository) RevokeAllForUser(ctx context.Context, userID string) error {
	err := r.db.WithContext(ctx).Model(&model.RefreshToken{}).
		Where("user_id = ? AND revoked_at IS NULL", userID).
		Update("revoked_at", time.Now().UTC()).Error
	if err != nil {
		return fmt.Errorf("revoke user refresh tokens: %w", err)
	}
	return nil
}
