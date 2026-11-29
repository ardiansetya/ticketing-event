package consumer

import (
	"time"

	"tiketku/notification/internal/service"
	"tiketku/pkg/broker"
	"tiketku/pkg/events"
)

func OrderPaidQueue(retryDelays []time.Duration) broker.Queue {
	return broker.Queue{
		Name:        service.ConsumerOrderPaid,
		Bindings:    []string{events.OrderPaid},
		RetryDelays: retryDelays,
	}
}

func OrderPaid(svc *service.NotificationService) broker.Handler { return svc.HandleOrderPaid }
