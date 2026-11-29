package service

import (
	"context"
	"errors"

	"tiketku/analytics/internal/client"
	"tiketku/analytics/internal/dto"
	"tiketku/analytics/internal/model"
	"tiketku/analytics/internal/repository"
	"tiketku/pkg/events"
)

const (
	ConsumerOrder        = "analytics.order"
	ConsumerNotification = "analytics.notification"
)

var ErrNotFound = errors.New("event not found")

// statusOf maps order.* routing keys to the order status they announce; others are ignored.
var statusOf = map[string]string{
	events.OrderCreated:   "RESERVED",
	events.OrderPaid:      "PAID",
	events.OrderExpired:   "EXPIRED",
	events.OrderCancelled: "FAILED",
}

var allStatuses = []string{"PENDING", "RESERVED", "PAID", "EXPIRED", "FAILED"}

type AnalyticsService struct {
	repo   *repository.FactsRepository
	events *client.EventClient
}

func NewAnalyticsService(repo *repository.FactsRepository, ev *client.EventClient) *AnalyticsService {
	return &AnalyticsService{repo: repo, events: ev}
}

func (s *AnalyticsService) HandleOrderEvent(ctx context.Context, env events.Envelope) error {
	status, ok := statusOf[env.EventType]
	if !ok {
		return nil // order.expire_check / order.expire are internal timers
	}
	d, err := events.Decode[events.OrderData](env)
	if err != nil {
		return err
	}
	return s.repo.ApplyOrder(ctx, env.EventID, ConsumerOrder, model.OrderFact{
		OrderID: d.OrderID, EventID: d.EventID, Qty: d.Qty, Amount: d.Amount, Status: status,
	})
}

func (s *AnalyticsService) HandleNotificationSent(ctx context.Context, env events.Envelope) error {
	d, err := events.Decode[events.OrderData](env)
	if err != nil {
		return err
	}
	return s.repo.RecordEmail(ctx, env.EventID, ConsumerNotification, model.EmailFact{OrderID: d.OrderID, EventID: d.EventID})
}

// Stats returns sales for an event the organizer owns (anything else is "not found").
func (s *AnalyticsService) Stats(ctx context.Context, organizerID, eventID string) (dto.EventStats, error) {
	owner, err := s.events.OrganizerID(ctx, eventID)
	if errors.Is(err, client.ErrEventNotFound) || (err == nil && owner != organizerID) {
		return dto.EventStats{}, ErrNotFound
	}
	if err != nil {
		return dto.EventStats{}, err
	}
	rows, emails, err := s.repo.Totals(ctx, eventID)
	if err != nil {
		return dto.EventStats{}, err
	}
	out := dto.EventStats{EventID: eventID, Orders: make(map[string]int, len(allStatuses)), EmailsSent: emails}
	for _, st := range allStatuses {
		out.Orders[st] = 0
	}
	for _, r := range rows {
		out.Orders[r.Status] = r.Orders
		if r.Status == "PAID" {
			out.Sold, out.Revenue = r.Qty, r.Amount
		}
	}
	return out, nil
}
