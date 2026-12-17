package service

import (
	"testing"
	"time"
	_ "time/tzdata"

	"github.com/zlarosav/trackingcf-backend/internal/domain"
	"github.com/zlarosav/trackingcf-backend/internal/external/codeforces"
)

func intPtr(v int) *int { return &v }

func TestCalculateScoreAndCategory(t *testing.T) {
	tests := []struct {
		rating   *int
		wantPts  int
		wantCat  string
	}{
		{nil, 1, "no_rating"},
		{intPtr(800), 1, "800_900"},
		{intPtr(900), 1, "800_900"},
		{intPtr(1000), 2, "1000"},
		{intPtr(1100), 3, "1100"},
		{intPtr(1200), 5, "1200_plus"},
		{intPtr(1900), 5, "1200_plus"},
		{intPtr(700), 0, "other"},
	}

	for _, tc := range tests {
		if got := CalculateScore(tc.rating); got != tc.wantPts {
			t.Errorf("CalculateScore(%v) = %d, want %d", tc.rating, got, tc.wantPts)
		}
		if got := GetRatingCategory(tc.rating); got != tc.wantCat {
			t.Errorf("GetRatingCategory(%v) = %s, want %s", tc.rating, got, tc.wantCat)
		}
	}
}

func TestCalculateStreakFromTimes_LimaTimezone(t *testing.T) {
	loc, err := time.LoadLocation("America/Lima")
	if err != nil {
		t.Fatal(err)
	}

	now := time.Date(2026, 12, 13, 12, 0, 0, 0, loc)
	// Submissions: today (Dec 13), yesterday (Dec 12), day before (Dec 11), gap, Dec 9
	times := []time.Time{
		time.Date(2026, 12, 13, 9, 0, 0, 0, loc),
		time.Date(2026, 12, 12, 23, 30, 0, 0, loc),
		time.Date(2026, 12, 11, 10, 0, 0, 0, loc),
		time.Date(2026, 12, 9, 10, 0, 0, 0, loc),
	}

	streak, lastDate := CalculateStreakFromTimes(times, now, loc)
	if streak != 3 {
		t.Fatalf("streak = %d, want 3", streak)
	}
	if lastDate == nil || *lastDate != "2026-12-13" {
		t.Fatalf("lastDate = %v, want 2026-12-13", lastDate)
	}
	if !IsStreakActive(lastDate, streak, now, loc) {
		t.Fatalf("expected streak to be active today")
	}

	// Yesterday-only streak is still valid (streak=2) but not active today
	yesterdayOnly := []time.Time{
		time.Date(2026, 12, 12, 18, 0, 0, 0, loc),
		time.Date(2026, 12, 11, 18, 0, 0, 0, loc),
	}
	s2, d2 := CalculateStreakFromTimes(yesterdayOnly, now, loc)
	if s2 != 2 || d2 == nil || *d2 != "2026-12-12" {
		t.Fatalf("yesterday-only streak = (%d, %v), want (2, 2026-12-12)", s2, d2)
	}
	if IsStreakActive(d2, s2, now, loc) {
		t.Fatalf("expected yesterday-only streak to not be active today")
	}

	// Gap > 1 day breaks streak
	broken := []time.Time{time.Date(2026, 12, 10, 12, 0, 0, 0, loc)}
	s3, d3 := CalculateStreakFromTimes(broken, now, loc)
	if s3 != 0 || d3 != nil {
		t.Fatalf("broken streak = (%d, %v), want (0, nil)", s3, d3)
	}
}

