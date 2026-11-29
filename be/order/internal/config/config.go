package config

import (
	"fmt"
	"time"

	"github.com/kelseyhightower/envconfig"
)

type Config struct {
	Addr        string `envconfig:"ADDR" default:":8080"`
	DatabaseURL string `envconfig:"DATABASE_URL" required:"true"`
	AMQPURL     string `envconfig:"AMQP_URL" required:"true"`
	RedisAddr   string `envconfig:"REDIS_ADDR" required:"true"`
	EventURL    string `envconfig:"EVENT_URL" required:"true"`
	// OrderTTL is the payment window. It is baked into order.expire.delay's x-message-ttl, so changing
	// it requires deleting that queue (RabbitMQ refuses to redeclare a queue with different args).
	OrderTTL      time.Duration `envconfig:"ORDER_TTL" default:"10m"`
	RelayInterval time.Duration `envconfig:"RELAY_INTERVAL" default:"200ms"`
	// Every POST /orders touches the DB (idempotency lookup, then the order + outbox insert), so the
	// pool size caps war-time throughput. Keep the sum over services under postgres max_connections.
	DBMaxConns int `envconfig:"DB_MAX_CONNS" default:"20"`
}

func Load() (Config, error) {
	var c Config
	if err := envconfig.Process("", &c); err != nil {
		return c, fmt.Errorf("load config: %w", err)
	}
	return c, nil
}
