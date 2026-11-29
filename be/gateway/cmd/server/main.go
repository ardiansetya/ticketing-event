package main

import (
	"context"
	"os"
	"os/signal"
	"sync"
	"syscall"

	"github.com/redis/go-redis/v9"
	"tiketku/gateway/internal/config"
	"tiketku/gateway/internal/consumer"
	"tiketku/gateway/internal/controller"
	"tiketku/gateway/internal/router"
	"tiketku/gateway/internal/service"
	"tiketku/pkg/broker"
	"tiketku/pkg/httpx"
	"tiketku/pkg/logger"
)

func main() {
	log := logger.New("gateway")
	cfg, err := config.Load()
	if err != nil {
		log.Error("config", "err", err)
		os.Exit(1)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	rdb := redis.NewClient(&redis.Options{Addr: cfg.RedisAddr})
	defer rdb.Close()
	conn, err := broker.Dial(ctx, cfg.AMQPURL, log)
	if err != nil {
		log.Error("broker", "err", err)
		os.Exit(1)
	}
	defer conn.Close()

	hub := service.NewHub()
	var wg sync.WaitGroup
	wg.Go(func() {
		broker.NewConsumer(conn, broker.NewPublisher(conn), log).Run(ctx, consumer.OrdersQueue(), consumer.Orders(hub))
	})

	r := router.New(cfg, log, rdb, controller.NewStreamController(cfg.OrderURL, hub, log))
	if err := httpx.Run(ctx, log, cfg.Addr, r); err != nil {
		log.Error("http", "err", err)
		stop()
	}
	wg.Wait()
}
