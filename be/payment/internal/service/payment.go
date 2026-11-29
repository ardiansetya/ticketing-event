package service

import (
	"context"
	"errors"
	"log/slog"
	"math/rand/v2"
	"time"

	"github.com/google/uuid"
	"tiketku/payment/internal/client"
	"tiketku/payment/internal/dto"
	"tiketku/payment/internal/model"
	"tiketku/payment/internal/repository"
	"tiketku/pkg/broker"
	"tiketku/pkg/events"
)

var (
	ErrOrderNotFound   = errors.New("order not found")
	ErrOrderNotPayable = errors.New("order not payable")
)

type PaymentService struct {
	repo   *repository.PaymentRepository
	orders *client.OrderClient
	pub    *broker.Publisher
	log    *slog.Logger
	// appCtx bounds the background processing; payments cut off by shutdown are resumed on start.
	appCtx context.Context
}

func NewPaymentService(appCtx context.Context, repo *repository.PaymentRepository, orders *client.OrderClient, pub *broker.Publisher, log *slog.Logger) *PaymentService {
	return &PaymentService{repo: repo, orders: orders, pub: pub, log: log, appCtx: appCtx}
}

// Pay accepts a payment and finishes it asynchronously after 1-3 s. Paying an order twice returns
// the first payment (idempotent per order_id).
func (s *PaymentService) Pay(ctx context.Context, userID, orderID string, fail bool) (dto.Payment, error) {
	if p, err := s.repo.FindByOrderID(ctx, orderID); err == nil {
		return toDTO(p), nil
	} else if !errors.Is(err, repository.ErrNotFound) {
		return dto.Payment{}, err
	}

	o, err := s.orders.Get(ctx, userID, orderID)
	if errors.Is(err, client.ErrOrderNotFound) {
		return dto.Payment{}, ErrOrderNotFound
	}
	if err != nil {
		return dto.Payment{}, err
	}
	if o.Status != "RESERVED" {
		return dto.Payment{}, ErrOrderNotPayable
	}

	p := &model.Payment{ID: uuid.Must(uuid.NewV7()).String(), OrderID: o.ID, Amount: o.Amount,
		Status: model.StatusProcessing, SimulateFail: fail, CreatedAt: time.Now().UTC()}
	if err := s.repo.Create(ctx, p); err != nil {
		if errors.Is(err, repository.ErrDuplicate) { // concurrent double click
			existing, ferr := s.repo.FindByOrderID(ctx, orderID)
			if ferr != nil {
				return dto.Payment{}, ferr
			}
			return toDTO(existing), nil
		}
		return dto.Payment{}, err
	}
	go s.process(*p, 1*time.Second+rand.N(2*time.Second))
	return toDTO(p), nil
}

// Resume finishes payments left PROCESSING by a previous run.
func (s *PaymentService) Resume(ctx context.Context) error {
	pending, err := s.repo.ListProcessing(ctx)
	if err != nil {
		return err
	}
	for _, p := range pending {
		go s.process(p, 0)
	}
	return nil
}

func (s *PaymentService) process(p model.Payment, delay time.Duration) {
	ctx := s.appCtx
	select {
	case <-ctx.Done():
		return
	case <-time.After(delay):
	}
	status, key := model.StatusSucceeded, events.PaymentSucceeded
	if p.SimulateFail {
		status, key = model.StatusFailed, events.PaymentFailed
	}
	env, err := events.New(key, p.OrderID, events.PaymentData{PaymentID: p.ID, OrderID: p.OrderID, Amount: p.Amount})
	if err != nil {
		s.log.Error("build payment event", "err", err)
		return
	}
	// Publish before recording the outcome: a crash in between republishes on Resume, and the order
	// service ignores the second result because the order is no longer RESERVED.
	for {
		if err = s.pub.Publish(ctx, key, env); err == nil {
			break
		}
		s.log.Warn("publish payment result, retrying", "payment_id", p.ID, "err", err)
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
	}
	if err := s.repo.SetStatus(ctx, p.ID, status); err != nil {
		s.log.Error("record payment status", "payment_id", p.ID, "err", err)
	}
}

func toDTO(p *model.Payment) dto.Payment {
	return dto.Payment{ID: p.ID, OrderID: p.OrderID, Amount: p.Amount, Status: p.Status, CreatedAt: p.CreatedAt}
}
