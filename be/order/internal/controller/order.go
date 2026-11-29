package controller

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	"tiketku/order/internal/dto"
	"tiketku/order/internal/service"
	"tiketku/pkg/httpx"
)

const maxIdempotencyKeyLen = 128

type OrderController struct {
	svc *service.OrderService
	log *slog.Logger
}

func NewOrderController(svc *service.OrderService, log *slog.Logger) *OrderController {
	return &OrderController{svc: svc, log: log}
}

func (h *OrderController) Create(c *gin.Context) {
	key := c.GetHeader("Idempotency-Key")
	if key == "" || len(key) > maxIdempotencyKeyLen {
		httpx.Fail(c, http.StatusBadRequest, "IDEMPOTENCY_KEY_REQUIRED", "Header Idempotency-Key wajib diisi")
		return
	}
	var req dto.CreateOrderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, http.StatusBadRequest, "VALIDATION_ERROR", "event_id wajib diisi dan jumlah tiket 1 sampai 4")
		return
	}
	id, err := h.svc.Create(c.Request.Context(), c.GetHeader(httpx.HeaderUserID), key, req)
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(http.StatusAccepted, dto.CreatedOrder{OrderID: id})
}

func (h *OrderController) List(c *gin.Context) {
	orders, err := h.svc.List(c.Request.Context(), c.GetHeader(httpx.HeaderUserID))
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, orders)
}

func (h *OrderController) Get(c *gin.Context) {
	o, err := h.svc.Get(c.Request.Context(), c.GetHeader(httpx.HeaderUserID), c.Param("id"))
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, o)
}

func (h *OrderController) fail(c *gin.Context, err error) {
	switch {
	case errors.Is(err, service.ErrNotFound):
		httpx.Fail(c, http.StatusNotFound, "ORDER_NOT_FOUND", "Pesanan tidak ditemukan")
	case errors.Is(err, service.ErrEventNotFound):
		httpx.Fail(c, http.StatusNotFound, "EVENT_NOT_FOUND", "Event tidak ditemukan")
	case errors.Is(err, service.ErrStockNotEnough):
		httpx.Fail(c, http.StatusConflict, "STOCK_NOT_ENOUGH", "Sisa kuota tidak cukup")
	case errors.Is(err, service.ErrIdempotencyConflict):
		httpx.Fail(c, http.StatusConflict, "IDEMPOTENCY_KEY_CONFLICT", "Idempotency-Key sudah dipakai")
	default:
		h.log.ErrorContext(c.Request.Context(), "order request failed", "err", err)
		httpx.Fail(c, http.StatusInternalServerError, "INTERNAL", "Terjadi kesalahan di server")
	}
}
