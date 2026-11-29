// Package testkit starts throwaway Postgres, Redis, RabbitMQ and Mailpit containers for integration
// tests (testcontainers). Tests skip when Docker is unavailable; `go test -short` skips them too.
package testkit

import (
	"context"
	"io/fs"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
	"gorm.io/gorm"
	"tiketku/pkg/broker"
	"tiketku/pkg/db"
)

func skip(t *testing.T) {
	t.Helper()
	if testing.Short() {
		t.Skip("integration test (needs Docker); run without -short")
	}
	testcontainers.SkipIfProviderIsNotHealthy(t)
}

func Log() *slog.Logger {
	return slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))
}

// Postgres starts Postgres 17 and applies `migrations` (an FS with db/migrations/*.sql).
func Postgres(t *testing.T, migrations fs.FS) *gorm.DB {
	t.Helper()
	skip(t)
	ctx := context.Background()
	ctr, err := postgres.Run(ctx, "postgres:17-alpine", postgres.BasicWaitStrategies())
	testcontainers.CleanupContainer(t, ctr)
	if err != nil {
		t.Fatalf("start postgres: %v", err)
	}
	dsn, err := ctr.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	gdb, err := db.Open(dsn, migrations)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	return gdb
}

// Redis returns host:port of a fresh Redis 7.
func Redis(t *testing.T) string {
	t.Helper()
	return endpoint(t, "redis:7-alpine", "6379/tcp", wait.ForLog("Ready to accept connections"), nil)
}

// RabbitMQ returns an AMQP URL for a fresh RabbitMQ 4 broker.
func RabbitMQ(t *testing.T) string {
	t.Helper()
	return "amqp://guest:guest@" + endpoint(t, "rabbitmq:4-alpine", "5672/tcp", wait.ForLog("Server startup complete").WithStartupTimeout(2*time.Minute), nil) + "/"
}

// Broker dials a fresh RabbitMQ and closes the connection when the test ends.
func Broker(t *testing.T) *broker.Conn {
	t.Helper()
	conn, err := broker.Dial(context.Background(), RabbitMQ(t), Log())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

// Mailpit returns (smtp host:port, http base URL). The container can be stopped via the returned func.
func Mailpit(t *testing.T) (smtpAddr, apiURL string, ctr testcontainers.Container) {
	t.Helper()
	skip(t)
	ctx := context.Background()
	c, err := testcontainers.Run(ctx, "axllent/mailpit:latest",
		testcontainers.WithExposedPorts("1025/tcp", "8025/tcp"),
		testcontainers.WithWaitStrategy(wait.ForListeningPort("1025/tcp"), wait.ForListeningPort("8025/tcp")))
	testcontainers.CleanupContainer(t, c)
	if err != nil {
		t.Fatalf("start mailpit: %v", err)
	}
	smtpAddr, err = c.PortEndpoint(ctx, "1025/tcp", "")
	if err != nil {
		t.Fatal(err)
	}
	api, err := c.PortEndpoint(ctx, "8025/tcp", "http")
	if err != nil {
		t.Fatal(err)
	}
	return smtpAddr, api, c
}

func endpoint(t *testing.T, image, port string, strategy wait.Strategy, env map[string]string) string {
	t.Helper()
	skip(t)
	ctx := context.Background()
	ctr, err := testcontainers.Run(ctx, image,
		testcontainers.WithExposedPorts(port),
		testcontainers.WithEnv(env),
		testcontainers.WithWaitStrategy(strategy, wait.ForListeningPort(port)))
	testcontainers.CleanupContainer(t, ctr)
	if err != nil {
		t.Fatalf("start %s: %v", image, err)
	}
	ep, err := ctr.PortEndpoint(ctx, port, "")
	if err != nil {
		t.Fatal(err)
	}
	return ep
}

// Eventually polls cond every 50ms until it holds or timeout passes.
func Eventually(t *testing.T, timeout time.Duration, cond func() bool, msg string) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("timed out after %s: %s", timeout, msg)
}
