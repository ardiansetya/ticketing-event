package router

import (
	"log/slog"

	"github.com/gin-gonic/gin"
	"tiketku/analytics/internal/controller"
	"tiketku/pkg/httpx"
)

func New(log *slog.Logger, h *controller.StatsController) *gin.Engine {
	r := httpx.New(log)
	r.GET("/organizer/stats/:id", httpx.RequireUser("organizer"), h.Get)
	return r
}
