package router

import (
	"log/slog"

	"github.com/gin-gonic/gin"
	"tiketku/auth/internal/controller"
	"tiketku/pkg/httpx"
)

func New(log *slog.Logger, h *controller.AuthController) *gin.Engine {
	r := httpx.New(log)
	r.POST("/auth/register", h.Register)
	r.POST("/auth/login", h.Login)
	r.POST("/auth/refresh", h.Refresh)
	r.POST("/auth/logout", h.Logout)
	r.GET("/users/:id", h.User) // internal only: the gateway does not route /users
	return r
}
