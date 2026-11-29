// Package client calls other services over REST.
package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"tiketku/pkg/httpx"
)

var ErrOrderNotFound = errors.New("order not found")

type Order struct {
	ID     string `json:"id"`
	Amount int64  `json:"amount"`
	Status string `json:"status"`
}

type OrderClient struct {
	base string
	http *http.Client
}

func NewOrderClient(base string) *OrderClient {
	return &OrderClient{base: base, http: &http.Client{Timeout: 3 * time.Second}}
}

// Get fetches the order as the buyer, so the order service's ownership check applies.
func (c *OrderClient) Get(ctx context.Context, userID, orderID string) (Order, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+"/orders/"+url.PathEscape(orderID), nil)
	if err != nil {
		return Order{}, fmt.Errorf("build order request: %w", err)
	}
	req.Header.Set(httpx.HeaderUserID, userID)
	req.Header.Set(httpx.HeaderUserRole, "buyer")
	res, err := c.http.Do(req)
	if err != nil {
		return Order{}, fmt.Errorf("get order: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound {
		return Order{}, ErrOrderNotFound
	}
	if res.StatusCode != http.StatusOK {
		return Order{}, fmt.Errorf("get order: status %d", res.StatusCode)
	}
	var o Order
	if err := json.NewDecoder(res.Body).Decode(&o); err != nil {
		return Order{}, fmt.Errorf("decode order: %w", err)
	}
	return o, nil
}
