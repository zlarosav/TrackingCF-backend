package leetcode

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/zlarosav/trackingcf-backend/internal/domain"
)

type Client struct {
	httpClient *http.Client
}

func NewClient() *Client {
	return &Client{httpClient: &http.Client{Timeout: 10 * time.Second}}
}

type graphQLResponse struct {
	Data struct {
		AllContests []struct {
			Title           string `json:"title"`
			TitleSlug       string `json:"titleSlug"`
			StartTime       int    `json:"startTime"`
			Duration        int    `json:"duration"`
			OriginStartTime int    `json:"originStartTime"`
			IsVirtual       bool   `json:"isVirtual"`
		} `json:"allContests"`
	} `json:"data"`
}

func (c *Client) FetchContests(ctx context.Context) ([]domain.ContestInput, error) {
	payload := map[string]string{
		"query": `{
			allContests {
				title
				titleSlug
				startTime
				duration
				originStartTime
				isVirtual
			}
		}`,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://leetcode.com/graphql", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/91.0.4472.124 Safari/537.36")
	req.Header.Set("Referer", "https://leetcode.com/contest/")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var gql graphQLResponse
	if err := json.NewDecoder(resp.Body).Decode(&gql); err != nil {
		return nil, err
	}

	nowSec := int(time.Now().Unix())
	contests := make([]domain.ContestInput, 0)
	for _, raw := range gql.Data.AllContests {
		phase := "FINISHED"
		if raw.StartTime > nowSec {
			phase = "BEFORE"
		} else if raw.StartTime <= nowSec && nowSec < raw.StartTime+raw.Duration {
			phase = "CODING"
		}
		if phase == "FINISHED" {
			continue
		}

		contests = append(contests, domain.ContestInput{
			ID:                  raw.TitleSlug,
			Name:                raw.Title,
			Type:                "LEETCODE",
			Phase:               phase,
			Frozen:              false,
			DurationSeconds:     raw.Duration,
			StartTimeSeconds:    raw.StartTime,
			RelativeTimeSeconds: raw.StartTime - nowSec,
			Platform:            "LEETCODE",
		})
	}
	return contests, nil
}
