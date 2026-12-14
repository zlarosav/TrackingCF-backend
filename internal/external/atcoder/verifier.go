package atcoder

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

// VerifyProfileToken fetches the public AtCoder profile page and checks whether
// the user's Affiliation field contains the expected verification token.
func (c *Client) VerifyProfileToken(ctx context.Context, handle, token string) (bool, error) {
	endpoint := fmt.Sprintf("https://atcoder.jp/users/%s?lang=en", url.PathEscape(strings.TrimSpace(handle)))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return false, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36")
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return false, fmt.Errorf("el usuario '%s' no existe en AtCoder", handle)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return false, fmt.Errorf("AtCoder returned HTTP %d", resp.StatusCode)
	}

	affiliation, err := extractAtCoderAffiliation(resp.Body)
	if err != nil {
		return false, err
	}
	return strings.Contains(affiliation, token), nil
}

func extractAtCoderAffiliation(r io.Reader) (string, error) {
	doc, err := goquery.NewDocumentFromReader(r)
	if err != nil {
		return "", err
	}
	var affiliation string
	doc.Find("table.dl-table tr").EachWithBreak(func(_ int, tr *goquery.Selection) bool {
		th := strings.TrimSpace(tr.Find("th").First().Text())
		if strings.EqualFold(th, "Affiliation") || th == "所属" {
			affiliation = strings.TrimSpace(tr.Find("td").First().Text())
			return false
		}
		return true
	})
	return affiliation, nil
}
