package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/zlarosav/trackingcf-backend/internal/domain"
	cf "github.com/zlarosav/trackingcf-backend/internal/external/codeforces"
)

func TestSpoilerFreeRecommendations(t *testing.T) {
	cards := []problemCard{
		{ID: "2227/D", Name: "Palindromex", Rating: 1200, Tags: []string{"binary search"}, URL: "https://codeforces.com/problemset/problem/2227/D"},
		{ID: "123/A", Name: "Test", Rating: 1400, Tags: []string{"trees"}, URL: "https://codeforces.com/problemset/problem/123/A"},
	}
	for _, n := range []int{1, 2} {
		result := formatProblems("zlarosav", cards[:n], n)
		input := domain.ChatReply{
			Practice:  &domain.PracticeRequest{Count: n},
			Reply:     "Prueba binary search, es de 1200. Consulta USACO Guide.",
			Resources: []string{"usaco", "cp"}, Suggestions: []string{"¿Cómo usar binary search?"},
		}
		got := practiceReply(input, result)
		intro, _, _ := strings.Cut(got.Reply, cardMarker)
		if !strings.Contains(intro, "zlarosav") || strings.Count(got.Reply, cardMarker) != n || len(got.Suggestions) != 3 {
			t.Fatal(got)
		}
		for _, hint := range []string{"1200", "binary search", "sincronización", "USACO", "CP-Algorithms"} {
			if strings.Contains(intro+strings.Join(got.Suggestions, " "), hint) {
				t.Fatal(hint, got)
			}
		}
		if got.Reply != result || len(got.Resources) != 0 {
			t.Fatal("unexpected resources", got)
		}
		input.Practice.IncludeResources = true
		withResources := practiceReply(input, result)
		if !strings.Contains(withResources.Reply, "https://usaco.guide/") || !strings.Contains(withResources.Reply, "https://cp-algorithms.com/") {
			t.Fatal(withResources)
		}
	}
}

func TestPracticeFilters(t *testing.T) {
	now := time.Now()
	var catalog []cf.CFProblem
	for i := 1; i <= 7; i++ {
		catalog = append(catalog, cf.CFProblem{ContestID: i, Index: "A", Rating: intPtr(1400), Tags: []string{"graphs", "trees"}})
	}
	catalog[2].Tags = []string{"trees"}
	catalog[3].Rating = intPtr(900)
	catalog = append(catalog, catalog[4])
	solved := []domain.Submission{{ContestID: "1", ProblemIndex: "A"}}
	history := []domain.ChatMessage{{Role: "model", Message: cardMarker + "{\"id\":\"2/A\"}\n```"}}
	req := domain.PracticeRequest{Tags: []string{"graphs", "trees"}, Count: 3, Min: 1400, Max: 1400}
	got := selectProblems(catalog, solved, history, req, 0, now)
	if len(got) != 3 || got[0].ID != "5/A" || got[2].ID != "7/A" {
		t.Fatalf("wrong selection: %+v", got)
	}
	req.Any = true
	if selectProblems(catalog, solved, history, req, 0, now)[0].ID != "3/A" {
		t.Fatal("alternatives ignored")
	}
	if selectProblems(catalog, nil, nil, domain.PracticeRequest{}, 0, now)[0].ID != "4/A" {
		t.Fatal("unrated range")
	}
	req.Tags = []string{"dp"}
	if len(selectProblems(catalog, nil, nil, req, 0, now)) != 0 {
		t.Fatal("relaxed filters")
	}
}

func TestPracticeBreakdown(t *testing.T) {
	now := time.Now()
	var subs []domain.Submission
	for _, days := range []int{1, 30, 70, 91} {
		subs = append(subs, domain.Submission{SubmissionTime: now.AddDate(0, 0, -days), Rating: intPtr(1100), Tags: []string{"dp"}})
	}
	stats := analyzePractice(subs, 1100, now)
	if s := stats["dp"]; s.Days30 != 2 || s.Days90 != 3 || s.Total != 4 || s.Near != 4 || s.Ratings[1100] != 4 {
		t.Fatalf("%+v", s)
	}
	if stats["greedy"].Total != 0 || stats["trees"] != nil {
		t.Fatal("wrong level priorities")
	}
}

func TestPracticeCatalogCache(t *testing.T) {
	calls := 0
	c := problemCatalog{fetch: func(context.Context) ([]cf.CFProblem, error) {
		calls++
		if calls == 1 {
			return nil, errors.New("offline")
		}
		return []cf.CFProblem{{ContestID: 1}}, nil
	}}
	if _, err := c.get(t.Context()); err == nil {
		t.Fatal("catalog unavailable")
	}
	for range 2 {
		if _, err := c.get(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	if calls != 2 {
		t.Fatal(calls)
	}
	c.expires = time.Now().Add(-time.Minute)
	if _, err := c.get(t.Context()); err != nil || calls != 3 {
		t.Fatal("expected refresh")
	}
}

func TestChatResources(t *testing.T) {
	result := formatResources(domain.ChatReply{Reply: "https://bad.example https://example.org/a.png", Resources: []string{"video-dp", "image-bfs", "invalid"}}, []domain.ChatMessage{{Role: "user", Message: "Mira https://example.org/a.png"}})
	if strings.Contains(result, "bad.example") || !strings.Contains(result, "youtube.com/watch") || !strings.Contains(result, "/chat/bfs.svg") || !strings.Contains(result, "example.org/a.png") {
		t.Fatal(result)
	}
}

// Optional read-only integration check against an existing TrackingCF installation.
func TestPracticePublicSnapshot(t *testing.T) {
	base := os.Getenv("TRACKINGCF_TEST_API")
	if base == "" {
		t.Skip("set TRACKINGCF_TEST_API for live catalog check")
	}
	client := http.Client{Timeout: 20 * time.Second}
	var result struct {
		Data struct {
			Submissions []domain.Submission
			Pagination  struct{ HasMore bool }
		}
	}
	resp, err := client.Get(base + "/submissions/zxpty?limit=2000&offset=0")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if err = json.NewDecoder(resp.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	subs := result.Data.Submissions
	if len(subs) < 1331 || result.Data.Pagination.HasMore {
		t.Fatal("incomplete tracking history")
	}
	catalog, err := cf.NewClient("", "").Problemset(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	solved := map[string]bool{}
	tags := map[string]int{}
	for _, s := range subs {
		solved[fmt.Sprintf("%s/%s", s.ContestID, s.ProblemIndex)] = true
		for _, tag := range s.Tags {
			tags[tag]++
		}
	}
	stats := analyzePractice(subs, 1300, time.Now())
	for tag, n := range tags {
		if stats[tag].Total != n {
			t.Fatal(tag)
		}
	}
	if len(tags) < 33 {
		t.Fatal(len(tags))
	}
	req := domain.PracticeRequest{Count: len(catalog), Min: 800, Max: 5000}
	cards := selectProblems(catalog, subs, nil, req, 1300, time.Now())
	if len(cards) == 0 {
		t.Fatal("empty selection")
	}
	for _, c := range cards {
		if solved[c.ID] {
			t.Fatal("already solved", c.ID)
		}
	}
	t.Logf("%d solved, %d tags, %d verified candidates", len(subs), len(tags), len(cards))
}
