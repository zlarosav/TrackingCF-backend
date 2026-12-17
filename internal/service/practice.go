package service

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/zlarosav/trackingcf-backend/internal/domain"
	cf "github.com/zlarosav/trackingcf-backend/internal/external/codeforces"
)

type problemCatalog struct {
	mu       sync.Mutex
	fetch    func(context.Context) ([]cf.CFProblem, error)
	problems []cf.CFProblem
	expires  time.Time
}

func (c *problemCatalog) get(ctx context.Context) ([]cf.CFProblem, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if time.Now().Before(c.expires) {
		return c.problems, nil
	}
	data, err := c.fetch(ctx)
	if err != nil {
		return nil, err
	}
	c.problems = data
	c.expires = time.Now().Add(24 * time.Hour)
	return data, nil
}

type practiceStats struct {
	Total, Days30, Days90, Near int
	Ratings                     map[int]int
}

func targetRange(rating int) (int, int) {
	if rating <= 0 {
		return 800, 1000
	}
	return max(800, rating-100), max(800, rating+200)
}

func fundamentals(rating int) []string {
	tags := []string{"implementation", "math", "greedy", "brute force", "strings", "sortings"}
	if rating >= 1000 {
		tags = append(tags, "binary search", "two pointers", "constructive algorithms", "number theory")
	}
	if rating >= 1200 {
		tags = append(tags, "data structures", "dp", "graphs", "dfs and similar")
	}
	if rating >= 1400 {
		tags = append(tags, "trees", "dsu", "shortest paths", "bitmasks")
	}
	return tags
}

func analyzePractice(subs []domain.Submission, rating int, now time.Time) map[string]*practiceStats {
	lo, hi := targetRange(rating)
	cut30, cut90 := now.AddDate(0, 0, -30), now.AddDate(0, 0, -90)
	topics := map[string]*practiceStats{}
	for _, t := range fundamentals(rating) {
		topics[t] = &practiceStats{Ratings: map[int]int{}}
	}
	for _, sub := range subs {
		difficulty := 0
		if sub.Rating != nil {
			difficulty = *sub.Rating
		}
		for _, t := range sub.Tags {
			if topics[t] == nil {
				topics[t] = &practiceStats{Ratings: map[int]int{}}
			}
			s := topics[t]
			s.Total++
			s.Ratings[difficulty]++
			if difficulty >= lo && difficulty <= hi {
				s.Near++
			}
			if !sub.SubmissionTime.Before(cut30) {
				s.Days30++
			}
			if !sub.SubmissionTime.Before(cut90) {
				s.Days90++
			}
		}
	}
	return topics
}

func priorityTags(topics map[string]*practiceStats, rating int) []string {
	tags := fundamentals(rating)
	sort.SliceStable(tags, func(i, j int) bool {
		a, b := topics[tags[i]], topics[tags[j]]
		if a.Near != b.Near {
			return a.Near < b.Near
		}
		if a.Days90 != b.Days90 {
			return a.Days90 < b.Days90
		}
		return a.Total < b.Total
	})
	return tags
}

func practiceContext(subs []domain.Submission, rating int, now time.Time) string {
	topics := analyzePractice(subs, rating, now)
	data, _ := json.Marshal(topics)
	lo, hi := targetRange(rating)
	return fmt.Sprintf("Codeforces por tema (AC únicos; Days30 y Days90 por fecha del último AC guardado, Near en %d–%d, Ratings por dificultad, 0 sin rating): %s\nFundamentos de su nivel ordenados de menor a mayor práctica cercana, reciente e histórica: %s\n", lo, hi, data, strings.Join(priorityTags(topics, rating), ", "))
}

type problemCard struct {
	ID     string   `json:"id"`
	Name   string   `json:"name"`
	Rating int      `json:"rating"`
	Tags   []string `json:"tags"`
	URL    string   `json:"url"`
}

const cardMarker = "```trackingcf-problem\n"

var problemIndex = regexp.MustCompile("^[A-Za-z0-9]+$")

