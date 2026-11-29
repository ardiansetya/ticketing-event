package broker

import (
	"fmt"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
	"tiketku/pkg/events"
)

// Queue describes one queue bound to the events exchange.
type Queue struct {
	Name     string
	Bindings []string   // routing keys (topic patterns) on events.Exchange
	Args     amqp.Table // extra x-arguments (TTL, DLX, ...)
	// RetryDelays declares <name>.retry.1..N (each with its own TTL, dead-lettering back to <name>)
	// plus <name>.dlq. One queue per delay avoids per-message TTL head-of-line blocking.
	RetryDelays []time.Duration
	// Exclusive queues are per-connection and auto-deleted (gateway SSE fan-in).
	Exclusive bool
}

func RetryQueueName(queue string, attempt int) string { return fmt.Sprintf("%s.retry.%d", queue, attempt) }
func DLQName(queue string) string                     { return queue + ".dlq" }

// Declare is idempotent: it creates the exchange, the queues, their bindings and retry/DLQ pairs.
// Changing a queue's arguments later needs the old queue deleted first (RabbitMQ rejects the diff).
func Declare(ch *amqp.Channel, queues ...Queue) error {
	if err := ch.ExchangeDeclare(events.Exchange, "topic", true, false, false, false, nil); err != nil {
		return fmt.Errorf("declare exchange: %w", err)
	}
	for _, q := range queues {
		if _, err := ch.QueueDeclare(q.Name, !q.Exclusive, q.Exclusive, q.Exclusive, false, q.Args); err != nil {
			return fmt.Errorf("declare queue %s: %w", q.Name, err)
		}
		for _, key := range q.Bindings {
			if err := ch.QueueBind(q.Name, key, events.Exchange, false, nil); err != nil {
				return fmt.Errorf("bind %s to %s: %w", q.Name, key, err)
			}
		}
		for i, delay := range q.RetryDelays {
			args := amqp.Table{
				"x-message-ttl":             delay.Milliseconds(),
				"x-dead-letter-exchange":    "",
				"x-dead-letter-routing-key": q.Name,
			}
			if _, err := ch.QueueDeclare(RetryQueueName(q.Name, i+1), true, false, false, false, args); err != nil {
				return fmt.Errorf("declare retry queue: %w", err)
			}
		}
		if len(q.RetryDelays) > 0 {
			if _, err := ch.QueueDeclare(DLQName(q.Name), true, false, false, false, nil); err != nil {
				return fmt.Errorf("declare dlq: %w", err)
			}
		}
	}
	return nil
}

// DeclareOnce opens a channel, declares the queues, and closes it (for publish-only topology such as delay queues).
func DeclareOnce(c *Conn, queues ...Queue) error {
	ch, err := c.Channel()
	if err != nil {
		return err
	}
	defer ch.Close()
	return Declare(ch, queues...)
}
