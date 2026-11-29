package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"tiketku/order/internal/client"
	"tiketku/order/internal/dto"
	"tiketku/order/internal/model"
	"tiketku/order/internal/repository"
	"tiketku/pkg/db"
	"tiketku/pkg/events"
)

var (
	ErrNotFound            = errors.New("order not found")
	ErrEventNotFound       = errors.New("event not found")
	ErrStockNotEnough      = errors.New("stock not enough")
	ErrIdempotencyConflict = errors.New("idempotency key belongs to another user")
)

// Consumer names recorded in processed_events.
const (
	ConsumerPaymentResult = "order.payment_result"
	ConsumerExpire        = "order.expire"
)

type OrderService struct {
	repo   *repository.OrderRepository
	stock  *repository.StockStore
	events *client.EventClient
	ttl    time.Duration
	log    *slog.Logger
}

func NewOrderService(repo *repository.OrderRepository, stock *repository.StockStore, ev *client.EventClient, ttl time.Duration, log *slog.Logger) *OrderService {
	return &OrderService{repo: repo, stock: stock, events: ev, ttl: ttl, log: log}
}

// Create locks stock in Redis, then writes the order and its outbox events in one transaction.
// The same Idempotency-Key always resolves to the same order.
func (s *OrderService) Create(ctx context.Context, userID, key string, req dto.CreateOrderRequest) (string, error) {
	if id, err := s.existing(ctx, userID, key); err != nil || id != "" {
		return id, err
	}
	ev, err := s.events.Get(ctx, req.EventID)
	if errors.Is(err, client.ErrEventNotFound) {
		return "", ErrEventNotFound
	}
	if err != nil {
		return "", err
	}
	seed := func(ctx context.Context) (int, error) {
		fresh, err := s.events.Fetch(ctx, ev.ID)
		return fresh.Quota - fresh.Remaining, err // seats already sold
	}
	if err := s.stock.Reserve(ctx, ev.ID, req.Qty, ev.Quota, seed); err != nil {
		if errors.Is(err, repository.ErrStockNotEnough) {
			return "", ErrStockNotEnough
		}
		return "", err
	}

	now := time.Now().UTC()
	o := model.Order{
		ID: uuid.Must(uuid.NewV7()).String(), UserID: userID, EventID: ev.ID, Qty: req.Qty,
		Amount: int64(req.Qty) * ev.Price, Status: model.StatusReserved, IdempotencyKey: key,
		ExpiresAt: now.Add(s.ttl), CreatedAt: now, UpdatedAt: now,
	}
	created, err := outboxRow(events.OrderCreated, &o)
	if err != nil {
		return "", err
	}
	expireCheck, err := outboxRow(events.OrderExpireCheck, &o)
	if err != nil {
		return "", err
	}
	err = s.repo.Transaction(ctx, func(_ *gorm.DB, repo *repository.OrderRepository) error {
		if err := repo.Create(ctx, &o); err != nil {
			return err
		}
		return repo.AddOutbox(ctx, created, expireCheck)
	})
	if err != nil {
		s.release(ctx, ev.ID, req.Qty)
		if errors.Is(err, repository.ErrDuplicateKey) { // a concurrent request with the same key won
			return s.existing(ctx, userID, key)
		}
		return "", err
	}
	return o.ID, nil
}

func (s *OrderService) existing(ctx context.Context, userID, key string) (string, error) {
	o, err := s.repo.FindByIdempotencyKey(ctx, key)
	if errors.Is(err, repository.ErrNotFound) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if o.UserID != userID {
		return "", ErrIdempotencyConflict
	}
	return o.ID, nil
}

func (s *OrderService) Get(ctx context.Context, userID, id string) (dto.Order, error) {
	if uuid.Validate(id) != nil {
		return dto.Order{}, ErrNotFound
	}
	o, err := s.repo.FindByID(ctx, id)
	if errors.Is(err, repository.ErrNotFound) || (err == nil && o.UserID != userID) {
		return dto.Order{}, ErrNotFound
	}
	if err != nil {
		return dto.Order{}, err
	}
	return toDTO(o), nil
}

func (s *OrderService) List(ctx context.Context, userID string) ([]dto.Order, error) {
	rows, err := s.repo.ListByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make([]dto.Order, 0, len(rows))
	for i := range rows {
		out = append(out, toDTO(&rows[i]))
	}
	return out, nil
}

