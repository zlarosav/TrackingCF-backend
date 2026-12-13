package codeforces

import (
	"context"
	"strconv"
	"strings"
	"time"
)

// VerifySubmission checks if the handle submitted ANY attempt (including COMPILATION_ERROR)
// to (contestID, problemCode) after startedAt (with 30s clock-skew tolerance).
func (c *Client) VerifySubmission(ctx context.Context, handle, contestID, problemCode string, startedAt time.Time) (bool, string, error) {
	hiCtx := WithInteractivePriority(ctx)
	subs, err := c.GetUserSubmissions(hiCtx, handle, 15)
	if err != nil {
		return false, "", err
	}

	minSec := startedAt.Unix() - 30
	for _, sub := range subs {
		if sub.CreationTimeSeconds < minSec {
			continue
		}
		if strconv.Itoa(sub.Problem.ContestID) == contestID && strings.EqualFold(sub.Problem.Index, problemCode) {
			return true, sub.Verdict, nil
		}
	}
	return false, "", nil
}
