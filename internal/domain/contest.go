package domain

import (
	"encoding/json"
	"time"
)

type Contest struct {
	ID                  string          `json:"id"`
	Name                string          `json:"name"`
	Type                *string         `json:"type"`
	Phase               *string         `json:"phase"`
	Frozen              *bool           `json:"frozen"`
	DurationSeconds     *int            `json:"durationSeconds"`
	StartTimeSeconds    *int            `json:"startTimeSeconds"`
	RelativeTimeSeconds *int            `json:"relativeTimeSeconds"`
	Problems            json.RawMessage `json:"problems"`
	Platform            string          `json:"platform"`
	CreatedAt           time.Time       `json:"created_at"`
	UpdatedAt           time.Time       `json:"updated_at"`
}

type ContestInput struct {
	ID                  string
	Name                string
	Type                string
	Phase               string
	Frozen              bool
	DurationSeconds     int
	StartTimeSeconds    int
	RelativeTimeSeconds int
	Platform            string
}

type ContestParticipant struct {
	ID             int     `json:"id"`
	Handle         string  `json:"handle"`
	AvatarURL      *string `json:"avatar_url"`
	Rating         *int    `json:"rating"`
	Rank           *string `json:"rank"`
	CurrentStreak  int     `json:"current_streak"`
	LastStreakDate *string `json:"last_streak_date"`
	StreakActive   bool    `json:"streak_active"`
}

type RecentContest struct {
	Contest
	Participants     []ContestParticipant `json:"participants"`
	ParticipantCount int                  `json:"participantCount"`
}
