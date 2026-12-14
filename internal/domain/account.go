package domain

import (
	"sort"
	"time"
)

type PlatformDescriptor struct {
	Platform         string `json:"platform"`
	Label            string `json:"label"`
	Verifiable       bool   `json:"verifiable"`
	VerificationMode string `json:"verification_mode"` // "any_submission" | "accepted_only" | "none"
	ProfileURLPrefix string `json:"profile_url_prefix"`
}

var SupportedPlatforms = []PlatformDescriptor{
	{Platform: "CODEFORCES", Label: "Codeforces", Verifiable: true, VerificationMode: "any_submission", ProfileURLPrefix: "https://codeforces.com/profile/"},
	{Platform: "ATCODER", Label: "AtCoder", Verifiable: true, VerificationMode: "profile_token", ProfileURLPrefix: "https://atcoder.jp/users/"},
	{Platform: "CODECHEF", Label: "CodeChef", Verifiable: true, VerificationMode: "any_submission", ProfileURLPrefix: "https://www.codechef.com/users/"},
	{Platform: "LEETCODE", Label: "LeetCode", Verifiable: true, VerificationMode: "profile_token", ProfileURLPrefix: "https://leetcode.com/u/"},
	{Platform: "VJUDGE", Label: "VJudge", Verifiable: false, VerificationMode: "none", ProfileURLPrefix: "https://vjudge.net/user/"},
	{Platform: "USACO", Label: "USACO", Verifiable: false, VerificationMode: "none", ProfileURLPrefix: ""},
	{Platform: "BLITZCODING", Label: "Blitzcoding", Verifiable: false, VerificationMode: "none", ProfileURLPrefix: "https://blitzcoding.com/"},
	{Platform: "KATTIS", Label: "Kattis", Verifiable: false, VerificationMode: "none", ProfileURLPrefix: "https://open.kattis.com/users/"},
	{Platform: "SPOJ", Label: "SPOJ", Verifiable: false, VerificationMode: "none", ProfileURLPrefix: "https://www.spoj.com/users/"},
	{Platform: "CSES", Label: "CSES", Verifiable: false, VerificationMode: "none", ProfileURLPrefix: ""},
}

func FindPlatformDescriptor(platform string) (PlatformDescriptor, bool) {
	for _, p := range SupportedPlatforms {
		if p.Platform == platform {
			return p, true
		}
	}
	return PlatformDescriptor{}, false
}

func PlatformRank(platform string) int {
	for i, p := range SupportedPlatforms {
		if p.Platform == platform {
			return i
		}
	}
	return len(SupportedPlatforms) + 100
}

// SortHandlesForDisplay orders handles so that:
// 1. Verified handles come first (in SupportedPlatforms order)
// 2. Unverified handles from verifiable judges come next
// 3. Handles from non-verifiable judges come last
func SortHandlesForDisplay(handles []AccountHandle) []AccountHandle {
	out := make([]AccountHandle, len(handles))
	copy(out, handles)
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.IsVerified != b.IsVerified {
			return a.IsVerified
		}
		da, _ := FindPlatformDescriptor(a.Platform)
		db, _ := FindPlatformDescriptor(b.Platform)
		if da.Verifiable != db.Verifiable {
			return da.Verifiable
		}
		return PlatformRank(a.Platform) < PlatformRank(b.Platform)
	})
	return out
}

const PrimaryAdminUsername = "zlarosav"

type Account struct {
	ID                  int        `json:"id"`
	Username            string     `json:"username"`
	Email               string     `json:"email"`
	PasswordHash        string     `json:"-"`
	IsAdmin             bool       `json:"is_admin"`
	TrackedUserID       *int       `json:"tracked_user_id"`
	TrackedHandle       *string    `json:"tracked_handle,omitempty"`
	AvatarURL           *string    `json:"avatar_url,omitempty"`
	TrackingStatus      string     `json:"tracking_status"`
	TrackingRequestedAt *time.Time `json:"tracking_requested_at"`
	TrackingApprovedAt  *time.Time `json:"tracking_approved_at"`
	TrackingApprovedBy  *int       `json:"tracking_approved_by"`
	CreatedAt           time.Time  `json:"created_at"`
	UpdatedAt           time.Time  `json:"updated_at"`
}

type CustomSocialLink struct {
	Label string `json:"label"`
	URL   string `json:"url"`
}

type SocialLinks struct {
	GitHub    string             `json:"github,omitempty"`
	LinkedIn  string             `json:"linkedin,omitempty"`
	Instagram string             `json:"instagram,omitempty"`
	X         string             `json:"x,omitempty"`
	Website   string             `json:"website,omitempty"`
	Custom    []CustomSocialLink `json:"custom,omitempty"`
}

