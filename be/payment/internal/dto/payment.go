package dto

import "time"

type CreatePaymentRequest struct {
	OrderID string `json:"order_id" binding:"required,uuid"`
}

type PaymentQuery struct {
	Fail bool `form:"fail"`
}

type Payment struct {
	ID        string    `json:"id"`
	OrderID   string    `json:"order_id"`
	Amount    int64     `json:"amount"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
}
