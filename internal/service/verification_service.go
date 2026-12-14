package service

import (
	"context"
	"crypto/rand"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/zlarosav/trackingcf-backend/internal/domain"
	"github.com/zlarosav/trackingcf-backend/internal/external/atcoder"
	"github.com/zlarosav/trackingcf-backend/internal/external/codechef"
	"github.com/zlarosav/trackingcf-backend/internal/external/codeforces"
	"github.com/zlarosav/trackingcf-backend/internal/external/leetcode"
	"github.com/zlarosav/trackingcf-backend/internal/repository"
)

const (
	verificationCheckCooldown = 10 * time.Second
	tokenAlphabet             = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
)

type VerificationService struct {
	accountRepo *repository.AccountRepository
	verifRepo   *repository.VerificationRepository
	cfClient    *codeforces.Client
	acClient    *atcoder.Client
	ccClient    *codechef.Client
	lcClient    *leetcode.Client
}

func NewVerificationService(
	accountRepo *repository.AccountRepository,
	verifRepo *repository.VerificationRepository,
	cfClient *codeforces.Client,
	acClient *atcoder.Client,
	ccClient *codechef.Client,
	lcClient *leetcode.Client,
) *VerificationService {
	return &VerificationService{
		accountRepo: accountRepo,
		verifRepo:   verifRepo,
		cfClient:    cfClient,
		acClient:    acClient,
		ccClient:    ccClient,
		lcClient:    lcClient,
	}
}

func generateProfileToken() (string, error) {
	const length = 6
	buf := make([]byte, length)
	max := big.NewInt(int64(len(tokenAlphabet)))
	for i := 0; i < length; i++ {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		buf[i] = tokenAlphabet[n.Int64()]
	}
	return "TCF-" + string(buf), nil
}

func (s *VerificationService) StartChallenge(ctx context.Context, accountID int, rawPlatform string) (*domain.VerificationChallenge, error) {
	platform := strings.ToUpper(strings.TrimSpace(rawPlatform))
	desc, ok := domain.FindPlatformDescriptor(platform)
	if !ok {
		return nil, domain.ErrBadRequest("INVALID_PLATFORM", "Plataforma no soportada")
	}
	if !desc.Verifiable {
		return nil, domain.ErrBadRequest("NOT_VERIFIABLE", fmt.Sprintf("%s no soporta verificación automática", desc.Label))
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

	expiresAt := time.Now().UTC().Add(15 * time.Minute)

	if desc.VerificationMode == "profile_token" {
		token, err := generateProfileToken()
		if err != nil {
			return nil, domain.ErrInternal("Error generando código de verificación", err)
		}
		return s.verifRepo.CreateTokenChallenge(ctx, accountID, platform, h.Handle, token, expiresAt)
	}

	problem, err := s.verifRepo.PickRandomUnusedProblem(ctx, accountID, platform)
	if err != nil {
		return nil, err
	}
	if problem == nil {
		return nil, domain.ErrBadRequest("NO_PROBLEMS_LEFT", fmt.Sprintf("Ya agotaste todos los problemas de verificación disponibles para %s", desc.Label))
	}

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
		return nil, domain.ErrBadRequest("CHALLENGE_EXPIRED", "El tiempo del reto expiró. Genera uno nuevo para intentar de nuevo.")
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
		if ch.Problem == nil {
			return nil, domain.ErrBadRequest("INVALID_CHALLENGE", "Reto de verificación inválido. Inicia uno nuevo.")
		}
		matched, verdict, vErr = s.cfClient.VerifySubmission(ctx, ch.Handle, ch.Problem.ContestID, ch.Problem.ProblemCode, ch.StartedAt)
	case "CODECHEF":
		if ch.Problem == nil {
			return nil, domain.ErrBadRequest("INVALID_CHALLENGE", "Reto de verificación inválido. Inicia uno nuevo.")
		}
		matched, verdict, vErr = s.ccClient.VerifySubmission(ctx, ch.Handle, ch.Problem.ProblemCode, ch.StartedAt)
	case "ATCODER":
		if ch.VerificationToken == nil || *ch.VerificationToken == "" {
			return nil, domain.ErrBadRequest("INVALID_CHALLENGE", "Reto de verificación inválido. Inicia uno nuevo.")
		}
		matched, vErr = s.acClient.VerifyProfileToken(ctx, ch.Handle, *ch.VerificationToken)
		if matched {
			verdict = "PROFILE_TOKEN"
		}
	case "LEETCODE":
		if ch.VerificationToken == nil || *ch.VerificationToken == "" {
			return nil, domain.ErrBadRequest("INVALID_CHALLENGE", "Reto de verificación inválido. Inicia uno nuevo.")
		}
		matched, vErr = s.lcClient.VerifyProfileToken(ctx, ch.Handle, *ch.VerificationToken)
		if matched {
			verdict = "PROFILE_TOKEN"
		}
	default:
		return nil, domain.ErrBadRequest("NOT_VERIFIABLE", "Plataforma no soportada para verificación")
	}

	if vErr != nil {
		return nil, domain.ErrInternal("Error consultando el juez externo: "+vErr.Error(), vErr)
	}

	if !matched {
		hint := "Aún no detectamos tu envío para ese problema. Asegúrate de enviarlo con el handle exacto e intenta de nuevo en unos segundos."
		if platform == "ATCODER" {
			hint = "No encontramos el código en el campo Affiliation de tu perfil público de AtCoder. Verifica que guardaste los cambios en atcoder.jp/settings e intenta de nuevo."
		} else if platform == "LEETCODE" {
			hint = "No encontramos el código en tu perfil público de LeetCode (Summary / About Me o Name). Verifica que guardaste los cambios en leetcode.com/profile e intenta de nuevo."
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
