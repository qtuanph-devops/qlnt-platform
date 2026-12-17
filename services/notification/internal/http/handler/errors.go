package handler

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	domain "github.com/qtuanph-devops/qlnt-platform/services/notification/internal/domain"
	"github.com/qtuanph-devops/qlnt-platform/services/notification/internal/httpx"
)

const (
	messageResidentNotFound = "Không tìm thấy cư dân"
	messageNotificationGone = "Không tìm thấy thông báo"
	messageEmptyBatch       = "Không có người dùng nào được chọn"
	messageBatchExpired     = "Batch đã hết hạn, vui lòng chọn lại người dùng"
	messageBatchChanged     = "Batch đã thay đổi, vui lòng chọn lại người dùng"
	messageIdentityDown     = "Dịch vụ người dùng không khả dụng"
)

// writeServiceError maps domain errors to the shared JSON error contract.
func writeServiceError(c *gin.Context, logger *slog.Logger, err error) {
	var validation *domain.ValidationError
	switch {
	case errors.As(err, &validation):
		httpx.AbortWithError(c, http.StatusBadRequest, validation.Message)
	case errors.Is(err, domain.ErrNotFound):
		httpx.AbortWithError(c, http.StatusNotFound, messageNotificationGone)
	case errors.Is(err, domain.ErrResidentNotFound):
		httpx.AbortWithError(c, http.StatusNotFound, messageResidentNotFound)
	case errors.Is(err, domain.ErrBatchNotFound):
		httpx.AbortWithError(c, http.StatusBadRequest, messageEmptyBatch)
	case errors.Is(err, domain.ErrBatchExpired):
		httpx.AbortWithError(c, http.StatusBadRequest, messageBatchExpired)
	case errors.Is(err, domain.ErrBatchChanged):
		httpx.AbortWithError(c, http.StatusConflict, messageBatchChanged)
	case errors.Is(err, domain.ErrIdentityUnavailable),
		errors.Is(err, domain.ErrIdentityUnauthorized):
		httpx.AbortWithError(c, http.StatusBadGateway, messageIdentityDown)
	default:
		logger.Error("notification request failed",
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
			"error", err,
		)
		httpx.InternalError(c)
	}
}

func parsePositiveID(c *gin.Context, name string) (int64, bool) {
	value, err := strconv.ParseInt(c.Param(name), 10, 64)
	if err != nil || value <= 0 {
		return 0, false
	}
	return value, true
}
