package service_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"tiketku/event"
	"tiketku/event/internal/dto"
	"tiketku/event/internal/repository"
	"tiketku/event/internal/service"
	"tiketku/pkg/events"
	"tiketku/pkg/testkit"
)

func TestEventService(t *testing.T) {
	ctx := context.Background()
	svc := service.NewEventService(repository.NewEventRepository(testkit.Postgres(t, event.Migrations)))
	organizer := "0193f1c2-0000-7000-8000-000000000001"

	page, err := svc.List(ctx, dto.ListQuery{Page: 1, Limit: 4})
	if err != nil || page.Total != 6 || len(page.Items) != 4 {
		t.Fatalf("seed: total=%d items=%d err=%v", page.Total, len(page.Items), err)
	}
	if !page.Items[0].StartsAt.Before(page.Items[1].StartsAt) {
		t.Fatal("events must be sorted by start time")
	}
	page2, _ := svc.List(ctx, dto.ListQuery{Page: 2, Limit: 4})
	if len(page2.Items) != 2 {
		t.Fatalf("page 2 has %d items, want 2", len(page2.Items))
	}

	if _, err := svc.Create(ctx, organizer, dto.CreateEventRequest{Name: "Lama", Venue: "Aula", StartsAt: time.Now().Add(-time.Hour), Quota: 10}); !errors.Is(err, service.ErrPastEvent) {
		t.Fatalf("past event: %v", err)
	}
	created, err := svc.Create(ctx, organizer, dto.CreateEventRequest{Name: "  Konser Uji  ", Venue: "Aula", StartsAt: time.Now().Add(time.Hour), Price: 50000, Quota: 10})
	if err != nil || created.Name != "Konser Uji" || created.Remaining != 10 || created.OrganizerID != organizer {
		t.Fatalf("create: %+v %v", created, err)
	}
	if _, err := svc.Get(ctx, "nope"); !errors.Is(err, service.ErrNotFound) {
		t.Fatal("invalid id must be not found")
	}
	if _, err := svc.Get(ctx, "0193f1c3-0000-7000-8000-0000000000ff"); !errors.Is(err, service.ErrNotFound) {
		t.Fatal("unknown id must be not found")
	}

	apply := func(kind string, qty int) events.Envelope {
		env, _ := events.New(kind, "o", events.OrderData{OrderID: "o", EventID: created.ID, Qty: qty})
		if err := svc.ApplyStockEvent(ctx, env); err != nil {
			t.Fatal(err)
		}
		return env
	}
	remaining := func() int { e, _ := svc.Get(ctx, created.ID); return e.Remaining }

	createdEvt := apply(events.OrderCreated, 3)
	if err := svc.ApplyStockEvent(ctx, createdEvt); err != nil || remaining() != 7 {
		t.Fatalf("order.created twice must take seats once: remaining=%d", remaining())
	}
	apply(events.OrderExpired, 2)
	apply(events.OrderCancelled, 1)
	apply(events.OrderPaid, 4) // not a stock event
	if remaining() != 10 {
		t.Fatalf("remaining=%d, want 10 after releases", remaining())
	}
	over, _ := events.New(events.OrderCreated, "o2", events.OrderData{OrderID: "o2", EventID: created.ID, Qty: 11})
	if err := svc.ApplyStockEvent(ctx, over); err == nil {
		t.Fatal("going below zero must fail (CHECK constraint) so the message is retried, not silently applied")
	}
}
