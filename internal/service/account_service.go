package service

import (
	"context"
	"fmt"
	"net/mail"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"

	"github.com/zlarosav/trackingcf-backend/internal/domain"
	"github.com/zlarosav/trackingcf-backend/internal/repository"
)

var usernameRegex = regexp.MustCompile(`^[A-Za-z0-9_.-]{3,30}$`)

type AccountService struct {
	accountRepo *repository.AccountRepository
	verifRepo   *repository.VerificationRepository
	userRepo    *repository.UserRepository
	adminSvc    *AdminService
	jwtSecret   string
}

func NewAccountService(
	accountRepo *repository.AccountRepository,
	verifRepo *repository.VerificationRepository,
	userRepo *repository.UserRepository,
	adminSvc *AdminService,
	jwtSecret string,
) *AccountService {
	return &AccountService{
		accountRepo: accountRepo,
		verifRepo:   verifRepo,
		userRepo:    userRepo,
		adminSvc:    adminSvc,
		jwtSecret:   jwtSecret,
	}
}

func (s *AccountService) signUserToken(acc *domain.Account) (string, error) {
	claims := jwt.MapClaims{
		"role":       "user",
		"account_id": acc.ID,
		"username":   acc.Username,
		"is_admin":   acc.IsAdmin || strings.EqualFold(acc.Username, domain.PrimaryAdminUsername),
		"exp":        time.Now().Add(7 * 24 * time.Hour).Unix(),
		"iat":        time.Now().Unix(),
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(s.jwtSecret))
}

func (s *AccountService) Register(ctx context.Context, username, email, password string) (string, *domain.Account, error) {
	cleanUser := strings.TrimSpace(username)
	cleanEmail := strings.ToLower(strings.TrimSpace(email))

	if !usernameRegex.MatchString(cleanUser) {
		return "", nil, domain.ErrBadRequest("INVALID_USERNAME", "El nombre de usuario debe tener entre 3 y 30 caracteres (letras, números, ., _, -)")
	}
	if _, err := mail.ParseAddress(cleanEmail); err != nil || !strings.Contains(cleanEmail, ".") {
		return "", nil, domain.ErrBadRequest("INVALID_EMAIL", "Correo electrónico inválido")
	}
	if len(password) < 8 {
		return "", nil, domain.ErrBadRequest("WEAK_PASSWORD", "La contraseña debe tener al menos 8 caracteres")
	}

	userTaken, emailTaken, err := s.accountRepo.ExistsUsernameOrEmail(ctx, cleanUser, cleanEmail)
	if err != nil {
		return "", nil, err
	}
	if userTaken {
		return "", nil, domain.ErrConflict("USERNAME_EXISTS", "Ese nombre de usuario ya está en uso")
	}
	if emailTaken {
		return "", nil, domain.ErrConflict("EMAIL_EXISTS", "Ese correo electrónico ya está registrado")
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), 10)
	if err != nil {
		return "", nil, err
	}

	acc, err := s.accountRepo.Create(ctx, cleanUser, cleanEmail, string(hash))
	if err != nil {
		return "", nil, err
	}

	token, err := s.signUserToken(acc)
	if err != nil {
		return "", nil, err
	}
	return token, acc, nil
}

func (s *AccountService) Login(ctx context.Context, identifier, password string) (string, *domain.Account, error) {
	cleanID := strings.TrimSpace(identifier)
	if cleanID == "" || password == "" {
		return "", nil, domain.ErrBadRequest("CREDENTIALS_REQUIRED", "Usuario/correo y contraseña requeridos")
	}

	acc, err := s.accountRepo.FindByIdentifier(ctx, cleanID)
	if err != nil {
		return "", nil, err
	}
	if acc == nil {
		return "", nil, domain.ErrUnauthorized("INVALID_CREDENTIALS", "Credenciales inválidas")
	}
	if err := bcrypt.CompareHashAndPassword([]byte(acc.PasswordHash), []byte(password)); err != nil {
		return "", nil, domain.ErrUnauthorized("INVALID_CREDENTIALS", "Credenciales inválidas")
	}

	token, err := s.signUserToken(acc)
	if err != nil {
		return "", nil, err
	}
	return token, acc, nil
}

