package codeforces

import (
	"net/url"
	"strings"
)

// NormalizeAvatarURL rewrites userpic.codeforces.org URLs through codeforces.com
// so clients avoid HTTP 503 responses from the userpic subdomain.
func NormalizeAvatarURL(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if strings.HasPrefix(trimmed, "//") {
		trimmed = "https:" + trimmed
	} else if strings.HasPrefix(trimmed, "/") {
		trimmed = "https://codeforces.com" + trimmed
	}

	u, err := url.Parse(trimmed)
	if err == nil && strings.EqualFold(u.Hostname(), "userpic.codeforces.org") {
		rebuilt := "https://codeforces.com/userpic.codeforces.org" + u.EscapedPath()
		if u.RawQuery != "" {
			rebuilt += "?" + u.RawQuery
		}
		return rebuilt
	}
	return trimmed
}

func NormalizeAvatarURLPtr(raw *string) *string {
	if raw == nil {
		return nil
	}
	norm := NormalizeAvatarURL(*raw)
	if norm == "" {
		return nil
	}
	return &norm
}