// HandlePaymentResult applies payment.succeeded (-> PAID, publish order.paid) or
// payment.failed (-> FAILED, publish order.cancelled, release stock). Saga compensation lives here.
func (s *OrderService) HandlePaymentResult(ctx context.Context, env events.Envelope) error {
	p, err := events.Decode[events.PaymentData](env)
	if err != nil {
		return err
	}
	to, publish := model.StatusPaid, events.OrderPaid
	if env.EventType == events.PaymentFailed {
		to, publish = model.StatusFailed, events.OrderCancelled
	}
	o, changed, err := s.transition(ctx, env.EventID, ConsumerPaymentResult, p.OrderID, to, publish)
	if err != nil {
		return err
	}
	if !changed && o != nil {
		s.log.WarnContext(ctx, "payment result for order not awaiting payment", "order_id", o.ID, "status", o.Status, "event", env.EventType)
	}
	if changed && to == model.StatusFailed {
		s.release(ctx, o.EventID, o.Qty)
	}
	return nil
}

// HandleExpire runs when order.expire_check comes back from the delay queue: still unpaid -> EXPIRED.
func (s *OrderService) HandleExpire(ctx context.Context, env events.Envelope) error {
	data, err := events.Decode[events.OrderData](env)
	if err != nil {
		return err
	}
	o, changed, err := s.transition(ctx, env.EventID, ConsumerExpire, data.OrderID, model.StatusExpired, events.OrderExpired)
	if err != nil {
		return err
	}
	if changed {
		s.release(ctx, o.EventID, o.Qty)
	}
	return nil
}

// transition moves a RESERVED order to `to` and queues `publish` in the outbox, all in one transaction
// guarded by processed_events. changed is false for duplicates and for orders no longer RESERVED.
func (s *OrderService) transition(ctx context.Context, eventID, consumer, orderID string, to model.Status, publish string) (*model.Order, bool, error) {
	var order *model.Order
	changed := false
	err := s.repo.Transaction(ctx, func(tx *gorm.DB, repo *repository.OrderRepository) error {
		fresh, err := db.MarkProcessed(ctx, tx, eventID, consumer)
		if err != nil || !fresh {
			return err
		}
		o, err := repo.FindByID(ctx, orderID)
		if errors.Is(err, repository.ErrNotFound) {
			s.log.WarnContext(ctx, "event for unknown order", "order_id", orderID)
			return nil
		}
		if err != nil {
			return err
		}
		order = o
		ok, err := repo.UpdateStatus(ctx, o.ID, model.StatusReserved, to)
		if err != nil || !ok {
			return err
		}
		o.Status = to
		row, err := outboxRow(publish, o)
		if err != nil {
			return err
		}
		changed = true
		return repo.AddOutbox(ctx, row)
	})
	if err != nil {
		return nil, false, err
	}
	return order, changed, nil
}

// release returns seats to Redis after the DB change committed. A failure here leaks seats
// (undersell) rather than risking a double release (oversell), so it is logged, not retried.
func (s *OrderService) release(ctx context.Context, eventID string, qty int) {
	if err := s.stock.Release(ctx, eventID, qty); err != nil {
		s.log.ErrorContext(ctx, "stock release failed", "event_id", eventID, "qty", qty, "err", err)
	}
}

func outboxRow(eventType string, o *model.Order) (model.Outbox, error) {
	env, err := events.New(eventType, o.ID, events.OrderData{
		OrderID: o.ID, UserID: o.UserID, EventID: o.EventID, Qty: o.Qty, Amount: o.Amount,
	})
	if err != nil {
		return model.Outbox{}, err
	}
	payload, err := json.Marshal(env)
	if err != nil {
		return model.Outbox{}, fmt.Errorf("marshal outbox: %w", err)
	}
	return model.Outbox{ID: env.EventID, AggregateID: o.ID, EventType: eventType, Payload: string(payload), CreatedAt: env.OccurredAt}, nil
}

func toDTO(o *model.Order) dto.Order {
	return dto.Order{ID: o.ID, UserID: o.UserID, EventID: o.EventID, Qty: o.Qty, Amount: o.Amount,
		Status: string(o.Status), ExpiresAt: o.ExpiresAt, CreatedAt: o.CreatedAt, UpdatedAt: o.UpdatedAt}
}
