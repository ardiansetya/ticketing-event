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
)

var ErrEventNotFound = errors.New("event not found")

type Event struct {
	ID        string    `json:"id"`
	Price     int64     `json:"price"`
	Remaining int       `json:"remaining"`
	StartsAt  time.Time `json:"starts_at"`
}

type EventClient struct {
	base string
	http *http.Client
}

func NewEventClient(base string) *EventClient {
	return &EventClient{base: base, http: &http.Client{Timeout: 3 * time.Second}}
}

func (c *EventClient) Get(ctx context.Context, id string) (Event, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+"/events/"+url.PathEscape(id), nil)
	if err != nil {
		return Event{}, fmt.Errorf("build event request: %w", err)
	}
	res, err := c.http.Do(req)
	if err != nil {
		return Event{}, fmt.Errorf("get event: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound {
		return Event{}, ErrEventNotFound
	}
	if res.StatusCode != http.StatusOK {
		return Event{}, fmt.Errorf("get event: status %d", res.StatusCode)
	}
	var e Event
	if err := json.NewDecoder(res.Body).Decode(&e); err != nil {
		return Event{}, fmt.Errorf("decode event: %w", err)
	}
	return e, nil
}
