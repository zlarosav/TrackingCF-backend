package domain

import "time"

type Admin struct {
	ID           int       `json:"id"`
	Username     string    `json:"username"`
	PasswordHash string    `json:"-"`
	CreatedAt    time.Time `json:"created_at"`
}

type TrackResult struct {
	Handle         string  `json:"handle"`
	NewSubmissions int     `json:"newSubmissions"`
	Error          *string `json:"error"`
}
