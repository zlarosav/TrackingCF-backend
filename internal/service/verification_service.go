package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/zlarosav/trackingcf-backend/internal/domain"
	"github.com/zlarosav/trackingcf-backend/internal/external/atcoder"
	"github.com/zlarosav/trackingcf-backend/internal/external/codechef"
	"github.com/zlarosav/trackingcf-backend/internal/external/codeforces"
	"github.com/zlarosav/trackingcf-backend/internal/external/leetcode"
	"github.com/zlarosav/trackingcf-backend/internal/external/vjudge"
	"github.com/zlarosav/trackingcf-backend/internal/repository"
)

const verificationCheckCooldown = 10 * time.Second

type VerificationService struct {
	accountRepo *repository.AccountRepository
	verifRepo   *repository.VerificationRepository
	cfClient    *codeforces.Client
	acClient    *atcoder.Client
	ccClient    *codechef.Client
	lcClient    *leetcode.Client
	vjClient    *vjudge.Client
}

func NewVerificationService(
	accountRepo *repository.AccountRepository,
	verifRepo *repository.VerificationRepository,
	cfClient *codeforces.Client,
	acClient *atcoder.Client,
	ccClient *codechef.Client,
	lcClient *leetcode.Client,
	vjClient *vjudge.Client,
) *VerificationService {
	return &VerificationService{
		accountRepo: accountRepo,
		verifRepo:   verifRepo,
		cfClient:    cfClient,
		acClient:    acClient,
		ccClient:    ccClient,
		lcClient:    lcClient,
		vjClient:    vjClient,
	}
}

func (s *VerificationService) StartChallenge(ctx context.Context, accountID int, rawPlatform string) (*domain.VerificationChallenge, error) {
	platform := strings.ToUpper(strings.TrimSpace(rawPlatform))
	desc, ok := domain.FindPlatformDescriptor(platform)
	if !ok {
		return nil, domain.ErrBadRequest("INVALID_PLATFORM", "Plataforma no soportada")
	}
	if !desc.Verifiable {
		return nil, domain.ErrBadRequest("NOT_VERIFIABLE", fmt.Sprintf("%s no soporta verificación automática por envío", desc.Label))
	}

	h, err := s.accountRepo.GetHandle(ctx, accountID, platform)
	if err != nil {
		return nil, err
	}
	if h == nil || strings.TrimSpace(h.Handle) == "" {
		return nil, domain.ErrBadRequest("HANDLE_NOT_SET", fmt.Sprintf("Primero guarda tu handle de %s antes de verificarlo", desc.Label))
	}
	if h.IsVerified {
		return nil, domain.ErrBadRequest("ALREADY_VERIFIED", fmt.Sprintf("Tu handle de %s ya está verificado", desc.Label))
	}

	takenByOther, err := s.accountRepo.IsHandleVerifiedByOther(ctx, accountID, platform, h.Handle)
	if err != nil {
		return nil, err
	}
	if takenByOther {
		return nil, domain.ErrConflict("HANDLE_ALREADY_VERIFIED", fmt.Sprintf("El handle '%s' en %s ya está verificado por otra cuenta", h.Handle, desc.Label))
	}

	if err := s.verifRepo.CancelPending(ctx, accountID, platform); err != nil {
		return nil, err
	}

	problem, err := s.verifRepo.PickRandomUnusedProblem(ctx, accountID, platform)
	if err != nil {
		return nil, err
	}
	if problem == nil {
		return nil, domain.ErrBadRequest("NO_PROBLEMS_LEFT", fmt.Sprintf("Ya agotaste todos los problemas de verificación disponibles para %s", desc.Label))
	}

	window := 15 * time.Minute
	if platform == "ATCODER" {
		window = 20 * time.Minute
	}
	expiresAt := time.Now().UTC().Add(window)

	return s.verifRepo.CreateChallenge(ctx, accountID, platform, h.Handle, *problem, expiresAt)
}

func (s *VerificationService) GetActiveChallenge(ctx context.Context, accountID int, rawPlatform string) (*domain.VerificationChallenge, error) {
	platform := strings.ToUpper(strings.TrimSpace(rawPlatform))
	ch, err := s.verifRepo.GetActiveChallenge(ctx, accountID, platform)
	if err != nil || ch == nil {
		return ch, err
	}
	if time.Now().After(ch.ExpiresAt) {
		_ = s.verifRepo.MarkExpired(ctx, ch.ID)
		return nil, nil
	}
	return ch, nil
}

type CheckVerificationResult struct {
	Verified       bool   `json:"verified"`
	Verdict        string `json:"verdict,omitempty"`
	Message        string `json:"message"`
	TrackingStatus string `json:"tracking_status,omitempty"`
}

