package model

import "time"

const (
	StatusProcessing = "PROCESSING"
	StatusSucceeded  = "SUCCEEDED"
	StatusFailed     = "FAILED"
)

type Payment struct {
	ID           string
	OrderID      string
	Amount       int64
	Status       string
	SimulateFail bool
	CreatedAt    time.Time
}
