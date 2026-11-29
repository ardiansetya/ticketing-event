package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"tiketku/payment"
	"tiketku/payment/internal/client"
	"tiketku/payment/internal/config"
	"tiketku/payment/internal/controller"
	"tiketku/payment/internal/repository"
	"tiketku/payment/internal/router"
	"tiketku/payment/internal/service"
	"tiketku/pkg/broker"
	"tiketku/pkg/db"
	"tiketku/pkg/httpx"
	"tiketku/pkg/logger"
)

func main() {
	log := logger.New("payment")
	cfg, err := config.Load()
	if err != nil {
		log.Error("config", "err", err)
		os.Exit(1)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	gdb, err := db.Open(cfg.DatabaseURL, payment.Migrations)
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
	// Declare the exchange so payment.* is never published into the void on a fresh broker.
	if err := broker.DeclareOnce(conn); err != nil {
		log.Error("declare exchange", "err", err)
		os.Exit(1)
	}

	svc := service.NewPaymentService(ctx, repository.NewPaymentRepository(gdb), client.NewOrderClient(cfg.OrderURL), broker.NewPublisher(conn), log)
	if err := svc.Resume(ctx); err != nil {
		log.Error("resume payments", "err", err)
	}
	if err := httpx.Run(ctx, log, cfg.Addr, router.New(log, controller.NewPaymentController(svc, log))); err != nil {
		log.Error("http", "err", err)
		os.Exit(1)
	}
}
