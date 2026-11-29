// Package httpx holds the Gin setup shared by every service: request ID, slog access log, recovery,
// the uniform error body, identity headers set by the gateway, and graceful shutdown.
package httpx

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"tiketku/pkg/logger"
	"tiketku/pkg/metrics"
)

// Identity headers. Only the gateway sets them (after verifying the JWT) and it strips any the client sent.
const (
	HeaderRequestID = "X-Request-ID"
	HeaderUserID    = "X-User-ID"
	HeaderUserRole  = "X-User-Role"
	HeaderUserEmail = "X-User-Email"
)

// MetricsAddr serves GET /metrics on its own port, kept off the public one (only Prometheus reaches it).
const MetricsAddr = ":9091"

// New returns gin.New() with request ID, access log + latency metric, recovery and GET /healthz.
func New(log *slog.Logger) *gin.Engine {
	r := gin.New()
	r.Use(requestID(), accessLog(log), gin.CustomRecovery(func(c *gin.Context, err any) {
		log.ErrorContext(c.Request.Context(), "panic", "err", err)
		Fail(c, http.StatusInternalServerError, "INTERNAL", "Terjadi kesalahan di server")
	}))
	r.GET("/healthz", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"status": "ok"}) })
	return r
}

func requestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.GetHeader(HeaderRequestID)
		if id == "" {
			id = uuid.NewString()
			c.Request.Header.Set(HeaderRequestID, id) // forwarded by the gateway proxy
		}
		c.Header(HeaderRequestID, id)
		c.Request = c.Request.WithContext(logger.WithCorrelationID(c.Request.Context(), id))
		c.Next()
	}
}

func accessLog(log *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		if c.Request.URL.Path == "/healthz" || c.Request.URL.Path == "/metrics" {
			return
		}
		elapsed := time.Since(start)
		route := c.FullPath() // the template, e.g. /orders/:id, keeps label cardinality bounded
		if route == "" {
			route = "unmatched"
		}
		metrics.HTTPDuration.WithLabelValues(c.Request.Method, route, strconv.Itoa(c.Writer.Status())).Observe(elapsed.Seconds())
		log.InfoContext(c.Request.Context(), "http",
			"method", c.Request.Method, "path", c.Request.URL.Path, "status", c.Writer.Status(),
			"duration_ms", elapsed.Milliseconds())
	}
}

// Fail writes the PRD error body: {"error":{"code":"...","message":"..."}}.
func Fail(c *gin.Context, status int, code, message string) {
	c.AbortWithStatusJSON(status, gin.H{"error": gin.H{"code": code, "message": message}})
}

// RequireUser rejects requests without gateway identity headers (or with the wrong role, when given).
func RequireUser(role string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.GetHeader(HeaderUserID) == "" {
			Fail(c, http.StatusUnauthorized, "UNAUTHORIZED", "Silakan masuk terlebih dahulu")
			return
		}
		if role != "" && c.GetHeader(HeaderUserRole) != role {
			Fail(c, http.StatusForbidden, "FORBIDDEN", "Akses ditolak")
			return
		}
		c.Next()
	}
}

// Run serves h on addr (and Prometheus metrics on MetricsAddr) until ctx is cancelled, then drains
// in-flight requests.
func Run(ctx context.Context, log *slog.Logger, addr string, h http.Handler) error {
	srv := &http.Server{Addr: addr, Handler: h, ReadHeaderTimeout: 10 * time.Second}
	metricsSrv := &http.Server{Addr: MetricsAddr, Handler: promhttp.Handler(), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		if err := metricsSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Warn("metrics server stopped", "err", err)
		}
	}()
	defer metricsSrv.Close()
	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	log.Info("http listening", "addr", addr, "metrics", MetricsAddr)
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdown); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
