package gemini

import "testing"

func TestParseStructuredChatResponse(t *testing.T) {
	raw := `{"reply": "Buen avance en **DP**.", "suggestions": ["Plan de 7 días", "Problemas de rating 1300", "Comparar racha", "Extra ignored"]}`
	got := parseStructuredChatResponse(raw)
	if got.Reply != "Buen avance en **DP**." {
		t.Fatalf("unexpected reply: %q", got.Reply)
	}
	if len(got.Suggestions) != 3 {
		t.Fatalf("expected 3 suggestions, got %d: %v", len(got.Suggestions), got.Suggestions)
	}

	fenced := "```json\n{\"reply\":\"Hola\",\"suggestions\":[\"Opción 1\"]}\n```"
	got2 := parseStructuredChatResponse(fenced)
	if got2.Reply != "Hola" || len(got2.Suggestions) != 1 {
		t.Fatalf("failed fenced JSON parse: %+v", got2)
	}

	plain := "Respuesta en texto plano sin JSON."
	got3 := parseStructuredChatResponse(plain)
	if got3.Reply != plain || len(got3.Suggestions) != 0 {
		t.Fatalf("failed plain fallback: %+v", got3)
	}
}
