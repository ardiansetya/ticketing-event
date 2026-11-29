package broker_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"tiketku/pkg/broker"
	"tiketku/pkg/events"
	"tiketku/pkg/testkit"
)

func TestBrokerIntegration(t *testing.T) {
	conn := testkit.Broker(t)
	pub := broker.NewPublisher(conn)
	cons := broker.NewConsumer(conn, pub, testkit.Log())

	t.Run("publish then consume acks once", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		q := broker.Queue{Name: "it.ok", Bindings: []string{"it.ok"}}
		declare(t, conn, q) // queue AND binding exist before publishing, or the message is unroutable
		got := make(chan events.Envelope, 1)
		var wg sync.WaitGroup
		wg.Go(func() {
			cons.Run(ctx, q, func(_ context.Context, e events.Envelope) error { got <- e; return nil })
		})

		env, _ := events.New("it.ok", "corr-1", events.OrderData{OrderID: "o1", Qty: 2})
		if err := pub.Publish(context.Background(), "it.ok", env); err != nil {
			t.Fatal(err)
		}
		select {
		case e := <-got:
			data, err := events.Decode[events.OrderData](e)
			if err != nil || data.OrderID != "o1" || e.CorrelationID != "corr-1" {
				t.Fatalf("unexpected envelope %+v %v", e, err)
			}
		case <-time.After(10 * time.Second):
			t.Fatal("message not consumed")
		}
		cancel()
		wg.Wait() // graceful: Run returns after cancel
	})

	t.Run("failing handler retries per tier then lands in dlq", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		q := broker.Queue{Name: "it.fail", Bindings: []string{"it.fail"},
			RetryDelays: []time.Duration{50 * time.Millisecond, 100 * time.Millisecond, 150 * time.Millisecond}}
		declare(t, conn, q)
		var calls atomic.Int32
		go cons.Run(ctx, q, func(context.Context, events.Envelope) error {
			calls.Add(1)
			return errors.New("boom")
		})

		env, _ := events.New("it.fail", "corr-2", map[string]string{})
		if err := pub.Publish(context.Background(), "it.fail", env); err != nil {
			t.Fatal(err)
		}
		testkit.Eventually(t, 15*time.Second, func() bool { return depth(t, conn, broker.DLQName(q.Name)) == 1 }, "message in dlq")
		if n := calls.Load(); n != 4 { // 1 delivery + 3 retries
			t.Fatalf("handler calls = %d, want 4", n)
		}
	})
}

func declare(t *testing.T, conn *broker.Conn, q broker.Queue) {
	t.Helper()
	if err := broker.DeclareOnce(conn, q); err != nil {
		t.Fatal(err)
	}
}

// depth returns the ready-message count, or -1 if the queue does not exist yet.
func depth(t *testing.T, conn *broker.Conn, name string) int {
	t.Helper()
	ch, err := conn.Channel()
	if err != nil {
		return -1
	}
	defer ch.Close()
	q, err := ch.QueueDeclarePassive(name, true, false, false, false, nil)
	if err != nil {
		return -1
	}
	return q.Messages
}
