package main

import (
	"context"
	"os"
	"os/signal"
	"sync"
	"syscall"

	"tiketku/analytics"
	"tiketku/analytics/internal/client"
	"tiketku/analytics/internal/config"
	"tiketku/analytics/internal/consumer"
	"tiketku/analytics/internal/controller"
	"tiketku/analytics/internal/repository"
	"tiketku/analytics/internal/router"
	"tiketku/analytics/internal/service"
	"tiketku/pkg/broker"
	"tiketku/pkg/db"
	"tiketku/pkg/httpx"
	"tiketku/pkg/logger"
)

func main() {
	log := logger.New("analytics")
	cfg, err := config.Load()
	if err != nil {
		log.Error("config", "err", err)
		os.Exit(1)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	gdb, err := db.Open(cfg.DatabaseURL, analytics.Migrations)
	if err != nil {
		log.Error("database", "err", err)
		os.Exit(1)
	}
	conn, err := broker.Dial(ctx, cfg.AMQPURL, log)
	if err != nil {
		log.Error("broker", "err", err)
		os.Exit(1)
	}
	defer conn.Close()

	svc := service.NewAnalyticsService(repository.NewFactsRepository(gdb), client.NewEventClient(cfg.EventURL))
	cons := broker.NewConsumer(conn, broker.NewPublisher(conn), log)
	var wg sync.WaitGroup
	wg.Go(func() { cons.Run(ctx, consumer.OrderQueue, consumer.Order(svc)) })
	wg.Go(func() { cons.Run(ctx, consumer.NotificationQueue, consumer.Notification(svc)) })

	if err := httpx.Run(ctx, log, cfg.Addr, router.New(log, controller.NewStatsController(svc, log))); err != nil {
		log.Error("http", "err", err)
		stop()
	}
	wg.Wait()
}
