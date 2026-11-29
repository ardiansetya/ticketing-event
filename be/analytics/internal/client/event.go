// Package client reads event ownership from the event service.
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

type EventClient struct {
	base string
	http *http.Client
}

func NewEventClient(base string) *EventClient {
	return &EventClient{base: base, http: &http.Client{Timeout: 3 * time.Second}}
}

func (c *EventClient) OrganizerID(ctx context.Context, eventID string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+"/events/"+url.PathEscape(eventID), nil)
	if err != nil {
		return "", fmt.Errorf("build event request: %w", err)
	}
	res, err := c.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("get event: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound {
		return "", ErrEventNotFound
	}
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("get event: status %d", res.StatusCode)
	}
	var e struct {
		OrganizerID string `json:"organizer_id"`
	}
	if err := json.NewDecoder(res.Body).Decode(&e); err != nil {
		return "", fmt.Errorf("decode event: %w", err)
	}
	return e.OrganizerID, nil
}
