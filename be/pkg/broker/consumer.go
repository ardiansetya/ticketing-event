package broker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	amqp "github.com/rabbitmq/amqp091-go"
	"tiketku/pkg/events"
	"tiketku/pkg/logger"
	"tiketku/pkg/metrics"
)

const (
	HeaderRetryCount = "x-retry-count"
	HeaderLastError  = "x-last-error"
	defaultPrefetch  = 10
	handlerTimeout   = 30 * time.Second
)

// Handler processes one envelope. Returning an error sends the message to the next retry queue,
// or to the DLQ once retries are exhausted. Handlers must be idempotent (see db.MarkProcessed).
type Handler func(ctx context.Context, env events.Envelope) error

type Consumer struct {
	c   *Conn
	pub *Publisher
	log *slog.Logger
}

func NewConsumer(c *Conn, pub *Publisher, log *slog.Logger) *Consumer {
	return &Consumer{c: c, pub: pub, log: log}
}

// Run consumes q until ctx is cancelled, reopening the channel after broker failures.
// On cancel it stops taking deliveries, lets the in-flight handler finish, and returns.
func (cs *Consumer) Run(ctx context.Context, q Queue, h Handler) {
	for {
		err := cs.runOnce(ctx, q, h)
		if ctx.Err() != nil {
			return
		}
		cs.log.Warn("consumer stopped, restarting", "queue", q.Name, "err", err)
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
	}
}

func (cs *Consumer) runOnce(ctx context.Context, q Queue, h Handler) error {
	ch, err := cs.c.Channel()
	if err != nil {
		return err
	}
	defer ch.Close()
	if err := Declare(ch, q); err != nil {
		return err
	}
	if err := ch.Qos(defaultPrefetch, 0, false); err != nil {
		return fmt.Errorf("qos: %w", err)
	}
	tag := q.Name + "." + uuid.NewString()[:8]
	deliveries, err := ch.Consume(q.Name, tag, false, q.Exclusive, false, false, nil)
	if err != nil {
		return fmt.Errorf("consume %s: %w", q.Name, err)
	}
	cs.log.Info("consuming", "queue", q.Name)

	for {
		select {
		case <-ctx.Done():
			// Stop new deliveries; prefetched-but-unacked messages are requeued when the channel closes.
			_ = ch.Cancel(tag, false)
			return nil
		case d, ok := <-deliveries:
			if !ok {
				return errors.New("delivery channel closed")
			}
			cs.handle(ctx, q, h, d)
		}
	}
}

func (cs *Consumer) handle(ctx context.Context, q Queue, h Handler, d amqp.Delivery) {
	// The handler outlives a shutdown signal so in-flight work completes instead of half-applying.
	hctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), handlerTimeout)
	defer cancel()

	// Exclusive queues have per-instance names; one label keeps metric cardinality fixed.
	label := q.Name
	if q.Exclusive {
		label = "exclusive"
	}
	start := time.Now()
	var env events.Envelope
	err := json.Unmarshal(d.Body, &env)
	if err == nil {
		hctx = logger.WithCorrelationID(hctx, env.CorrelationID)
		err = h(hctx, env)
	} else {
		err = fmt.Errorf("malformed envelope: %w", err)
	}
	metrics.HandlerDuration.WithLabelValues(label).Observe(time.Since(start).Seconds())
	if err == nil {
		_ = d.Ack(false)
		metrics.Consumed.WithLabelValues(label, "ack").Inc()
		return
	}

	attempt := RetryCount(d.Headers)
	cs.log.WarnContext(hctx, "handler failed", "queue", q.Name, "event_type", env.EventType, "event_id", env.EventID, "attempt", attempt, "err", err)
	if len(q.RetryDelays) == 0 {
		_ = d.Ack(false) // no retry topology (e.g. SSE fan-in): drop
		metrics.Consumed.WithLabelValues(label, "dropped").Inc()
		return
	}

	headers := amqp.Table{}
	for k, v := range d.Headers {
		headers[k] = v
	}
	headers[HeaderRetryCount] = int32(attempt + 1)
	headers[HeaderLastError] = err.Error()
	dest := NextDestination(q, attempt)
	msg := amqp.Publishing{
		Headers: headers, ContentType: d.ContentType, MessageId: d.MessageId,
		CorrelationId: d.CorrelationId, Type: d.Type, Timestamp: d.Timestamp, Body: d.Body,
	}
	if perr := cs.pub.PublishRaw(hctx, "", dest, msg); perr != nil {
		cs.log.ErrorContext(hctx, "retry publish failed, requeueing", "queue", q.Name, "err", perr)
		_ = d.Nack(false, true) // keep the message rather than lose it
		metrics.Consumed.WithLabelValues(label, "requeued").Inc()
		return
	}
	// The copy now lives in the retry queue or DLQ; drop the original.
	_ = d.Nack(false, false)
	if dest == DLQName(q.Name) {
		metrics.Consumed.WithLabelValues(label, "dlq").Inc()
		cs.log.ErrorContext(hctx, "moved to dlq", "queue", q.Name, "event_id", env.EventID)
		return
	}
	metrics.Consumed.WithLabelValues(label, "retry").Inc()
}

// NextDestination picks where a message that failed for the (attempt+1)th time goes:
// retry queue 1..N in order, then the DLQ.
func NextDestination(q Queue, attempt int) string {
	if attempt < len(q.RetryDelays) {
		return RetryQueueName(q.Name, attempt+1)
	}
	return DLQName(q.Name)
}

// RetryCount reads x-retry-count from message headers (0 when absent).
func RetryCount(h amqp.Table) int {
	switch v := h[HeaderRetryCount].(type) {
	case int32:
		return int(v)
	case int64:
		return int(v)
	case int:
		return v
	case int16:
		return int(v)
	case int8:
		return int(v)
	default:
		return 0
	}
}
