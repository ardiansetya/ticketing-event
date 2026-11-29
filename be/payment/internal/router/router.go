package router

import (
	"log/slog"

	"github.com/gin-gonic/gin"
	"tiketku/payment/internal/controller"
	"tiketku/pkg/httpx"
)

func New(log *slog.Logger, h *controller.PaymentController) *gin.Engine {
	r := httpx.New(log)
	r.POST("/payments", httpx.RequireUser("buyer"), h.Create)
	return r
}
