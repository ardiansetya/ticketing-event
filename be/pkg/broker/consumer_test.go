package broker

import (
	"testing"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

func TestNextDestination(t *testing.T) {
	q := Queue{Name: "notification.order_paid", RetryDelays: []time.Duration{5 * time.Second, 30 * time.Second, 2 * time.Minute}}
	want := []string{
		"notification.order_paid.retry.1",
		"notification.order_paid.retry.2",
		"notification.order_paid.retry.3",
		"notification.order_paid.dlq", // after 3 retries
		"notification.order_paid.dlq",
	}
	for attempt, w := range want {
		if got := NextDestination(q, attempt); got != w {
			t.Errorf("attempt %d: got %s, want %s", attempt, got, w)
		}
	}
}

func TestRetryCount(t *testing.T) {
	cases := map[string]struct {
		h    amqp.Table
		want int
	}{
		"absent": {amqp.Table{}, 0},
		"int32":  {amqp.Table{HeaderRetryCount: int32(2)}, 2},
		"int64":  {amqp.Table{HeaderRetryCount: int64(3)}, 3},
		"junk":   {amqp.Table{HeaderRetryCount: "x"}, 0},
	}
	for name, c := range cases {
		if got := RetryCount(c.h); got != c.want {
			t.Errorf("%s: got %d, want %d", name, got, c.want)
		}
	}
}
