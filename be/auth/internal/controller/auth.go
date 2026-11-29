package controller

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	"tiketku/auth/internal/dto"
	"tiketku/auth/internal/service"
	"tiketku/pkg/httpx"
	"tiketku/pkg/jwtx"
)

const refreshCookie = "tiketku_refresh"

type AuthController struct {
	svc          *service.AuthService
	log          *slog.Logger
	cookiePath   string
	cookieSecure bool
}

func NewAuthController(svc *service.AuthService, log *slog.Logger, cookiePath string, cookieSecure bool) *AuthController {
	return &AuthController{svc: svc, log: log, cookiePath: cookiePath, cookieSecure: cookieSecure}
}

func (h *AuthController) Register(c *gin.Context) {
	var req dto.RegisterRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, http.StatusBadRequest, "VALIDATION_ERROR", "Email valid, password minimal 8 karakter, dan role wajib diisi")
		return
	}
	s, err := h.svc.Register(c.Request.Context(), req)
	h.respond(c, http.StatusCreated, s, err)
}

func (h *AuthController) Login(c *gin.Context) {
	var req dto.LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, http.StatusBadRequest, "VALIDATION_ERROR", "Email dan password wajib diisi")
		return
	}
	s, err := h.svc.Login(c.Request.Context(), req)
	h.respond(c, http.StatusOK, s, err)
}

// Refresh reads the refresh token from its httpOnly cookie and rotates it.
func (h *AuthController) Refresh(c *gin.Context) {
	token, err := c.Cookie(refreshCookie)
	if err != nil {
		h.fail(c, service.ErrInvalidRefresh)
		return
	}
	s, err := h.svc.Refresh(c.Request.Context(), token)
	if errors.Is(err, service.ErrInvalidRefresh) {
		h.setCookie(c, "", -1)
	}
	h.respond(c, http.StatusOK, s, err)
}

func (h *AuthController) Logout(c *gin.Context) {
	if token, err := c.Cookie(refreshCookie); err == nil {
		if err := h.svc.Logout(c.Request.Context(), token); err != nil {
			h.fail(c, err)
			return
		}
	}
	h.setCookie(c, "", -1)
	c.Status(http.StatusNoContent)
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

func (h *AuthController) respond(c *gin.Context, status int, s dto.Session, err error) {
	if err != nil {
		h.fail(c, err)
		return
	}
	h.setCookie(c, s.RefreshToken, int(jwtx.RefreshTTL.Seconds()))
	c.JSON(status, s)
}

// setCookie scopes the refresh token to the auth endpoints only; maxAge < 0 deletes it.
func (h *AuthController) setCookie(c *gin.Context, value string, maxAge int) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name: refreshCookie, Value: value, Path: h.cookiePath, MaxAge: maxAge,
		HttpOnly: true, Secure: h.cookieSecure,
		// Strict: localhost:3000 and :8080 are the same site. A frontend on another site would need None.
		SameSite: http.SameSiteStrictMode,
	})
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
