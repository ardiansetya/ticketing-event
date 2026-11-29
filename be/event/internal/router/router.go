package router

import (
	"log/slog"

	"github.com/gin-gonic/gin"
	"tiketku/event/internal/controller"
	"tiketku/pkg/httpx"
)

func New(log *slog.Logger, h *controller.EventController) *gin.Engine {
	r := httpx.New(log)
	r.GET("/events", h.List)
	r.GET("/events/:id", h.Get)
	r.POST("/events", httpx.RequireUser("organizer"), h.Create)
	r.PUT("/events/:id", httpx.RequireUser("organizer"), h.Update)
	r.DELETE("/events/:id", httpx.RequireUser("organizer"), h.Delete)
	return r
}
