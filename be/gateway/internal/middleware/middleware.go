package middleware

import (
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"tiketku/pkg/httpx"
	"tiketku/pkg/jwtx"
)

// StripIdentity drops identity headers a client might forge; only Auth may set them.
func StripIdentity() gin.HandlerFunc {
	return func(c *gin.Context) {
		for _, h := range []string{httpx.HeaderUserID, httpx.HeaderUserRole, httpx.HeaderUserEmail} {
			c.Request.Header.Del(h)
		}
		c.Next()
	}
}

func CORS(origin string) gin.HandlerFunc {
	return func(c *gin.Context) {
		h := c.Writer.Header()
		h.Set("Access-Control-Allow-Origin", origin)
		h.Set("Access-Control-Allow-Credentials", "true") // the refresh cookie rides on auth requests
		h.Set("Vary", "Origin")
		if c.Request.Method == http.MethodOptions {
			h.Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
			h.Set("Access-Control-Allow-Headers", "Authorization, Content-Type, Idempotency-Key, Accept")
			h.Set("Access-Control-Max-Age", "600")
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}

// Auth verifies the access token and forwards the caller's identity to the upstream service.
// An empty role accepts any signed-in user.
func Auth(secret []byte, role string) gin.HandlerFunc {
	return func(c *gin.Context) {
		token, ok := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
		claims, err := jwtx.Verify(secret, jwtx.Access, token)
		if !ok || err != nil {
			httpx.Fail(c, http.StatusUnauthorized, "UNAUTHORIZED", "Sesi berakhir, silakan masuk lagi")
			return
		}
		if role != "" && claims.Role != role {
			httpx.Fail(c, http.StatusForbidden, "FORBIDDEN", "Akses ditolak")
			return
		}
		c.Request.Header.Set(httpx.HeaderUserID, claims.Subject)
		c.Request.Header.Set(httpx.HeaderUserRole, claims.Role)
		c.Request.Header.Set(httpx.HeaderUserEmail, claims.Email)
		c.Next()
	}
}

// RateLimit is a fixed one-second window per user in Redis. It fails open: a Redis outage must not
// stop ticket sales, and the stock lock still prevents oversell.
func RateLimit(rdb *redis.Client, perSecond int, log *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx := c.Request.Context()
		key := fmt.Sprintf("rl:orders:%s:%d", c.GetHeader(httpx.HeaderUserID), time.Now().Unix())
		n, err := rdb.Incr(ctx, key).Result()
		if err != nil {
			log.WarnContext(ctx, "rate limit unavailable", "err", err)
			c.Next()
			return
		}
		if n == 1 {
			rdb.Expire(ctx, key, 2*time.Second)
		}
		if n > int64(perSecond) {
			c.Header("Retry-After", "1")
			httpx.Fail(c, http.StatusTooManyRequests, "RATE_LIMITED", "Terlalu banyak permintaan, coba lagi sebentar")
			return
		}
		c.Next()
	}
}
