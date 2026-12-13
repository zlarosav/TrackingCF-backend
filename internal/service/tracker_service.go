package service

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/zlarosav/trackingcf-backend/internal/domain"
	"github.com/zlarosav/trackingcf-backend/internal/external/atcoder"
	"github.com/zlarosav/trackingcf-backend/internal/external/codeforces"
	"github.com/zlarosav/trackingcf-backend/internal/repository"
)

const cutoffTimestamp2024 int64 = 1704067200 // 2024-01-01 00:00:00 UTC

type TrackerService struct {
	userRepo           *repository.UserRepository
	submissionRepo     *repository.SubmissionRepository
	contestRepo        *repository.ContestRepository
	metaRepo           *repository.MetadataRepository
	statsSvc           *StatsService
	notifSvc           *NotificationService
	cfClient           *codeforces.Client
	acClient           *atcoder.Client
	loc                *time.Location
	trackingInProgress atomic.Bool
}

func NewTrackerService(
	userRepo *repository.UserRepository,
	submissionRepo *repository.SubmissionRepository,
	contestRepo *repository.ContestRepository,
	metaRepo *repository.MetadataRepository,
	statsSvc *StatsService,
	notifSvc *NotificationService,
	cfClient *codeforces.Client,
	acClient *atcoder.Client,
	loc *time.Location,
) *TrackerService {
	return &TrackerService{
		userRepo:       userRepo,
		submissionRepo: submissionRepo,
		contestRepo:    contestRepo,
		metaRepo:       metaRepo,
		statsSvc:       statsSvc,
		notifSvc:       notifSvc,
		cfClient:       cfClient,
		acClient:       acClient,
		loc:            loc,
	}
}

func FilterValidSubmissions(submissions []codeforces.CFSubmission) []codeforces.CFSubmission {
	seen := make(map[string]struct{})
	valid := make([]codeforces.CFSubmission, 0)
	for _, sub := range submissions {
		if sub.Verdict != "OK" {
			continue
		}
		if sub.CreationTimeSeconds < cutoffTimestamp2024 {
			continue
		}
		key := fmt.Sprintf("%d%s", sub.Problem.ContestID, sub.Problem.Index)
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		valid = append(valid, sub)
	}
	return valid
}

func FormatCFSubmission(sub codeforces.CFSubmission) domain.SubmissionInput {
	tags := sub.Problem.Tags
	if tags == nil {
		tags = []string{}
	}
	return domain.SubmissionInput{
		Platform:       "CODEFORCES",
		ContestID:      fmt.Sprintf("%d", sub.Problem.ContestID),
		ProblemIndex:   sub.Problem.Index,
		ProblemName:    sub.Problem.Name,
		Rating:         sub.Problem.Rating,
		Tags:           tags,
		SubmissionTime: time.Unix(sub.CreationTimeSeconds, 0).UTC(),
	}
}

func (s *TrackerService) TrackUser(ctx context.Context, handle string) domain.TrackResult {
	return s.trackUserInternal(codeforces.WithInteractivePriority(ctx), handle, nil)
}

