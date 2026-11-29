package consumer

import (
	"time"

	"tiketku/event/internal/service"
	"tiketku/pkg/broker"
	"tiketku/pkg/events"
)

// StockQueue keeps events.remaining in step with orders. The PRD catalog's event.stock_release only
// releases seats; order.created is bound here too so the listed "sisa kuota" also drops on purchase.
var StockQueue = broker.Queue{
	Name:        service.StockConsumer,
	Bindings:    []string{events.OrderCreated, events.OrderExpired, events.OrderCancelled},
	RetryDelays: []time.Duration{5 * time.Second, 30 * time.Second, 2 * time.Minute},
}

func Stock(svc *service.EventService) broker.Handler { return svc.ApplyStockEvent }
