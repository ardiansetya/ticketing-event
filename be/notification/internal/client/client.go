// Package client looks up the buyer (auth) and the event (event) for the e-ticket.
package client

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

type User struct {
	Email string `json:"email"`
}

type Event struct {
	Name     string    `json:"name"`
	Venue    string    `json:"venue"`
	StartsAt time.Time `json:"starts_at"`
}

type Client struct {
	authURL, eventURL string
	http              *http.Client
}

func New(authURL, eventURL string) *Client {
	return &Client{authURL: authURL, eventURL: eventURL, http: &http.Client{Timeout: 3 * time.Second}}
}

func (c *Client) User(ctx context.Context, id string) (User, error) {
	var u User
	return u, c.get(ctx, c.authURL+"/users/"+url.PathEscape(id), &u)
}

func (c *Client) Event(ctx context.Context, id string) (Event, error) {
	var e Event
	return e, c.get(ctx, c.eventURL+"/events/"+url.PathEscape(id), &e)
}

func (c *Client) get(ctx context.Context, u string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	res, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("get %s: %w", u, err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("get %s: status %d", u, res.StatusCode)
	}
	if err := json.NewDecoder(res.Body).Decode(out); err != nil {
		return fmt.Errorf("decode %s: %w", u, err)
	}
	return nil
}
