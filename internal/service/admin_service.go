package service

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"

	"github.com/zlarosav/trackingcf-backend/internal/domain"
	"github.com/zlarosav/trackingcf-backend/internal/external/codeforces"
	"github.com/zlarosav/trackingcf-backend/internal/repository"
)

type AdminService struct {
	adminRepo  *repository.AdminRepository
	userRepo   *repository.UserRepository
	metaRepo   *repository.MetadataRepository
	cfClient   *codeforces.Client
	trackerSvc *TrackerService
	jwtSecret  string
	loc        *time.Location
}

func NewAdminService(
	adminRepo *repository.AdminRepository,
	userRepo *repository.UserRepository,
	metaRepo *repository.MetadataRepository,
	cfClient *codeforces.Client,
	trackerSvc *TrackerService,
	jwtSecret string,
	loc *time.Location,
) *AdminService {
	return &AdminService{
		adminRepo:  adminRepo,
		userRepo:   userRepo,
		metaRepo:   metaRepo,
		cfClient:   cfClient,
		trackerSvc: trackerSvc,
		jwtSecret:  jwtSecret,
		loc:        loc,
	}
}

func (s *AdminService) Login(ctx context.Context, username, password string) (string, int, string, error) {
	admin, err := s.adminRepo.FindByUsername(ctx, username)
	if err != nil {
		return "", 0, "", err
	}
	if admin == nil {
		return "", 0, "user_not_found", domain.ErrUnauthorized("INVALID_CREDENTIALS", "Credenciales inválidas")
	}

	if err := bcrypt.CompareHashAndPassword([]byte(admin.PasswordHash), []byte(password)); err != nil {
		return "", admin.ID, "wrong_password", domain.ErrUnauthorized("INVALID_CREDENTIALS", "Credenciales inválidas")
	}

	claims := jwt.MapClaims{
		"role":     "admin",
		"id":       admin.ID,
		"username": admin.Username,
		"exp":      time.Now().Add(24 * time.Hour).Unix(),
		"iat":      time.Now().Unix(),
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString([]byte(s.jwtSecret))
	if err != nil {
		return "", admin.ID, "", err
	}
	return signed, admin.ID, "", nil
}

func (s *AdminService) CountAdmins(ctx context.Context) (int, error) {
	return s.adminRepo.Count(ctx)
}

func (s *AdminService) CreateAdmin(ctx context.Context, username, password string) (*domain.Admin, error) {
	cleanUser := strings.TrimSpace(username)
	if cleanUser == "" {
		return nil, domain.ErrBadRequest("ADMIN_USERNAME_REQUIRED", "El usuario admin es requerido.")
	}
	if password == "" {
		return nil, domain.ErrBadRequest("ADMIN_PASSWORD_REQUIRED", "La contraseña admin es requerida.")
	}

	existing, err := s.adminRepo.FindByUsername(ctx, cleanUser)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return nil, domain.ErrConflict("ADMIN_EXISTS", fmt.Sprintf(`El administrador "%s" ya existe.`, cleanUser))
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), 10)
	if err != nil {
		return nil, err
	}
	id, err := s.adminRepo.Create(ctx, cleanUser, string(hash))
	if err != nil {
		return nil, err
	}
	return &domain.Admin{ID: id, Username: cleanUser}, nil
}

func (s *AdminService) DeleteAdmin(ctx context.Context, username string) (bool, error) {
	return s.adminRepo.DeleteByUsername(ctx, strings.TrimSpace(username))
}

func (s *AdminService) EnsureBootstrapAdmin(ctx context.Context, username, password string) {
	if strings.TrimSpace(username) == "" || password == "" {
		return
	}
	count, err := s.adminRepo.Count(ctx)
	if err != nil {
		slog.Error("Bootstrap admin check failed", "error", err)
		return
	}
	if count > 0 {
		return
	}
	admin, err := s.CreateAdmin(ctx, username, password)
	if err != nil {
		slog.Error("Bootstrap admin creation failed", "error", err)
		return
	}
	slog.Info("Bootstrap admin created", "username", admin.Username)
}

