package domain

import "time"

type Submission struct {
	ID             int       `json:"id"`
	UserID         int       `json:"user_id"`
	Platform       string    `json:"platform"`
	ContestID      string    `json:"contest_id"`
	ProblemIndex   string    `json:"problem_index"`
	ProblemName    string    `json:"problem_name"`
	Rating         *int      `json:"rating"`
	Tags           []string  `json:"tags"`
	SubmissionTime time.Time `json:"submission_time"`
	CreatedAt      time.Time `json:"created_at"`
}

type GlobalSubmission struct {
	ID             int       `json:"id"`
	Platform       string    `json:"platform"`
	ContestID      string    `json:"contest_id"`
	ProblemIndex   string    `json:"problem_index"`
	ProblemName    string    `json:"problem_name"`
	Rating         *int      `json:"rating"`
	Tags           []string  `json:"tags"`
	SubmissionTime time.Time `json:"submission_time"`
	Handle         string    `json:"handle"`
	AvatarURL      *string   `json:"avatar_url"`
}

type SubmissionInput struct {
	Platform       string
	ContestID      string
	ProblemIndex   string
	ProblemName    string
	Rating         *int
	Tags           []string
	SubmissionTime time.Time
}

type SubmissionFilter struct {
	RatingMin *int
	RatingMax *int
	DateFrom  string
	DateTo    string
	NoRating  bool
	SortBy    string
	Order     string
	Limit     int
	Offset    int
}

type Pagination struct {
	Total   int  `json:"total"`
	Limit   int  `json:"limit"`
	Offset  int  `json:"offset"`
	HasMore bool `json:"hasMore"`
}
