package atcoder

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/zlarosav/trackingcf-backend/internal/domain"
)

const (
	submissionsAPI = "https://kenkoooo.com/atcoder/atcoder-api/v3/user/submissions"
	problemsAPI    = "https://kenkoooo.com/atcoder/resources/problems.json"
	cacheTTL       = time.Hour
)

type equivalentBand struct {
	Rating int
	Band   string
}

var abcToCFEquivalent = map[string]equivalentBand{
	"A":  {Rating: 800, Band: "700-900"},
	"B":  {Rating: 900, Band: "800-1000"},
	"C":  {Rating: 1100, Band: "1000-1200"},
	"D":  {Rating: 1350, Band: "1200-1500"},
	"E":  {Rating: 1650, Band: "1500-1800"},
	"F":  {Rating: 1900, Band: "1800+"},
	"G":  {Rating: 2100, Band: "2000+"},
	"H":  {Rating: 2300, Band: "2200+"},
	"EX": {Rating: 2400, Band: "2400+"},
}

var abcRegex = regexp.MustCompile(`(?i)^abc\d+$`)

type Client struct {
	httpClient *http.Client
	mu         sync.RWMutex
	cache      map[string]string
	cacheAt    time.Time
}

func NewClient() *Client {
	return &Client{
		httpClient: &http.Client{Timeout: 15 * time.Second},
	}
}

type rawSubmission struct {
	ID          int64  `json:"id"`
	EpochSecond int64  `json:"epoch_second"`
	ProblemID   string `json:"problem_id"`
	ContestID   string `json:"contest_id"`
	Result      string `json:"result"`
}

type rawProblem struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

func GetTaskLevel(problemID string) string {
	if problemID == "" {
		return ""
	}
	parts := strings.Split(problemID, "_")
	upper := strings.ToUpper(parts[len(parts)-1])
	if upper == "EX" {
		return "EX"
	}
	if len(upper) == 1 && upper[0] >= 'A' && upper[0] <= 'H' {
		return upper
	}
	return ""
}

func MapDifficulty(contestID, problemID string) (*int, []string) {
	if !abcRegex.MatchString(contestID) {
		return nil, []string{}
	}
	level := GetTaskLevel(problemID)
	mapped, ok := abcToCFEquivalent[level]
	if !ok {
		return nil, []string{}
	}
	r := mapped.Rating
	return &r, []string{"ATCODER_" + level, "CF_EQ_" + mapped.Band}
}

func (c *Client) loadProblemsMap(ctx context.Context) (map[string]string, error) {
	c.mu.RLock()
	if c.cache != nil && time.Since(c.cacheAt) < cacheTTL {
		m := c.cache
		c.mu.RUnlock()
		return m, nil
	}
	c.mu.RUnlock()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, problemsAPI, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var problems []rawProblem
	if err := json.NewDecoder(resp.Body).Decode(&problems); err != nil {
		return nil, err
	}

	m := make(map[string]string, len(problems))
	for _, p := range problems {
		if p.ID != "" {
			if p.Title != "" {
				m[p.ID] = p.Title
			} else {
				m[p.ID] = p.ID
			}
		}
	}

	c.mu.Lock()
	c.cache = m
	c.cacheAt = time.Now()
	c.mu.Unlock()
	return m, nil
}

func (c *Client) GetUserSubmissions(ctx context.Context, handle string, fromSecond int64) ([]rawSubmission, error) {
	u := fmt.Sprintf("%s?user=%s&from_second=%d", submissionsAPI, handle, fromSecond)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var list []rawSubmission
	if err := json.NewDecoder(resp.Body).Decode(&list); err != nil {
		return nil, err
	}
	return list, nil
}

func (c *Client) NormalizeAcceptedSubmissions(ctx context.Context, handle string, fromSecond int64) ([]domain.SubmissionInput, error) {
	subs, err := c.GetUserSubmissions(ctx, handle, fromSecond)
	if err != nil {
		return nil, err
	}
	problemsMap, err := c.loadProblemsMap(ctx)
	if err != nil {
		problemsMap = map[string]string{}
	}

	bestByProblem := make(map[string]rawSubmission)
	for _, sub := range subs {
		if sub.Result != "AC" || sub.ProblemID == "" {
			continue
		}
		if existing, ok := bestByProblem[sub.ProblemID]; !ok || sub.EpochSecond > existing.EpochSecond {
			bestByProblem[sub.ProblemID] = sub
		}
	}

	values := make([]rawSubmission, 0, len(bestByProblem))
	for _, sub := range bestByProblem {
		values = append(values, sub)
	}
	sort.Slice(values, func(i, j int) bool {
		return values[i].EpochSecond > values[j].EpochSecond
	})

	result := make([]domain.SubmissionInput, 0, len(values))
	for _, sub := range values {
		contestID := sub.ContestID
		if contestID == "" {
			parts := strings.Split(sub.ProblemID, "_")
			if parts[0] != "" {
				contestID = parts[0]
			} else {
				contestID = "atcoder"
			}
		}
		title := problemsMap[sub.ProblemID]
		if title == "" {
			title = sub.ProblemID
		}
		rating, tags := MapDifficulty(contestID, sub.ProblemID)
		result = append(result, domain.SubmissionInput{
			Platform:       "ATCODER",
			ContestID:      contestID,
			ProblemIndex:   sub.ProblemID,
			ProblemName:    title,
			Rating:         rating,
			Tags:           tags,
			SubmissionTime: time.Unix(sub.EpochSecond, 0).UTC(),
		})
	}
	return result, nil
}
