package service

import (
	"testing"
	"time"
	_ "time/tzdata"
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
	svc := NewChatService(nil, nil, nil, nil)
	base := time.Now()

	for i := 0; i < 10; i++ {
		if !svc.CheckRateLimit("127.0.0.1_sess1", base.Add(time.Duration(i)*time.Second)) {
			t.Fatalf("request %d should be allowed", i+1)
		}
	}
	if svc.CheckRateLimit("127.0.0.1_sess1", base.Add(15*time.Second)) {
		t.Fatalf("11th request within 60s should be rejected")
	}
	if !svc.CheckRateLimit("127.0.0.1_sess1", base.Add(61*time.Second)) {
		t.Fatalf("request after window expiration should be allowed")
	}
}
