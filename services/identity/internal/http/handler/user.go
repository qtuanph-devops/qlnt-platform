package handler

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	identity "github.com/qtuanph-devops/qlnt-platform/services/identity/internal/domain"
	"github.com/qtuanph-devops/qlnt-platform/services/identity/internal/http/middleware"
	"github.com/qtuanph-devops/qlnt-platform/services/identity/internal/httpx"
)

type homeResponse struct {
	Username string            `json:"username"`
	Resident *residentResponse `json:"resident"`
}

// UserHandler serves /api/user/**.
type UserHandler struct {
	service UserService
	logger  *slog.Logger
}

// NewUserHandler creates the user handler.
func NewUserHandler(service UserService, logger *slog.Logger) *UserHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &UserHandler{service: service, logger: logger}
}

// Home handles GET /api/user/home.
func (h *UserHandler) Home(c *gin.Context) {
	account, err := h.service.GetAccountByUsername(c.Request.Context(), currentSubject(c))
	if err != nil {
		if errors.Is(err, identity.ErrNotFound) {
			httpx.AbortWithError(c, http.StatusUnauthorized, "unauthorized")
			return
		}
		writeServerError(c, h.logger, "load home account failed", err)
		return
	}

	c.JSON(http.StatusOK, homeResponse{
		Username: account.User.Name,
		Resident: toResidentResponse(account.Resident),
	})
}

// GetChangePassword handles GET /api/user/change-password.
func (h *UserHandler) GetChangePassword(c *gin.Context) {
	account, err := h.service.GetAccountByUsername(c.Request.Context(), currentSubject(c))
	if err != nil {
		if errors.Is(err, identity.ErrNotFound) {
			httpx.AbortWithError(c, http.StatusUnauthorized, "unauthorized")
			return
		}
		writeServerError(c, h.logger, "load change-password account failed", err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"userId": account.User.ID})
}

// ChangePassword handles POST /api/user/change-password.
func (h *UserHandler) ChangePassword(c *gin.Context) {
	var request changePasswordRequest
	if err := c.ShouldBindJSON(&request); err != nil ||
		request.OldPassword == "" || request.NewPassword == "" {
		httpx.AbortWithError(c, http.StatusBadRequest, "invalid request")
		return
	}

	err := h.service.ChangePassword(c.Request.Context(), currentSubject(c), identity.ChangePasswordInput{
		UserID:      int64(request.UserID),
		OldPassword: request.OldPassword,
		NewPassword: request.NewPassword,
	})
	if err != nil {
		writeUserPasswordError(c, h.logger, err)
		return
	}
	writeMessage(c, http.StatusOK, "success")
}

func writeUserPasswordError(c *gin.Context, logger *slog.Logger, err error) {
	switch {
	case errors.Is(err, identity.ErrNotFound):
		c.JSON(http.StatusBadRequest, gin.H{"error": "error_user_not_found"})
	case errors.Is(err, identity.ErrWrongPassword):
		c.JSON(http.StatusBadRequest, gin.H{"error": "error_wrong_old_password"})
	case errors.Is(err, identity.ErrForbidden):
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden"})
	default:
		if _, ok := passwordPolicyMessage(err); ok {
			c.JSON(http.StatusBadRequest, gin.H{"error": "error_invalid_new_password"})
			return
		}
		writeServerError(c, logger, "change password failed", err)
	}
}

func currentSubject(c *gin.Context) string {
	return c.GetString(middleware.ContextKeySubject)
}