func (s *AccountService) GetMe(ctx context.Context, accountID int) (*domain.AccountMeResponse, error) {
	acc, err := s.accountRepo.FindByID(ctx, accountID)
	if err != nil {
		return nil, err
	}
	if acc == nil {
		return nil, domain.ErrNotFound("ACCOUNT_NOT_FOUND", "Cuenta no encontrada")
	}

	profile, err := s.accountRepo.GetProfile(ctx, accountID)
	if err != nil {
		return nil, err
	}
	handles, err := s.accountRepo.ListHandlesByAccount(ctx, accountID)
	if err != nil {
		return nil, err
	}
	challenges, err := s.verifRepo.ListActiveChallenges(ctx, accountID)
	if err != nil {
		return nil, err
	}

	return &domain.AccountMeResponse{
		Account:          *acc,
		Profile:          profile,
		Handles:          handles,
		ActiveChallenges: challenges,
		Platforms:        domain.SupportedPlatforms,
	}, nil
}

func cleanOptString(raw *string, maxLen int) *string {
	if raw == nil {
		return nil
	}
	s := strings.TrimSpace(*raw)
	if s == "" {
		return nil
	}
	if len(s) > maxLen {
		s = s[:maxLen]
	}
	return &s
}

func normalizeSocialURL(raw, handlePrefix string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", nil
	}
	if len(s) > 300 {
		return "", domain.ErrBadRequest("INVALID_URL", "Un enlace supera el máximo de 300 caracteres")
	}

	lower := strings.ToLower(s)
	// Block dangerous schemes (javascript:, data:, vbscript:, file:, etc.)
	if idx := strings.IndexByte(lower, ':'); idx > 0 {
		scheme := lower[:idx]
		if !strings.Contains(scheme, "/") && !strings.Contains(scheme, ".") && scheme != "http" && scheme != "https" {
			return "", domain.ErrBadRequest("INVALID_URL", "Solo se permiten enlaces http:// o https://")
		}
	}

	// If handlePrefix is provided and user typed just "@user" or "user" (no slash, no dot), expand cleanly.
	if handlePrefix != "" && !strings.Contains(s, "://") && !strings.Contains(s, "/") && !strings.Contains(s, ".") {
		handle := strings.TrimPrefix(s, "@")
		if handle == "" {
			return "", nil
		}
		s = handlePrefix + handle
	} else if !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") {
		s = "https://" + s
	}

	u, err := url.ParseRequestURI(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || !strings.Contains(u.Host, ".") {
		return "", domain.ErrBadRequest("INVALID_URL", fmt.Sprintf("Enlace inválido: %s", raw))
	}
	return u.String(), nil
}

func CleanSocialLinks(in domain.SocialLinks) (domain.SocialLinks, error) {
	var out domain.SocialLinks
	var err error
	if out.GitHub, err = normalizeSocialURL(in.GitHub, "https://github.com/"); err != nil {
		return out, err
	}
	if out.LinkedIn, err = normalizeSocialURL(in.LinkedIn, "https://linkedin.com/in/"); err != nil {
		return out, err
	}
	if out.Instagram, err = normalizeSocialURL(in.Instagram, "https://instagram.com/"); err != nil {
		return out, err
	}
	if out.X, err = normalizeSocialURL(in.X, "https://x.com/"); err != nil {
		return out, err
	}
	if out.Website, err = normalizeSocialURL(in.Website, ""); err != nil {
		return out, err
	}

	out.Custom = make([]domain.CustomSocialLink, 0, len(in.Custom))
	for _, item := range in.Custom {
		cleanURL, err := normalizeSocialURL(item.URL, "")
		if err != nil {
			return out, err
		}
		if cleanURL == "" {
			continue
		}
		label := strings.TrimSpace(item.Label)
		if len(label) > 40 {
			label = label[:40]
		}
		if label == "" {
			if parsed, pErr := url.Parse(cleanURL); pErr == nil && parsed.Host != "" {
				label = strings.TrimPrefix(parsed.Host, "www.")
			} else {
				label = "Enlace"
			}
		}
		out.Custom = append(out.Custom, domain.CustomSocialLink{
			Label: label,
			URL:   cleanURL,
		})
		if len(out.Custom) >= 5 {
			break
		}
	}
	return out, nil
}