func (s *TrackerService) trackUserInternal(ctx context.Context, handle string, prefetchedInfo *codeforces.CFUser) domain.TrackResult {
	slog.Info("Tracking user", "handle", handle)

	user, err := s.userRepo.FindByHandle(ctx, handle)
	if err != nil {
		errMsg := err.Error()
		return domain.TrackResult{Handle: handle, Error: &errMsg}
	}
	if user == nil {
		errMsg := fmt.Sprintf("Usuario %s no encontrado en la base de datos", handle)
		return domain.TrackResult{Handle: handle, Error: &errMsg}
	}

	currentAvatar := user.AvatarURL
	currentRating := user.Rating
	currentRank := user.Rank

	// Update profile info from Codeforces (using batched prefetch when available)
	cfInfo := prefetchedInfo
	var infoErr error
	if cfInfo == nil {
		cfInfo, infoErr = s.cfClient.GetUserInfo(ctx, handle)
	}
	if infoErr != nil || cfInfo == nil {
		if infoErr != nil {
			slog.Warn("Could not update Codeforces profile", "handle", handle, "error", infoErr)
		}
	} else {
		rawAvatar := cfInfo.Avatar
		if rawAvatar == "" {
			rawAvatar = cfInfo.TitlePhoto
		}
		normAvatar := codeforces.NormalizeAvatarURL(rawAvatar)
		var avatarPtr *string
		if normAvatar != "" {
			avatarPtr = &normAvatar
		}
		var rankPtr *string
		if cfInfo.Rank != "" {
			rankPtr = &cfInfo.Rank
		}

		if err := s.userRepo.UpdateUserInfo(ctx, user.ID, domain.UserProfileUpdate{
			AvatarURL:          avatarPtr,
			Rating:             cfInfo.Rating,
			Rank:               rankPtr,
			LastSubmissionTime: user.LastSubmissionTime,
		}); err == nil {
			currentAvatar = avatarPtr
			currentRating = cfInfo.Rating
			currentRank = rankPtr
		}

		if user.Rank != nil && cfInfo.Rank != "" && *user.Rank != cfInfo.Rank {
			oldR := 0
			if user.Rating != nil {
				oldR = *user.Rating
			}
			newR := 0
			if cfInfo.Rating != nil {
				newR = *cfInfo.Rating
			}
			if newR > oldR {
				rel := handle
				s.notifSvc.CreateNotification(
					ctx,
					"RANK_UP",
					fmt.Sprintf("🚀 %s ha alcanzado un nuevo rango: %s!", handle, cfInfo.Rank),
					&rel,
					nil,
					24,
				)
			}
		}
	}

	count := 500
	if user.LastSubmissionTime != nil {
		count = 100
	}
	rawSubs, err := s.cfClient.GetUserSubmissions(ctx, handle, count)
	if err != nil {
		errMsg := err.Error()
		slog.Error("Error tracking user", "handle", handle, "error", errMsg)
		return domain.TrackResult{Handle: handle, Error: &errMsg}
	}
	if len(rawSubs) == 0 {
		return domain.TrackResult{Handle: handle, NewSubmissions: 0}
	}

	validSubs := FilterValidSubmissions(rawSubs)
	if len(validSubs) == 0 {
		return domain.TrackResult{Handle: handle, NewSubmissions: 0}
	}

	formatted := make([]domain.SubmissionInput, 0, len(validSubs))
	for _, sub := range validSubs {
		formatted = append(formatted, FormatCFSubmission(sub))
	}

	newCount, err := s.submissionRepo.BulkUpsert(ctx, user.ID, formatted)
	if err != nil {
		errMsg := err.Error()
		return domain.TrackResult{Handle: handle, Error: &errMsg}
	}

	if newCount > 0 && len(formatted) > 0 {
		latestTime := formatted[0].SubmissionTime
		_ = s.userRepo.UpdateUserInfo(ctx, user.ID, domain.UserProfileUpdate{
			AvatarURL:          currentAvatar,
			Rating:             currentRating,
			Rank:               currentRank,
			LastSubmissionTime: &latestTime,
		})
	}

	// Optional AtCoder tracking behind feature flag
	if meta, metaErr := s.metaRepo.GetMultiple(ctx, []string{FeatureAtCoderSubmissions}); metaErr == nil && ParseFlagValue(meta[FeatureAtCoderSubmissions]) {
		if user.AtCoderHandle != nil && *user.AtCoderHandle != "" {
			var fromSec int64 = 1735689600
			if lastAtcoder, acErr := s.submissionRepo.GetLastSubmissionTimeByPlatform(ctx, user.ID, "ATCODER"); acErr == nil && lastAtcoder != nil {
				fromSec = lastAtcoder.Unix()
			}
			if acSubs, acErr := s.acClient.NormalizeAcceptedSubmissions(ctx, *user.AtCoderHandle, fromSec); acErr != nil {
				slog.Error("Error tracking AtCoder", "handle", handle, "error", acErr)
			} else if len(acSubs) > 0 {
				if _, upErr := s.submissionRepo.BulkUpsert(ctx, user.ID, acSubs); upErr != nil {
					slog.Error("Error saving AtCoder submissions", "handle", handle, "error", upErr)
				}
			}
		}
	}

	if _, err := s.statsSvc.CalculateUserStats(ctx, user.ID); err != nil {
		errMsg := err.Error()
		return domain.TrackResult{Handle: handle, Error: &errMsg}
	}

	if newCount > 0 && len(formatted) > 0 {
		if times, tErr := s.submissionRepo.GetSubmissionTimesByUser(ctx, user.ID); tErr == nil {
			streak, lastDate := CalculateStreakFromTimes(times, time.Now(), s.loc)
			_ = s.userRepo.UpdateStreak(ctx, user.ID, streak, lastDate)
		}
	}

	_ = s.userRepo.UpdateLastUpdated(ctx, user.ID)
	slog.Info("User tracked", "handle", handle, "newSubmissions", newCount)

	return domain.TrackResult{
		Handle:         handle,
		NewSubmissions: newCount,
	}
}

