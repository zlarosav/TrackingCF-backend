package domain

import (
	"encoding/json"
	"time"
)

type PlatformHandles struct {
	LeetCodeHandle *string `json:"leetcodeHandle"`
	AtCoderHandle  *string `json:"atcoderHandle"`
	CodeChefHandle *string `json:"codechefHandle"`
}

type User struct {
	ID                 int             `json:"id"`
	Handle             string          `json:"handle"`
	LeetCodeHandle     *string         `json:"leetcode_handle"`
	AtCoderHandle      *string         `json:"atcoder_handle"`
	CodeChefHandle     *string         `json:"codechef_handle"`
	AvatarURL          *string         `json:"avatar_url"`
	Rating             *int            `json:"rating"`
	Rank               *string         `json:"rank"`
	LastSubmissionTime *time.Time      `json:"last_submission_time"`
	CurrentStreak      int             `json:"current_streak"`
	LastStreakDate     *string         `json:"last_streak_date"`
	RatingHistory      json.RawMessage `json:"rating_history"`
	Enabled            bool            `json:"enabled"`
	IsHidden           bool            `json:"is_hidden"`
	CreatedAt          time.Time             `json:"created_at"`
	LastUpdated        time.Time             `json:"last_updated"`
	StreakActive       bool                  `json:"streak_active"`
	CFVerified         bool                  `json:"cf_verified"`
	AccountProfile     *PublicAccountProfile `json:"account_profile,omitempty"`
	PublicHandles      []AccountHandle       `json:"public_handles,omitempty"`
}

type LeaderboardUser struct {
	ID               int             `json:"id"`
	Handle           string          `json:"handle"`
	AccountUsername  *string         `json:"account_username,omitempty"`
	AvatarURL        *string         `json:"avatar_url"`
	Rating           *int            `json:"rating"`
	Rank             *string         `json:"rank"`
	LastUpdated      time.Time       `json:"last_updated"`
	CurrentStreak    int             `json:"current_streak"`
	LastStreakDate   *string         `json:"last_streak_date"`
	StreakActive     bool            `json:"streak_active"`
	CFVerified       bool            `json:"cf_verified"`
	VerifiedHandles  map[string]bool `json:"verified_handles,omitempty"`
	TotalSubmissions int             `json:"total_submissions"`
	CountNoRating    int       `json:"count_no_rating"`
	Count800_900     int       `json:"count_800_900"`
	Count1000        int       `json:"count_1000"`
	Count1100        int       `json:"count_1100"`
	Count1200Plus    int       `json:"count_1200_plus"`
	TotalScore       int       `json:"total_score"`
}

type UserCard struct {
	Handle          string       `json:"handle"`
	AccountUsername *string      `json:"account_username,omitempty"`
	AvatarURL       *string      `json:"avatar_url"`
	Rating        *int         `json:"rating"`
	Rank          *string      `json:"rank"`
	CurrentStreak int          `json:"current_streak"`
	StreakActive  bool         `json:"streak_active"`
	Last7Days     []DailyCount `json:"last7Days"`
}

type AdminUserItem struct {
	ID             int       `json:"id"`
	Handle         string    `json:"handle"`
	LeetCodeHandle *string   `json:"leetcode_handle"`
	AtCoderHandle  *string   `json:"atcoder_handle"`
	CodeChefHandle *string   `json:"codechef_handle"`
	IsHidden       bool      `json:"is_hidden"`
	Enabled        bool      `json:"enabled"`
	LastUpdated    time.Time `json:"last_updated"`
}

type UserStatusSummary struct {
	Total    int `json:"total"`
	Enabled  int `json:"enabled"`
	Disabled int `json:"disabled"`
	Hidden   int `json:"hidden"`
	Visible  int `json:"visible"`
}

type DisabledUserItem struct {
	ID          int       `json:"id"`
	Handle      string    `json:"handle"`
	IsHidden    bool      `json:"is_hidden"`
	Enabled     bool      `json:"enabled"`
	LastUpdated time.Time `json:"last_updated"`
}

type UserProfileUpdate struct {
	AvatarURL          *string
	Rating             *int
	Rank               *string
	LastSubmissionTime *time.Time
}

type CreateTrackedUserResult struct {
	UserID         int      `json:"userId,omitempty"`
	Handle         string   `json:"handle"`
	LeetCodeHandle *string  `json:"leetcodeHandle"`
	AtCoderHandle  *string  `json:"atcoderHandle"`
	CodeChefHandle *string  `json:"codechefHandle"`
	AvatarURL      *string  `json:"avatarUrl,omitempty"`
	Rating         *int     `json:"rating,omitempty"`
	Rank           *string  `json:"rank"`
	NewSubmissions int      `json:"newSubmissions"`
	TrackError     *string  `json:"trackError,omitempty"`
	Streak         int      `json:"streak"`
	Warnings       []string `json:"warnings"`
}
