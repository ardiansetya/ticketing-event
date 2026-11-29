// Package broker wraps amqp091-go: a self-healing connection, a confirming publisher, topology
// declaration, and a manual-ack consumer with tiered retry queues and a DLQ.
// Services must publish and consume only through this package (CLAUDE.md rule 3).
package broker

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

// Conn keeps one AMQP connection alive, redialing with backoff when the broker drops it.
type Conn struct {
	url    string
	log    *slog.Logger
	mu     sync.RWMutex
	conn   *amqp.Connection
	closed chan struct{}
}

// Dial blocks until the first connection succeeds or ctx ends.
func Dial(ctx context.Context, url string, log *slog.Logger) (*Conn, error) {
	c := &Conn{url: url, log: log, closed: make(chan struct{})}
	if err := c.connect(ctx); err != nil {
		return nil, err
	}
	go c.watch()
	return c, nil
}

func (c *Conn) connect(ctx context.Context) error {
	backoff := 500 * time.Millisecond
	for {
		conn, err := amqp.Dial(c.url)
		if err == nil {
			c.mu.Lock()
			c.conn = conn
			c.mu.Unlock()
			c.log.Info("amqp connected")
			return nil
		}
		c.log.Warn("amqp dial failed", "err", err, "retry_in", backoff.String())
		select {
		case <-ctx.Done():
			return fmt.Errorf("amqp dial: %w", ctx.Err())
		case <-c.closed:
			return errors.New("amqp dial: connection closed")
		case <-time.After(backoff):
		}
		backoff = min(backoff*2, 10*time.Second)
	}
}

func (c *Conn) watch() {
	for {
		c.mu.RLock()
		conn := c.conn
		c.mu.RUnlock()
		err, ok := <-conn.NotifyClose(make(chan *amqp.Error, 1))
		select {
		case <-c.closed:
			return
		default:
		}
		c.log.Warn("amqp connection lost, reconnecting", "err", err, "graceful", !ok)
		if c.connect(context.Background()) != nil {
			return
		}
	}
}

// Channel opens a channel on the current connection. Callers reopen after errors; the connection
// itself is restored in the background.
func (c *Conn) Channel() (*amqp.Channel, error) {
	c.mu.RLock()
	conn := c.conn
	c.mu.RUnlock()
	ch, err := conn.Channel()
	if err != nil {
		return nil, fmt.Errorf("open channel: %w", err)
	}
	return ch, nil
}

func (c *Conn) Close() error {
	close(c.closed)
	c.mu.RLock()
	defer c.mu.RUnlock()
	if err := c.conn.Close(); err != nil && !errors.Is(err, amqp.ErrClosed) {
		return fmt.Errorf("close amqp: %w", err)
	}
	return nil
}
