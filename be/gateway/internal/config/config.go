package config

import (
	"fmt"

	"github.com/kelseyhightower/envconfig"
	"tiketku/pkg/jwtx"
)

type Config struct {
	Addr       string `envconfig:"ADDR" default:":8080"`
	JWTSecret  string `envconfig:"JWT_SECRET" required:"true"`
	RedisAddr  string `envconfig:"REDIS_ADDR" required:"true"`
	AMQPURL    string `envconfig:"AMQP_URL" required:"true"`
	AuthURL    string `envconfig:"AUTH_URL" required:"true"`
	EventURL   string `envconfig:"EVENT_URL" required:"true"`
	OrderURL   string `envconfig:"ORDER_URL" required:"true"`
	PaymentURL   string `envconfig:"PAYMENT_URL" required:"true"`
	AnalyticsURL string `envconfig:"ANALYTICS_URL" required:"true"`
	CORSOrigin string `envconfig:"CORS_ORIGIN" default:"http://localhost:3000"`
	// FR-GW-2: requests per second per user on POST /orders.
	OrderRateLimit int `envconfig:"ORDER_RATE_LIMIT" default:"10"`
}

func Load() (Config, error) {
	var c Config
	if err := envconfig.Process("", &c); err != nil {
		return c, fmt.Errorf("load config: %w", err)
	}
	if len(c.JWTSecret) < jwtx.MinSecretLen {
		return c, fmt.Errorf("load config: JWT_SECRET must be at least %d characters", jwtx.MinSecretLen)
	}
	return c, nil
}
