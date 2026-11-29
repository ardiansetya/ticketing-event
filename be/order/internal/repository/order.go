package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"tiketku/order/internal/model"
)

var (
	ErrNotFound     = errors.New("order not found")
	ErrDuplicateKey = errors.New("idempotency key already used")
)

type OrderRepository struct{ db *gorm.DB }

func NewOrderRepository(db *gorm.DB) *OrderRepository { return &OrderRepository{db: db} }

// Transaction runs fn with a repository bound to one DB transaction.
func (r *OrderRepository) Transaction(ctx context.Context, fn func(tx *gorm.DB, repo *OrderRepository) error) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error { return fn(tx, &OrderRepository{db: tx}) })
}

func (r *OrderRepository) Create(ctx context.Context, o *model.Order) error {
	if err := r.db.WithContext(ctx).Create(o).Error; err != nil {
		var pg *pgconn.PgError
		if errors.As(err, &pg) && pg.Code == "23505" {
			return ErrDuplicateKey
		}
		return fmt.Errorf("create order: %w", err)
	}
	return nil
}

func (r *OrderRepository) AddOutbox(ctx context.Context, rows ...model.Outbox) error {
	if err := r.db.WithContext(ctx).Create(&rows).Error; err != nil {
		return fmt.Errorf("insert outbox: %w", err)
	}
	return nil
}

func (r *OrderRepository) FindByID(ctx context.Context, id string) (*model.Order, error) {
	return r.first(ctx, "id = ?", id)
}

func (r *OrderRepository) FindByIdempotencyKey(ctx context.Context, key string) (*model.Order, error) {
	return r.first(ctx, "idempotency_key = ?", key)
}

func (r *OrderRepository) ListByUser(ctx context.Context, userID string) ([]model.Order, error) {
	var out []model.Order
	if err := r.db.WithContext(ctx).Where("user_id = ?", userID).Order("created_at DESC").Limit(100).Find(&out).Error; err != nil {
		return nil, fmt.Errorf("list orders: %w", err)
	}
	return out, nil
}

// UpdateStatus moves the order from -> to only if it is still in `from`. Returns false when another
// transition won the race (e.g. expiry vs. payment), which callers treat as "nothing to do".
func (r *OrderRepository) UpdateStatus(ctx context.Context, id string, from, to model.Status) (bool, error) {
	if !model.CanTransition(from, to) {
		return false, fmt.Errorf("illegal transition %s -> %s", from, to)
	}
	res := r.db.WithContext(ctx).Model(&model.Order{}).Where("id = ? AND status = ?", id, from).
		Updates(map[string]any{"status": to, "updated_at": time.Now().UTC()})
	if res.Error != nil {
		return false, fmt.Errorf("update order status: %w", res.Error)
	}
	return res.RowsAffected == 1, nil
}

// LockUnpublished claims a batch of outbox rows; SKIP LOCKED lets several relays run side by side.
func (r *OrderRepository) LockUnpublished(ctx context.Context, limit int) ([]model.Outbox, error) {
	var rows []model.Outbox
	err := r.db.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).
		Where("published_at IS NULL").Order("created_at").Limit(limit).Find(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("lock outbox: %w", err)
	}
	return rows, nil
}

func (r *OrderRepository) MarkPublished(ctx context.Context, ids []string) error {
	if err := r.db.WithContext(ctx).Model(&model.Outbox{}).Where("id IN ?", ids).
		Update("published_at", time.Now().UTC()).Error; err != nil {
		return fmt.Errorf("mark outbox published: %w", err)
	}
	return nil
}

func (r *OrderRepository) first(ctx context.Context, query string, arg any) (*model.Order, error) {
	var o model.Order
	err := r.db.WithContext(ctx).Where(query, arg).First(&o).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("find order: %w", err)
	}
	return &o, nil
}
