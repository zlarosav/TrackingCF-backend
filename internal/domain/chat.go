package domain

import "time"

type ChatMessage struct {
	Role      string    `json:"role"`
	Message   string    `json:"message"`
	Timestamp time.Time `json:"timestamp"`
}

type ChatReply struct {
	Reply       string   `json:"reply"`
	Suggestions []string `json:"suggestions"`
}

type ChatQuota struct {
	Remaining int `json:"remaining"`
	Limit     int `json:"limit"`
}
