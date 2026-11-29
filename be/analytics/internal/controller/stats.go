package controller

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	"tiketku/analytics/internal/service"
	"tiketku/pkg/httpx"
)

type StatsController struct {
	svc *service.AnalyticsService
	log *slog.Logger
}

func NewStatsController(svc *service.AnalyticsService, log *slog.Logger) *StatsController {
	return &StatsController{svc: svc, log: log}
}

func (h *StatsController) Get(c *gin.Context) {
	stats, err := h.svc.Stats(c.Request.Context(), c.GetHeader(httpx.HeaderUserID), c.Param("id"))
	switch {
	case err == nil:
		c.JSON(http.StatusOK, stats)
	case errors.Is(err, service.ErrNotFound):
		httpx.Fail(c, http.StatusNotFound, "EVENT_NOT_FOUND", "Event tidak ditemukan")
	default:
		h.log.ErrorContext(c.Request.Context(), "stats request failed", "err", err)
		httpx.Fail(c, http.StatusInternalServerError, "INTERNAL", "Terjadi kesalahan di server")
	}
}
