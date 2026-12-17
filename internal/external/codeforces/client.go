package codeforces

import (
	"context"
	"crypto/rand"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"sort"
	"strings"
	"time"
)

type APIError struct {
	StatusCode int
	Message    string
}

func (e *APIError) Error() string {
	return e.Message
}

func IsTemporaryHTTPStatus(err error) bool {
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		return apiErr.StatusCode == 502 || apiErr.StatusCode == 503 || apiErr.StatusCode == 504
	}
	msg := err.Error()
	return strings.Contains(msg, "502") || strings.Contains(msg, "503") || strings.Contains(msg, "504")
}

type Client struct {
	apiKey     string
	apiSecret  string
	baseURL    string
	httpClient *http.Client
	limiter    *PriorityLimiter
}

func NewClient(apiKey, apiSecret string) *Client {
	return &Client{
		apiKey:    apiKey,
		apiSecret: apiSecret,
		baseURL:   "https://codeforces.com/api",
		httpClient: &http.Client{
			Timeout: 15 * time.Second,
		},
		limiter: NewPriorityLimiter(2100 * time.Millisecond),
	}
}

type CFUser struct {
	Handle     string `json:"handle"`
	Rating     *int   `json:"rating"`
	Rank       string `json:"rank"`
	Avatar     string `json:"avatar"`
	TitlePhoto string `json:"titlePhoto"`
}

type CFProblem struct {
	ContestID int      `json:"contestId"`
	Index     string   `json:"index"`
	Name      string   `json:"name"`
	Rating    *int     `json:"rating"`
	Tags      []string `json:"tags"`
}

type CFSubmission struct {
	ID                  int64     `json:"id"`
	ContestID           int       `json:"contestId"`
	CreationTimeSeconds int64     `json:"creationTimeSeconds"`
	Verdict             string    `json:"verdict"`
	TimeConsumedMillis  int       `json:"timeConsumedMillis"`
	Problem             CFProblem `json:"problem"`
}

type CFRatingChange struct {
	ContestID               int    `json:"contestId"`
	ContestName             string `json:"contestName"`
	Handle                  string `json:"handle"`
	Rank                    int    `json:"rank"`
	RatingUpdateTimeSeconds int64  `json:"ratingUpdateTimeSeconds"`
	OldRating               int    `json:"oldRating"`
	NewRating               int    `json:"newRating"`
}

type CFContest struct {
	ID                  int    `json:"id"`
	Name                string `json:"name"`
	Type                string `json:"type"`
	Phase               string `json:"phase"`
	Frozen              bool   `json:"frozen"`
	DurationSeconds     int    `json:"durationSeconds"`
	StartTimeSeconds    int    `json:"startTimeSeconds"`
	RelativeTimeSeconds int    `json:"relativeTimeSeconds"`
}

type cfEnvelope struct {
	Status  string          `json:"status"`
	Comment string          `json:"comment"`
	Result  json.RawMessage `json:"result"`
}

type cfStandingsResult struct {
	Problems []CFProblem `json:"problems"`
}

// BuildSignedURL constructs a signed or anonymous Codeforces API URL matching Codeforces' SHA-512 signature spec.
func BuildSignedURL(baseURL, methodName string, params map[string]string, apiKey, apiSecret string, anonymous bool, nowSec int64, randStr string) string {
	fullParams := make(map[string]string)
	if anonymous {
		if cid, ok := params["contestId"]; ok {
			fullParams["contestId"] = cid
		}
	} else {
		for k, v := range params {
			fullParams[k] = v
		}
		fullParams["apiKey"] = apiKey
		fullParams["time"] = fmt.Sprintf("%d", nowSec)
	}

	keys := make([]string, 0, len(fullParams))
	for k := range fullParams {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	pairs := make([]string, 0, len(keys))
	for _, k := range keys {
		pairs = append(pairs, fmt.Sprintf("%s=%s", k, fullParams[k]))
	}
	sortedQuery := strings.Join(pairs, "&")

	if anonymous {
		return fmt.Sprintf("%s/%s?%s", strings.TrimRight(baseURL, "/"), methodName, sortedQuery)
	}

	toHash := fmt.Sprintf("%s/%s?%s#%s", randStr, methodName, sortedQuery, apiSecret)
	sum := sha512.Sum512([]byte(toHash))
	apiSig := randStr + hex.EncodeToString(sum[:])
	return fmt.Sprintf("%s/%s?%s&apiSig=%s", strings.TrimRight(baseURL, "/"), methodName, sortedQuery, apiSig)
}

func randomSixDigits() string {
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		return fmt.Sprintf("%06d", time.Now().UnixNano()%1000000)
	}
	return fmt.Sprintf("%06d", n.Int64())
}

