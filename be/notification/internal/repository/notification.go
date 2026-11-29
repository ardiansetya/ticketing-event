package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"tiketku/notification/internal/model"
	"tiketku/pkg/db"
)

type NotificationRepository struct{ db *gorm.DB }

func NewNotificationRepository(db *gorm.DB) *NotificationRepository {
	return &NotificationRepository{db: db}
}

// AlreadyHandled is true when this event was processed, or this order's e-ticket already went out.
func (r *NotificationRepository) AlreadyHandled(ctx context.Context, eventID, consumer, orderID string) (bool, error) {
	var n int64
	err := r.db.WithContext(ctx).Raw(`
		SELECT (SELECT count(*) FROM processed_events WHERE event_id = ? AND consumer = ?)
		     + (SELECT count(*) FROM notifications WHERE order_id = ? AND status = ?)`,
		eventID, consumer, orderID, model.StatusSent).Scan(&n).Error
	if err != nil {
		return false, fmt.Errorf("check processed: %w", err)
	}
	return n > 0, nil
}

// RecordSent stores the SENT row and the processed event in one transaction.
func (r *NotificationRepository) RecordSent(ctx context.Context, eventID, consumer, orderID string) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if _, err := db.MarkProcessed(ctx, tx, eventID, consumer); err != nil {
			return err
		}
		return r.upsert(ctx, tx, orderID, model.StatusSent, nil)
	})
}

func (r *NotificationRepository) RecordFailure(ctx context.Context, orderID string, cause error) error {
	msg := cause.Error()
	return r.upsert(ctx, r.db, orderID, model.StatusFailed, &msg)
}

func (r *NotificationRepository) upsert(ctx context.Context, tx *gorm.DB, orderID, status string, lastErr *string) error {
	n := model.Notification{ID: uuid.Must(uuid.NewV7()).String(), OrderID: orderID, Channel: "email",
		Status: status, Attempts: 1, LastError: lastErr, CreatedAt: time.Now().UTC()}
	err := tx.WithContext(ctx).Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "order_id"}},
		DoUpdates: clause.Assignments(map[string]any{
			"status": status, "last_error": lastErr, "attempts": gorm.Expr("notifications.attempts + 1"),
		}),
	}).Create(&n).Error
	if err != nil {
		return fmt.Errorf("upsert notification: %w", err)
	}
	return nil
}
