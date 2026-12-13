package codeforces

import (
	"crypto/sha512"
	"encoding/hex"
	"strings"
	"testing"
)

func TestBuildSignedURL_SortedAndHashed(t *testing.T) {
	url := BuildSignedURL(
		"https://codeforces.com/api",
		"user.status",
		map[string]string{"handle": "tourist", "count": "10", "from": "1"},
		"mykey",
		"mysecret",
		false,
		1700000000,
		"123456",
	)

	expectedQuery := "apiKey=mykey&count=10&from=1&handle=tourist&time=1700000000"
	sum := sha512.Sum512([]byte("123456/user.status?" + expectedQuery + "#mysecret"))
	expectedSig := "123456" + hex.EncodeToString(sum[:])

	if !strings.Contains(url, expectedQuery) {
		t.Fatalf("expected sorted query %q in %q", expectedQuery, url)
	}
	if !strings.HasSuffix(url, "&apiSig="+expectedSig) {
		t.Fatalf("expected apiSig %q in %q", expectedSig, url)
	}
}

func TestBuildSignedURL_AnonymousStandings(t *testing.T) {
	url := BuildSignedURL(
		"https://codeforces.com/api",
		"contest.standings",
		map[string]string{"contestId": "1900", "from": "1"},
		"mykey",
		"mysecret",
		true,
		1700000000,
		"123456",
	)

	expected := "https://codeforces.com/api/contest.standings?contestId=1900"
	if url != expected {
		t.Fatalf("got %q, want %q", url, expected)
	}
}

func TestNormalizeAvatarURL(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"", ""},
		{"//userpic.codeforces.org/123/avatar.jpg", "https://codeforces.com/userpic.codeforces.org/123/avatar.jpg"},
		{"https://userpic.codeforces.org/456/title/pic.png?v=1", "https://codeforces.com/userpic.codeforces.org/456/title/pic.png?v=1"},
		{"/images/no-title.jpg", "https://codeforces.com/images/no-title.jpg"},
		{"https://codeforces.com/userpic.codeforces.org/1/a.jpg", "https://codeforces.com/userpic.codeforces.org/1/a.jpg"},
	}

	for _, tc := range cases {
		if got := NormalizeAvatarURL(tc.in); got != tc.want {
			t.Errorf("NormalizeAvatarURL(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
