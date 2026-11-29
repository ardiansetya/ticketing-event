package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
	"tiketku/payment/internal/model"
)

var (
	ErrNotFound  = errors.New("payment not found")
	ErrDuplicate = errors.New("order already has a payment")
)

type PaymentRepository struct{ db *gorm.DB }

func NewPaymentRepository(db *gorm.DB) *PaymentRepository { return &PaymentRepository{db: db} }

func (r *PaymentRepository) Create(ctx context.Context, p *model.Payment) error {
	if err := r.db.WithContext(ctx).Create(p).Error; err != nil {
		var pg *pgconn.PgError
		if errors.As(err, &pg) && pg.Code == "23505" {
			return ErrDuplicate
		}
		return fmt.Errorf("create payment: %w", err)
	}
	return nil
}

func (r *PaymentRepository) FindByOrderID(ctx context.Context, orderID string) (*model.Payment, error) {
	var p model.Payment
	err := r.db.WithContext(ctx).First(&p, "order_id = ?", orderID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("find payment: %w", err)
	}
	return &p, nil
}

func (r *PaymentRepository) ListProcessing(ctx context.Context) ([]model.Payment, error) {
	var out []model.Payment
	if err := r.db.WithContext(ctx).Where("status = ?", model.StatusProcessing).Find(&out).Error; err != nil {
		return nil, fmt.Errorf("list processing payments: %w", err)
	}
	return out, nil
}

func (r *PaymentRepository) SetStatus(ctx context.Context, id, status string) error {
	if err := r.db.WithContext(ctx).Model(&model.Payment{}).Where("id = ?", id).Update("status", status).Error; err != nil {
		return fmt.Errorf("update payment: %w", err)
	}
	return nil
}
