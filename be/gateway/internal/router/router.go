package router

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"tiketku/gateway/internal/config"
	"tiketku/gateway/internal/controller"
	mw "tiketku/gateway/internal/middleware"
	"tiketku/pkg/httpx"
)

func New(cfg config.Config, log *slog.Logger, rdb *redis.Client, stream *controller.StreamController) *gin.Engine {
	r := httpx.New(log)
	r.Use(mw.StripIdentity(), mw.CORS(cfg.CORSOrigin))
	secret := []byte(cfg.JWTSecret)
	buyer, organizer := mw.Auth(secret, "buyer"), mw.Auth(secret, "organizer")
	authSvc, eventSvc := controller.Proxy(cfg.AuthURL, log), controller.Proxy(cfg.EventURL, log)
	orderSvc, paymentSvc := controller.Proxy(cfg.OrderURL, log), controller.Proxy(cfg.PaymentURL, log)

	api := r.Group("/api")
	api.OPTIONS("/*path", func(c *gin.Context) {}) // answered by the CORS middleware

	api.POST("/auth/register", authSvc)
	api.POST("/auth/login", authSvc)
	api.POST("/auth/refresh", authSvc)
	api.POST("/auth/logout", authSvc)

	api.GET("/events", eventSvc)
	api.GET("/events/:id", eventSvc)
	api.POST("/events", organizer, eventSvc)
	api.PUT("/events/:id", organizer, eventSvc)
	api.DELETE("/events/:id", organizer, eventSvc)

	api.POST("/orders", buyer, mw.RateLimit(rdb, cfg.OrderRateLimit, log), orderSvc)
	api.GET("/orders", buyer, orderSvc)
	api.GET("/orders/:id", buyer, orderSvc)

	api.POST("/payments", buyer, paymentSvc)
	api.GET("/stream/orders/:id", buyer, stream.Orders)

	api.GET("/organizer/stats/:id", organizer, controller.Proxy(cfg.AnalyticsURL, log))

	r.NoRoute(func(c *gin.Context) { httpx.Fail(c, http.StatusNotFound, "NOT_FOUND", "Endpoint tidak ditemukan") })
	return r
}
