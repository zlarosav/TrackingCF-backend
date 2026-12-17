package domain

import "time"

type ChatMessage struct {
	Role      string    `json:"role"`
	Message   string    `json:"message"`
	Timestamp time.Time `json:"timestamp"`
}

type ChatReply struct {
	OwnProfileRequested bool             `json:"ownProfileRequested,omitempty"`
	Reply               string           `json:"reply"`
	Suggestions         []string         `json:"suggestions"`
	Practice            *PracticeRequest `json:"practice,omitempty"`
	Resources           []string         `json:"resources,omitempty"`
}

type PracticeRequest struct {
	IncludeResources bool     `json:"includeResources"`
	Tags             []string `json:"tags"`
	Any              bool     `json:"anyTag"`
	Min              int      `json:"minRating"`
	Max              int      `json:"maxRating"`
	Count            int      `json:"count"`
}

type ChatQuota struct {
	Remaining int `json:"remaining"`
	Limit     int `json:"limit"`
}