func (c *Client) call(ctx context.Context, methodName string, params map[string]string, anonymous bool) (json.RawMessage, error) {
	if !anonymous && (c.apiKey == "" || c.apiSecret == "") {
		slog.Warn("API_KEY_CF or API_SECRET_CF not configured")
	}

	const maxRetries = 3
	for attempt := 1; attempt <= maxRetries; attempt++ {
		if err := c.limiter.Acquire(ctx); err != nil {
			return nil, err
		}
		reqURL := BuildSignedURL(c.baseURL, methodName, params, c.apiKey, c.apiSecret, anonymous, time.Now().Unix(), randomSixDigits())
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
		if err != nil {
			return nil, err
		}

		resp, err := c.httpClient.Do(req)
		if err != nil {
			if attempt >= maxRetries {
				slog.Error("CF API failed after retries", "method", methodName, "error", err)
				return nil, err
			}
			var netErr net.Error
			if errors.As(err, &netErr) && netErr.Timeout() {
				slog.Warn("CF API timeout, retrying", "method", methodName, "attempt", attempt)
			} else {
				slog.Warn("CF API error, retrying", "method", methodName, "attempt", attempt, "error", err)
			}
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(500 * time.Millisecond):
			}
			continue
		}

		body, readErr := io.ReadAll(resp.Body)
		resp.Body.Close()
		if readErr != nil {
			if attempt >= maxRetries {
				return nil, readErr
			}
			continue
		}

		var env cfEnvelope
		_ = json.Unmarshal(body, &env)

		if resp.StatusCode >= 200 && resp.StatusCode < 300 && env.Status == "OK" {
			return env.Result, nil
		}

		msg := env.Comment
		if msg == "" {
			msg = fmt.Sprintf("Codeforces API Error (HTTP %d)", resp.StatusCode)
		}
		apiErr := &APIError{StatusCode: resp.StatusCode, Message: msg}

		isRateLimit := resp.StatusCode == http.StatusTooManyRequests
		isClientError := resp.StatusCode >= 400 && resp.StatusCode < 500 && !isRateLimit

		if isClientError {
			slog.Error("CF API client error", "method", methodName, "status", resp.StatusCode, "error", msg)
			return nil, apiErr
		}

		if attempt >= maxRetries {
			slog.Error("CF API failed after max retries", "method", methodName, "status", resp.StatusCode, "error", msg)
			return nil, apiErr
		}

		delay := 500 * time.Millisecond
		if isRateLimit {
			delay = time.Duration(attempt) * time.Second
		}
		slog.Warn("CF API retrying", "method", methodName, "status", resp.StatusCode, "delay", delay)
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(delay):
		}
	}

	return nil, errors.New("unexpected end of retry loop")
}

func (c *Client) GetUserInfo(ctx context.Context, handle string) (*CFUser, error) {
	raw, err := c.call(ctx, "user.info", map[string]string{"handles": handle}, false)
	if err != nil {
		return nil, err
	}
	var users []CFUser
	if err := json.Unmarshal(raw, &users); err != nil {
		return nil, err
	}
	if len(users) == 0 {
		return nil, &APIError{StatusCode: http.StatusNotFound, Message: "User not found"}
	}
	return &users[0], nil
}

