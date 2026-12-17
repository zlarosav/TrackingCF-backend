package service

import (
	"context"
	"strings"
	"testing"

	"github.com/zlarosav/trackingcf-backend/internal/domain"
	cf "github.com/zlarosav/trackingcf-backend/internal/external/codeforces"
)

func TestProfileChatScope(t *testing.T) {
	open := &domain.User{Handle: "zxpty"}
	for _, p := range []chatProfile{{}, {user: open, own: true}, {user: open, username: "my_account"}} {
		calls := 0
		desc := p.describe(func(u *domain.User) string {
			calls++
			if u != open {
				t.Fatal("unexpected profile")
			}
			return "stats for " + u.Handle
		})
		if p.user == nil && calls != 0 || p.user != nil && calls != 1 || strings.Contains(desc, "my_account") {
			t.Fatal(desc)
		}
		if p.visiting() && !strings.Contains(desc, "tercera persona") {
			t.Fatal(desc)
		}
	}
}

func TestVisitedProfileRequests(t *testing.T) {
	p := chatProfile{username: "my_account", user: &domain.User{Handle: "zxpty"}}
	s := ChatService{}
	for _, msg := range []string{"Analiza mi perfil", "¿Y mis debilidades?", "Compárame con zxpty", "Revisa mi propia cuenta"} {
		r := s.answerChat(t.Context(), p, nil, msg)
		if !strings.Contains(r.Reply, "/u/my_account?tab=chat") || !strings.Contains(r.Reply, "zxpty") || r.Practice != nil {
			t.Fatal(r)
		}
	}
	for _, msg := range []string{"Recomiéndame un problema", "Dame otro", "¿Cuáles son sus debilidades?"} {
		if ownAnalysis.MatchString(msg) {
			t.Fatal(msg)
		}
	}
	for _, practice := range []bool{false, true} {
		for _, suggestion := range p.suggestions(practice) {
			if !strings.Contains(suggestion, "zxpty") || ownAnalysis.MatchString(suggestion) {
				t.Fatal(suggestion)
			}
		}
	}
}

func TestGeneralPractice(t *testing.T) {
	s := ChatService{catalog: problemCatalog{fetch: func(context.Context) ([]cf.CFProblem, error) {
		return []cf.CFProblem{{ContestID: 123, Index: "A", Name: "Test", Tags: []string{"dp"}, Rating: intPtr(1500)}}, nil
	}}}
	got := s.recommend(t.Context(), nil, nil, domain.PracticeRequest{Tags: []string{"dp"}, Min: 1500, Max: 1500})
	if !strings.Contains(got, generalPracticeIntro) || !strings.Contains(got, "123/A") {
		t.Fatal(got)
	}
}

func TestChatSessionAccountBoundary(t *testing.T) {
	s := ChatService{}
	if err := s.validateChatSession(t.Context(), 1, "1_legacy"); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"11_legacy", "2_token", "", "1_" + strings.Repeat("x", 100)} {
		if s.validateChatSession(t.Context(), 1, id) == nil {
			t.Errorf("accepted %q", id)
		}
	}
}
