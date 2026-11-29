package dto

import "time"

type ListQuery struct {
	Page  int `form:"page,default=1" binding:"min=1"`
	Limit int `form:"limit,default=12" binding:"min=1,max=50"`
}

type CreateEventRequest struct {
	Name     string    `json:"name" binding:"required,min=3,max=200"`
	Venue    string    `json:"venue" binding:"required,min=3,max=200"`
	StartsAt time.Time `json:"starts_at" binding:"required"`
	Price    int64     `json:"price" binding:"min=0"`
	Quota    int       `json:"quota" binding:"required,min=1,max=100000"`
}

// UpdateEventRequest replaces every editable field (PUT semantics).
type UpdateEventRequest = CreateEventRequest

type Event struct {
	ID          string    `json:"id"`
	OrganizerID string    `json:"organizer_id"`
	Name        string    `json:"name"`
	Venue       string    `json:"venue"`
	StartsAt    time.Time `json:"starts_at"`
	Price       int64     `json:"price"`
	Quota       int       `json:"quota"`
	Remaining   int       `json:"remaining"`
	CreatedAt   time.Time `json:"created_at"`
}

type EventPage struct {
	Items []Event `json:"items"`
	Page  int     `json:"page"`
	Limit int     `json:"limit"`
	Total int64   `json:"total"`
}
