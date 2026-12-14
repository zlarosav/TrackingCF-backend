package repository

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/zlarosav/trackingcf-backend/internal/domain"
	"github.com/zlarosav/trackingcf-backend/internal/external/codeforces"
)

type AccountRepository struct {
	pool *pgxpool.Pool
}

func NewAccountRepository(pool *pgxpool.Pool) *AccountRepository {
	return &AccountRepository{pool: pool}
}

func (r *AccountRepository) Create(ctx context.Context, username, email, passwordHash string) (*domain.Account, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	isAdmin := strings.EqualFold(strings.TrimSpace(username), domain.PrimaryAdminUsername)
	var acc domain.Account
	err = tx.QueryRow(ctx, `
		INSERT INTO accounts (username, email, password_hash, is_admin)
		VALUES ($1, $2, $3, $4)
		RETURNING id, username, email, password_hash, is_admin, tracked_user_id, tracking_status,
		          tracking_requested_at, tracking_approved_at, tracking_approved_by, created_at, updated_at
	`, username, email, passwordHash, isAdmin).Scan(
		&acc.ID, &acc.Username, &acc.Email, &acc.PasswordHash, &acc.IsAdmin, &acc.TrackedUserID, &acc.TrackingStatus,
		&acc.TrackingRequestedAt, &acc.TrackingApprovedAt, &acc.TrackingApprovedBy, &acc.CreatedAt, &acc.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}

	if _, err := tx.Exec(ctx, `INSERT INTO account_profiles (account_id) VALUES ($1) ON CONFLICT DO NOTHING`, acc.ID); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &acc, nil
}

func (r *AccountRepository) ExistsUsernameOrEmail(ctx context.Context, username, email string) (usernameTaken bool, emailTaken bool, err error) {
	err = r.pool.QueryRow(ctx, `
		SELECT
			EXISTS(SELECT 1 FROM accounts WHERE LOWER(username) = LOWER($1)),
			EXISTS(SELECT 1 FROM accounts WHERE LOWER(email) = LOWER($2))
	`, username, email).Scan(&usernameTaken, &emailTaken)
	return usernameTaken, emailTaken, err
}

