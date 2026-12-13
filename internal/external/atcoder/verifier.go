package atcoder

import (
	"context"
	"strings"
	"time"
)

// VerifySubmission checks Kenkoooo AtCoder API v3 for ANY submission (including CE/WA/AC)
// matching problemCode after startedAt (with 30s clock-skew tolerance).
func (c *Client) VerifySubmission(ctx context.Context, handle, problemCode string, startedAt time.Time) (bool, string, error) {
	minSec := startedAt.Unix() - 30
	subs, err := c.GetUserSubmissions(ctx, handle, minSec)
	if err != nil {
		return false, "", err
	}
	for _, sub := range subs {
		if sub.EpochSecond < minSec {
			continue
		}
		if strings.EqualFold(sub.ProblemID, problemCode) {
			return true, sub.Result, nil
		}
	}
	return false, "", nil
}
