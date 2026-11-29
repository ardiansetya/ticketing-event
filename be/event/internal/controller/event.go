package controller

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	"tiketku/event/internal/dto"
	"tiketku/event/internal/service"
	"tiketku/pkg/httpx"
)

type EventController struct {
	svc *service.EventService
	log *slog.Logger
}

func NewEventController(svc *service.EventService, log *slog.Logger) *EventController {
	return &EventController{svc: svc, log: log}
}

func (h *EventController) List(c *gin.Context) {
	var q dto.ListQuery
	if err := c.ShouldBindQuery(&q); err != nil {
		httpx.Fail(c, http.StatusBadRequest, "VALIDATION_ERROR", "page minimal 1, limit 1 sampai 50")
		return
	}
	page, err := h.svc.List(c.Request.Context(), q)
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, page)
}

func (h *EventController) Get(c *gin.Context) {
	e, err := h.svc.Get(c.Request.Context(), c.Param("id"))
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, e)
}

func (h *EventController) Create(c *gin.Context) {
	var req dto.CreateEventRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, http.StatusBadRequest, "VALIDATION_ERROR", "Nama, venue, tanggal, harga, dan kuota wajib diisi dengan benar")
		return
	}
	e, err := h.svc.Create(c.Request.Context(), c.GetHeader(httpx.HeaderUserID), req)
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(http.StatusCreated, e)
}

func (h *EventController) Update(c *gin.Context) {
	var req dto.UpdateEventRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, http.StatusBadRequest, "VALIDATION_ERROR", "Nama, venue, tanggal, harga, dan kuota wajib diisi dengan benar")
		return
	}
	e, err := h.svc.Update(c.Request.Context(), c.GetHeader(httpx.HeaderUserID), c.Param("id"), req)
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, e)
}

func (h *EventController) Delete(c *gin.Context) {
	if err := h.svc.Delete(c.Request.Context(), c.GetHeader(httpx.HeaderUserID), c.Param("id")); err != nil {
		h.fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *EventController) fail(c *gin.Context, err error) {
	switch {
	case errors.Is(err, service.ErrNotFound):
		httpx.Fail(c, http.StatusNotFound, "EVENT_NOT_FOUND", "Event tidak ditemukan")
	case errors.Is(err, service.ErrPastEvent):
		httpx.Fail(c, http.StatusBadRequest, "VALIDATION_ERROR", "Tanggal harus di masa depan")
	case errors.Is(err, service.ErrForbidden):
		httpx.Fail(c, http.StatusForbidden, "FORBIDDEN", "Kamu bukan pemilik event ini")
	case errors.Is(err, service.ErrQuotaBelowSold):
		httpx.Fail(c, http.StatusConflict, "QUOTA_BELOW_SOLD", "Kuota tidak boleh lebih kecil dari kursi yang sudah terjual")
	case errors.Is(err, service.ErrHasSales):
		httpx.Fail(c, http.StatusConflict, "EVENT_HAS_SALES", "Event yang sudah ada penjualannya tidak bisa dihapus")
	default:
		h.log.ErrorContext(c.Request.Context(), "event request failed", "err", err)
		httpx.Fail(c, http.StatusInternalServerError, "INTERNAL", "Terjadi kesalahan di server")
	}
}
