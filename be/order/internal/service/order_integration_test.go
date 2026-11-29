package service_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
	"tiketku/order"
	"tiketku/order/internal/client"
	"tiketku/order/internal/dto"
	"tiketku/order/internal/repository"
	"tiketku/order/internal/service"
	"tiketku/pkg/broker"
	"tiketku/pkg/events"
	"tiketku/pkg/testkit"
)

const (
	eventID = "0193f1c3-0000-7000-8000-0000000000aa"
	alice   = "0193f1c2-0000-7000-8000-0000000000a1"
	bob     = "0193f1c2-0000-7000-8000-0000000000b2"
	price   = 150000
)

type env struct {
	svc   *service.OrderService
	db    *gorm.DB
	rdb   *redis.Client
	quota *atomic.Int64
}

// setup serves a fresh event (nothing sold) whose quota the test can change later.
func setup(t *testing.T, remaining int) env {
	t.Helper()
	gdb := testkit.Postgres(t, order.Migrations)
	rdb := redis.NewClient(&redis.Options{Addr: testkit.Redis(t)})
	t.Cleanup(func() { _ = rdb.Close() })
	quota := &atomic.Int64{}
	quota.Store(int64(remaining))
	events := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/events/"+eventID {
			http.NotFound(w, r)
			return
		}
		q := quota.Load()
		_ = json.NewEncoder(w).Encode(map[string]any{"id": eventID, "price": price, "quota": q, "remaining": q, "starts_at": time.Now().Add(24 * time.Hour)})
	}))
	t.Cleanup(events.Close)
	svc := service.NewOrderService(repository.NewOrderRepository(gdb), repository.NewStockStore(rdb),
		client.NewEventClient(events.URL), time.Minute, testkit.Log())
	return env{svc: svc, db: gdb, rdb: rdb, quota: quota}
}

// stock is the number of seats still available: quota - sold (Redis counts sold seats).
func (e env) stock(t *testing.T) int {
	n, err := e.rdb.Get(context.Background(), "sold:"+eventID).Int()
	if err != nil {
		t.Fatal(err)
	}
	return int(e.quota.Load()) - n
}

func (e env) outbox(t *testing.T, orderID, eventType string) int64 {
	var n int64
	e.db.Table("outbox").Where("aggregate_id = ? AND event_type = ?", orderID, eventType).Count(&n)
	return n
}

func (e env) status(t *testing.T, orderID string) string {
	o, err := e.svc.Get(context.Background(), alice, orderID)
	if err != nil {
		t.Fatal(err)
	}
	return o.Status
}

