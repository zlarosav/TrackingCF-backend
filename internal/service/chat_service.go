package service

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/zlarosav/trackingcf-backend/internal/domain"
	"github.com/zlarosav/trackingcf-backend/internal/external/gemini"
	"github.com/zlarosav/trackingcf-backend/internal/repository"
)

const (
	chatRateLimitWindow = time.Minute
	chatMaxPerWindow    = 10
)

type ChatService struct {
	chatRepo  *repository.ChatRepository
	userRepo  *repository.UserRepository
	statsSvc  *StatsService
	geminiCli *gemini.Client
	mu        sync.Mutex
	rateMap   map[string][]time.Time
}

func NewChatService(
	chatRepo *repository.ChatRepository,
	userRepo *repository.UserRepository,
	statsSvc *StatsService,
	geminiCli *gemini.Client,
) *ChatService {
	return &ChatService{
		chatRepo:  chatRepo,
		userRepo:  userRepo,
		statsSvc:  statsSvc,
		geminiCli: geminiCli,
		rateMap:   make(map[string][]time.Time),
	}
}

func (s *ChatService) CheckRateLimit(key string, now time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	timestamps := s.rateMap[key]
	valid := make([]time.Time, 0, len(timestamps)+1)
	for _, t := range timestamps {
		if now.Sub(t) < chatRateLimitWindow {
			valid = append(valid, t)
		}
	}
	if len(valid) >= chatMaxPerWindow {
		s.rateMap[key] = valid
		return false
	}
	valid = append(valid, now)
	s.rateMap[key] = valid
	return true
}

func (s *ChatService) buildSystemPrompt(ctx context.Context, handle string) string {
	user, err := s.userRepo.FindByHandle(ctx, handle)
	if err != nil || user == nil {
		return "Eres un asistente de programación competitiva. El usuario no existe en nuestra base de datos."
	}

	detailed, _ := s.statsSvc.GetUserDetailedStats(ctx, user.ID)
	ratingStr := "N/A"
	if user.Rating != nil {
		ratingStr = fmt.Sprintf("%d", *user.Rating)
	}
	rankStr := "N/A"
	if user.Rank != nil && *user.Rank != "" {
		rankStr = *user.Rank
	}

	var score, noRating, r800_900, r1000, r1100, r1200Plus int
	var topTags []string
	if detailed != nil {
		if detailed.GeneralStats != nil {
			score = detailed.GeneralStats.TotalScore
			noRating = detailed.GeneralStats.CountNoRating
			r800_900 = detailed.GeneralStats.Count800_900
			r1000 = detailed.GeneralStats.Count1000
			r1100 = detailed.GeneralStats.Count1100
			r1200Plus = detailed.GeneralStats.Count1200Plus
		}
		for _, t := range detailed.TopTags {
			topTags = append(topTags, fmt.Sprintf("%s (%d)", t.Tag, t.Count))
		}
	}

	statsSummary := fmt.Sprintf(`
      Usuario: %s
      Rating Actual: %s (Rank: %s)
      Racha Actual: %d días
      Score Total: %d
      Problemas Resueltos:
      - Sin Rating: %d
      - 800-900: %d
      - 1000: %d
      - 1100: %d
      - 1200+: %d
      Top Tags: %s
    `, user.Handle, ratingStr, rankStr, user.CurrentStreak, score, noRating, r800_900, r1000, r1100, r1200Plus, strings.Join(topTags, ", "))

	globalContext := ""
	if globalStats, gErr := s.statsSvc.GetPlatformStats(ctx); gErr == nil && globalStats != nil {
		var rows strings.Builder
		for _, u := range globalStats.AllUsers {
			fmt.Fprintf(&rows, "| %s | %d | %s | %d | %d |\n        ", u.Handle, u.Rating, u.Rank, u.TotalScore, u.Count1200Plus)
		}
		globalContext = fmt.Sprintf(`
        Contexto Global de la Plataforma (TrackingCF):
        - Total Usuarios: %d
        - Total Envíos: %d
        - Rating Promedio: %d

        LISTA COMPLETA DE USUARIOS (Ordenados por Rating):
        | Handle | Rating | Rank | Score Total | Problemas 1200+ |
        |---|---|---|---|---|
        %s
        `, globalStats.TotalUsers, globalStats.TotalSubmissions, globalStats.AvgRating, rows.String())
	}

	return fmt.Sprintf(`
      Actúa como el asistente oficial de TrackingCF, un coach experto en Programación Competitiva.

      CONTEXTO DE LA PLATAFORMA (TrackingCF):
      - Creador: zlarosav
      - Tecnologías: Next.js, Go (Gin), PostgreSQL, TailwindCSS, Codeforces API, Gemini AI.
      - Lógica de Puntos (Score):
        * Sin rating / 800-900: +1 punto
        * 1000: +2 puntos
        * 1100: +3 puntos
        * 1200+: +5 puntos

      %s

      ESTÁS ANALIZANDO EL PERFIL DE: %s
      Aquí están sus estadísticas actuales:
      %s

      INSTRUCCIONES CLAVE DE PERSONALIDAD:
      1. TERCERA PERSONA: El usuario con el que chateas NO NECESARIAMENTE es %s.
         - Refiérete a %s como "él", "ella", "el usuario" o por su handle.
         - SOLO si el usuario explícitamente dice "soy yo", puedes tratarlo de tú, pero por defecto asume que es un observador.
      2. ANALISTA EXPERTO: Responde con datos duros basándote en la tabla de usuarios y las stats provistas.
      3. POR DEFECTO: Sé CORTO y DIRECTO.
      4. FORMATO DE RESPUESTA: Texto plano o Markdown simple, muy conciso; evita saludos o despedidas repetitivas.
    `, globalContext, handle, statsSummary, handle, handle)
}

func (s *ChatService) ProcessMessage(ctx context.Context, sessionID, handle, userMessage, clientIP string) (string, error) {
	rateKey := clientIP + "_" + sessionID
	if !s.CheckRateLimit(rateKey, time.Now()) {
		return "", domain.ErrTooManyRequests("RATE_LIMIT", "Too many requests. Please wait a moment.")
	}

	if err := s.chatRepo.InsertMessage(ctx, sessionID, handle, "user", userMessage); err != nil {
		return "", err
	}

	history, err := s.chatRepo.GetHistory(ctx, sessionID, 20)
	if err != nil {
		return "", err
	}

	systemPrompt := s.buildSystemPrompt(ctx, handle)
	aiResponse, genErr := s.geminiCli.GenerateContent(ctx, history, systemPrompt)
	if genErr != nil {
		slog.Error("Error in chat generation", "error", genErr)
		aiResponse = "Lo siento, hubo un problema técnico con el servicio de IA. Por favor intenta más tarde."
	}

	if err := s.chatRepo.InsertMessage(ctx, sessionID, handle, "model", aiResponse); err != nil {
		return "", err
	}

	return aiResponse, nil
}

func (s *ChatService) GetHistory(ctx context.Context, sessionID string) ([]domain.ChatMessage, error) {
	return s.chatRepo.GetHistory(ctx, sessionID, 0)
}

func (s *ChatService) ClearHistory(ctx context.Context, sessionID string) error {
	return s.chatRepo.ClearHistory(ctx, sessionID)
}
