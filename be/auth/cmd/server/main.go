package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"tiketku/auth"
	"tiketku/auth/internal/config"
	"tiketku/auth/internal/controller"
	"tiketku/auth/internal/repository"
	"tiketku/auth/internal/router"
	"tiketku/auth/internal/service"
	"tiketku/pkg/db"
	"tiketku/pkg/httpx"
	"tiketku/pkg/logger"
)

func main() {
	log := logger.New("auth")
	cfg, err := config.Load()
	if err != nil {
		log.Error("config", "err", err)
		os.Exit(1)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	gdb, err := db.Open(cfg.DatabaseURL, auth.Migrations)
	if err != nil {
		log.Error("database", "err", err)
		os.Exit(1)
	}
	svc := service.NewAuthService(repository.NewUserRepository(gdb), repository.NewRefreshTokenRepository(gdb), cfg.JWTSecret, cfg.RefreshReuseGrace)
	r := router.New(log, controller.NewAuthController(svc, log, cfg.CookiePath, cfg.CookieSecure))
	if err := httpx.Run(ctx, log, cfg.Addr, r); err != nil {
		log.Error("http", "err", err)
		os.Exit(1)
	}
}
