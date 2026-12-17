package service

import (
	"fmt"
	"strings"
	"testing"

	"github.com/zlarosav/trackingcf-backend/internal/domain"
)

func TestChatTagContext(t *testing.T) {
	for _, stats := range []*domain.DetailedStats{nil, {}} {
		if got := formatTagContext(stats, 0); !strings.Contains(got, "Sin datos") || strings.Contains(got, "(0)") {
			t.Fatalf("missing data interpreted as zero practice: %s", got)
		}
	}
	few := formatTagContext(&domain.DetailedStats{TopTags: []domain.TopTagItem{
		{Tag: "math", Count: 3}, {Tag: "graphs", Count: 2},
	}}, 1400)
	_, low, ok := strings.Cut(few, "Tags clave poco practicados:")
	if !ok || !strings.Contains(low, "graphs(2)") || !strings.Contains(low, "trees(0)") || strings.Contains(low, "math") {
		t.Fatalf("incorrect practice threshold: %s", few)
	}

	// Snapshot of the public tag frequencies for Zxpty.
	tags := []domain.TopTagItem{
		{Tag: "greedy", Count: 550}, {Tag: "math", Count: 467}, {Tag: "implementation", Count: 429},
		{Tag: "brute force", Count: 260}, {Tag: "constructive algorithms", Count: 236}, {Tag: "sortings", Count: 200},
		{Tag: "strings", Count: 138}, {Tag: "number theory", Count: 118}, {Tag: "dp", Count: 107},
		{Tag: "data structures", Count: 96}, {Tag: "binary search", Count: 84}, {Tag: "two pointers", Count: 84},
		{Tag: "bitmasks", Count: 59}, {Tag: "dfs and similar", Count: 58}, {Tag: "graphs", Count: 53},
		{Tag: "games", Count: 33}, {Tag: "combinatorics", Count: 27}, {Tag: "trees", Count: 26},
		{Tag: "geometry", Count: 21}, {Tag: "dsu", Count: 19}, {Tag: "shortest paths", Count: 16},
		{Tag: "*special", Count: 7}, {Tag: "hashing", Count: 5}, {Tag: "interactive", Count: 3},
		{Tag: "probabilities", Count: 3}, {Tag: "flows", Count: 2}, {Tag: "ternary search", Count: 2},
		{Tag: "chinese remainder theorem", Count: 1}, {Tag: "divide and conquer", Count: 1}, {Tag: "fft", Count: 1},
		{Tag: "graph matchings", Count: 1}, {Tag: "matrices", Count: 1}, {Tag: "schedules", Count: 1},
	}
	got := formatTagContext(&domain.DetailedStats{TopTags: tags}, 1300)
	for _, tag := range tags {
		if !strings.Contains(got, fmt.Sprintf("%s(%d)", tag.Tag, tag.Count)) {
			t.Errorf("missing tag frequency: %v", tag)
		}
	}
	if strings.Contains(got, "poco practicados") {
		t.Fatalf("incorrectly flagged core tags: %s", got)
	}
}