func (s *VerificationService) CheckChallenge(ctx context.Context, accountID int, rawPlatform string) (*CheckVerificationResult, error) {
	platform := strings.ToUpper(strings.TrimSpace(rawPlatform))
	ch, err := s.verifRepo.GetActiveChallenge(ctx, accountID, platform)
	if err != nil {
		return nil, err
	}
	if ch == nil {
		return nil, domain.ErrNotFound("NO_ACTIVE_CHALLENGE", "No tienes un reto de verificación activo para esta plataforma. Inicia uno nuevo.")
	}
	if time.Now().After(ch.ExpiresAt) {
		_ = s.verifRepo.MarkExpired(ctx, ch.ID)
		return nil, domain.ErrBadRequest("CHALLENGE_EXPIRED", "El tiempo del reto expiró. Genera un nuevo problema para intentar de nuevo.")
	}

	if ch.LastCheckedAt != nil {
		since := time.Since(*ch.LastCheckedAt)
		if since < verificationCheckCooldown {
			waitSec := int((verificationCheckCooldown - since).Seconds()) + 1
			return nil, domain.ErrTooManyRequests("CHECK_COOLDOWN", fmt.Sprintf("Espera %d segundos antes de volver a comprobar.", waitSec))
		}
	}

	_ = s.verifRepo.TouchLastChecked(ctx, ch.ID)

	var (
		matched bool
		verdict string
		vErr    error
	)

	switch platform {
	case "CODEFORCES":
		matched, verdict, vErr = s.cfClient.VerifySubmission(ctx, ch.Handle, ch.Problem.ContestID, ch.Problem.ProblemCode, ch.StartedAt)
	case "ATCODER":
		matched, verdict, vErr = s.acClient.VerifySubmission(ctx, ch.Handle, ch.Problem.ProblemCode, ch.StartedAt)
	case "CODECHEF":
		matched, verdict, vErr = s.ccClient.VerifySubmission(ctx, ch.Handle, ch.Problem.ProblemCode, ch.StartedAt)
	case "VJUDGE":
		matched, verdict, vErr = s.vjClient.VerifySubmission(ctx, ch.Handle, ch.Problem.ContestID, ch.Problem.ProblemCode, ch.StartedAt)
	case "LEETCODE":
		matched, verdict, vErr = s.lcClient.VerifyAcceptedSubmission(ctx, ch.Handle, ch.Problem.ProblemCode, ch.StartedAt)
	default:
		return nil, domain.ErrBadRequest("NOT_VERIFIABLE", "Plataforma no soportada para verificación")
	}

	if vErr != nil {
		return nil, domain.ErrInternal("Error consultando el juez externo: "+vErr.Error(), vErr)
	}

	if !matched {
		hint := "Aún no detectamos tu envío para ese problema. Asegúrate de enviarlo con el handle exacto e intenta de nuevo en unos segundos."
		if platform == "ATCODER" {
			hint = "Aún no aparece tu envío en la API pública de AtCoder (puede tardar 1–2 minutos en reflejarse). Intenta de nuevo en breve."
		} else if platform == "LEETCODE" {
			hint = "Aún no detectamos un envío Accepted para ese problema en tu perfil público de LeetCode."
		}
		return &CheckVerificationResult{
			Verified: false,
			Message:  hint,
		}, nil
	}

	now := time.Now().UTC()
	if err := s.verifRepo.MarkVerified(ctx, ch.ID, now); err != nil {
		return nil, err
	}
	if err := s.accountRepo.MarkHandleVerified(ctx, accountID, platform, now); err != nil {
		return nil, err
	}

	trackingStatus := ""
	if platform == "CODEFORCES" {
		// Never activate tracking automatically — place account into pending_approval for manual /consola review.
		_ = s.accountRepo.SetTrackingPending(ctx, accountID)
		if acc, aErr := s.accountRepo.FindByID(ctx, accountID); aErr == nil && acc != nil {
			trackingStatus = acc.TrackingStatus
		}
	}

	msg := fmt.Sprintf("¡Handle '%s' verificado correctamente en %s!", ch.Handle, platform)
	if platform == "CODEFORCES" && trackingStatus == "pending_approval" {
		msg = fmt.Sprintf("¡Handle '%s' verificado! Tu cuenta quedó pendiente de aprobación por un administrador en consola para activar el tracking.", ch.Handle)
	}

	return &CheckVerificationResult{
		Verified:       true,
		Verdict:        verdict,
		Message:        msg,
		TrackingStatus: trackingStatus,
	}, nil
}
