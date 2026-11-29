package dto

import "time"

type CreateOrderRequest struct {
	EventID string `json:"event_id" binding:"required,uuid"`
	Qty     int    `json:"qty" binding:"required,min=1,max=4"`
}

type CreatedOrder struct {
	OrderID string `json:"order_id"`
}

type Order struct {
	ID        string    `json:"id"`
	UserID    string    `json:"user_id"`
	EventID   string    `json:"event_id"`
	Qty       int       `json:"qty"`
	Amount    int64     `json:"amount"`
	Status    string    `json:"status"`
	ExpiresAt time.Time `json:"expires_at"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}
