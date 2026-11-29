package main

import (
	"context"
	"os"
	"os/signal"
	"sync"
	"syscall"

	"tiketku/notification"
	"tiketku/notification/internal/client"
	"tiketku/notification/internal/config"
	"tiketku/notification/internal/consumer"
	"tiketku/notification/internal/repository"
	"tiketku/notification/internal/service"
	"tiketku/pkg/broker"
	"tiketku/pkg/db"
	"tiketku/pkg/httpx"
	"tiketku/pkg/logger"
)

func main() {
	log := logger.New("notification")
	cfg, err := config.Load()
	if err != nil {
		log.Error("config", "err", err)
		os.Exit(1)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	gdb, err := db.Open(cfg.DatabaseURL, notification.Migrations)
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

	pub := broker.NewPublisher(conn)
	svc := service.NewNotificationService(repository.NewNotificationRepository(gdb),
		client.New(cfg.AuthURL, cfg.EventURL), pub, cfg.SMTPAddr, cfg.MailFrom, log)
	var wg sync.WaitGroup
	wg.Go(func() {
		broker.NewConsumer(conn, pub, log).Run(ctx, consumer.OrderPaidQueue(cfg.RetryDelays), consumer.OrderPaid(svc))
	})

	if err := httpx.Run(ctx, log, cfg.Addr, httpx.New(log)); err != nil { // /healthz only
		log.Error("http", "err", err)
		stop()
	}
	wg.Wait()
}
