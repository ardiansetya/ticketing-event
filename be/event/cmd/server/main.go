package main

import (
	"context"
	"os"
	"os/signal"
	"sync"
	"syscall"

	"tiketku/event"
	"tiketku/event/internal/config"
	"tiketku/event/internal/consumer"
	"tiketku/event/internal/controller"
	"tiketku/event/internal/repository"
	"tiketku/event/internal/router"
	"tiketku/event/internal/service"
	"tiketku/pkg/broker"
	"tiketku/pkg/db"
	"tiketku/pkg/httpx"
	"tiketku/pkg/logger"
)

func main() {
	log := logger.New("event")
	cfg, err := config.Load()
	if err != nil {
		log.Error("config", "err", err)
		os.Exit(1)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	gdb, err := db.Open(cfg.DatabaseURL, event.Migrations)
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

	svc := service.NewEventService(repository.NewEventRepository(gdb))
	var wg sync.WaitGroup
	wg.Go(func() {
		broker.NewConsumer(conn, broker.NewPublisher(conn), log).Run(ctx, consumer.StockQueue, consumer.Stock(svc))
	})

	if err := httpx.Run(ctx, log, cfg.Addr, router.New(log, controller.NewEventController(svc, log))); err != nil {
		log.Error("http", "err", err)
		stop()
	}
	wg.Wait() // let the consumer finish its in-flight message before closing the connection
}
