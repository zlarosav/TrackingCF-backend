package leetcode

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type recentAcResponse struct {
	Data struct {
		RecentAcSubmissionList []struct {
			TitleSlug string `json:"titleSlug"`
			Timestamp string `json:"timestamp"`
		} `json:"recentAcSubmissionList"`
	} `json:"data"`
}

// VerifyAcceptedSubmission checks LeetCode public GraphQL recentAcSubmissionList
// for an Accepted submission to titleSlug after startedAt (with 60s clock-skew tolerance).
func (c *Client) VerifyAcceptedSubmission(ctx context.Context, handle, titleSlug string, startedAt time.Time) (bool, string, error) {
	payload := map[string]any{
		"query":     `query($username: String!, $limit: Int!) { recentAcSubmissionList(username: $username, limit: $limit) { titleSlug timestamp } }`,
		"variables": map[string]any{"username": handle, "limit": 15},
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return false, "", err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://leetcode.com/graphql", bytes.NewReader(body))
	if err != nil {
		return false, "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36")
	req.Header.Set("Referer", "https://leetcode.com/")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return false, "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return false, "", fmt.Errorf("LeetCode returned HTTP %d", resp.StatusCode)
	}

	var gql recentAcResponse
	if err := json.NewDecoder(resp.Body).Decode(&gql); err != nil {
		return false, "", err
	}

	minSec := startedAt.Unix() - 60
	for _, sub := range gql.Data.RecentAcSubmissionList {
		ts, parseErr := strconv.ParseInt(sub.Timestamp, 10, 64)
		if parseErr != nil || ts < minSec {
			continue
		}
		if strings.EqualFold(sub.TitleSlug, titleSlug) {
			return true, "Accepted", nil
		}
	}
	return false, "", nil
}