func (s *AdminService) GetAtCoderFeatureFlag(ctx context.Context) (bool, error) {
	meta, err := s.metaRepo.GetMultiple(ctx, []string{FeatureAtCoderSubmissions})
	if err != nil {
		return false, err
	}
	return ParseFlagValue(meta[FeatureAtCoderSubmissions]), nil
}

func (s *AdminService) SetAtCoderFeatureFlag(ctx context.Context, enabled bool) error {
	val := "0"
	if enabled {
		val = "1"
	}
	return s.metaRepo.Upsert(ctx, FeatureAtCoderSubmissions, val)
}

func normalizeOptionalHandle(raw *string) *string {
	if raw == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*raw)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func (s *AdminService) CreateTrackedUser(ctx context.Context, handle string, handles domain.PlatformHandles) (*domain.CreateTrackedUserResult, error) {
	cleanHandle := strings.TrimSpace(handle)
	if cleanHandle == "" {
		return nil, domain.ErrBadRequest("HANDLE_REQUIRED", "Handle requerido")
	}
	cleanHandles := domain.PlatformHandles{
		LeetCodeHandle: normalizeOptionalHandle(handles.LeetCodeHandle),
		AtCoderHandle:  normalizeOptionalHandle(handles.AtCoderHandle),
		CodeChefHandle: normalizeOptionalHandle(handles.CodeChefHandle),
	}

	existing, err := s.userRepo.FindByHandle(ctx, cleanHandle)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return nil, domain.ErrBadRequest("USER_EXISTS", fmt.Sprintf("El usuario '%s' ya existe", cleanHandle))
	}

	cfInfo, err := s.cfClient.GetUserInfo(ctx, cleanHandle)
	if err != nil {
		return nil, domain.ErrNotFound("CODEFORCES_USER_NOT_FOUND", fmt.Sprintf("Usuario '%s' no encontrado en Codeforces", cleanHandle))
	}

	userID, err := s.userRepo.Create(ctx, cleanHandle, cleanHandles)
	if err != nil {
		return nil, err
	}

	cleanupOnTemporaryError := func(opErr error) {
		if codeforces.IsTemporaryHTTPStatus(opErr) {
			slog.Warn("Rolling back partially created user due to temporary Codeforces error", "handle", cleanHandle)
			_, _ = s.userRepo.Delete(ctx, cleanHandle)
		}
	}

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

	if err := s.userRepo.UpdateUserInfo(ctx, userID, domain.UserProfileUpdate{
		AvatarURL: avatarPtr,
		Rating:    cfInfo.Rating,
		Rank:      rankPtr,
	}); err != nil {
		cleanupOnTemporaryError(err)
		return nil, err
	}
	if err := s.userRepo.EnsureEmptyStats(ctx, userID); err != nil {
		cleanupOnTemporaryError(err)
		return nil, err
	}
	if err := s.userRepo.UpdatePlatformHandles(ctx, userID, cleanHandles); err != nil {
		cleanupOnTemporaryError(err)
		return nil, err
	}

	warnings := make([]string, 0)
	if history, histErr := s.trackerSvc.GetEnrichedRatingHistory(ctx, cleanHandle); histErr != nil {
		warnings = append(warnings, fmt.Sprintf("No se pudo obtener historial de ratings: %s", histErr.Error()))
	} else {
		_ = s.userRepo.UpdateRatingHistory(ctx, userID, history)
	}

	trackResult := s.trackerSvc.TrackUser(ctx, cleanHandle)

	times, _ := s.trackerSvc.submissionRepo.GetSubmissionTimesByUser(ctx, userID)
	streak, lastDate := CalculateStreakFromTimes(times, time.Now(), s.loc)
	if streak > 0 {
		_ = s.userRepo.UpdateStreak(ctx, userID, streak, lastDate)
	}

	return &domain.CreateTrackedUserResult{
		UserID:         userID,
		Handle:         cleanHandle,
		LeetCodeHandle: cleanHandles.LeetCodeHandle,
		AtCoderHandle:  cleanHandles.AtCoderHandle,
		CodeChefHandle: cleanHandles.CodeChefHandle,
		AvatarURL:      avatarPtr,
		Rating:         cfInfo.Rating,
		Rank:           rankPtr,
		NewSubmissions: trackResult.NewSubmissions,
		TrackError:     trackResult.Error,
		Streak:         streak,
		Warnings:       warnings,
	}, nil
}

