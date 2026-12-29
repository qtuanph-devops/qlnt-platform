package handler

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	domain "github.com/qtuanph-devops/qlnt-platform/services/notification/internal/domain"
	"github.com/qtuanph-devops/qlnt-platform/services/notification/internal/http/middleware"
	"github.com/qtuanph-devops/qlnt-platform/services/notification/internal/httpx"
)

// UserService is the resident-facing use case port.
type UserService interface {
	Check(ctx context.Context, username string) (domain.CheckResult, error)
	MarkAllRead(ctx context.Context, username string) error
	MarkRead(ctx context.Context, username string, notificationID int64) error
	Delete(ctx context.Context, username string, notificationID int64) error
}

// UserHandler serves /api/notifications endpoints for the current user.
type UserHandler struct {
	service UserService
	logger  *slog.Logger
}

// NewUserHandler creates a resident notification handler.
func NewUserHandler(service UserService, logger *slog.Logger) *UserHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &UserHandler{service: service, logger: logger}
}

// Check handles GET /api/notifications/check.
func (h *UserHandler) Check(c *gin.Context) {
	result, err := h.service.Check(c.Request.Context(), c.GetString(middleware.ContextKeySubject))
	if err != nil {
		writeServiceError(c, h.logger, err)
		return
	}
	c.JSON(http.StatusOK, toCheckResponse(result))
}

// MarkAllRead handles POST /api/notifications/mark-as-read.
func (h *UserHandler) MarkAllRead(c *gin.Context) {
	if err := h.service.MarkAllRead(c.Request.Context(), c.GetString(middleware.ContextKeySubject)); err != nil {
		writeServiceError(c, h.logger, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true})
}

// MarkRead handles PUT /api/notifications/mark-as-read/{id}.
func (h *UserHandler) MarkRead(c *gin.Context) {
	id, ok := parsePositiveID(c, "id")
	if !ok {
		httpx.AbortWithError(c, http.StatusNotFound, messageNotificationGone)
		return
	}
	if err := h.service.MarkRead(c.Request.Context(), c.GetString(middleware.ContextKeySubject), id); err != nil {
		writeServiceError(c, h.logger, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true})
}

// Delete handles DELETE /api/notifications/delete/{id}.
func (h *UserHandler) Delete(c *gin.Context) {
	id, ok := parsePositiveID(c, "id")
	if !ok {
		httpx.AbortWithError(c, http.StatusNotFound, messageNotificationGone)
		return
	}
	if err := h.service.Delete(c.Request.Context(), c.GetString(middleware.ContextKeySubject), id); err != nil {
		writeServiceError(c, h.logger, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true})
}
