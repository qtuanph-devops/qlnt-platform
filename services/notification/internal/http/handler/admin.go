package handler

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	domain "github.com/qtuanph-devops/qlnt-platform/services/notification/internal/domain"
	"github.com/qtuanph-devops/qlnt-platform/services/notification/internal/http/middleware"
	"github.com/qtuanph-devops/qlnt-platform/services/notification/internal/httpx"
)

// AdminService is the admin-facing use case port.
type AdminService interface {
	SendManual(ctx context.Context, input domain.SendManualInput) (domain.SendManualResult, error)
	ListManual(ctx context.Context) ([]domain.ManualNotification, error)
	PrepareBatch(ctx context.Context, adminUsername string, userIDs []int64) error
	SendBatch(ctx context.Context, adminUsername, message string) (domain.BatchResult, error)
}

// AdminHandler serves /api/admin notification endpoints.
type AdminHandler struct {
	service AdminService
	logger  *slog.Logger
}

// NewAdminHandler creates an admin notification handler.
func NewAdminHandler(service AdminService, logger *slog.Logger) *AdminHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &AdminHandler{service: service, logger: logger}
}

type sendNotificationRequest struct {
	ResidentIDs []int64 `json:"residentIds"`
	UserIDs     []int64 `json:"userIds"`
	Message     string  `json:"message"`
}

type batchSendRequest struct {
	Message string `json:"message"`
}

type batchNotifyUsersRequest struct {
	IDs     []int64 `json:"ids"`
	Message string  `json:"message"`
}

// Send handles POST /api/admin/send-noti.
func (h *AdminHandler) Send(c *gin.Context) {
	var request sendNotificationRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		httpx.AbortWithError(c, http.StatusBadRequest, "Dữ liệu gửi thông báo không hợp lệ")
		return
	}

	result, err := h.service.SendManual(c.Request.Context(), domain.SendManualInput{
		ResidentIDs: request.ResidentIDs,
		UserIDs:     request.UserIDs,
		Message:     request.Message,
	})
	if err != nil {
		writeServiceError(c, h.logger, err)
		return
	}

	response := gin.H{
		"success": true,
		"message": fmt.Sprintf("Đã gửi thông báo đến %d cư dân", result.ResidentCount),
	}
	if len(result.FailedUsers) > 0 {
		response["failedUsers"] = result.FailedUsers
	}
	if len(result.FailedResidents) > 0 {
		response["failedResidents"] = result.FailedResidents
	}
	if failedCount := len(result.FailedUsers) + len(result.FailedResidents); failedCount > 0 {
		response["failedCount"] = failedCount
	}
	c.JSON(http.StatusOK, response)
}

// ListManual handles GET /api/admin/notifications/manual.
func (h *AdminHandler) ListManual(c *gin.Context) {
	items, err := h.service.ListManual(c.Request.Context())
	if err != nil {
		writeServiceError(c, h.logger, err)
		return
	}
	c.JSON(http.StatusOK, toManualNotificationResponses(items))
}

// PrepareBatch handles POST /api/admin/notifications/prepare-batch.
func (h *AdminHandler) PrepareBatch(c *gin.Context) {
	var userIDs []int64
	if err := c.ShouldBindJSON(&userIDs); err != nil {
		httpx.AbortWithError(c, http.StatusBadRequest, "Dữ liệu chọn người dùng không hợp lệ")
		return
	}

	adminUsername := c.GetString(middleware.ContextKeySubject)
	if err := h.service.PrepareBatch(c.Request.Context(), adminUsername, userIDs); err != nil {
		writeServiceError(c, h.logger, err)
		return
	}
	c.Data(http.StatusOK, "text/plain;charset=UTF-8", []byte("success"))
}

// SendBatch handles POST /api/admin/notifications/batch/send.
func (h *AdminHandler) SendBatch(c *gin.Context) {
	var request batchSendRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		httpx.AbortWithError(c, http.StatusBadRequest, "Dữ liệu gửi thông báo không hợp lệ")
		return
	}

	adminUsername := c.GetString(middleware.ContextKeySubject)
	result, err := h.service.SendBatch(c.Request.Context(), adminUsername, request.Message)
	if err != nil {
		writeServiceError(c, h.logger, err)
		return
	}

	failedUsers := result.FailedUsers
	if failedUsers == nil {
		failedUsers = make(map[string]string)
	}
	c.JSON(http.StatusOK, BatchSendResponse{
		Success:      true,
		SuccessCount: result.SuccessCount,
		FailedUsers:  failedUsers,
		FailedCount:  len(failedUsers),
		Message:      "Gửi thông báo hoàn tất",
	})
}

// BatchNotifyUsers handles POST /api/admin/users/batch/notify.
func (h *AdminHandler) BatchNotifyUsers(c *gin.Context) {
	var request batchNotifyUsersRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		httpx.AbortWithError(c, http.StatusBadRequest, "Dữ liệu gửi thông báo không hợp lệ")
		return
	}

	result, err := h.service.SendManual(c.Request.Context(), domain.SendManualInput{
		UserIDs: request.IDs,
		Message: request.Message,
	})
	if err != nil {
		writeServiceError(c, h.logger, err)
		return
	}

	response := gin.H{
		"success":       true,
		"notifiedCount": result.ResidentCount,
		"message":       fmt.Sprintf("Đã gửi thông báo đến %d cư dân", result.ResidentCount),
	}
	if len(result.FailedUsers) > 0 {
		response["failedUsers"] = result.FailedUsers
		response["failedCount"] = len(result.FailedUsers)
	}
	c.JSON(http.StatusOK, response)
}