// GetUsersInfoBatch fetches up to 100 handles per Codeforces API request using semicolon-delimited handles.
// Keys in the returned map are lowercase handles for case-insensitive lookup.
func (c *Client) GetUsersInfoBatch(ctx context.Context, handles []string) map[string]CFUser {
	result := make(map[string]CFUser, len(handles))
	if len(handles) == 0 {
		return result
	}

	const batchSize = 100
	for start := 0; start < len(handles); start += batchSize {
		end := start + batchSize
		if end > len(handles) {
			end = len(handles)
		}
		chunk := handles[start:end]
		raw, err := c.call(ctx, "user.info", map[string]string{"handles": strings.Join(chunk, ";")}, false)
		if err != nil {
			slog.Warn("Batch user.info failed, falling back to individual lookups for chunk", "chunkSize", len(chunk), "error", err)
			for _, h := range chunk {
				if u, uErr := c.GetUserInfo(ctx, h); uErr == nil && u != nil {
					result[strings.ToLower(u.Handle)] = *u
					result[strings.ToLower(h)] = *u
				}
			}
			continue
		}
		var users []CFUser
		if err := json.Unmarshal(raw, &users); err != nil {
			continue
		}
		for _, u := range users {
			result[strings.ToLower(u.Handle)] = u
		}
	}
	return result
}

// Problemset returns the public main catalog, independent of the tracked user.
func (c *Client) Problemset(ctx context.Context) ([]CFProblem, error) {
	raw, err := c.call(ctx, "problemset.problems", nil, true)
	if err != nil {
		return nil, err
	}
	var data struct {
		Problems []CFProblem `json:"problems"`
	}
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, err
	}
	if len(data.Problems) == 0 {
		return nil, errors.New("empty Codeforces catalog")
	}
	return data.Problems, nil
}

func (c *Client) GetUserSubmissions(ctx context.Context, handle string, count int) ([]CFSubmission, error) {
	if count <= 0 {
		count = 500
	}
	raw, err := c.call(ctx, "user.status", map[string]string{
		"handle": handle,
		"from":   "1",
		"count":  fmt.Sprintf("%d", count),
	}, false)
	if err != nil {
		return nil, err
	}
	var subs []CFSubmission
	if err := json.Unmarshal(raw, &subs); err != nil {
		return nil, err
	}
	return subs, nil
}

func (c *Client) GetUserRatingHistory(ctx context.Context, handle string) ([]CFRatingChange, error) {
	raw, err := c.call(ctx, "user.rating", map[string]string{"handle": handle}, false)
	if err != nil {
		return nil, err
	}
	var history []CFRatingChange
	if err := json.Unmarshal(raw, &history); err != nil {
		return nil, err
	}
	if history == nil {
		history = []CFRatingChange{}
	}
	return history, nil
}

func (c *Client) GetContestList(ctx context.Context, gym bool) ([]CFContest, error) {
	raw, err := c.call(ctx, "contest.list", map[string]string{"gym": fmt.Sprintf("%t", gym)}, false)
	if err != nil {
		return nil, err
	}
	var contests []CFContest
	if err := json.Unmarshal(raw, &contests); err != nil {
		return nil, err
	}
	return contests, nil
}

func (c *Client) GetContestStandingsProblems(ctx context.Context, contestID int) ([]CFProblem, error) {
	raw, err := c.call(ctx, "contest.standings", map[string]string{"contestId": fmt.Sprintf("%d", contestID)}, true)
	if err != nil {
		return nil, err
	}
	var res cfStandingsResult
	if err := json.Unmarshal(raw, &res); err != nil {
		return nil, err
	}
	if res.Problems == nil {
		res.Problems = []CFProblem{}
	}
	return res.Problems, nil
}
