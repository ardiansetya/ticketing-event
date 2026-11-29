package model

import "time"

type OrderFact struct {
	OrderID   string `gorm:"primaryKey"`
	EventID   string
	Qty       int
	Amount    int64
	Status    string
	UpdatedAt time.Time
}

type EmailFact struct {
	OrderID string `gorm:"primaryKey"`
	EventID string
	SentAt  time.Time
}

// StatusTotal is one row of the per-status aggregate.
type StatusTotal struct {
	Status string
	Orders int
	Qty    int
	Amount int64
}