func (r *AccountRepository) FindByIdentifier(ctx context.Context, identifier string) (*domain.Account, error) {
	var acc domain.Account
	err := r.pool.QueryRow(ctx, `
		SELECT a.id, a.username, a.email, a.password_hash, (a.is_admin OR LOWER(a.username) = 'zlarosav'),
		       a.tracked_user_id, u.handle,
		       COALESCE(u.avatar_url, ucf.avatar_url),
		       a.tracking_status, a.tracking_requested_at, a.tracking_approved_at, a.tracking_approved_by,
		       a.created_at, a.updated_at
		FROM accounts a
		LEFT JOIN users u ON u.id = a.tracked_user_id
		LEFT JOIN account_handles cfh ON cfh.account_id = a.id AND cfh.platform = 'CODEFORCES'
		LEFT JOIN users ucf ON LOWER(ucf.handle) = LOWER(cfh.handle)
		WHERE LOWER(a.username) = LOWER($1) OR LOWER(a.email) = LOWER($1)
		LIMIT 1
	`, identifier).Scan(
		&acc.ID, &acc.Username, &acc.Email, &acc.PasswordHash, &acc.IsAdmin, &acc.TrackedUserID, &acc.TrackedHandle,
		&acc.AvatarURL,
		&acc.TrackingStatus, &acc.TrackingRequestedAt, &acc.TrackingApprovedAt, &acc.TrackingApprovedBy,
		&acc.CreatedAt, &acc.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	acc.AvatarURL = codeforces.NormalizeAvatarURLPtr(acc.AvatarURL)
	return &acc, nil
}

func (r *AccountRepository) FindByID(ctx context.Context, id int) (*domain.Account, error) {
	var acc domain.Account
	err := r.pool.QueryRow(ctx, `
		SELECT a.id, a.username, a.email, a.password_hash, (a.is_admin OR LOWER(a.username) = 'zlarosav'),
		       a.tracked_user_id, u.handle,
		       COALESCE(u.avatar_url, ucf.avatar_url),
		       a.tracking_status, a.tracking_requested_at, a.tracking_approved_at, a.tracking_approved_by,
		       a.created_at, a.updated_at
		FROM accounts a
		LEFT JOIN users u ON u.id = a.tracked_user_id
		LEFT JOIN account_handles cfh ON cfh.account_id = a.id AND cfh.platform = 'CODEFORCES'
		LEFT JOIN users ucf ON LOWER(ucf.handle) = LOWER(cfh.handle)
		WHERE a.id = $1
		LIMIT 1
	`, id).Scan(
		&acc.ID, &acc.Username, &acc.Email, &acc.PasswordHash, &acc.IsAdmin, &acc.TrackedUserID, &acc.TrackedHandle,
		&acc.AvatarURL,
		&acc.TrackingStatus, &acc.TrackingRequestedAt, &acc.TrackingApprovedAt, &acc.TrackingApprovedBy,
		&acc.CreatedAt, &acc.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	acc.AvatarURL = codeforces.NormalizeAvatarURLPtr(acc.AvatarURL)
	return &acc, nil
}

func (r *AccountRepository) FindByUsername(ctx context.Context, username string) (*domain.Account, error) {
	var acc domain.Account
	err := r.pool.QueryRow(ctx, `
		SELECT a.id, a.username, a.email, a.password_hash, (a.is_admin OR LOWER(a.username) = 'zlarosav'),
		       a.tracked_user_id, u.handle,
		       COALESCE(u.avatar_url, ucf.avatar_url),
		       a.tracking_status, a.tracking_requested_at, a.tracking_approved_at, a.tracking_approved_by,
		       a.created_at, a.updated_at
		FROM accounts a
		LEFT JOIN users u ON u.id = a.tracked_user_id
		LEFT JOIN account_handles cfh ON cfh.account_id = a.id AND cfh.platform = 'CODEFORCES'
		LEFT JOIN users ucf ON LOWER(ucf.handle) = LOWER(cfh.handle)
		WHERE LOWER(a.username) = LOWER($1)
		LIMIT 1
	`, username).Scan(
		&acc.ID, &acc.Username, &acc.Email, &acc.PasswordHash, &acc.IsAdmin, &acc.TrackedUserID, &acc.TrackedHandle,
		&acc.AvatarURL,
		&acc.TrackingStatus, &acc.TrackingRequestedAt, &acc.TrackingApprovedAt, &acc.TrackingApprovedBy,
		&acc.CreatedAt, &acc.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	acc.AvatarURL = codeforces.NormalizeAvatarURLPtr(acc.AvatarURL)
	return &acc, nil
}

func (r *AccountRepository) IsAdminAccount(ctx context.Context, accountID int) (bool, error) {
	var ok bool
	err := r.pool.QueryRow(ctx, `
		SELECT (is_admin OR LOWER(username) = 'zlarosav')
		FROM accounts
		WHERE id = $1
	`, accountID).Scan(&ok)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return ok, err
}

func (r *AccountRepository) SetAdminRole(ctx context.Context, accountID int, isAdmin bool) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE accounts
		SET is_admin = $2
		WHERE id = $1
	`, accountID, isAdmin)
	return err
}

func parseSocialLinksJSON(raw []byte) domain.SocialLinks {
	var sl domain.SocialLinks
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &sl)
	}
	if sl.Custom == nil {
		sl.Custom = make([]domain.CustomSocialLink, 0)
	}
	return sl
}

func (r *AccountRepository) GetProfile(ctx context.Context, accountID int) (domain.AccountProfile, error) {
	var p domain.AccountProfile
	p.AccountID = accountID
	p.ShowPersonal = true
	p.ShowAcademic = true
	p.ShowHandles = true
	p.ShowSocials = true
	p.SocialLinks.Custom = make([]domain.CustomSocialLink, 0)
	var socialRaw []byte
	err := r.pool.QueryRow(ctx, `
		SELECT first_name, last_name, bio, university, career, admission_year, graduation_year,
		       show_personal, show_academic, show_handles, show_socials, social_links, updated_at
		FROM account_profiles
		WHERE account_id = $1
	`, accountID).Scan(
		&p.FirstName, &p.LastName, &p.Bio, &p.University, &p.Career,
		&p.AdmissionYear, &p.GraduationYear,
		&p.ShowPersonal, &p.ShowAcademic, &p.ShowHandles, &p.ShowSocials, &socialRaw, &p.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, nil
	}
	if err != nil {
		return p, err
	}
	p.SocialLinks = parseSocialLinksJSON(socialRaw)
	return p, nil
}

func (r *AccountRepository) UpsertProfile(ctx context.Context, p domain.AccountProfile) error {
	socialJSON, err := json.Marshal(p.SocialLinks)
	if err != nil {
		socialJSON = []byte("{}")
	}
	_, err = r.pool.Exec(ctx, `
		INSERT INTO account_profiles (
			account_id, first_name, last_name, bio, university, career, admission_year, graduation_year,
			show_personal, show_academic, show_handles, show_socials, social_links
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
		ON CONFLICT (account_id) DO UPDATE SET
			first_name = EXCLUDED.first_name,
			last_name = EXCLUDED.last_name,
			bio = EXCLUDED.bio,
			university = EXCLUDED.university,
			career = EXCLUDED.career,
			admission_year = EXCLUDED.admission_year,
			graduation_year = EXCLUDED.graduation_year,
			show_personal = EXCLUDED.show_personal,
			show_academic = EXCLUDED.show_academic,
			show_handles = EXCLUDED.show_handles,
			show_socials = EXCLUDED.show_socials,
			social_links = EXCLUDED.social_links
	`, p.AccountID, p.FirstName, p.LastName, p.Bio, p.University, p.Career, p.AdmissionYear, p.GraduationYear,
		p.ShowPersonal, p.ShowAcademic, p.ShowHandles, p.ShowSocials, socialJSON)
	return err
}

func (r *AccountRepository) ListHandlesByAccount(ctx context.Context, accountID int) ([]domain.AccountHandle, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, account_id, platform, handle, is_verified, verified_at
		FROM account_handles
		WHERE account_id = $1
		ORDER BY id ASC
	`, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]domain.AccountHandle, 0)
	for rows.Next() {
		var h domain.AccountHandle
		if err := rows.Scan(&h.ID, &h.AccountID, &h.Platform, &h.Handle, &h.IsVerified, &h.VerifiedAt); err != nil {
			return nil, err
		}
		list = append(list, h)
	}
	return list, rows.Err()
}

func (r *AccountRepository) GetHandle(ctx context.Context, accountID int, platform string) (*domain.AccountHandle, error) {
	var h domain.AccountHandle
	err := r.pool.QueryRow(ctx, `
		SELECT id, account_id, platform, handle, is_verified, verified_at
		FROM account_handles
		WHERE account_id = $1 AND platform = $2
	`, accountID, platform).Scan(&h.ID, &h.AccountID, &h.Platform, &h.Handle, &h.IsVerified, &h.VerifiedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &h, nil
}

// UpsertHandle saves or updates a handle; if the handle text changed, it resets is_verified = FALSE.
func (r *AccountRepository) UpsertHandle(ctx context.Context, accountID int, platform, handle string) (changed bool, err error) {
	existing, err := r.GetHandle(ctx, accountID, platform)
	if err != nil {
		return false, err
	}
	if existing != nil && existing.Handle == handle {
		return false, nil
	}

	_, err = r.pool.Exec(ctx, `
		INSERT INTO account_handles (account_id, platform, handle, is_verified, verified_at)
		VALUES ($1, $2, $3, FALSE, NULL)
		ON CONFLICT (account_id, platform) DO UPDATE SET
			handle = EXCLUDED.handle,
			is_verified = FALSE,
			verified_at = NULL
	`, accountID, platform, handle)
	return true, err
}

func (r *AccountRepository) DeleteHandle(ctx context.Context, accountID int, platform string) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM account_handles WHERE account_id = $1 AND platform = $2`, accountID, platform)
	return err
}

func (r *AccountRepository) IsHandleVerifiedByOther(ctx context.Context, accountID int, platform, handle string) (bool, error) {
	var exists bool
	err := r.pool.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM account_handles
			WHERE platform = $1 AND LOWER(handle) = LOWER($2)
			  AND is_verified = TRUE AND account_id <> $3
		)
	`, platform, handle, accountID).Scan(&exists)
	return exists, err
}

