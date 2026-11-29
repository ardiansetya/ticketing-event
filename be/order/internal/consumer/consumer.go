package consumer

import (
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
	"tiketku/order/internal/service"
	"tiketku/pkg/broker"
	"tiketku/pkg/events"
)

var retryDelays = []time.Duration{5 * time.Second, 30 * time.Second, 2 * time.Minute}

var PaymentResultQueue = broker.Queue{
	Name:        service.ConsumerPaymentResult,
	Bindings:    []string{events.PaymentSucceeded, events.PaymentFailed},
	RetryDelays: retryDelays,
}

var ExpireQueue = broker.Queue{
	Name:        service.ConsumerExpire,
	Bindings:    []string{events.OrderExpire},
	RetryDelays: retryDelays,
}

// ExpireDelayQueue has no consumer: order.expire_check waits here for the TTL, then the DLX
// re-publishes it to the events exchange as order.expire.
func ExpireDelayQueue(ttl time.Duration) broker.Queue {
	return broker.Queue{
		Name:     "order.expire.delay",
		Bindings: []string{events.OrderExpireCheck},
		Args: amqp.Table{
			"x-message-ttl":             ttl.Milliseconds(),
			"x-dead-letter-exchange":    events.Exchange,
			"x-dead-letter-routing-key": events.OrderExpire,
		},
	}
}

func PaymentResult(svc *service.OrderService) broker.Handler { return svc.HandlePaymentResult }
func Expire(svc *service.OrderService) broker.Handler        { return svc.HandleExpire }
