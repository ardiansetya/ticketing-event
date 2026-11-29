package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"tiketku/event/internal/dto"
	"tiketku/event/internal/model"
	"tiketku/event/internal/repository"
	"tiketku/pkg/db"
	"tiketku/pkg/events"
)

var (
	ErrNotFound       = errors.New("event not found")
	ErrPastEvent      = errors.New("event must start in the future")
	ErrForbidden      = errors.New("event belongs to another organizer")
	ErrQuotaBelowSold = errors.New("quota below seats already taken")
	ErrHasSales       = errors.New("event has sales")
)

const StockConsumer = "event.stock"

type EventService struct{ repo *repository.EventRepository }

func NewEventService(repo *repository.EventRepository) *EventService { return &EventService{repo: repo} }

func (s *EventService) List(ctx context.Context, q dto.ListQuery) (dto.EventPage, error) {
	items, total, err := s.repo.List(ctx, (q.Page-1)*q.Limit, q.Limit)
	if err != nil {
		return dto.EventPage{}, err
	}
	out := dto.EventPage{Items: make([]dto.Event, 0, len(items)), Page: q.Page, Limit: q.Limit, Total: total}
	for i := range items {
		out.Items = append(out.Items, toDTO(&items[i]))
	}
	return out, nil
}

func (s *EventService) Get(ctx context.Context, id string) (dto.Event, error) {
	if uuid.Validate(id) != nil {
		return dto.Event{}, ErrNotFound
	}
	e, err := s.repo.Get(ctx, id)
	if errors.Is(err, repository.ErrNotFound) {
		return dto.Event{}, ErrNotFound
	}
	if err != nil {
		return dto.Event{}, err
	}
	return toDTO(e), nil
}

func (s *EventService) Create(ctx context.Context, organizerID string, req dto.CreateEventRequest) (dto.Event, error) {
	if !req.StartsAt.After(time.Now()) {
		return dto.Event{}, ErrPastEvent
	}
	e := &model.Event{
		ID: uuid.Must(uuid.NewV7()).String(), OrganizerID: organizerID,
		Name: strings.TrimSpace(req.Name), Venue: strings.TrimSpace(req.Venue), StartsAt: req.StartsAt.UTC(),
		Price: req.Price, Quota: req.Quota, Remaining: req.Quota,
	}
	if err := s.repo.Create(ctx, e); err != nil {
		return dto.Event{}, err
	}
	return toDTO(e), nil
}

// Update edits an event the organizer owns. Price and quota changes reach the order service
// within its event cache TTL; a quota below the seats already taken is rejected.
func (s *EventService) Update(ctx context.Context, organizerID, id string, req dto.UpdateEventRequest) (dto.Event, error) {
	if _, err := s.owned(ctx, organizerID, id); err != nil {
		return dto.Event{}, err
	}
	if !req.StartsAt.After(time.Now()) {
		return dto.Event{}, ErrPastEvent
	}
	err := s.repo.Update(ctx, &model.Event{ID: id, Name: strings.TrimSpace(req.Name), Venue: strings.TrimSpace(req.Venue),
		StartsAt: req.StartsAt.UTC(), Price: req.Price, Quota: req.Quota})
	switch {
	case errors.Is(err, repository.ErrQuotaBelowSold):
		return dto.Event{}, ErrQuotaBelowSold
	case errors.Is(err, repository.ErrNotFound):
		return dto.Event{}, ErrNotFound
	case err != nil:
		return dto.Event{}, err
	}
	return s.Get(ctx, id)
}

// Delete removes an event the organizer owns, only while nothing has been sold.
func (s *EventService) Delete(ctx context.Context, organizerID, id string) error {
	if _, err := s.owned(ctx, organizerID, id); err != nil {
		return err
	}
	if err := s.repo.DeleteUnsold(ctx, id); errors.Is(err, repository.ErrHasSales) {
		return ErrHasSales
	} else if err != nil {
		return err
	}
	return nil
}

func (s *EventService) owned(ctx context.Context, organizerID, id string) (dto.Event, error) {
	e, err := s.Get(ctx, id)
	if err != nil {
		return dto.Event{}, err
	}
	if e.OrganizerID != organizerID {
		return dto.Event{}, ErrForbidden
	}
	return e, nil
}

// ApplyStockEvent mirrors the order service's Redis stock into events.remaining:
// order.created takes seats, order.expired / order.cancelled give them back. Duplicates are skipped.
func (s *EventService) ApplyStockEvent(ctx context.Context, env events.Envelope) error {
	data, err := events.Decode[events.OrderData](env)
	if err != nil {
		return err
	}
	delta := data.Qty
	switch env.EventType {
	case events.OrderCreated:
		delta = -data.Qty
	case events.OrderExpired, events.OrderCancelled:
	default:
		return nil
	}
	return s.repo.Transaction(ctx, func(tx *gorm.DB, repo *repository.EventRepository) error {
		fresh, err := db.MarkProcessed(ctx, tx, env.EventID, StockConsumer)
		if err != nil || !fresh {
			return err
		}
		if err := repo.AdjustRemaining(ctx, data.EventID, delta); err != nil {
			return fmt.Errorf("apply %s: %w", env.EventType, err)
		}
		return nil
	})
}

func toDTO(e *model.Event) dto.Event {
	return dto.Event{ID: e.ID, OrganizerID: e.OrganizerID, Name: e.Name, Venue: e.Venue, StartsAt: e.StartsAt,
		Price: e.Price, Quota: e.Quota, Remaining: e.Remaining, CreatedAt: e.CreatedAt}
}