func (s *AdminService) ListUsers(ctx context.Context) ([]domain.AdminUserItem, error) {
	return s.userRepo.ListAdminUsers(ctx)
}

func (s *AdminService) GetStatusSummary(ctx context.Context) (domain.UserStatusSummary, error) {
	return s.userRepo.GetStatusSummary(ctx)
}

func (s *AdminService) ListDisabledUsers(ctx context.Context) ([]domain.DisabledUserItem, error) {
	return s.userRepo.ListDisabledUsers(ctx)
}

func (s *AdminService) EnableAllDisabled(ctx context.Context) (int, error) {
	return s.userRepo.EnableAllDisabled(ctx)
}

func (s *AdminService) ToggleVisibility(ctx context.Context, handle string) (bool, error) {
	newStatus, found, err := s.userRepo.ToggleVisibility(ctx, handle)
	if err != nil {
		return false, err
	}
	if !found {
		return false, domain.ErrNotFound("USER_NOT_FOUND", "Usuario no encontrado")
	}
	return newStatus, nil
}

func (s *AdminService) SetEnabled(ctx context.Context, handle string, explicit *bool) (previous bool, next bool, err error) {
	prev, nxt, found, err := s.userRepo.SetEnabled(ctx, handle, explicit)
	if err != nil {
		return false, false, err
	}
	if !found {
		return false, false, domain.ErrNotFound("USER_NOT_FOUND", "Usuario no encontrado")
	}
	return prev, nxt, nil
}

func (s *AdminService) RenameUser(ctx context.Context, oldHandle, newHandle string) error {
	cleanNew := strings.TrimSpace(newHandle)
	if cleanNew == "" {
		return domain.ErrBadRequest("HANDLE_REQUIRED", "Nuevo handle requerido")
	}
	user, err := s.userRepo.FindByHandle(ctx, oldHandle)
	if err != nil {
		return err
	}
	if user == nil {
		return domain.ErrNotFound("USER_NOT_FOUND", "Usuario no encontrado")
	}
	if _, err := s.cfClient.GetUserInfo(ctx, cleanNew); err != nil {
		return domain.ErrBadRequest("CODEFORCES_USER_NOT_FOUND", fmt.Sprintf("El handle '%s' no existe en Codeforces", cleanNew))
	}
	ok, err := s.userRepo.Rename(ctx, oldHandle, cleanNew)
	if err != nil {
		return err
	}
	if !ok {
		return domain.ErrInternal("No se pudo renombrar el usuario", nil)
	}
	return nil
}

func (s *AdminService) UpdatePlatformHandles(ctx context.Context, handle string, handles domain.PlatformHandles) (domain.PlatformHandles, error) {
	user, err := s.userRepo.FindByHandle(ctx, handle)
	if err != nil {
		return domain.PlatformHandles{}, err
	}
	if user == nil {
		return domain.PlatformHandles{}, domain.ErrNotFound("USER_NOT_FOUND", "Usuario no encontrado")
	}
	clean := domain.PlatformHandles{
		LeetCodeHandle: normalizeOptionalHandle(handles.LeetCodeHandle),
		AtCoderHandle:  normalizeOptionalHandle(handles.AtCoderHandle),
		CodeChefHandle: normalizeOptionalHandle(handles.CodeChefHandle),
	}
	if err := s.userRepo.UpdatePlatformHandles(ctx, user.ID, clean); err != nil {
		return domain.PlatformHandles{}, err
	}
	return clean, nil
}

func (s *AdminService) DeleteUser(ctx context.Context, handle string) error {
	ok, err := s.userRepo.Delete(ctx, handle)
	if err != nil {
		return err
	}
	if !ok {
		return domain.ErrNotFound("USER_NOT_FOUND", "Usuario no encontrado")
	}
	return nil
}
