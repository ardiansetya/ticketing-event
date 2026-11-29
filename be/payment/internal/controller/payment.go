package controller

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	"tiketku/payment/internal/dto"
	"tiketku/payment/internal/service"
	"tiketku/pkg/httpx"
)

type PaymentController struct {
	svc *service.PaymentService
	log *slog.Logger
}

func NewPaymentController(svc *service.PaymentService, log *slog.Logger) *PaymentController {
	return &PaymentController{svc: svc, log: log}
}

func (h *PaymentController) Create(c *gin.Context) {
	var req dto.CreatePaymentRequest
	var q dto.PaymentQuery
	if c.ShouldBindJSON(&req) != nil || c.ShouldBindQuery(&q) != nil {
		httpx.Fail(c, http.StatusBadRequest, "VALIDATION_ERROR", "order_id wajib diisi")
		return
	}
	p, err := h.svc.Pay(c.Request.Context(), c.GetHeader(httpx.HeaderUserID), req.OrderID, q.Fail)
	switch {
	case err == nil:
		c.JSON(http.StatusAccepted, p)
	case errors.Is(err, service.ErrOrderNotFound):
		httpx.Fail(c, http.StatusNotFound, "ORDER_NOT_FOUND", "Pesanan tidak ditemukan")
	case errors.Is(err, service.ErrOrderNotPayable):
		httpx.Fail(c, http.StatusConflict, "ORDER_NOT_PAYABLE", "Pesanan ini tidak bisa dibayar")
	default:
		h.log.ErrorContext(c.Request.Context(), "payment request failed", "err", err)
		httpx.Fail(c, http.StatusInternalServerError, "INTERNAL", "Terjadi kesalahan di server")
	}
}