func (s *TrackerService) TrackAllUsers(ctx context.Context) ([]domain.TrackResult, error) {
	if !s.trackingInProgress.CompareAndSwap(false, true) {
		slog.Warn("Tracking already in progress, skipping overlapping run")
		return []domain.TrackResult{}, nil
	}
	defer s.trackingInProgress.Store(false)

	users, err := s.userRepo.ListEnabledUsers(ctx)
	if err != nil {
		return nil, err
	}
	if len(users) == 0 {
		slog.Info("No enabled users to track")
		return []domain.TrackResult{}, nil
	}

	slog.Info("Starting paced tracking run", "enabledUsers", len(users))

	// Batch user.info: 100 users in 1 Codeforces API call instead of 100 calls.
	handles := make([]string, 0, len(users))
	for _, u := range users {
		handles = append(handles, u.Handle)
	}
	infoByHandle := s.cfClient.GetUsersInfoBatch(ctx, handles)

	results := make([]domain.TrackResult, 0, len(users))
	totalNew := 0
	errorCount := 0

	for _, u := range users {
		if err := ctx.Err(); err != nil {
			return results, err
		}
		var prefetched *codeforces.CFUser
		if info, ok := infoByHandle[strings.ToLower(u.Handle)]; ok {
			copyInfo := info
			prefetched = &copyInfo
		}
		res := s.trackUserInternal(ctx, u.Handle, prefetched)
		results = append(results, res)
		totalNew += res.NewSubmissions
		if res.Error != nil {
			errorCount++
		}
	}

	nowUTC := time.Now().UTC().Format("2006-01-02 15:04:05")
	if err := s.metaRepo.Upsert(ctx, "last_tracker_run", nowUTC); err != nil {
		slog.Warn("Could not update last_tracker_run", "error", err)
	}

	slog.Info("Tracking completed", "users", len(users), "newSubmissions", totalNew, "errors", errorCount)
	return results, nil
}

// SyncRatingHistoryIfChanged checks lightweight user.rating first and only fetches
// heavy user.status(5000) + contest.standings when a user has new rated contests.
func (s *TrackerService) SyncRatingHistoryIfChanged(ctx context.Context, userID int, handle string) (bool, error) {
	ratingHistory, err := s.cfClient.GetUserRatingHistory(ctx, handle)
	if err != nil {
		return false, err
	}

	cachedRaw, found, err := s.userRepo.FindRatingHistory(ctx, handle)
	if err == nil && found && len(cachedRaw) > 0 {
		var cached []EnrichedRatingEvent
		if json.Unmarshal(cachedRaw, &cached) == nil && len(cached) == len(ratingHistory) {
			if len(cached) == 0 || cached[len(cached)-1].ContestID == ratingHistory[len(ratingHistory)-1].ContestID {
				return false, nil
			}
		}
	}

	richHistory, err := s.GetEnrichedRatingHistory(ctx, handle)
	if err != nil {
		return false, err
	}
	if err := s.userRepo.UpdateRatingHistory(ctx, userID, richHistory); err != nil {
		return false, err
	}
	return true, nil
}