func (s *AccountService) UpdateProfile(ctx context.Context, accountID int, p domain.AccountProfile) (domain.AccountProfile, error) {
	if p.AdmissionYear != nil && (*p.AdmissionYear < 1970 || *p.AdmissionYear > 2040) {
		return domain.AccountProfile{}, domain.ErrBadRequest("INVALID_YEAR", "Año de ingreso inválido")
	}
	if p.GraduationYear != nil && (*p.GraduationYear < 1970 || *p.GraduationYear > 2050) {
		return domain.AccountProfile{}, domain.ErrBadRequest("INVALID_YEAR", "Año de egreso inválido")
	}
	cleanSocials, err := CleanSocialLinks(p.SocialLinks)
	if err != nil {
		return domain.AccountProfile{}, err
	}

	cleaned := domain.AccountProfile{
		AccountID:      accountID,
		FirstName:      cleanOptString(p.FirstName, 100),
		LastName:       cleanOptString(p.LastName, 100),
		Bio:            cleanOptString(p.Bio, 500),
		University:     cleanOptString(p.University, 200),
		Career:         cleanOptString(p.Career, 200),
		AdmissionYear:  p.AdmissionYear,
		GraduationYear: p.GraduationYear,
		ShowPersonal:   p.ShowPersonal,
		ShowAcademic:   p.ShowAcademic,
		ShowHandles:    p.ShowHandles,
		ShowSocials:    p.ShowSocials,
		SocialLinks:    cleanSocials,
	}

	if err := s.accountRepo.UpsertProfile(ctx, cleaned); err != nil {
		return domain.AccountProfile{}, err
	}
	return s.accountRepo.GetProfile(ctx, accountID)
}

func (s *AccountService) UpsertHandle(ctx context.Context, accountID int, rawPlatform, rawHandle string) ([]domain.AccountHandle, error) {
	platform := strings.ToUpper(strings.TrimSpace(rawPlatform))
	if _, ok := domain.FindPlatformDescriptor(platform); !ok {
		return nil, domain.ErrBadRequest("INVALID_PLATFORM", "Plataforma no soportada: "+platform)
	}

	handle := strings.TrimSpace(rawHandle)
	if handle == "" {
		if err := s.accountRepo.DeleteHandle(ctx, accountID, platform); err != nil {
			return nil, err
		}
		_ = s.verifRepo.CancelPending(ctx, accountID, platform)
		if platform == "CODEFORCES" {
			_ = s.accountRepo.ResetTrackingStatusIfNotApproved(ctx, accountID)
		}
		return s.accountRepo.ListHandlesByAccount(ctx, accountID)
	}

	if len(handle) > 100 {
		return nil, domain.ErrBadRequest("INVALID_HANDLE", "El handle es demasiado largo")
	}

	changed, err := s.accountRepo.UpsertHandle(ctx, accountID, platform, handle)
	if err != nil {
		return nil, err
	}
	if changed {
		_ = s.verifRepo.CancelPending(ctx, accountID, platform)
		if platform == "CODEFORCES" {
			_ = s.accountRepo.ResetTrackingStatusIfNotApproved(ctx, accountID)
		}
	}

	return s.accountRepo.ListHandlesByAccount(ctx, accountID)
}

func (s *AccountService) DeleteHandle(ctx context.Context, accountID int, rawPlatform string) ([]domain.AccountHandle, error) {
	platform := strings.ToUpper(strings.TrimSpace(rawPlatform))
	if err := s.accountRepo.DeleteHandle(ctx, accountID, platform); err != nil {
		return nil, err
	}
	_ = s.verifRepo.CancelPending(ctx, accountID, platform)
	if platform == "CODEFORCES" {
		_ = s.accountRepo.ResetTrackingStatusIfNotApproved(ctx, accountID)
	}
	return s.accountRepo.ListHandlesByAccount(ctx, accountID)
}

