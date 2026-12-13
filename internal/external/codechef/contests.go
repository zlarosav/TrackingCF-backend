package codechef

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/zlarosav/trackingcf-backend/internal/domain"
)

type Client struct {
	httpClient *http.Client
}

func NewClient() *Client {
	return &Client{httpClient: &http.Client{Timeout: 10 * time.Second}}
}

type rawContest struct {
	ContestCode         string `json:"contest_code"`
	ContestName         string `json:"contest_name"`
	ContestStartDate    string `json:"contest_start_date"`
	ContestEndDate      string `json:"contest_end_date"`
	ContestStartDateISO string `json:"contest_start_date_iso"`
	ContestEndDateISO   string `json:"contest_end_date_iso"`
}

type apiResponse struct {
	PresentContests []rawContest `json:"present_contests"`
	FutureContests  []rawContest `json:"future_contests"`
}

func parseCodeChefTime(isoVal, fallbackVal string) (time.Time, bool) {
	for _, cand := range []string{isoVal, fallbackVal} {
		if cand == "" {
			continue
		}
		if t, err := time.Parse(time.RFC3339, cand); err == nil {
			return t, true
		}
		if t, err := time.Parse("02 Jan 2006 15:04:05", cand); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

func (c *Client) FetchContests(ctx context.Context) ([]domain.ContestInput, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://www.codechef.com/api/list/contests/all", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/91.0.4472.124 Safari/537.36")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var payload apiResponse
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, err
	}

	nowSec := int(time.Now().Unix())
	contests := make([]domain.ContestInput, 0)

	processList := func(list []rawContest) {
		for _, item := range list {
			if !strings.HasPrefix(item.ContestCode, "START") {
				continue
			}
			dtStart, okStart := parseCodeChefTime(item.ContestStartDateISO, item.ContestStartDate)
			dtEnd, okEnd := parseCodeChefTime(item.ContestEndDateISO, item.ContestEndDate)
			if !okStart || !okEnd {
				continue
			}

			startSec := int(dtStart.Unix())
			durationSec := int(dtEnd.Unix()) - startSec

			phase := "FINISHED"
			if startSec > nowSec {
				phase = "BEFORE"
			} else if startSec <= nowSec && nowSec < startSec+durationSec {
				phase = "CODING"
			}

			contests = append(contests, domain.ContestInput{
				ID:                  item.ContestCode,
				Name:                item.ContestName,
				Type:                "CODECHEF",
				Phase:               phase,
				Frozen:              false,
				DurationSeconds:     durationSec,
				StartTimeSeconds:    startSec,
				RelativeTimeSeconds: startSec - nowSec,
				Platform:            "CODECHEF",
			})
		}
	}

	processList(payload.PresentContests)
	processList(payload.FutureContests)
	return contests, nil
}
