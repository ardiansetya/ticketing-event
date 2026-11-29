package model

import "time"

type Event struct {
	ID          string
	OrganizerID string
	Name        string
	Venue       string
	StartsAt    time.Time
	Price       int64
	Quota       int
	Remaining   int
	CreatedAt   time.Time
}
