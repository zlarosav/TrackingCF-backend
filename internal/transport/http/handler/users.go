package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/zlarosav/trackingcf-backend/internal/service"
)

type UsersHandler struct {
	userSvc *service.UserService
}

func NewUsersHandler(userSvc *service.UserService) *UsersHandler {
	return &UsersHandler{userSvc: userSvc}
}

func (h *UsersHandler) List(c *gin.Context) {
	period := c.DefaultQuery("period", "all")
	users, lastTrackerRun, err := h.userSvc.GetLeaderboard(c.Request.Context(), period)
	if err != nil {
		respondError(c, err, "Error al obtener usuarios")
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success":        true,
		"data":           users,
		"lastTrackerRun": lastTrackerRun,
	})
}

func (h *UsersHandler) GetByHandle(c *gin.Context) {
	handle := c.Param("handle")
	user, err := h.userSvc.GetUserByHandle(c.Request.Context(), handle)
	if err != nil {
		respondError(c, err, "Error al obtener usuario")
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data":    user,
	})
}

func (h *UsersHandler) GetRatingHistory(c *gin.Context) {
	handle := c.Param("handle")
	history, err := h.userSvc.GetRatingHistory(c.Request.Context(), handle)
	if err != nil {
		respondError(c, err, "Error obteniendo historial de rating")
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data":    history,
	})
}

func (h *UsersHandler) GetCard(c *gin.Context) {
	handle := c.Param("handle")
	card, err := h.userSvc.GetUserCard(c.Request.Context(), handle)
	if err != nil {
		respondError(c, err, "Error obteniendo resumen de usuario")
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data":    card,
	})
}
