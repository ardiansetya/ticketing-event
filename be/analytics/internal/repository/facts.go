package repository

import (
	"context"
	"fmt"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"tiketku/analytics/internal/model"
	"tiketku/pkg/db"
)

type FactsRepository struct{ db *gorm.DB }

func NewFactsRepository(db *gorm.DB) *FactsRepository { return &FactsRepository{db: db} }

// ApplyOrder records an order status once per event_id. A terminal status always wins over RESERVED,
// and a terminal status is never overwritten, so delivery order does not matter.
func (r *FactsRepository) ApplyOrder(ctx context.Context, eventID, consumer string, f model.OrderFact) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		fresh, err := db.MarkProcessed(ctx, tx, eventID, consumer)
		if err != nil || !fresh {
			return err
		}
		err = tx.Exec(`
			INSERT INTO order_facts (order_id, event_id, qty, amount, status, updated_at) VALUES (?, ?, ?, ?, ?, now())
			ON CONFLICT (order_id) DO UPDATE SET status = EXCLUDED.status, updated_at = now()
			WHERE order_facts.status = 'RESERVED' AND EXCLUDED.status <> 'RESERVED'`,
			f.OrderID, f.EventID, f.Qty, f.Amount, f.Status).Error
		if err != nil {
			return fmt.Errorf("apply order fact: %w", err)
		}
		return nil
	})
}

func (r *FactsRepository) RecordEmail(ctx context.Context, eventID, consumer string, f model.EmailFact) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		fresh, err := db.MarkProcessed(ctx, tx, eventID, consumer)
		if err != nil || !fresh {
			return err
		}
		f.SentAt = time.Now().UTC()
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&f).Error; err != nil {
			return fmt.Errorf("record email fact: %w", err)
		}
		return nil
	})
}

func (r *FactsRepository) Totals(ctx context.Context, eventID string) ([]model.StatusTotal, int, error) {
	var rows []model.StatusTotal
	err := r.db.WithContext(ctx).Model(&model.OrderFact{}).
		Select("status, count(*) AS orders, coalesce(sum(qty), 0) AS qty, coalesce(sum(amount), 0) AS amount").
		Where("event_id = ?", eventID).Group("status").Scan(&rows).Error
	if err != nil {
		return nil, 0, fmt.Errorf("order totals: %w", err)
	}
	var emails int64
	if err := r.db.WithContext(ctx).Model(&model.EmailFact{}).Where("event_id = ?", eventID).Count(&emails).Error; err != nil {
		return nil, 0, fmt.Errorf("email totals: %w", err)
	}
	return rows, int(emails), nil
}
