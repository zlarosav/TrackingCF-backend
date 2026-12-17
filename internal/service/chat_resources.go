package service

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/zlarosav/trackingcf-backend/internal/domain"
)

type learningResource struct{ id, title, url string }

var learningResources = []learningResource{
	{"cp", "CP-Algorithms · Algoritmos y estructuras de datos", "https://cp-algorithms.com/"},
	{"usaco", "USACO Guide · Rutas por nivel", "https://usaco.guide/"},
	{"cses", "CSES · Colección de ejercicios", "https://cses.fi/problemset/"},
	{"book", "Competitive Programmer’s Handbook · PDF", "https://cses.fi/book/book.pdf"},
	{"dp", "Programación dinámica · CP-Algorithms", "https://cp-algorithms.com/dynamic_programming/intro-to-dp.html"},
	{"graphs", "Recorrido BFS · CP-Algorithms", "https://cp-algorithms.com/graph/breadth-first-search.html"},
	{"video-dp", "Video de programación dinámica · freeCodeCamp", "https://www.youtube.com/watch?v=oBt53YbR9Kk"},
	{"video-graphs", "Video de algoritmos de grafos · freeCodeCamp", "https://www.youtube.com/watch?v=tWVWeAqZ0WU"},
	{"image-bfs", "Diagrama de búsqueda por niveles BFS", "/chat/bfs.svg"},
	{"image-dp", "Diagrama de programación dinámica con Fibonacci", "/chat/dp.svg"},
}

func resourceMenu() string {
	var b strings.Builder
	for _, r := range learningResources {
		fmt.Fprintf(&b, "%s — %s\n", r.id, r.title)
	}
	return b.String()
}

var webLink = regexp.MustCompile("(?i)https?://[^\\s<>\\[\\]()`]+")

func formatResources(reply domain.ChatReply, history []domain.ChatMessage) string {
	allowed := map[string]bool{}
	for _, r := range learningResources {
		allowed[r.url] = true
	}
	for _, m := range history {
		if m.Role == "user" {
			for _, u := range webLink.FindAllString(m.Message, -1) {
				allowed[strings.TrimRight(u, ".,;!?")] = true
			}
		}
	}
	// Only the recommender may create problem cards.
	body := strings.ReplaceAll(reply.Reply, "trackingcf-problem", "text")
	body = webLink.ReplaceAllStringFunc(body, func(u string) string {
		if allowed[strings.TrimRight(u, ".,;!?")] {
			return u
		}
		return ""
	})
	body = appendLearningResources(body, reply.Resources)
	if body == "" && reply.Practice == nil {
		return "No encontré un recurso verificado para esa petición. ¿Qué tema quieres practicar?"
	}
	return body
}

func appendLearningResources(body string, ids []string) string {
	for _, id := range ids {
		for _, r := range learningResources {
			if id != r.id || strings.Contains(body, r.url) {
				continue
			}
			prefix := ""
			if strings.HasPrefix(id, "image-") {
				prefix = "!"
			}
			body += fmt.Sprintf("\n\n%s[%s](%s)", prefix, r.title, r.url)
		}
	}
	return strings.TrimSpace(body)
}
