package service

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/zlarosav/trackingcf-backend/internal/domain"
)

// The chat subject always comes from the open profile, never from Gemini.
type chatProfile struct {
	user     *domain.User
	own      bool
	username string
}

func (s *ChatService) resolveChatProfile(ctx context.Context, accountID int, handle string) (chatProfile, error) {
	acc, err := s.accountRepo.FindByID(ctx, accountID)
	if err != nil {
		return chatProfile{}, err
	}
	if acc == nil {
		return chatProfile{}, domain.ErrNotFound("ACCOUNT_NOT_FOUND", "Cuenta no encontrada")
	}
	if handle == "" {
		return chatProfile{}, nil
	}
	u, err := s.userRepo.FindByHandle(ctx, handle)
	if err != nil {
		return chatProfile{}, err
	}
	own := u != nil && acc.TrackedUserID != nil && *acc.TrackedUserID == u.ID && acc.TrackingStatus != "pending_approval"
	if u == nil || !u.Enabled || (u.IsHidden && !own) {
		return chatProfile{}, domain.ErrNotFound("PROFILE_NOT_FOUND", "Perfil no disponible")
	}
	return chatProfile{user: u, own: own, username: acc.Username}, nil
}

func (p chatProfile) visiting() bool { return p.user != nil && !p.own }

func (p chatProfile) describe(contextFor func(*domain.User) string) string {
	if p.user == nil {
		return "Chat general sin métricas personales ni historial de resueltos. Ofrece orientación, revisión de código y planes según el nivel indicado."
	}
	if p.own {
		return "Este es el perfil propio. Habla en segunda persona.\n" + contextFor(p.user)
	}
	return fmt.Sprintf("Este chat trata exclusivamente sobre %s. Habla de %s en tercera persona. Todas las preguntas y recomendaciones, incluso «recomiéndame un problema» y «dame otro», se refieren a este perfil. Si se solicita analizar al propio interlocutor, comparar con él o cambiar a sus datos, devuelve ownProfileRequested=true sin hacer el análisis. No cambies de perfil ni asumas que quien escribe es el competidor.\n", p.user.Handle, p.user.Handle) + contextFor(p.user)
}

func (p chatProfile) ownChatNotice() domain.ChatReply {
	return domain.ChatReply{Reply: fmt.Sprintf("Este chat está dedicado a **%s**. Para consultar tus propios datos, [abre Chat IA en tu perfil](/u/%s?tab=chat).", p.user.Handle, url.PathEscape(p.username))}
}

func (p chatProfile) suggestions(practice bool) []string {
	h := p.user.Handle
	if practice {
		return []string{"Otro problema para " + h, "Cambia el nivel del ejercicio para " + h, "Recursos para " + h}
	}
	return []string{"¿Qué debería practicar " + h + "?", "Un problema para " + h, "Plan semanal para " + h}
}

var ownAnalysis = regexp.MustCompile(`(?i)\b(?:mi (?:propio )?perfil|mi (?:propia )?cuenta|mis (?:estadísticas|estadisticas|métricas|metricas|debilidades|fortalezas)|mi (?:rating|progreso|racha)|analízame|analizame|compárame|comparame|compararnos)\b`)

var legacyResetID = regexp.MustCompile("^[0-9a-f]{20}$")

func (s *ChatService) validateChatSession(ctx context.Context, accountID int, id string) error {
	if accountID > 0 && len(id) <= 100 && strings.HasPrefix(id, fmt.Sprintf("%d_", accountID)) {
		return nil
	}
	// Old reset IDs have no account prefix. Check the original query's author.
	if accountID > 0 && legacyResetID.MatchString(id) {
		ok, err := s.chatRepo.LegacySessionOwner(ctx, id, accountID)
		if err != nil {
			return err
		}
		if ok {
			return nil
		}
	}
	return domain.ErrBadRequest("INVALID_CHAT_SESSION", "Esta conversación no pertenece a la cuenta actual.")
}