func TestChatRateLimiter(t *testing.T) {
	loc, _ := time.LoadLocation("America/Lima")
	svc := NewChatService(nil, nil, nil, nil, nil, nil, nil, loc, ChatLimits{
		PerMinute:   3,
		DailyUser:   5,
		DailyGlobal: 6,
	})
	base := time.Date(2026, 12, 13, 10, 0, 0, 0, loc)

	// 3 requests within 1 minute should pass
	for i := 0; i < 3; i++ {
		q, err := svc.ConsumeQuota(42, base.Add(time.Duration(i)*time.Second))
		if err != nil {
			t.Fatalf("request %d should be allowed: %v", i+1, err)
		}
		if q.Remaining != 5-(i+1) {
			t.Fatalf("remaining = %d, want %d", q.Remaining, 5-(i+1))
		}
	}
	// 4th within 60s should fail per-minute limit
	if _, err := svc.ConsumeQuota(42, base.Add(15*time.Second)); err == nil {
		t.Fatalf("4th request within 60s should be rejected")
	}

	// After 61s, requests 4 and 5 succeed, 6th hits per-user daily limit
	for i := 0; i < 2; i++ {
		if _, err := svc.ConsumeQuota(42, base.Add(time.Duration(65+i)*time.Second)); err != nil {
			t.Fatalf("post-window request %d should be allowed: %v", i+4, err)
		}
	}
	if _, err := svc.ConsumeQuota(42, base.Add(70*time.Second)); err == nil {
		t.Fatalf("6th request same day should hit per-user daily limit")
	}

	// Different user can use remaining global quota (1 left), then hits global daily cap
	if _, err := svc.ConsumeQuota(99, base.Add(71*time.Second)); err != nil {
		t.Fatalf("second user should be allowed while global quota remains: %v", err)
	}
	if _, err := svc.ConsumeQuota(99, base.Add(72*time.Second)); err == nil {
		t.Fatalf("should hit global daily cap")
	}

	// Next day resets daily counters cleanly
	nextDay := base.Add(24 * time.Hour)
	if q, err := svc.ConsumeQuota(42, nextDay); err != nil || q.Remaining != 4 {
		t.Fatalf("next day should reset quota, got q=%+v err=%v", q, err)
	}
}

func TestCleanSocialLinks(t *testing.T) {
	cleaned, err := CleanSocialLinks(domain.SocialLinks{
		GitHub:    "@zlarosav",
		Instagram: "zlarosav",
		LinkedIn:  "https://linkedin.com/in/zlarosav",
		Website:   "zlarosav.dev",
		Custom: []domain.CustomSocialLink{
			{Label: "Blog", URL: "https://blog.example.com/cp"},
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cleaned.GitHub != "https://github.com/zlarosav" {
		t.Fatalf("github=%q", cleaned.GitHub)
	}
	if cleaned.Instagram != "https://instagram.com/zlarosav" {
		t.Fatalf("instagram=%q", cleaned.Instagram)
	}
	if cleaned.Website != "https://zlarosav.dev" {
		t.Fatalf("website=%q", cleaned.Website)
	}
	if len(cleaned.Custom) != 1 || cleaned.Custom[0].Label != "Blog" {
		t.Fatalf("custom=%+v", cleaned.Custom)
	}

	if _, err := CleanSocialLinks(domain.SocialLinks{Website: "javascript:alert(1)"}); err == nil {
		t.Fatalf("expected javascript: URL to be rejected")
	}
}

func TestFilterValidSubmissions_FullHistoryAndDedup(t *testing.T) {
	subs := []codeforces.CFSubmission{
		{Verdict: "OK", CreationTimeSeconds: 1735689600, Problem: codeforces.CFProblem{ContestID: 100, Index: "A", Name: "P1"}},
		{Verdict: "WRONG_ANSWER", CreationTimeSeconds: 1735689500, Problem: codeforces.CFProblem{ContestID: 100, Index: "B", Name: "P2"}},
		// Duplicate problem resolved earlier (pre-2024) should be deduplicated
		{Verdict: "OK", CreationTimeSeconds: 1600000000, Problem: codeforces.CFProblem{ContestID: 100, Index: "A", Name: "P1"}},
		// Unique problem resolved in 2020 (pre-2024) MUST be kept now
		{Verdict: "OK", CreationTimeSeconds: 1580000000, Problem: codeforces.CFProblem{ContestID: 4, Index: "A", Name: "Watermelon"}},
	}
	got := FilterValidSubmissions(subs)
	if len(got) != 2 {
		t.Fatalf("expected 2 valid submissions (including pre-2024), got %d: %+v", len(got), got)
	}
	if got[1].Problem.ContestID != 4 || got[1].Problem.Index != "A" {
		t.Fatalf("expected pre-2024 problem 4A to be retained, got %+v", got[1].Problem)
	}
}