type BackfillResult struct {
	Handle         string  `json:"handle"`
	NewSubmissions int     `json:"newSubmissions,omitempty"`
	Error          *string `json:"error,omitempty"`
}

func (s *TrackerService) BackfillAllEnabledUsers(ctx context.Context) ([]BackfillResult, error) {
	users, err := s.userRepo.ListEnabledUsers(ctx)
	if err != nil {
		return nil, err
	}
	results := make([]BackfillResult, 0)

	for _, u := range users {
		raw, err := s.cfClient.GetUserSubmissions(ctx, u.Handle, 5000)
		if err != nil {
			msg := err.Error()
			results = append(results, BackfillResult{Handle: u.Handle, Error: &msg})
			continue
		}
		if len(raw) == 0 {
			continue
		}

		formatted := make([]domain.SubmissionInput, 0)
		for _, sub := range raw {
			if sub.Verdict != "OK" || sub.CreationTimeSeconds < cutoffTimestamp2024 {
				continue
			}
			formatted = append(formatted, FormatCFSubmission(sub))
		}
		if len(formatted) == 0 {
			continue
		}

		newCount, err := s.submissionRepo.BulkUpsert(ctx, u.ID, formatted)
		if err != nil {
			msg := err.Error()
			results = append(results, BackfillResult{Handle: u.Handle, Error: &msg})
			continue
		}
		_, _ = s.statsSvc.CalculateUserStats(ctx, u.ID)
		if newCount > 0 {
			_ = s.userRepo.UpdateLastSubmissionTime(ctx, u.ID, formatted[0].SubmissionTime)
		}
		results = append(results, BackfillResult{Handle: u.Handle, NewSubmissions: newCount})

		select {
		case <-ctx.Done():
			return results, ctx.Err()
		case <-time.After(600 * time.Millisecond):
		}
	}

	return results, nil
}

type EnrichedContestProblem struct {
	Index     string   `json:"index"`
	Name      string   `json:"name"`
	Rating    *int     `json:"rating,omitempty"`
	Tags      []string `json:"tags"`
	Verdict   *string  `json:"verdict"`
	Attempted bool     `json:"attempted"`
}

type EnrichedRatingEvent struct {
	ContestID               int                      `json:"contestId"`
	ContestName             string                   `json:"contestName"`
	Handle                  string                   `json:"handle"`
	Rank                    int                      `json:"rank"`
	RatingUpdateTimeSeconds int64                    `json:"ratingUpdateTimeSeconds"`
	OldRating               int                      `json:"oldRating"`
	NewRating               int                      `json:"newRating"`
	Problems                []EnrichedContestProblem `json:"problems"`
}

