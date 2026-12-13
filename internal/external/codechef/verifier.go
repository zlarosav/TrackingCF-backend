package codechef

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
)

type recentUserResponse struct {
	MaxPage int    `json:"max_page"`
	Content string `json:"content"`
}

var relativeTimeRe = regexp.MustCompile(`(?i)(\d+)\s*(sec|secs|second|seconds|min|mins|minute|minutes|hour|hours)\s*ago`)

// VerifySubmission checks CodeChef's public /recent/user endpoint for any submission
// to problemCode whose timestamp falls within the active challenge window.
func (c *Client) VerifySubmission(ctx context.Context, handle, problemCode string, startedAt time.Time) (bool, string, error) {
	endpoint := "https://www.codechef.com/recent/user?page=0&user_handle=" + url.QueryEscape(handle)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return false, "", err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36")
	req.Header.Set("X-Requested-With", "XMLHttpRequest")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return false, "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return false, "", fmt.Errorf("CodeChef returned HTTP %d", resp.StatusCode)
	}

	var payload recentUserResponse
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return false, "", err
	}
	if payload.Content == "" {
		return false, "", nil
	}

	doc, err := goquery.NewDocumentFromReader(strings.NewReader(payload.Content))
	if err != nil {
		return false, "", err
	}

	maxAge := time.Since(startedAt) + 2*time.Minute
	if maxAge < 2*time.Minute {
		maxAge = 2 * time.Minute
	}

	found := false
	verdict := ""

	doc.Find("table.dataTable tbody tr").EachWithBreak(func(_ int, tr *goquery.Selection) bool {
		tds := tr.Find("td")
		if tds.Length() < 3 {
			return true
		}
		probTitle, _ := tds.Eq(1).Attr("title")
		probText := strings.TrimSpace(tds.Eq(1).Text())
		if !strings.EqualFold(strings.TrimSpace(probTitle), problemCode) && !strings.EqualFold(probText, problemCode) {
			return true
		}

		timeTitle, _ := tds.Eq(0).Attr("title")
		timeText := strings.TrimSpace(timeTitle)
		if timeText == "" {
			timeText = strings.TrimSpace(tds.Eq(0).Text())
		}
		if age, ok := parseCodeChefRelativeAge(timeText); ok && age <= maxAge {
			found = true
			if v, exists := tds.Eq(2).Find("span").First().Attr("title"); exists {
				verdict = v
			}
			return false
		}
		return true
	})

	return found, verdict, nil
}

func parseCodeChefRelativeAge(raw string) (time.Duration, bool) {
	lower := strings.ToLower(strings.TrimSpace(raw))
	if strings.Contains(lower, "just now") {
		return 0, true
	}
	m := relativeTimeRe.FindStringSubmatch(lower)
	if len(m) != 3 {
		return 0, false
	}
	n, err := strconv.Atoi(m[1])
	if err != nil {
		return 0, false
	}
	unit := m[2]
	switch {
	case strings.HasPrefix(unit, "sec"):
		return time.Duration(n) * time.Second, true
	case strings.HasPrefix(unit, "min"):
		return time.Duration(n) * time.Minute, true
	case strings.HasPrefix(unit, "hour"):
		return time.Duration(n) * time.Hour, true
	default:
		return 0, false
	}
}