func (s *AccountService) GetPublicProfileByUsername(ctx context.Context, slug string) (*domain.PublicAccountProfile, error) {
	acc, err := s.accountRepo.FindByUsername(ctx, slug)
	if err != nil {
		return nil, err
	}
	if acc != nil {
		profile, err := s.accountRepo.GetProfile(ctx, acc.ID)
		if err != nil {
			return nil, err
		}
		handles, err := s.accountRepo.ListHandlesByAccount(ctx, acc.ID)
		if err != nil {
			return nil, err
		}

		pub := &domain.PublicAccountProfile{
			Username:       acc.Username,
			HasAccount:     true,
			AvatarURL:      acc.AvatarURL,
			ShowPersonal:   profile.ShowPersonal,
			ShowAcademic:   profile.ShowAcademic,
			ShowHandles:    profile.ShowHandles,
			ShowSocials:    profile.ShowSocials,
			SocialLinks:    domain.SocialLinks{Custom: make([]domain.CustomSocialLink, 0)},
			TrackingStatus: acc.TrackingStatus,
			TrackedHandle:  acc.TrackedHandle,
			Handles:        make([]domain.AccountHandle, 0),
			CreatedAt:      acc.CreatedAt,
		}
		if profile.ShowPersonal {
			pub.FirstName = profile.FirstName
			pub.LastName = profile.LastName
			pub.Bio = profile.Bio
		}
		if profile.ShowAcademic {
			pub.University = profile.University
			pub.Career = profile.Career
			pub.AdmissionYear = profile.AdmissionYear
			pub.GraduationYear = profile.GraduationYear
		}
		if profile.ShowHandles {
			pub.Handles = domain.SortHandlesForDisplay(handles)
		}
		if profile.ShowSocials {
			pub.SocialLinks = profile.SocialLinks
		}
		return pub, nil
	}

	// Fallback: resolve by tracked Codeforces handle even when no account is linked yet.
	u, err := s.userRepo.FindByHandle(ctx, slug)
	if err != nil {
		return nil, err
	}
	if u == nil || !u.Enabled || u.IsHidden {
		return nil, domain.ErrNotFound("PROFILE_NOT_FOUND", "Perfil no encontrado")
	}

	// If this tracked user actually has a linked account, return that full account profile.
	if linked, lErr := s.accountRepo.FindPublicProfileByTrackedUserID(ctx, u.ID); lErr == nil && linked != nil {
		if linked.AvatarURL == nil {
			linked.AvatarURL = u.AvatarURL
		}
		return linked, nil
	}

	// Synthetic public profile for tracked user without a registered account.
	handles := make([]domain.AccountHandle, 0, 4)
	handles = append(handles, domain.AccountHandle{Platform: "CODEFORCES", Handle: u.Handle, IsVerified: false})
	if u.AtCoderHandle != nil && *u.AtCoderHandle != "" {
		handles = append(handles, domain.AccountHandle{Platform: "ATCODER", Handle: *u.AtCoderHandle, IsVerified: false})
	}
	if u.CodeChefHandle != nil && *u.CodeChefHandle != "" {
		handles = append(handles, domain.AccountHandle{Platform: "CODECHEF", Handle: *u.CodeChefHandle, IsVerified: false})
	}
	if u.LeetCodeHandle != nil && *u.LeetCodeHandle != "" {
		handles = append(handles, domain.AccountHandle{Platform: "LEETCODE", Handle: *u.LeetCodeHandle, IsVerified: false})
	}
	hCopy := u.Handle
	return &domain.PublicAccountProfile{
		Username:       u.Handle,
		HasAccount:     false,
		AvatarURL:      u.AvatarURL,
		ShowPersonal:   false,
		ShowAcademic:   false,
		ShowHandles:    true,
		TrackingStatus: "approved",
		TrackedHandle:  &hCopy,
		Handles:        domain.SortHandlesForDisplay(handles),
		CreatedAt:      u.CreatedAt,
	}, nil
}

func (s *AccountService) ListAccountsForAdmin(ctx context.Context, statusFilter string) ([]domain.AdminAccountItem, error) {
	return s.accountRepo.ListAccountsForAdmin(ctx, statusFilter)
}

