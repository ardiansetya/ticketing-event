package router

import (
	"log/slog"

	"github.com/gin-gonic/gin"
	"tiketku/order/internal/controller"
	"tiketku/pkg/httpx"
)

func New(log *slog.Logger, h *controller.OrderController) *gin.Engine {
	r := httpx.New(log)
	orders := r.Group("/orders", httpx.RequireUser("buyer"))
	orders.POST("", h.Create)
	orders.GET("", h.List)
	orders.GET("/:id", h.Get)
	return r
}
