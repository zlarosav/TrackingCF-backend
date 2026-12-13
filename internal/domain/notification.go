package domain

import "time"

type Notification struct {
	ID        int        `json:"id"`
	Type      string     `json:"type"`
	Message   string     `json:"message"`
	RelatedID *string    `json:"related_id"`
	Link      *string    `json:"link"`
	CreatedAt time.Time  `json:"created_at"`
	ExpiresAt *time.Time `json:"expires_at"`
}

type GlobalBanner struct {
	Message   string `json:"message"`
	Type      string `json:"type"`
	ExpiresAt string `json:"expiresAt"`
}
