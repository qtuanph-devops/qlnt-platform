package handler

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	identity "github.com/qtuanph-devops/qlnt-platform/services/identity/internal/domain"
	"github.com/qtuanph-devops/qlnt-platform/services/identity/internal/httpx"
)

// AdminHandler serves /admin/** (authenticated users) and the user list used by
// /api/admin/users.
type AdminHandler struct {
	service AdminService
	logger  *slog.Logger
}

// NewAdminHandler creates the admin handler.
func NewAdminHandler(service AdminService, logger *slog.Logger) *AdminHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &AdminHandler{service: service, logger: logger}
}

// Home handles GET /admin/home.
func (h *AdminHandler) Home(c *gin.Context) {
	h.listUsers(c)
}

// ListUsers handles GET /api/admin/users.
func (h *AdminHandler) ListUsers(c *gin.Context) {
	h.listUsers(c)
}

// GetChangePassword handles GET /admin/change-password.
func (h *AdminHandler) GetChangePassword(c *gin.Context) {
	account, err := h.service.GetAccountByUsername(c.Request.Context(), currentSubject(c))
	if err != nil {
		if errors.Is(err, identity.ErrNotFound) {
			httpx.AbortWithError(c, http.StatusUnauthorized, "unauthorized")
			return
		}
		writeServerError(c, h.logger, "load admin change-password account failed", err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"userId": account.User.ID})
}

// ChangePassword handles POST /admin/change-password. The core always returned
// 200 with a message, including failures, so the body stays compatible.
func (h *AdminHandler) ChangePassword(c *gin.Context) {
	var request changePasswordRequest
	if err := c.ShouldBindJSON(&request); err != nil ||
		request.OldPassword == "" || request.NewPassword == "" {
		c.JSON(http.StatusOK, gin.H{"message": "error"})
		return
	}

	err := h.service.ChangePassword(c.Request.Context(), currentSubject(c), identity.ChangePasswordInput{
		UserID:      int64(request.UserID),
		OldPassword: request.OldPassword,
		NewPassword: request.NewPassword,
	})
	result := adminPasswordResult(err)
	if result == "error" {
		h.logger.Error("admin change password failed",
			"path", c.FullPath(),
			"error", err,
		)
	}
	c.JSON(http.StatusOK, gin.H{"message": result})
}

func (h *AdminHandler) listUsers(c *gin.Context) {
	summaries, err := h.service.ListUserSummaries(c.Request.Context(), currentSubject(c))
	if err != nil {
		if errors.Is(err, identity.ErrNotFound) {
			httpx.AbortWithError(c, http.StatusUnauthorized, "unauthorized")
			return
		}
		if errors.Is(err, identity.ErrForbidden) {
			httpx.AbortWithError(c, http.StatusForbidden, "forbidden")
			return
		}
		writeServerError(c, h.logger, "list users failed", err)
		return
	}
	c.JSON(http.StatusOK, toUserSummaryResponses(summaries))
}

func adminPasswordResult(err error) string {
	switch {
	case err == nil:
		return "success"
	case errors.Is(err, identity.ErrNotFound):
		return "error_user_not_found"
	case errors.Is(err, identity.ErrWrongPassword):
		return "error_wrong_old_password"
	case errors.Is(err, identity.ErrForbidden):
		return "error_forbidden"
	default:
		if _, ok := passwordPolicyMessage(err); ok {
			return "error_invalid_new_password"
		}
		return "error"
	}
}
