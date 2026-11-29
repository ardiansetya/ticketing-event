package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
	"tiketku/event/internal/model"
)

var (
	ErrNotFound       = errors.New("event not found")
	ErrQuotaBelowSold = errors.New("quota below seats already taken")
	ErrHasSales       = errors.New("event has sales")
)

// Update rewrites the editable fields. remaining moves by the quota change (the SQL right-hand side
// sees the old quota); the remaining_in_range CHECK rejects a quota below the seats already taken.
func (r *EventRepository) Update(ctx context.Context, e *model.Event) error {
	res := r.db.WithContext(ctx).Model(&model.Event{}).Where("id = ?", e.ID).Updates(map[string]any{
		"name": e.Name, "venue": e.Venue, "starts_at": e.StartsAt, "price": e.Price, "quota": e.Quota,
		"remaining": gorm.Expr("remaining + (? - quota)", e.Quota),
	})
	var pg *pgconn.PgError
	if errors.As(res.Error, &pg) && pg.Code == "23514" { // check_violation
		return ErrQuotaBelowSold
	}
	if res.Error != nil {
		return fmt.Errorf("update event: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteUnsold deletes the event only while no seat has been taken.
// shortcut: "taken" is the async mirror of the order service's Redis stock, so an order reserved
// in the last few milliseconds can slip through; soft-delete (hide + block new orders) if that matters.
func (r *EventRepository) DeleteUnsold(ctx context.Context, id string) error {
	res := r.db.WithContext(ctx).Where("id = ? AND remaining = quota", id).Delete(&model.Event{})
	if res.Error != nil {
		return fmt.Errorf("delete event: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return ErrHasSales
	}
	return nil
}

type EventRepository struct{ db *gorm.DB }

func NewEventRepository(db *gorm.DB) *EventRepository { return &EventRepository{db: db} }

func (r *EventRepository) List(ctx context.Context, offset, limit int) ([]model.Event, int64, error) {
	var items []model.Event
	var total int64
	q := r.db.WithContext(ctx).Model(&model.Event{})
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("count events: %w", err)
	}
	if err := q.Order("starts_at").Offset(offset).Limit(limit).Find(&items).Error; err != nil {
		return nil, 0, fmt.Errorf("list events: %w", err)
	}
	return items, total, nil
}

func (r *EventRepository) Get(ctx context.Context, id string) (*model.Event, error) {
	var e model.Event
	err := r.db.WithContext(ctx).First(&e, "id = ?", id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get event: %w", err)
	}
	return &e, nil
}

func (r *EventRepository) Create(ctx context.Context, e *model.Event) error {
	if err := r.db.WithContext(ctx).Create(e).Error; err != nil {
		return fmt.Errorf("create event: %w", err)
	}
	return nil
}

// Transaction runs fn with a repository bound to one DB transaction.
func (r *EventRepository) Transaction(ctx context.Context, fn func(tx *gorm.DB, repo *EventRepository) error) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error { return fn(tx, &EventRepository{db: tx}) })
}

// AdjustRemaining adds delta to remaining; the table's CHECK keeps it within [0, quota].
func (r *EventRepository) AdjustRemaining(ctx context.Context, id string, delta int) error {
	res := r.db.WithContext(ctx).Model(&model.Event{}).Where("id = ?", id).
		Update("remaining", gorm.Expr("remaining + ?", delta))
	if res.Error != nil {
		return fmt.Errorf("adjust remaining: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}
