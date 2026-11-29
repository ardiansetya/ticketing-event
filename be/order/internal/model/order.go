package model

import "time"

type Status string

const (
	StatusPending  Status = "PENDING"
	StatusReserved Status = "RESERVED"
	StatusPaid     Status = "PAID"
	StatusExpired  Status = "EXPIRED"
	StatusFailed   Status = "FAILED"
)

// transitions is the order state machine. Terminal states have no entry.
var transitions = map[Status][]Status{
	StatusPending:  {StatusReserved, StatusFailed},
	StatusReserved: {StatusPaid, StatusFailed, StatusExpired},
}

func CanTransition(from, to Status) bool {
	for _, s := range transitions[from] {
		if s == to {
			return true
		}
	}
	return false
}

type Order struct {
	ID             string
	UserID         string
	EventID        string
	Qty            int
	Amount         int64
	Status         Status
	IdempotencyKey string
	ExpiresAt      time.Time
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

type Outbox struct {
	ID          string
	AggregateID string
	EventType   string // routing key
	Payload     string `gorm:"type:jsonb"` // full events.Envelope, so retries keep the same event_id
	CreatedAt   time.Time
	PublishedAt *time.Time
}

func (Outbox) TableName() string { return "outbox" }