func paymentEvent(t *testing.T, kind, orderID string) events.Envelope {
	e, err := events.New(kind, orderID, events.PaymentData{OrderID: orderID, PaymentID: "p", Amount: 1})
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func TestOrderService(t *testing.T) {
	ctx := context.Background()
	e := setup(t, 4)
	req := func(qty int) dto.CreateOrderRequest { return dto.CreateOrderRequest{EventID: eventID, Qty: qty} }

	// Create + idempotency
	first, err := e.svc.Create(ctx, alice, "key-1", req(2))
	if err != nil {
		t.Fatal(err)
	}
	again, err := e.svc.Create(ctx, alice, "key-1", req(2))
	if err != nil || again != first {
		t.Fatalf("same key must return the same order: %s vs %s (%v)", first, again, err)
	}
	if _, err := e.svc.Create(ctx, bob, "key-1", req(1)); !errors.Is(err, service.ErrIdempotencyConflict) {
		t.Fatalf("another user's key: %v", err)
	}
	if got := e.stock(t); got != 2 {
		t.Fatalf("stock after one order of 2 = %d, want 2 (idempotent retries must not take seats)", got)
	}
	if e.outbox(t, first, events.OrderCreated) != 1 || e.outbox(t, first, events.OrderExpireCheck) != 1 {
		t.Fatal("order.created and order.expire_check must be in the outbox")
	}
	o, _ := e.svc.Get(ctx, alice, first)
	if o.Status != "RESERVED" || o.Amount != 2*price || o.Qty != 2 {
		t.Fatalf("unexpected order %+v", o)
	}

	// Stock and lookups
	if _, err := e.svc.Create(ctx, alice, "key-2", req(3)); !errors.Is(err, service.ErrStockNotEnough) {
		t.Fatalf("3 seats of 2 left: %v", err)
	}
	if _, err := e.svc.Create(ctx, alice, "key-3", dto.CreateOrderRequest{EventID: "0193f1c3-0000-7000-8000-0000000000ff", Qty: 1}); !errors.Is(err, service.ErrEventNotFound) {
		t.Fatalf("unknown event: %v", err)
	}
	if _, err := e.svc.Get(ctx, bob, first); !errors.Is(err, service.ErrNotFound) {
		t.Fatal("bob must not see alice's order")
	}
	if _, err := e.svc.Get(ctx, alice, "not-a-uuid"); !errors.Is(err, service.ErrNotFound) {
		t.Fatal("invalid id must be not found")
	}

	// payment.succeeded -> PAID once, even when redelivered
	paid := paymentEvent(t, events.PaymentSucceeded, first)
	for range 3 {
		if err := e.svc.HandlePaymentResult(ctx, paid); err != nil {
			t.Fatal(err)
		}
	}
	if e.status(t, first) != "PAID" || e.outbox(t, first, events.OrderPaid) != 1 {
		t.Fatal("payment.succeeded must mark PAID and queue exactly one order.paid")
	}
	// A late expiry must not touch a paid order or return its seats.
	expire, _ := events.New(events.OrderExpire, first, events.OrderData{OrderID: first})
	if err := e.svc.HandleExpire(ctx, expire); err != nil || e.status(t, first) != "PAID" || e.stock(t) != 2 {
		t.Fatal("expiry after payment must be a no-op")
	}

	// payment.failed -> FAILED, seats back, order.cancelled
	failed, err := e.svc.Create(ctx, alice, "key-4", req(1))
	if err != nil {
		t.Fatal(err)
	}
	if err := e.svc.HandlePaymentResult(ctx, paymentEvent(t, events.PaymentFailed, failed)); err != nil {
		t.Fatal(err)
	}
	if e.status(t, failed) != "FAILED" || e.stock(t) != 2 || e.outbox(t, failed, events.OrderCancelled) != 1 {
		t.Fatal("payment.failed must mark FAILED, release the seat and queue order.cancelled")
	}

	// expiry -> EXPIRED, seats back
	unpaid, err := e.svc.Create(ctx, alice, "key-5", req(2))
	if err != nil || e.stock(t) != 0 {
		t.Fatalf("create: %v stock=%d", err, e.stock(t))
	}
	expire, _ = events.New(events.OrderExpire, unpaid, events.OrderData{OrderID: unpaid})
	if err := e.svc.HandleExpire(ctx, expire); err != nil {
		t.Fatal(err)
	}
	if e.status(t, unpaid) != "EXPIRED" || e.stock(t) != 2 || e.outbox(t, unpaid, events.OrderExpired) != 1 {
		t.Fatal("expiry must mark EXPIRED, release seats and queue order.expired")
	}
	list, err := e.svc.List(ctx, alice)
	if err != nil || len(list) != 3 {
		t.Fatalf("alice has 3 orders, got %d (%v)", len(list), err)
	}

	// Outbox relay publishes every row once the broker confirms, then marks them.
	conn := testkit.Broker(t)
	capture := broker.Queue{Name: "test.capture", Bindings: []string{"order.*"}}
	if err := broker.DeclareOnce(conn, capture); err != nil {
		t.Fatal(err)
	}
	var unpublished int64
	e.db.Table("outbox").Where("published_at IS NULL").Count(&unpublished)
	rctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go e.svc.RunRelay(rctx, broker.NewPublisher(conn), 20*time.Millisecond)
	testkit.Eventually(t, 10*time.Second, func() bool {
		var left int64
		e.db.Table("outbox").Where("published_at IS NULL").Count(&left)
		return left == 0
	}, "outbox drained")
	ch, _ := conn.Channel()
	defer ch.Close()
	q, err := ch.QueueDeclarePassive(capture.Name, true, false, false, false, nil)
	if err != nil || int64(q.Messages) != unpublished {
		t.Fatalf("published %d messages, want %d (%v)", q.Messages, unpublished, err)
	}
}

func TestQuotaChangeAppliesWithinCacheTTL(t *testing.T) {
	ctx := context.Background()
	e := setup(t, 2)
	req := dto.CreateOrderRequest{EventID: eventID, Qty: 2}
	if _, err := e.svc.Create(ctx, alice, "q-1", req); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Create(ctx, alice, "q-2", req); !errors.Is(err, service.ErrStockNotEnough) {
		t.Fatalf("sold out: %v", err)
	}
	e.quota.Store(4) // organizer raises the quota; no Redis change needed
	testkit.Eventually(t, 10*time.Second, func() bool {
		_, err := e.svc.Create(ctx, alice, "q-3", req)
		return err == nil
	}, "new quota reaches the order service after the event cache expires")
	if e.stock(t) != 0 {
		t.Fatalf("remaining = %d, want 0", e.stock(t))
	}
}

func TestConcurrentOrdersNeverOversell(t *testing.T) {
	ctx := context.Background()
	e := setup(t, 10)
	results := make(chan error, 50)
	for i := range 50 {
		go func() {
			user := alice
			if i%2 == 1 {
				user = bob
			}
			_, err := e.svc.Create(ctx, user, "race-"+string(rune('A'+i)), dto.CreateOrderRequest{EventID: eventID, Qty: 1})
			results <- err
		}()
	}
	ok := 0
	for range 50 {
		err := <-results
		switch {
		case err == nil:
			ok++
		case !errors.Is(err, service.ErrStockNotEnough):
			t.Fatalf("unexpected error: %v", err)
		}
	}
	var rows int64
	e.db.Table("orders").Count(&rows)
	if ok != 10 || rows != 10 || e.stock(t) != 0 {
		t.Fatalf("accepted=%d rows=%d stock=%d, want 10/10/0", ok, rows, e.stock(t))
	}
}
