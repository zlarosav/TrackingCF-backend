package service

import (
	"sort"
	"time"
)

// CalculateStreakFromTimes computes the active/pending streak length and latest active date (YYYY-MM-DD)
// in the configured timezone, matching the original Luxon-based algorithm.
func CalculateStreakFromTimes(times []time.Time, now time.Time, loc *time.Location) (int, *string) {
	if len(times) == 0 {
		return 0, nil
	}
	if loc == nil {
		loc = time.UTC
	}

	uniqueDays := make(map[string]struct{})
	for _, ts := range times {
		dayKey := ts.In(loc).Format("2006-01-02")
		uniqueDays[dayKey] = struct{}{}
	}

	if len(uniqueDays) == 0 {
		return 0, nil
	}

	sortedDays := make([]string, 0, len(uniqueDays))
	for day := range uniqueDays {
		sortedDays = append(sortedDays, day)
	}
	sort.Sort(sort.Reverse(sort.StringSlice(sortedDays)))

	localNow := now.In(loc)
	todayStr := localNow.Format("2006-01-02")
	yesterdayStr := localNow.AddDate(0, 0, -1).Format("2006-01-02")

	lastSubmissionDay := sortedDays[0]
	if lastSubmissionDay != todayStr && lastSubmissionDay != yesterdayStr {
		return 0, nil
	}

	streak := 1
	currentDayStr := lastSubmissionDay

	for i := 1; i < len(sortedDays); i++ {
		currentDt, err := time.ParseInLocation("2006-01-02", currentDayStr, loc)
		if err != nil {
			break
		}
		expectedPrevStr := currentDt.AddDate(0, 0, -1).Format("2006-01-02")
		if sortedDays[i] == expectedPrevStr {
			streak++
			currentDayStr = sortedDays[i]
		} else {
			break
		}
	}

	return streak, &lastSubmissionDay
}

// IsStreakActive returns true only if currentStreak > 0 and lastStreakDate matches today in loc.
func IsStreakActive(lastStreakDate *string, currentStreak int, now time.Time, loc *time.Location) bool {
	if lastStreakDate == nil || *lastStreakDate == "" || currentStreak <= 0 {
		return false
	}
	if loc == nil {
		loc = time.UTC
	}
	raw := *lastStreakDate
	if len(raw) > 10 {
		raw = raw[:10]
	}
	todayStr := now.In(loc).Format("2006-01-02")
	return raw == todayStr
}
