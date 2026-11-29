package broker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"

	amqp "github.com/rabbitmq/amqp091-go"
	"tiketku/pkg/events"
	"tiketku/pkg/metrics"
)

// Publisher sends persistent messages on a confirm-mode channel and waits for the broker ack,
// so a nil error means RabbitMQ has taken responsibility for the message.
type Publisher struct {
	c  *Conn
	mu sync.Mutex
	ch *amqp.Channel
}

func NewPublisher(c *Conn) *Publisher { return &Publisher{c: c} }

// Publish sends env to the events exchange with the given routing key.
func (p *Publisher) Publish(ctx context.Context, routingKey string, env events.Envelope) error {
	body, err := json.Marshal(env)
	if err != nil {
		return fmt.Errorf("marshal envelope: %w", err)
	}
	return p.PublishRaw(ctx, events.Exchange, routingKey, amqp.Publishing{
		ContentType:   "application/json",
		DeliveryMode:  amqp.Persistent,
		MessageId:     env.EventID,
		CorrelationId: env.CorrelationID,
		Type:          env.EventType,
		Timestamp:     env.OccurredAt,
		Body:          body,
	})
}

// PublishRaw publishes msg as-is (used for retry, DLQ and replay routing via the default exchange).
func (p *Publisher) PublishRaw(ctx context.Context, exchange, key string, msg amqp.Publishing) (err error) {
	defer func() {
		result := "ok"
		if err != nil {
			result = "error"
		}
		metrics.Published.WithLabelValues(key, result).Inc()
	}()
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.ch == nil || p.ch.IsClosed() {
		ch, err := p.c.Channel()
		if err != nil {
			return err
		}
		if err := ch.Confirm(false); err != nil {
			_ = ch.Close()
			return fmt.Errorf("enable confirms: %w", err)
		}
		p.ch = ch
	}
	msg.DeliveryMode = amqp.Persistent
	dc, err := p.ch.PublishWithDeferredConfirmWithContext(ctx, exchange, key, false, false, msg)
	if err != nil {
		p.ch = nil
		return fmt.Errorf("publish %s: %w", key, err)
	}
	ok, err := dc.WaitContext(ctx)
	if err != nil {
		p.ch = nil
		return fmt.Errorf("await confirm %s: %w", key, err)
	}
	if !ok {
		return errors.New("publish " + key + ": broker nacked")
	}
	return nil
}
