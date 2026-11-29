// Package events is the Event Catalog from docs/PRD.md: routing keys, the envelope, and payloads.
package events

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
)

const Exchange = "tiketku.events"

// Routing keys.
const (
	OrderCreated     = "order.created"
	OrderExpireCheck = "order.expire_check"
	OrderExpire      = "order.expire" // dead-lettered from order.expire.delay after the TTL
	OrderPaid        = "order.paid"
	OrderExpired     = "order.expired"
	OrderCancelled   = "order.cancelled"
	PaymentSucceeded = "payment.succeeded"
	PaymentFailed    = "payment.failed"
	NotificationSent = "notification.sent" // data: OrderData of the ticket that was emailed
)

type Envelope struct {
	EventID       string          `json:"event_id"`
	EventType     string          `json:"event_type"`
	OccurredAt    time.Time       `json:"occurred_at"`
	CorrelationID string          `json:"correlation_id"`
	Version       int             `json:"version"`
	Data          json.RawMessage `json:"data"`
}

// OrderData is the payload of every order.* event.
type OrderData struct {
	OrderID string `json:"order_id"`
	UserID  string `json:"user_id"`
	EventID string `json:"event_id"`
	Qty     int    `json:"qty"`
	Amount  int64  `json:"amount"`
}

// PaymentData is the payload of payment.succeeded / payment.failed.
type PaymentData struct {
	PaymentID string `json:"payment_id"`
	OrderID   string `json:"order_id"`
	Amount    int64  `json:"amount"`
}

// New builds an envelope with a fresh time-ordered event_id. correlationID is the order id for the saga.
func New(eventType, correlationID string, data any) (Envelope, error) {
	raw, err := json.Marshal(data)
	if err != nil {
		return Envelope{}, fmt.Errorf("marshal %s: %w", eventType, err)
	}
	id, err := uuid.NewV7()
	if err != nil {
		return Envelope{}, fmt.Errorf("event id: %w", err)
	}
	return Envelope{
		EventID:       id.String(),
		EventType:     eventType,
		OccurredAt:    time.Now().UTC(),
		CorrelationID: correlationID,
		Version:       1,
		Data:          raw,
	}, nil
}

// Decode unmarshals the envelope payload into T.
func Decode[T any](e Envelope) (T, error) {
	var v T
	if err := json.Unmarshal(e.Data, &v); err != nil {
		return v, fmt.Errorf("decode %s data: %w", e.EventType, err)
	}
	return v, nil
}
