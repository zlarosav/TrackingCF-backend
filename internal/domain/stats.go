package domain

type UserStats struct {
	TotalScore       int `json:"total_score"`
	TotalSubmissions int `json:"total_submissions"`
	CountNoRating    int `json:"count_no_rating"`
	Count800_900     int `json:"count_800_900"`
	Count1000        int `json:"count_1000"`
	Count1100        int `json:"count_1100"`
	Count1200Plus    int `json:"count_1200_plus"`
}

type RatingDistItem struct {
	Category string `json:"category"`
	Count    int    `json:"count"`
}

type TemporalProgressItem struct {
	Month string `json:"month"`
	Count int    `json:"count"`
}

type TopTagItem struct {
	Tag   string `json:"tag"`
	Count int    `json:"count"`
}

type DetailedStats struct {
	GeneralStats       *UserStats             `json:"generalStats"`
	RatingDistribution []RatingDistItem       `json:"ratingDistribution"`
	TemporalProgress   []TemporalProgressItem `json:"temporalProgress"`
	TopTags            []TopTagItem           `json:"topTags"`
}

type DailyCount struct {
	Date  string `json:"date"`
	Count int    `json:"count"`
}

type PlatformUserSummary struct {
	Handle        string
	Rating        int
	Rank          string
	TotalScore    int
	Count1200Plus int
}

type PlatformStats struct {
	AllUsers         []PlatformUserSummary
	TotalUsers       int
	TotalSubmissions int
	AvgRating        int
}
