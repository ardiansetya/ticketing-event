package service_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"tiketku/payment"
	"tiketku/payment/internal/client"
	"tiketku/payment/internal/model"
	"tiketku/payment/internal/repository"
	"tiketku/payment/internal/service"
	"tiketku/pkg/broker"
	"tiketku/pkg/events"
	"tiketku/pkg/httpx"
	"tiketku/pkg/testkit"
)

const buyer = "0193f1c2-0000-7000-8000-000000000002"

func TestPaymentService(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	gdb := testkit.Postgres(t, payment.Migrations)
	conn := testkit.Broker(t)
	capture := broker.Queue{Name: "test.payments", Bindings: []string{"payment.*"}}
	if err := broker.DeclareOnce(conn, capture); err != nil {
		t.Fatal(err)
	}

	// Fake order service: orders ending in "1" are RESERVED, "2" are PAID, anything else 404; only the buyer owns them.
	orders := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimPrefix(r.URL.Path, "/orders/")
		status := map[byte]string{'1': "RESERVED", '2': "PAID", '3': "RESERVED", '4': "RESERVED"}[id[len(id)-1]]
		if status == "" || r.Header.Get(httpx.HeaderUserID) != buyer {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"id": id, "amount": 300000, "status": status})
	}))
	defer orders.Close()

	repo := repository.NewPaymentRepository(gdb)
	svc := service.NewPaymentService(ctx, repo, client.NewOrderClient(orders.URL), broker.NewPublisher(conn), testkit.Log())
	statusOf := func(orderID string) string {
		p, err := repo.FindByOrderID(ctx, orderID)
		if err != nil {
			return ""
		}
		return p.Status
	}

	ok := "0193f1c4-0000-7000-8000-000000000001"
	p, err := svc.Pay(ctx, buyer, ok, false)
	if err != nil || p.Status != model.StatusProcessing || p.Amount != 300000 {
		t.Fatalf("pay: %+v %v", p, err)
	}
	again, err := svc.Pay(ctx, buyer, ok, true)
	if err != nil || again.ID != p.ID {
		t.Fatal("paying the same order twice must return the first payment")
	}
	fail := "0193f1c4-0000-7000-8000-000000000003"
	if _, err := svc.Pay(ctx, buyer, fail, true); err != nil {
		t.Fatal(err)
	}
	testkit.Eventually(t, 10*time.Second, func() bool {
		return statusOf(ok) == model.StatusSucceeded && statusOf(fail) == model.StatusFailed
	}, "payments settle after the simulated delay")

	if _, err := svc.Pay(ctx, buyer, "0193f1c4-0000-7000-8000-000000000002", false); !errors.Is(err, service.ErrOrderNotPayable) {
		t.Fatalf("paid order: %v", err)
	}
	if _, err := svc.Pay(ctx, "someone-else", "0193f1c4-0000-7000-8000-000000000004", false); !errors.Is(err, service.ErrOrderNotFound) {
		t.Fatalf("someone else's order: %v", err)
	}

	// A payment left PROCESSING by a crash is finished on Resume.
	stuck := "0193f1c4-0000-7000-8000-000000000004"
	if err := repo.Create(ctx, &model.Payment{ID: "0193f1c5-0000-7000-8000-000000000001", OrderID: stuck, Amount: 1, Status: model.StatusProcessing, CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if err := svc.Resume(ctx); err != nil {
		t.Fatal(err)
	}
	testkit.Eventually(t, 5*time.Second, func() bool { return statusOf(stuck) == model.StatusSucceeded }, "resumed payment finishes")

	// Each settled payment published exactly one result event.
	ch, _ := conn.Channel()
	defer ch.Close()
	got := map[string]string{}
	for {
		d, ok, err := ch.Get(capture.Name, true)
		if err != nil || !ok {
			break
		}
		var env events.Envelope
		_ = json.Unmarshal(d.Body, &env)
		data, _ := events.Decode[events.PaymentData](env)
		got[data.OrderID] = env.EventType
	}
	want := map[string]string{ok: events.PaymentSucceeded, fail: events.PaymentFailed, stuck: events.PaymentSucceeded}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("order %s: published %q, want %q (all: %v)", k, got[k], v, got)
		}
	}
}
