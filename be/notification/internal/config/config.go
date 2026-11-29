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
	AuthURL     string `envconfig:"AUTH_URL" required:"true"`
	EventURL    string `envconfig:"EVENT_URL" required:"true"`
	SMTPAddr    string `envconfig:"SMTP_ADDR" required:"true"`
	MailFrom    string `envconfig:"MAIL_FROM" default:"tiket@tiketku.test"`
	// Baked into the retry queues' TTLs; changing it requires deleting notification.order_paid.retry.*.
	RetryDelays []time.Duration `envconfig:"RETRY_DELAYS" default:"5s,30s,2m"`
}

func Load() (Config, error) {
	var c Config
	if err := envconfig.Process("", &c); err != nil {
		return c, fmt.Errorf("load config: %w", err)
	}
	return c, nil
}
