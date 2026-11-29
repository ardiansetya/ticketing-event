package config

import (
	"fmt"
	"time"

	"github.com/kelseyhightower/envconfig"
	"tiketku/pkg/jwtx"
)

type Config struct {
	Addr        string `envconfig:"ADDR" default:":8080"`
	DatabaseURL string `envconfig:"DATABASE_URL" required:"true"`
	JWTSecret   string `envconfig:"JWT_SECRET" required:"true"`
	// The refresh cookie's Path is what the browser sees (the gateway's /api prefix included).
	CookiePath string `envconfig:"REFRESH_COOKIE_PATH" default:"/api/auth"`
	// Secure cookies are fine on http://localhost (browsers treat it as a secure context); keep true.
	CookieSecure bool `envconfig:"REFRESH_COOKIE_SECURE" default:"true"`
	// A rotated refresh token may be replayed this long (concurrent refresh from two tabs) before it counts as theft.
	RefreshReuseGrace time.Duration `envconfig:"REFRESH_REUSE_GRACE" default:"30s"`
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