func (r *AccountRepository) MarkHandleVerified(ctx context.Context, accountID int, platform string, verifiedAt time.Time) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE account_handles
		SET is_verified = TRUE, verified_at = $3
		WHERE account_id = $1 AND platform = $2
	`, accountID, platform, verifiedAt.UTC())
	return err
}

func (r *AccountRepository) SetTrackingPending(ctx context.Context, accountID int) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE accounts
		SET tracking_status = 'pending_approval',
		    tracking_requested_at = COALESCE(tracking_requested_at, CURRENT_TIMESTAMP)
		WHERE id = $1 AND tracking_status IN ('none', 'rejected')
	`, accountID)
	return err
}

func (r *AccountRepository) ResetTrackingStatusIfNotApproved(ctx context.Context, accountID int) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE accounts
		SET tracking_status = 'none'
		WHERE id = $1 AND tracking_status = 'pending_approval'
	`, accountID)
	return err
}

func (r *AccountRepository) ApproveTracking(ctx context.Context, accountID, trackedUserID int, approverAccountID *int) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE accounts
		SET tracked_user_id = $2,
		    tracking_status = 'approved',
		    tracking_approved_at = CURRENT_TIMESTAMP,
		    tracking_approved_by = $3
		WHERE id = $1
	`, accountID, trackedUserID, approverAccountID)
	return err
}

