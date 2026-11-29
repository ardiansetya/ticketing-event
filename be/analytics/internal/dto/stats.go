package dto

type EventStats struct {
	EventID    string         `json:"event_id"`
	Sold       int            `json:"sold"`    // tickets in PAID orders
	Revenue    int64          `json:"revenue"` // rupiah from PAID orders
	Orders     map[string]int `json:"orders"`  // order count per status
	EmailsSent int            `json:"emails_sent"`
}
