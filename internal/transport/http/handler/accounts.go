package handler

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/zlarosav/trackingcf-backend/internal/domain"
	"github.com/zlarosav/trackingcf-backend/internal/service"
	"github.com/zlarosav/trackingcf-backend/internal/transport/http/middleware"
)

type AccountsHandler struct {
	accountSvc *service.AccountService
	verifSvc   *service.VerificationService
	auditSvc   *service.AuditService
}

func NewAccountsHandler(accountSvc *service.AccountService, verifSvc *service.VerificationService, auditSvc *service.AuditService) *AccountsHandler {
	return &AccountsHandler{
		accountSvc: accountSvc,
		verifSvc:   verifSvc,
		auditSvc:   auditSvc,
	}
}

func accountIDFromContext(c *gin.Context) int {
	if val, ok := c.Get(middleware.ContextAccountIDKey); ok {
		if id, okInt := val.(int); okInt {
			return id
		}
	}
	return 0
}

type registerRequest struct {
	Username string `json:"username"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (h *AccountsHandler) Register(c *gin.Context) {
	var req registerRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "Datos inválidos"})
		return
	}

	token, acc, err := h.accountSvc.Register(c.Request.Context(), req.Username, req.Email, req.Password)
	if err != nil {
		respondError(c, err, "Error al registrar cuenta")
		return
	}

	h.auditSvc.LogAction(c.Request.Context(), domain.AuditEntry{
		Action:    "ACCOUNT_REGISTER",
		Details:   map[string]any{"accountId": acc.ID, "username": acc.Username},
		IP:        clientIP(c),
		UserAgent: userAgent(c),
	})

	c.JSON(http.StatusCreated, gin.H{
		"success": true,
		"token":   token,
		"account": acc,
	})
}

type userLoginRequest struct {
	Identifier string `json:"identifier"`
	Username   string `json:"username"`
	Email      string `json:"email"`
	Password   string `json:"password"`
}

func (h *AccountsHandler) Login(c *gin.Context) {
	var req userLoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "Datos inválidos"})
		return
	}
	id := req.Identifier
	if id == "" {
		id = req.Username
	}
	if id == "" {
		id = req.Email
	}

	token, acc, err := h.accountSvc.Login(c.Request.Context(), id, req.Password)
	if err != nil {
		respondError(c, err, "Credenciales inválidas")
		return
	}

	h.auditSvc.LogAction(c.Request.Context(), domain.AuditEntry{
		Action:    "ACCOUNT_LOGIN",
		Details:   map[string]any{"accountId": acc.ID, "username": acc.Username},
		IP:        clientIP(c),
		UserAgent: userAgent(c),
	})

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"token":   token,
		"account": acc,
	})
}

func (h *AccountsHandler) GetMe(c *gin.Context) {
	accountID := accountIDFromContext(c)
	data, err := h.accountSvc.GetMe(c.Request.Context(), accountID)
	if err != nil {
		respondError(c, err, "Error al obtener cuenta")
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": data})
}

type updateProfileRequest struct {
	FirstName      *string             `json:"first_name"`
	LastName       *string             `json:"last_name"`
	Bio            *string             `json:"bio"`
	University     *string             `json:"university"`
	Career         *string             `json:"career"`
	AdmissionYear  *int                `json:"admission_year"`
	GraduationYear *int                `json:"graduation_year"`
	ShowPersonal   *bool               `json:"show_personal"`
	ShowAcademic   *bool               `json:"show_academic"`
	ShowHandles    *bool               `json:"show_handles"`
	ShowSocials    *bool               `json:"show_socials"`
	SocialLinks    *domain.SocialLinks `json:"social_links"`
}

func (h *AccountsHandler) UpdateProfile(c *gin.Context) {
	accountID := accountIDFromContext(c)
	var req updateProfileRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "Datos de perfil inválidos"})
		return
	}

	showPersonal := true
	if req.ShowPersonal != nil {
		showPersonal = *req.ShowPersonal
	}
	showAcademic := true
	if req.ShowAcademic != nil {
		showAcademic = *req.ShowAcademic
	}
	showHandles := true
	if req.ShowHandles != nil {
		showHandles = *req.ShowHandles
	}
	showSocials := true
	if req.ShowSocials != nil {
		showSocials = *req.ShowSocials
	}
	var socials domain.SocialLinks
	if req.SocialLinks != nil {
		socials = *req.SocialLinks
	}

	profile, err := h.accountSvc.UpdateProfile(c.Request.Context(), accountID, domain.AccountProfile{
		FirstName:      req.FirstName,
		LastName:       req.LastName,
		Bio:            req.Bio,
		University:     req.University,
		Career:         req.Career,
		AdmissionYear:  req.AdmissionYear,
		GraduationYear: req.GraduationYear,
		ShowPersonal:   showPersonal,
		ShowAcademic:   showAcademic,
		ShowHandles:    showHandles,
		ShowSocials:    showSocials,
		SocialLinks:    socials,
	})
	if err != nil {
		respondError(c, err, "Error al actualizar perfil")
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": profile})
}

type upsertHandleRequest struct {
	Handle string `json:"handle"`
}

func (h *AccountsHandler) UpsertHandle(c *gin.Context) {
	accountID := accountIDFromContext(c)
	platform := c.Param("platform")
	var req upsertHandleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "Handle inválido"})
		return
	}

	handles, err := h.accountSvc.UpsertHandle(c.Request.Context(), accountID, platform, req.Handle)
	if err != nil {
		respondError(c, err, "Error al guardar handle")
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": handles})
}

func (h *AccountsHandler) DeleteHandle(c *gin.Context) {
	accountID := accountIDFromContext(c)
	platform := c.Param("platform")
	handles, err := h.accountSvc.DeleteHandle(c.Request.Context(), accountID, platform)
	if err != nil {
		respondError(c, err, "Error al eliminar handle")
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": handles})
}

func (h *AccountsHandler) GetActiveVerification(c *gin.Context) {
	accountID := accountIDFromContext(c)
	platform := c.Param("platform")
	ch, err := h.verifSvc.GetActiveChallenge(c.Request.Context(), accountID, platform)
	if err != nil {
		respondError(c, err, "Error al obtener verificación activa")
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": ch})
}

func (h *AccountsHandler) StartVerification(c *gin.Context) {
	accountID := accountIDFromContext(c)
	platform := c.Param("platform")
	ch, err := h.verifSvc.StartChallenge(c.Request.Context(), accountID, platform)
	if err != nil {
		respondError(c, err, "Error al iniciar verificación")
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": ch})
}

func (h *AccountsHandler) CheckVerification(c *gin.Context) {
	accountID := accountIDFromContext(c)
	platform := c.Param("platform")
	res, err := h.verifSvc.CheckChallenge(c.Request.Context(), accountID, platform)
	if err != nil {
		respondError(c, err, "Error al comprobar envío")
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": res})
}

func (h *AccountsHandler) GetPublicProfile(c *gin.Context) {
	username := c.Param("username")
	pub, err := h.accountSvc.GetPublicProfileByUsername(c.Request.Context(), username)
	if err != nil {
		respondError(c, err, "Perfil no encontrado")
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": pub})
}

// Admin endpoints for manual tracking approval

func (h *AccountsHandler) AdminListAccounts(c *gin.Context) {
	status := c.DefaultQuery("status", "all")
	items, err := h.accountSvc.ListAccountsForAdmin(c.Request.Context(), status)
	if err != nil {
		respondError(c, err, "Error al obtener cuentas registradas")
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": items})
}

func (h *AccountsHandler) AdminApproveTracking(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "ID de cuenta inválido"})
		return
	}
	actorID := accountIDFromContext(c)
	var approverPtr *int
	if actorID > 0 {
		approverPtr = &actorID
	}

	updated, err := h.accountSvc.ApproveTracking(c.Request.Context(), id, approverPtr)
	if err != nil {
		respondError(c, err, "Error al aprobar tracking")
		return
	}

	h.auditSvc.LogAction(c.Request.Context(), domain.AuditEntry{
		AdminID:   adminIDPtr(c),
		Action:    "APPROVE_ACCOUNT_TRACKING",
		Details:   map[string]any{"accountId": id, "actorAccountId": actorID},
		IP:        clientIP(c),
		UserAgent: userAgent(c),
	})

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "Tracking aprobado y activado exitosamente",
		"data":    updated,
	})
}

func (h *AccountsHandler) AdminRejectTracking(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "ID de cuenta inválido"})
		return
	}
	if err := h.accountSvc.RejectTracking(c.Request.Context(), id); err != nil {
		respondError(c, err, "Error al rechazar tracking")
		return
	}

	h.auditSvc.LogAction(c.Request.Context(), domain.AuditEntry{
		AdminID:   adminIDPtr(c),
		Action:    "REJECT_ACCOUNT_TRACKING",
		Details:   map[string]any{"accountId": id, "actorAccountId": accountIDFromContext(c)},
		IP:        clientIP(c),
		UserAgent: userAgent(c),
	})

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "Solicitud de tracking rechazada",
	})
}

type setAdminRoleRequest struct {
	IsAdmin bool `json:"is_admin"`
}

func (h *AccountsHandler) AdminSetAdminRole(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "ID de cuenta inválido"})
		return
	}
	var req setAdminRoleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "Datos inválidos"})
		return
	}
	actorID := accountIDFromContext(c)
	updated, err := h.accountSvc.SetAdminRole(c.Request.Context(), id, actorID, req.IsAdmin)
	if err != nil {
		respondError(c, err, "Error al actualizar rol de administrador")
		return
	}

	h.auditSvc.LogAction(c.Request.Context(), domain.AuditEntry{
		AdminID:   adminIDPtr(c),
		Action:    "UPDATE_ACCOUNT_ADMIN_ROLE",
		Details:   map[string]any{"accountId": id, "isAdmin": req.IsAdmin, "actorAccountId": actorID},
		IP:        clientIP(c),
		UserAgent: userAgent(c),
	})

	msg := "Rol de administrador otorgado"
	if !req.IsAdmin {
		msg = "Rol de administrador revocado"
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": msg,
		"data":    updated,
	})
}
