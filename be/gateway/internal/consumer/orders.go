package consumer

import (
	"github.com/google/uuid"
	"tiketku/gateway/internal/service"
	"tiketku/pkg/broker"
)

// OrdersQueue is exclusive and auto-deleted: each gateway instance gets every order.* event for its
// own SSE clients, and the queue disappears with the instance.
func OrdersQueue() broker.Queue {
	return broker.Queue{Name: "gateway.sse." + uuid.NewString()[:8], Bindings: []string{"order.*"}, Exclusive: true}
}

func Orders(hub *service.Hub) broker.Handler { return hub.HandleOrderEvent }