func (s *TrackerService) GetEnrichedRatingHistory(ctx context.Context, handle string) ([]EnrichedRatingEvent, error) {
	var (
		ratingHistory []codeforces.CFRatingChange
		submissions   []codeforces.CFSubmission
		ratingErr     error
		subsErr       error
		wg            sync.WaitGroup
	)
	wg.Add(2)
	go func() {
		defer wg.Done()
		ratingHistory, ratingErr = s.cfClient.GetUserRatingHistory(ctx, handle)
	}()
	go func() {
		defer wg.Done()
		submissions, subsErr = s.cfClient.GetUserSubmissions(ctx, handle, 5000)
	}()
	wg.Wait()

	if ratingErr != nil {
		return nil, ratingErr
	}
	if subsErr != nil {
		return nil, subsErr
	}
	if len(ratingHistory) == 0 {
		return []EnrichedRatingEvent{}, nil
	}

	contestIDSet := make(map[int]struct{})
	contestIDStrs := make([]string, 0)
	for _, r := range ratingHistory {
		if _, seen := contestIDSet[r.ContestID]; !seen {
			contestIDSet[r.ContestID] = struct{}{}
			contestIDStrs = append(contestIDStrs, strconv.Itoa(r.ContestID))
		}
	}

	cachedRaw, err := s.contestRepo.GetProblemsByIDs(ctx, contestIDStrs)
	if err != nil {
		return nil, err
	}

	contestProblemsMap := make(map[int][]codeforces.CFProblem)
	for idStr, raw := range cachedRaw {
		cid, convErr := strconv.Atoi(idStr)
		if convErr != nil {
			continue
		}
		var probs []codeforces.CFProblem
		if jsonErr := json.Unmarshal(raw, &probs); jsonErr == nil {
			contestProblemsMap[cid] = probs
		}
	}

	for _, r := range ratingHistory {
		if _, exists := contestProblemsMap[r.ContestID]; exists {
			continue
		}
		probs, fetchErr := s.cfClient.GetContestStandingsProblems(ctx, r.ContestID)
		if fetchErr != nil {
			slog.Warn("Failed caching contest problems", "contestId", r.ContestID, "error", fetchErr)
			contestProblemsMap[r.ContestID] = []codeforces.CFProblem{}
		} else {
			contestProblemsMap[r.ContestID] = probs
			rawProbs, _ := json.Marshal(probs)
			_ = s.contestRepo.UpsertProblemsCache(ctx, strconv.Itoa(r.ContestID), r.ContestName, int(r.RatingUpdateTimeSeconds), rawProbs)
		}

		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}

	subsByContest := make(map[int][]codeforces.CFSubmission)
	for _, sub := range submissions {
		subsByContest[sub.ContestID] = append(subsByContest[sub.ContestID], sub)
	}

	richHistory := make([]EnrichedRatingEvent, 0, len(ratingHistory))
	for _, contest := range ratingHistory {
		globalProblems := contestProblemsMap[contest.ContestID]
		contestSubs := subsByContest[contest.ContestID]

		userStatus := make(map[string]string)
		for _, sub := range contestSubs {
			idx := sub.Problem.Index
			prev, hasPrev := userStatus[idx]
			if !hasPrev || (sub.Verdict == "OK" && prev != "OK") {
				userStatus[idx] = sub.Verdict
			}
		}

		problems := make([]EnrichedContestProblem, 0, len(globalProblems))
		for _, p := range globalProblems {
			tags := p.Tags
			if tags == nil {
				tags = []string{}
			}
			verdictStr, attempted := userStatus[p.Index]
			var verdictPtr *string
			if attempted {
				v := verdictStr
				verdictPtr = &v
			}
			problems = append(problems, EnrichedContestProblem{
				Index:     p.Index,
				Name:      p.Name,
				Rating:    p.Rating,
				Tags:      tags,
				Verdict:   verdictPtr,
				Attempted: attempted,
			})
		}

		sort.Slice(problems, func(i, j int) bool {
			if len(problems[i].Index) != len(problems[j].Index) {
				return len(problems[i].Index) < len(problems[j].Index)
			}
			return problems[i].Index < problems[j].Index
		})

		richHistory = append(richHistory, EnrichedRatingEvent{
			ContestID:               contest.ContestID,
			ContestName:             contest.ContestName,
			Handle:                  contest.Handle,
			Rank:                    contest.Rank,
			RatingUpdateTimeSeconds: contest.RatingUpdateTimeSeconds,
			OldRating:               contest.OldRating,
			NewRating:               contest.NewRating,
			Problems:                problems,
		})
	}

	return richHistory, nil
}
