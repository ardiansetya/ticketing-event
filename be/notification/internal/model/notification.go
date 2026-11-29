package model

import "time"

const (
	StatusSent   = "SENT"
	StatusFailed = "FAILED"
)

type Notification struct {
	ID        string
	OrderID   string
	Channel   string
	Status    string
	Attempts  int
	LastError *string
	CreatedAt time.Time
}
