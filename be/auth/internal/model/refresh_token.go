package model

import "time"

type RefreshToken struct {
	ID        string // JWT jti
	UserID    string
	ExpiresAt time.Time
	RevokedAt *time.Time
	RotatedAt *time.Time // set when revoked by rotation (not by logout)
	CreatedAt time.Time
}