func (r *AccountRepository) RejectTracking(ctx context.Context, accountID int) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE accounts
		SET tracking_status = 'rejected'
		WHERE id = $1
	`, accountID)
	return err
}

func (r *AccountRepository) ListAccountsForAdmin(ctx context.Context, statusFilter string) ([]domain.AdminAccountItem, error) {
	query := `
		SELECT a.id, a.username, a.email, (a.is_admin OR LOWER(a.username) = 'zlarosav'),
		       a.tracked_user_id, u.handle,
		       a.tracking_status, a.tracking_requested_at, a.tracking_approved_at, a.created_at,
		       p.first_name, p.last_name, p.bio, p.university, p.career, p.admission_year, p.graduation_year
		FROM accounts a
		LEFT JOIN users u ON u.id = a.tracked_user_id
		LEFT JOIN account_profiles p ON p.account_id = a.id`

	args := make([]any, 0, 1)
	if statusFilter != "" && statusFilter != "all" {
		args = append(args, statusFilter)
		query += ` WHERE a.tracking_status = $1`
	}
	query += `
		ORDER BY
			CASE a.tracking_status
				WHEN 'pending_approval' THEN 0
				WHEN 'approved' THEN 1
				WHEN 'none' THEN 2
				ELSE 3
			END,
			COALESCE(a.tracking_requested_at, a.created_at) DESC`

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]domain.AdminAccountItem, 0)
	accountIDs := make([]int, 0)
	indexByID := make(map[int]int)

	for rows.Next() {
		var item domain.AdminAccountItem
		if err := rows.Scan(
			&item.ID, &item.Username, &item.Email, &item.IsAdmin, &item.TrackedUserID, &item.TrackedHandle,
			&item.TrackingStatus, &item.TrackingRequestedAt, &item.TrackingApprovedAt, &item.CreatedAt,
			&item.Profile.FirstName, &item.Profile.LastName, &item.Profile.Bio,
			&item.Profile.University, &item.Profile.Career, &item.Profile.AdmissionYear, &item.Profile.GraduationYear,
		); err != nil {
			return nil, err
		}
		item.Handles = make([]domain.AccountHandle, 0)
		indexByID[item.ID] = len(items)
		accountIDs = append(accountIDs, item.ID)
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if len(accountIDs) == 0 {
		return items, nil
	}

	hRows, err := r.pool.Query(ctx, `
		SELECT id, account_id, platform, handle, is_verified, verified_at
		FROM account_handles
		WHERE account_id = ANY($1)
		ORDER BY id ASC
	`, accountIDs)
	if err != nil {
		return nil, err
	}
	defer hRows.Close()

	for hRows.Next() {
		var h domain.AccountHandle
		if err := hRows.Scan(&h.ID, &h.AccountID, &h.Platform, &h.Handle, &h.IsVerified, &h.VerifiedAt); err != nil {
			return nil, err
		}
		if idx, ok := indexByID[h.AccountID]; ok {
			items[idx].Handles = append(items[idx].Handles, h)
		}
	}
	return items, hRows.Err()
}

func (r *AccountRepository) FindPublicProfileByTrackedUserID(ctx context.Context, trackedUserID int) (*domain.PublicAccountProfile, error) {
	var accID int
	var pub domain.PublicAccountProfile
	var socialRaw []byte
	err := r.pool.QueryRow(ctx, `
		SELECT a.id, a.username, a.tracking_status, u.handle, u.avatar_url, a.created_at,
		       p.first_name, p.last_name, p.bio, p.university, p.career, p.admission_year, p.graduation_year,
		       COALESCE(p.show_personal, TRUE), COALESCE(p.show_academic, TRUE), COALESCE(p.show_handles, TRUE),
		       COALESCE(p.show_socials, TRUE), COALESCE(p.social_links, '{}'::jsonb)
		FROM accounts a
		LEFT JOIN users u ON u.id = a.tracked_user_id
		LEFT JOIN account_profiles p ON p.account_id = a.id
		WHERE a.tracked_user_id = $1
		LIMIT 1
	`, trackedUserID).Scan(
		&accID, &pub.Username, &pub.TrackingStatus, &pub.TrackedHandle, &pub.AvatarURL, &pub.CreatedAt,
		&pub.FirstName, &pub.LastName, &pub.Bio, &pub.University, &pub.Career, &pub.AdmissionYear, &pub.GraduationYear,
		&pub.ShowPersonal, &pub.ShowAcademic, &pub.ShowHandles, &pub.ShowSocials, &socialRaw,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	pub.HasAccount = true
	pub.AvatarURL = codeforces.NormalizeAvatarURLPtr(pub.AvatarURL)
	if !pub.ShowPersonal {
		pub.FirstName = nil
		pub.LastName = nil
		pub.Bio = nil
	}
	if !pub.ShowAcademic {
		pub.University = nil
		pub.Career = nil
		pub.AdmissionYear = nil
		pub.GraduationYear = nil
	}
	if pub.ShowSocials {
		pub.SocialLinks = parseSocialLinksJSON(socialRaw)
	} else {
		pub.SocialLinks = domain.SocialLinks{Custom: make([]domain.CustomSocialLink, 0)}
	}
	if pub.ShowHandles {
		handles, err := r.ListHandlesByAccount(ctx, accID)
		if err != nil {
			return nil, err
		}
		pub.Handles = domain.SortHandlesForDisplay(handles)
	} else {
		pub.Handles = make([]domain.AccountHandle, 0)
	}
	return &pub, nil
}

// GetVerifiedHandlesByTrackedUser returns map[trackedUserID]map[PLATFORM]bool for verified handles.
func (r *AccountRepository) GetVerifiedHandlesByTrackedUser(ctx context.Context) (map[int]map[string]bool, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT a.tracked_user_id, h.platform
		FROM accounts a
		INNER JOIN account_handles h ON h.account_id = a.id
		WHERE a.tracked_user_id IS NOT NULL AND h.is_verified = TRUE
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	res := make(map[int]map[string]bool)
	for rows.Next() {
		var userID int
		var platform string
		if err := rows.Scan(&userID, &platform); err != nil {
			return nil, err
		}
		if res[userID] == nil {
			res[userID] = make(map[string]bool)
		}
		res[userID][strings.ToUpper(platform)] = true
	}
	return res, rows.Err()
}

// GetAccountUsernamesByTrackedUser returns map[trackedUserID]username for accounts linked to tracked users.
func (r *AccountRepository) GetAccountUsernamesByTrackedUser(ctx context.Context) (map[int]string, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT tracked_user_id, username
		FROM accounts
		WHERE tracked_user_id IS NOT NULL
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	res := make(map[int]string)
	for rows.Next() {
		var userID int
		var uname string
		if err := rows.Scan(&userID, &uname); err != nil {
			return nil, err
		}
		res[userID] = uname
	}
	return res, rows.Err()
}
