package service_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"tiketku/notification"
	"tiketku/notification/internal/client"
	"tiketku/notification/internal/repository"
	"tiketku/notification/internal/service"
	"tiketku/pkg/broker"
	"tiketku/pkg/events"
	"tiketku/pkg/testkit"
)

func TestNotificationService(t *testing.T) {
	ctx := context.Background()
	gdb := testkit.Postgres(t, notification.Migrations)
	smtpAddr, mailAPI, _ := testkit.Mailpit(t)
	conn := testkit.Broker(t)
	sent := broker.Queue{Name: "test.sent", Bindings: []string{events.NotificationSent}}
	if err := broker.DeclareOnce(conn, sent); err != nil {
		t.Fatal(err)
	}
	lookup := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/users/"):
			_ = json.NewEncoder(w).Encode(map[string]any{"email": "pembeli@tiketku.test"})
		case strings.HasPrefix(r.URL.Path, "/events/"):
			_ = json.NewEncoder(w).Encode(map[string]any{"name": "Festival <Jazz>", "venue": "Kota Tua", "starts_at": time.Now()})
		default:
			http.NotFound(w, r)
		}
	}))
	defer lookup.Close()

	repo := repository.NewNotificationRepository(gdb)
	pub := broker.NewPublisher(conn)
	svc := service.NewNotificationService(repo, client.New(lookup.URL, lookup.URL), pub, smtpAddr, "tiket@tiketku.test", testkit.Log())
	mails := func() int {
		res, err := http.Get(mailAPI + "/api/v1/messages")
		if err != nil {
			return -1
		}
		defer res.Body.Close()
		var body struct{ Total int }
		_ = json.NewDecoder(res.Body).Decode(&body)
		return body.Total
	}
	paid := func(orderID string) events.Envelope {
		e, _ := events.New(events.OrderPaid, orderID, events.OrderData{OrderID: orderID, UserID: "u", EventID: "e", Qty: 2, Amount: 300000})
		return e
	}

	first := paid("0193f1c4-0000-7000-8000-000000000001")
	for range 3 { // redelivery of the same message sends one email
		if err := svc.HandleOrderPaid(ctx, first); err != nil {
			t.Fatal(err)
		}
	}
	// A second order.paid for the same order (new event id) is skipped too: that order's ticket went out.
	if err := svc.HandleOrderPaid(ctx, paid("0193f1c4-0000-7000-8000-000000000001")); err != nil {
		t.Fatal(err)
	}
	testkit.Eventually(t, 5*time.Second, func() bool { return mails() == 1 }, "exactly one email in mailpit")

	// SMTP down: the handler errors (so the broker retries) and the failure is recorded.
	broken := service.NewNotificationService(repo, client.New(lookup.URL, lookup.URL), pub, "127.0.0.1:1", "tiket@tiketku.test", testkit.Log())
	down := paid("0193f1c4-0000-7000-8000-000000000002")
	for range 2 {
		if err := broken.HandleOrderPaid(ctx, down); err == nil {
			t.Fatal("send without SMTP must fail")
		}
	}
	var attempts int
	gdb.Raw("SELECT attempts FROM notifications WHERE order_id = ? AND status = 'FAILED'", "0193f1c4-0000-7000-8000-000000000002").Scan(&attempts)
	if attempts != 2 {
		t.Fatalf("failed attempts = %d, want 2", attempts)
	}
	// After SMTP is back the retried message succeeds and flips the row to SENT.
	if err := svc.HandleOrderPaid(ctx, down); err != nil {
		t.Fatal(err)
	}
	testkit.Eventually(t, 5*time.Second, func() bool { return mails() == 2 }, "retried email delivered")

	ch, _ := conn.Channel()
	defer ch.Close()
	q, err := ch.QueueDeclarePassive(sent.Name, true, false, false, false, nil)
	if err != nil || q.Messages != 2 {
		t.Fatalf("notification.sent published %d times, want 2 (%v)", q.Messages, err)
	}
}
