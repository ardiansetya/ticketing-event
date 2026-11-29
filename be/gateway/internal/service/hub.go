package service

import (
	"context"
	"sync"

	"tiketku/pkg/events"
)

// Hub fans order.* events out to the SSE connections watching that order on this gateway instance.
type Hub struct {
	mu   sync.Mutex
	subs map[string]map[chan struct{}]struct{}
}

func NewHub() *Hub { return &Hub{subs: map[string]map[chan struct{}]struct{}{}} }

// Subscribe returns a channel that receives a tick whenever orderID changes, and a cancel func.
func (h *Hub) Subscribe(orderID string) (<-chan struct{}, func()) {
	ch := make(chan struct{}, 1)
	h.mu.Lock()
	if h.subs[orderID] == nil {
		h.subs[orderID] = map[chan struct{}]struct{}{}
	}
	h.subs[orderID][ch] = struct{}{}
	h.mu.Unlock()
	return ch, func() {
		h.mu.Lock()
		delete(h.subs[orderID], ch)
		if len(h.subs[orderID]) == 0 {
			delete(h.subs, orderID)
		}
		h.mu.Unlock()
	}
}

func (h *Hub) Notify(orderID string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.subs[orderID] {
		select {
		case ch <- struct{}{}:
		default: // a tick is already pending; the handler refetches the latest state anyway
		}
	}
}

// HandleOrderEvent is the broker handler for the gateway's exclusive order.* queue.
func (h *Hub) HandleOrderEvent(_ context.Context, env events.Envelope) error {
	data, err := events.Decode[events.OrderData](env)
	if err != nil {
		return err
	}
	h.Notify(data.OrderID)
	return nil
}