func (s SocialLinks) IsEmpty() bool {
	return s.GitHub == "" && s.LinkedIn == "" && s.Instagram == "" && s.X == "" && s.Website == "" && len(s.Custom) == 0
}

type AccountProfile struct {
	AccountID      int         `json:"account_id,omitempty"`
	FirstName      *string     `json:"first_name"`
	LastName       *string     `json:"last_name"`
	Bio            *string     `json:"bio"`
	University     *string     `json:"university"`
	Career         *string     `json:"career"`
	AdmissionYear  *int        `json:"admission_year"`
	GraduationYear *int        `json:"graduation_year"`
	ShowPersonal   bool        `json:"show_personal"`
	ShowAcademic   bool        `json:"show_academic"`
	ShowHandles    bool        `json:"show_handles"`
	ShowSocials    bool        `json:"show_socials"`
	SocialLinks    SocialLinks `json:"social_links"`
	UpdatedAt      *time.Time  `json:"updated_at,omitempty"`
}

type AccountHandle struct {
	ID         int        `json:"id,omitempty"`
	AccountID  int        `json:"account_id,omitempty"`
	Platform   string     `json:"platform"`
	Handle     string     `json:"handle"`
	IsVerified bool       `json:"is_verified"`
	VerifiedAt *time.Time `json:"verified_at"`
}

type VerificationProblem struct {
	ID          int    `json:"id"`
	Platform    string `json:"platform"`
	ContestID   string `json:"contest_id"`
	ProblemCode string `json:"problem_code"`
	ProblemName string `json:"problem_name"`
	ProblemURL  string `json:"problem_url"`
}

type VerificationChallenge struct {
	ID                int                  `json:"id"`
	AccountID         int                  `json:"account_id,omitempty"`
	Platform          string               `json:"platform"`
	Handle            string               `json:"handle"`
	ProblemID         *int                 `json:"problem_id,omitempty"`
	VerificationToken *string              `json:"verification_token,omitempty"`
	Status            string               `json:"status"`
	StartedAt         time.Time            `json:"started_at"`
	ExpiresAt         time.Time            `json:"expires_at"`
	LastCheckedAt     *time.Time           `json:"last_checked_at"`
	VerifiedAt        *time.Time           `json:"verified_at"`
	Problem           *VerificationProblem `json:"problem,omitempty"`
}

type AccountMeResponse struct {
	Account          Account                 `json:"account"`
	Profile          AccountProfile          `json:"profile"`
	Handles          []AccountHandle         `json:"handles"`
	ActiveChallenges []VerificationChallenge `json:"active_challenges"`
	Platforms        []PlatformDescriptor    `json:"platforms"`
}

type PublicAccountProfile struct {
	Username       string          `json:"username"`
	HasAccount     bool            `json:"has_account"`
	AvatarURL      *string         `json:"avatar_url,omitempty"`
	FirstName      *string         `json:"first_name"`
	LastName       *string         `json:"last_name"`
	Bio            *string         `json:"bio"`
	University     *string         `json:"university"`
	Career         *string         `json:"career"`
	AdmissionYear  *int            `json:"admission_year"`
	GraduationYear *int            `json:"graduation_year"`
	ShowPersonal   bool            `json:"show_personal"`
	ShowAcademic   bool            `json:"show_academic"`
	ShowHandles    bool            `json:"show_handles"`
	ShowSocials    bool            `json:"show_socials"`
	SocialLinks    SocialLinks     `json:"social_links"`
	TrackingStatus string          `json:"tracking_status"`
	TrackedHandle  *string         `json:"tracked_handle"`
	Handles        []AccountHandle `json:"handles"`
	CreatedAt      time.Time       `json:"created_at"`
}

type AdminAccountItem struct {
	ID                  int             `json:"id"`
	Username            string          `json:"username"`
	Email               string          `json:"email"`
	IsAdmin             bool            `json:"is_admin"`
	TrackedUserID       *int            `json:"tracked_user_id"`
	TrackedHandle       *string         `json:"tracked_handle"`
	TrackingStatus      string          `json:"tracking_status"`
	TrackingRequestedAt *time.Time      `json:"tracking_requested_at"`
	TrackingApprovedAt  *time.Time      `json:"tracking_approved_at"`
	CreatedAt           time.Time       `json:"created_at"`
	Profile             AccountProfile  `json:"profile"`
	Handles             []AccountHandle `json:"handles"`
}
