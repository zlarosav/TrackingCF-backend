package leetcode

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

type profileTokenResponse struct {
	Data struct {
		MatchedUser *struct {
			Username string `json:"username"`
			Profile  struct {
				RealName string `json:"realName"`
				AboutMe  string `json:"aboutMe"`
			} `json:"profile"`
		} `json:"matchedUser"`
	} `json:"data"`
}

// VerifyProfileToken queries LeetCode public GraphQL matchedUser.profile
// and checks whether AboutMe (Summary) or RealName contains the verification token.
func (c *Client) VerifyProfileToken(ctx context.Context, handle, token string) (bool, error) {
	payload := map[string]any{
		"query":     `query($username: String!) { matchedUser(username: $username) { username profile { realName aboutMe } } }`,
		"variables": map[string]any{"username": strings.TrimSpace(handle)},
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return false, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://leetcode.com/graphql", bytes.NewReader(body))
	if err != nil {
		return false, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36")
	req.Header.Set("Referer", "https://leetcode.com/")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return false, fmt.Errorf("LeetCode returned HTTP %d", resp.StatusCode)
	}

	return matchLeetCodeProfileToken(resp.Body, handle, token)
}

func matchLeetCodeProfileToken(r io.Reader, handle, token string) (bool, error) {
	var gql profileTokenResponse
	if err := json.NewDecoder(r).Decode(&gql); err != nil {
		return false, err
	}
	if gql.Data.MatchedUser == nil {
		return false, fmt.Errorf("el usuario '%s' no existe en LeetCode", handle)
	}
	p := gql.Data.MatchedUser.Profile
	if strings.Contains(p.AboutMe, token) || strings.Contains(p.RealName, token) {
		return true, nil
	}
	return false, nil
}
