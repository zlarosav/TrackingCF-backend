package vjudge

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type Client struct {
	httpClient *http.Client
}

func NewClient() *Client {
	return &Client{httpClient: &http.Client{Timeout: 12 * time.Second}}
}

type statusResponse struct {
	Data []struct {
		OJ      string `json:"oj"`
		ProbNum string `json:"probNum"`
		Status  string `json:"status"`
		Time    int64  `json:"time"` // Unix ms
	} `json:"data"`
}

// VerifySubmission checks VJudge public status feed for ANY submission to (oj, probNum)
// submitted after startedAt (with 30s clock-skew tolerance).
func (c *Client) VerifySubmission(ctx context.Context, handle, oj, probNum string, startedAt time.Time) (bool, string, error) {
	endpoint := "https://vjudge.net/status/data?draw=1&start=0&length=15&un=" + url.QueryEscape(handle)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return false, "", err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return false, "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return false, "", fmt.Errorf("VJudge returned HTTP %d", resp.StatusCode)
	}

	var payload statusResponse
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return false, "", err
	}

	minMs := (startedAt.Unix() - 30) * 1000
	for _, item := range payload.Data {
		if item.Time < minMs {
			continue
		}
		if strings.EqualFold(item.OJ, oj) && strings.EqualFold(item.ProbNum, probNum) {
			return true, item.Status, nil
		}
	}
	return false, "", nil
}
