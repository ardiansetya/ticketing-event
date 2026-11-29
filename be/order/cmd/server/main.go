package main

import (
	"context"
	"os"
	"os/signal"
	"sync"
	"syscall"

	"github.com/redis/go-redis/v9"
	"tiketku/order"
	"tiketku/order/internal/client"
	"tiketku/order/internal/config"
	"tiketku/order/internal/consumer"
	"tiketku/order/internal/controller"
	"tiketku/order/internal/repository"
	"tiketku/order/internal/router"
	"tiketku/order/internal/service"
	"tiketku/pkg/broker"
	"tiketku/pkg/db"
	"tiketku/pkg/httpx"
	"tiketku/pkg/logger"
)

func main() {
	log := logger.New("order")
	cfg, err := config.Load()
	if err != nil {
		log.Error("config", "err", err)
		os.Exit(1)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	gdb, err := db.Open(cfg.DatabaseURL, order.Migrations)
	if err != nil {
		log.Error("database", "err", err)
		os.Exit(1)
	}
	if sqlDB, err := gdb.DB(); err == nil {
		sqlDB.SetMaxOpenConns(cfg.DBMaxConns)
		sqlDB.SetMaxIdleConns(cfg.DBMaxConns)
	}
	rdb := redis.NewClient(&redis.Options{Addr: cfg.RedisAddr})
	defer rdb.Close()
	conn, err := broker.Dial(ctx, cfg.AMQPURL, log)
	if err != nil {
		log.Error("broker", "err", err)
		os.Exit(1)
	}
	defer conn.Close()
	if err := broker.DeclareOnce(conn, consumer.ExpireDelayQueue(cfg.OrderTTL)); err != nil {
		log.Error("declare delay queue (if ORDER_TTL changed, delete order.expire.delay first)", "err", err)
		os.Exit(1)
	}

	pub := broker.NewPublisher(conn)
	svc := service.NewOrderService(repository.NewOrderRepository(gdb), repository.NewStockStore(rdb),
		client.NewEventClient(cfg.EventURL), cfg.OrderTTL, log)
	cons := broker.NewConsumer(conn, pub, log)

	var wg sync.WaitGroup
	wg.Go(func() { svc.RunRelay(ctx, pub, cfg.RelayInterval) })
	wg.Go(func() { cons.Run(ctx, consumer.PaymentResultQueue, consumer.PaymentResult(svc)) })
	wg.Go(func() { cons.Run(ctx, consumer.ExpireQueue, consumer.Expire(svc)) })

	if err := httpx.Run(ctx, log, cfg.Addr, router.New(log, controller.NewOrderController(svc, log))); err != nil {
		log.Error("http", "err", err)
		stop()
	}
	wg.Wait()
}