func selectProblems(catalog []cf.CFProblem, subs []domain.Submission, history []domain.ChatMessage, req domain.PracticeRequest, rating int, now time.Time) []problemCard {
	excluded := make(map[string]bool, len(subs))
	for _, s := range subs {
		excluded[s.ContestID+"/"+s.ProblemIndex] = true
	}
	for _, msg := range history {
		if msg.Role != "model" {
			continue
		}
		for _, block := range strings.Split(msg.Message, cardMarker)[1:] {
			line, _, _ := strings.Cut(block, "\n")
			var prev problemCard
			if json.Unmarshal([]byte(line), &prev) == nil {
				excluded[prev.ID] = true
			}
		}
	}
	lo, hi := req.Min, req.Max
	if lo == 0 && hi == 0 {
		lo, hi = targetRange(rating)
	}
	if hi == 0 {
		hi = 10000
	}
	priority := map[string]int{}
	if len(req.Tags) == 0 {
		for i, tag := range priorityTags(analyzePractice(subs, rating, now), rating) {
			priority[tag] = i
		}
	}
	type candidate struct {
		card           problemCard
		rank, distance int
	}
	var candidates []candidate
	for _, p := range catalog {
		if p.Rating == nil || *p.Rating < lo || *p.Rating > hi || p.ContestID <= 0 || !problemIndex.MatchString(p.Index) || len(p.Tags) == 0 {
			continue
		}
		id := fmt.Sprintf("%d/%s", p.ContestID, p.Index)
		if excluded[id] {
			continue
		}
		rank := len(priority)
		for _, tag := range p.Tags {
			if n, ok := priority[tag]; ok {
				rank = min(n, rank)
			}
		}
		matches := 0
		for _, wanted := range req.Tags {
			for _, tag := range p.Tags {
				if strings.EqualFold(strings.TrimSpace(wanted), tag) {
					matches++
					break
				}
			}
		}
		if matches < len(req.Tags) && (!req.Any || matches == 0) {
			continue
		}
		excluded[id] = true
		dist := *p.Rating - max(800, rating)
		if dist < 0 {
			dist = -dist
		}
		card := problemCard{ID: id, Name: p.Name, Rating: *p.Rating, Tags: p.Tags, URL: "https://codeforces.com/problemset/problem/" + id}
		candidates = append(candidates, candidate{card, rank, dist})
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		a, b := candidates[i], candidates[j]
		if a.rank != b.rank {
			return a.rank < b.rank
		}
		return a.distance < b.distance
	})
	var result []problemCard
	for _, c := range candidates[:min(len(candidates), max(1, req.Count))] {
		result = append(result, c.card)
	}
	return result
}

const generalPracticeIntro = "Sin tracking vinculado, todavía no puedo comprobar si ya resolviste estos ejercicios."

func (s *ChatService) recommend(ctx context.Context, user *domain.User, history []domain.ChatMessage, req domain.PracticeRequest) string {
	const unavailable = "No pude verificar el catálogo y los problemas resueltos en TrackingCF. Inténtalo de nuevo en unos minutos."
	catalog, err := s.catalog.get(ctx)
	if err != nil {
		return unavailable
	}
	if user == nil {
		cards := selectProblems(catalog, nil, history, req, 0, time.Now())
		return formatProblems("", cards, req.Count)
	}
	subs, err := s.subRepo.PracticeHistory(ctx, user.ID)
	if err != nil {
		return unavailable
	}
	rating := 0
	if user.Rating != nil {
		rating = *user.Rating
	}
	cards := selectProblems(catalog, subs, history, req, rating, time.Now())
	return formatProblems(user.Handle, cards, req.Count)
}

func formatProblems(handle string, cards []problemCard, count int) string {
	if len(cards) == 0 {
		return "No encontré problemas con esos filtros. ¿Quieres ampliar el rango de rating o cambiar las etiquetas?"
	}
	var b strings.Builder
	if handle == "" {
		b.WriteString(generalPracticeIntro)
	} else if len(cards) == 1 {
		fmt.Fprintf(&b, "Para **%s**, recomiendo este problema.", handle)
	} else {
		fmt.Fprintf(&b, "Para **%s**, recomiendo estos %d problemas.", handle, len(cards))
	}
	for _, card := range cards {
		data, _ := json.Marshal(card)
		b.WriteString("\n\n" + cardMarker + string(data) + "\n```")
	}
	if len(cards) < count {
		b.WriteString("\n\n¿Ampliamos los filtros para encontrar más?")
	}
	return b.String()
}

// Keep generated prose and suggestions from disclosing the selection criteria.
func practiceReply(reply domain.ChatReply, result string) domain.ChatReply {
	reply.Reply = result
	reply.Suggestions = []string{"Dame otro problema", "Cambiemos los filtros", "Recomiéndame recursos para practicar"}
	if reply.Practice.IncludeResources {
		reply.Reply = appendLearningResources(result, reply.Resources)
	} else {
		reply.Resources = nil
	}
	return reply
}
