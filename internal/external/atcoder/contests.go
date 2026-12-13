package atcoder

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/zlarosav/trackingcf-backend/internal/domain"
)

// FetchContests scrapes active and upcoming contests from atcoder.jp.
func (c *Client) FetchContests(ctx context.Context) ([]domain.ContestInput, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://atcoder.jp/contests/", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/91.0.4472.124 Safari/537.36")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	doc, err := goquery.NewDocumentFromReader(resp.Body)
	if err != nil {
		return nil, err
	}

	nowSec := int(time.Now().Unix())
	contests := make([]domain.ContestInput, 0)

	parseTable := func(selector, defaultPhase string) {
		doc.Find(selector).Find("tbody tr").Each(func(_ int, sel *goquery.Selection) {
			cols := sel.Find("td")
			if cols.Length() < 3 {
				return
			}

			timeStr := strings.TrimSpace(cols.Find(".fixtime").Text())
			if timeStr == "" {
				return
			}
			isoStr := strings.Replace(timeStr, " ", "T", 1)
			dt, parseErr := time.Parse("2006-01-02T15:04:05-0700", isoStr)
			if parseErr != nil {
				dt, parseErr = time.Parse(time.RFC3339, isoStr)
				if parseErr != nil {
					slog.Warn("AtCoder invalid date", "timeStr", timeStr)
					return
				}
			}
			startSec := int(dt.Unix())

			link := cols.Eq(1).Find("a").First()
			name := strings.TrimSpace(link.Text())
			href, _ := link.Attr("href")
			parts := strings.Split(strings.TrimRight(href, "/"), "/")
			id := parts[len(parts)-1]
			if id == "" || name == "" {
				return
			}

			durParts := strings.Split(strings.TrimSpace(cols.Eq(2).Text()), ":")
			if len(durParts) != 2 {
				return
			}
			h, errH := strconv.Atoi(durParts[0])
			m, errM := strconv.Atoi(durParts[1])
			if errH != nil || errM != nil {
				return
			}
			durationSec := h*3600 + m*60

			phase := defaultPhase
			if startSec > nowSec {
				phase = "BEFORE"
			} else if startSec+durationSec > nowSec {
				phase = "CODING"
			} else {
				phase = "FINISHED"
			}

			contests = append(contests, domain.ContestInput{
				ID:                  id,
				Name:                name,
				Type:                "ATCODER",
				Phase:               phase,
				Frozen:              false,
				DurationSeconds:     durationSec,
				StartTimeSeconds:    startSec,
				RelativeTimeSeconds: startSec - nowSec,
				Platform:            "ATCODER",
			})
		})
	}

	parseTable("#contest-table-action", "CODING")
	parseTable("#contest-table-upcoming", "BEFORE")

	return contests, nil
}