// ApproveTracking manually activates tracking for a registered account whose Codeforces handle is verified.
// If the Codeforces handle already exists in `users`, it links the existing record preserving all history.
func (s *AccountService) ApproveTracking(ctx context.Context, accountID int, approverAccountID *int) (*domain.AdminAccountItem, error) {
	acc, err := s.accountRepo.FindByID(ctx, accountID)
	if err != nil {
		return nil, err
	}
	if acc == nil {
		return nil, domain.ErrNotFound("ACCOUNT_NOT_FOUND", "Cuenta no encontrada")
	}

	handles, err := s.accountRepo.ListHandlesByAccount(ctx, accountID)
	if err != nil {
		return nil, err
	}

	var cfHandle *domain.AccountHandle
	var secondary domain.PlatformHandles
	for i := range handles {
		h := handles[i]
		val := h.Handle
		switch h.Platform {
		case "CODEFORCES":
			cfHandle = &h
		case "LEETCODE":
			secondary.LeetCodeHandle = &val
		case "ATCODER":
			secondary.AtCoderHandle = &val
		case "CODECHEF":
			secondary.CodeChefHandle = &val
		}
	}

	if cfHandle == nil || !cfHandle.IsVerified {
		return nil, domain.ErrBadRequest("CF_NOT_VERIFIED", "El usuario debe tener su handle de Codeforces verificado antes de aprobar el tracking")
	}

	existingUser, err := s.userRepo.FindByHandle(ctx, cfHandle.Handle)
	if err != nil {
		return nil, err
	}

	var trackedUserID int
	if existingUser != nil {
		trackedUserID = existingUser.ID
		// Preserve existing history, ensure enabled=true and sync secondary handles if set on account
		enableTrue := true
		_, _, _, _ = s.userRepo.SetEnabled(ctx, existingUser.Handle, &enableTrue)
		merged := domain.PlatformHandles{
			LeetCodeHandle: existingUser.LeetCodeHandle,
			AtCoderHandle:  existingUser.AtCoderHandle,
			CodeChefHandle: existingUser.CodeChefHandle,
		}
		if secondary.LeetCodeHandle != nil {
			merged.LeetCodeHandle = secondary.LeetCodeHandle
		}
		if secondary.AtCoderHandle != nil {
			merged.AtCoderHandle = secondary.AtCoderHandle
		}
		if secondary.CodeChefHandle != nil {
			merged.CodeChefHandle = secondary.CodeChefHandle
		}
		_ = s.userRepo.UpdatePlatformHandles(ctx, trackedUserID, merged)
	} else {
		created, createErr := s.adminSvc.CreateTrackedUser(ctx, cfHandle.Handle, secondary)
		if createErr != nil {
			return nil, fmt.Errorf("error activando tracking para %s: %w", cfHandle.Handle, createErr)
		}
		trackedUserID = created.UserID
	}

	if err := s.accountRepo.ApproveTracking(ctx, accountID, trackedUserID, approverAccountID); err != nil {
		return nil, err
	}

	items, err := s.accountRepo.ListAccountsForAdmin(ctx, "all")
	if err == nil {
		for i := range items {
			if items[i].ID == accountID {
				return &items[i], nil
			}
		}
	}
	return nil, nil
}

func (s *AccountService) RejectTracking(ctx context.Context, accountID int) error {
	acc, err := s.accountRepo.FindByID(ctx, accountID)
	if err != nil {
		return err
	}
	if acc == nil {
		return domain.ErrNotFound("ACCOUNT_NOT_FOUND", "Cuenta no encontrada")
	}
	return s.accountRepo.RejectTracking(ctx, accountID)
}

func (s *AccountService) SetAdminRole(ctx context.Context, targetAccountID, actorAccountID int, isAdmin bool) (*domain.AdminAccountItem, error) {
	acc, err := s.accountRepo.FindByID(ctx, targetAccountID)
	if err != nil {
		return nil, err
	}
	if acc == nil {
		return nil, domain.ErrNotFound("ACCOUNT_NOT_FOUND", "Cuenta no encontrada")
	}
	if !isAdmin && strings.EqualFold(acc.Username, domain.PrimaryAdminUsername) {
		return nil, domain.ErrBadRequest("PRIMARY_ADMIN_PROTECTED", "No se puede quitar el rol de administrador a zlarosav.")
	}
	if !isAdmin && actorAccountID > 0 && targetAccountID == actorAccountID {
		return nil, domain.ErrBadRequest("SELF_DEMOTE_FORBIDDEN", "No puedes quitarte el rol de administrador a ti mismo.")
	}
	if err := s.accountRepo.SetAdminRole(ctx, targetAccountID, isAdmin); err != nil {
		return nil, err
	}
	items, err := s.accountRepo.ListAccountsForAdmin(ctx, "all")
	if err == nil {
		for i := range items {
			if items[i].ID == targetAccountID {
				return &items[i], nil
			}
		}
	}
	return nil, nil
}
