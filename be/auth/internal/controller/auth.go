package controller

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	"tiketku/auth/internal/dto"
	"tiketku/auth/internal/service"
	"tiketku/pkg/httpx"
)

type AuthController struct {
	svc *service.AuthService
	log *slog.Logger
}

func NewAuthController(svc *service.AuthService, log *slog.Logger) *AuthController {
	return &AuthController{svc: svc, log: log}
}

func (h *AuthController) Register(c *gin.Context) {
	var req dto.RegisterRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, http.StatusBadRequest, "VALIDATION_ERROR", "Email valid, password minimal 8 karakter, dan role wajib diisi")
		return
	}
	s, err := h.svc.Register(c.Request.Context(), req)
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(http.StatusCreated, s)
}

func (h *AuthController) Login(c *gin.Context) {
	var req dto.LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, http.StatusBadRequest, "VALIDATION_ERROR", "Email dan password wajib diisi")
		return
	}
	s, err := h.svc.Login(c.Request.Context(), req)
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, s)
}

func (h *AuthController) Refresh(c *gin.Context) {
	var req dto.RefreshRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, http.StatusBadRequest, "VALIDATION_ERROR", "refresh_token wajib diisi")
		return
	}
	s, err := h.svc.Refresh(c.Request.Context(), req)
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, s)
}

// User is internal (notification service looks up the buyer's email).
func (h *AuthController) User(c *gin.Context) {
	u, err := h.svc.User(c.Request.Context(), c.Param("id"))
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, u)
}

func (h *AuthController) fail(c *gin.Context, err error) {
	switch {
	case errors.Is(err, service.ErrEmailTaken):
		httpx.Fail(c, http.StatusConflict, "EMAIL_TAKEN", "Email sudah terdaftar")
	case errors.Is(err, service.ErrInvalidCredentials):
		httpx.Fail(c, http.StatusUnauthorized, "INVALID_CREDENTIALS", "Email atau password salah")
	case errors.Is(err, service.ErrInvalidRefresh):
		httpx.Fail(c, http.StatusUnauthorized, "INVALID_REFRESH_TOKEN", "Sesi berakhir, silakan masuk lagi")
	case errors.Is(err, service.ErrUserNotFound):
		httpx.Fail(c, http.StatusNotFound, "USER_NOT_FOUND", "User tidak ditemukan")
	default:
		h.log.ErrorContext(c.Request.Context(), "auth request failed", "err", err)
		httpx.Fail(c, http.StatusInternalServerError, "INTERNAL", "Terjadi kesalahan di server")
	}
}
