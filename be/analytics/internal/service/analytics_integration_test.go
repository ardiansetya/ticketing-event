package service_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"tiketku/analytics"
	"tiketku/analytics/internal/client"
	"tiketku/analytics/internal/repository"
	"tiketku/analytics/internal/service"
	"tiketku/pkg/events"
	"tiketku/pkg/testkit"
)

const (
	eventID   = "0193f1c3-0000-7000-8000-000000000001"
	organizer = "0193f1c2-0000-7000-8000-000000000001"
)

func TestAnalyticsService(t *testing.T) {
	ctx := context.Background()
	ev := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/events/"+eventID {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"organizer_id": organizer})
	}))
	defer ev.Close()
	svc := service.NewAnalyticsService(repository.NewFactsRepository(testkit.Postgres(t, analytics.Migrations)), client.NewEventClient(ev.URL))

	send := func(kind, orderID string, qty int) events.Envelope {
		e, _ := events.New(kind, orderID, events.OrderData{OrderID: orderID, EventID: eventID, Qty: qty, Amount: int64(qty) * 100000})
		if err := svc.HandleOrderEvent(ctx, e); err != nil {
			t.Fatal(err)
		}
		return e
	}
	o := func(n byte) string { return "0193f1c4-0000-7000-8000-00000000000" + string(n) }

	// Out of order: paid arrives before created; the terminal status must win.
	send(events.OrderPaid, o('1'), 2)
	send(events.OrderCreated, o('1'), 2)
	created := send(events.OrderCreated, o('2'), 1)
	if err := svc.HandleOrderEvent(ctx, created); err != nil { // duplicate delivery
		t.Fatal(err)
	}
	send(events.OrderCreated, o('3'), 3)
	send(events.OrderExpired, o('3'), 3)
	send(events.OrderCreated, o('4'), 1)
	send(events.OrderCancelled, o('4'), 1)
	send(events.OrderExpireCheck, o('5'), 1) // internal timer, ignored
	sent, _ := events.New(events.NotificationSent, o('1'), events.OrderData{OrderID: o('1'), EventID: eventID})
	for range 2 {
		if err := svc.HandleNotificationSent(ctx, sent); err != nil {
			t.Fatal(err)
		}
	}

	st, err := svc.Stats(ctx, organizer, eventID)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int{"PENDING": 0, "RESERVED": 1, "PAID": 1, "EXPIRED": 1, "FAILED": 1}
	for k, v := range want {
		if st.Orders[k] != v {
			t.Errorf("orders[%s] = %d, want %d", k, st.Orders[k], v)
		}
	}
	if st.Sold != 2 || st.Revenue != 200000 || st.EmailsSent != 1 {
		t.Fatalf("sold=%d revenue=%d emails=%d, want 2/200000/1", st.Sold, st.Revenue, st.EmailsSent)
	}
	if _, err := svc.Stats(ctx, "0193f1c2-0000-7000-8000-0000000000ff", eventID); !errors.Is(err, service.ErrNotFound) {
		t.Fatal("another organizer must not see these stats")
	}
	if _, err := svc.Stats(ctx, organizer, "0193f1c3-0000-7000-8000-0000000000ff"); !errors.Is(err, service.ErrNotFound) {
		t.Fatal("unknown event")
	}
}
