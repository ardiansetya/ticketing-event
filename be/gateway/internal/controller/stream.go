package controller

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"github.com/gin-gonic/gin"
	"tiketku/gateway/internal/service"
	"tiketku/pkg/httpx"
)

const heartbeat = 15 * time.Second

var errOrderNotFound = errors.New("order not found")

type StreamController struct {
	orderURL string
	hub      *service.Hub
	http     *http.Client
	log      *slog.Logger
}

func NewStreamController(orderURL string, hub *service.Hub, log *slog.Logger) *StreamController {
	return &StreamController{orderURL: orderURL, hub: hub, http: &http.Client{Timeout: 3 * time.Second}, log: log}
}

// Orders streams the order as SSE: a snapshot on connect, then the full order JSON each time an
// order.* event for it arrives. It closes once the order reaches a terminal status.
func (h *StreamController) Orders(c *gin.Context) {
	ctx := c.Request.Context()
	userID, orderID := c.GetHeader(httpx.HeaderUserID), c.Param("id")

	ticks, unsubscribe := h.hub.Subscribe(orderID) // before the first fetch, so no change slips between
	defer unsubscribe()
	body, terminal, err := h.fetch(ctx, userID, orderID)
	if errors.Is(err, errOrderNotFound) {
		httpx.Fail(c, http.StatusNotFound, "ORDER_NOT_FOUND", "Pesanan tidak ditemukan")
		return
	}
	if err != nil {
		h.log.ErrorContext(ctx, "sse snapshot", "err", err)
		httpx.Fail(c, http.StatusBadGateway, "UPSTREAM_UNAVAILABLE", "Layanan sedang tidak tersedia, coba lagi")
		return
	}

	w := c.Writer
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	send := func(b []byte) {
		fmt.Fprintf(w, "event: order\ndata: %s\n\n", b)
		w.Flush()
	}
	send(body)

	ping := time.NewTicker(heartbeat)
	defer ping.Stop()
	for !terminal {
		select {
		case <-ctx.Done():
			return
		case <-ping.C:
			fmt.Fprint(w, ": ping\n\n")
			w.Flush()
		case <-ticks:
		}
		// Refetch on every tick and heartbeat: events only say "something changed", and the
		// heartbeat refetch covers an event lost while the gateway's queue was reconnecting.
		next, done, err := h.fetch(ctx, userID, orderID)
		if err != nil {
			h.log.WarnContext(ctx, "sse refetch", "err", err)
			continue
		}
		if !bytes.Equal(next, body) {
			body, terminal = next, done
			send(body)
		}
	}
}

func (h *StreamController) fetch(ctx context.Context, userID, orderID string) ([]byte, bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, h.orderURL+"/orders/"+url.PathEscape(orderID), nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set(httpx.HeaderUserID, userID)
	req.Header.Set(httpx.HeaderUserRole, "buyer")
	res, err := h.http.Do(req)
	if err != nil {
		return nil, false, fmt.Errorf("get order: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound {
		return nil, false, errOrderNotFound
	}
	if res.StatusCode != http.StatusOK {
		return nil, false, fmt.Errorf("get order: status %d", res.StatusCode)
	}
	body, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, false, fmt.Errorf("read order: %w", err)
	}
	var o struct {
		Status string `json:"status"`
	}
	if err := json.Unmarshal(body, &o); err != nil {
		return nil, false, fmt.Errorf("decode order: %w", err)
	}
	return bytes.TrimSpace(body), o.Status == "PAID" || o.Status == "EXPIRED" || o.Status == "FAILED", nil
}
