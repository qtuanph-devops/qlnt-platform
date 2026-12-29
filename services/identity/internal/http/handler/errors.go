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

const (
	messageSessionExpired     = "Phiên đăng ký đã hết hạn!"
	messageEmailMissing       = "Không tìm thấy email trong session!"
	messageOTPSent            = "OTP đã được gửi đến email của bạn."
	messageOTPResent          = "OTP đã được gửi lại!"
	messageOTPInvalid         = "OTP không đúng. Vui lòng thử lại!"
	messageOTPVerified        = "Xác thực thành công!"
	messageOTPTooMany         = "Bạn đã yêu cầu quá nhiều lần. Vui lòng thử lại sau 15 phút."
	messageOTPVerifyTooMany   = "Bạn đã nhập sai quá nhiều lần. Vui lòng yêu cầu mã mới."
	messageOTPMailFailed      = "Không thể gửi OTP. Vui lòng thử lại sau."
	messageRegistrationStored = "User saved to session successfully!"
	messageForgotGeneric      = "If the account exists, an OTP has been sent"
	messageResetSuccess       = "Password changed successfully"
	messageResetInvalid       = "Invalid OTP!"
)

func writeMessage(c *gin.Context, status int, message string) {
	c.JSON(status, gin.H{"message": message})
}

func writeActionResult(c *gin.Context, status int, message string, success bool) {
	c.JSON(status, gin.H{"message": message, "success": success})
}

func writeValidationErrors(c *gin.Context, errs identity.ValidationErrors) {
	c.JSON(http.StatusBadRequest, gin.H{"errors": errs})
}

func writeFieldError(c *gin.Context, field, message string) {
	c.JSON(http.StatusBadRequest, gin.H{field: message})
}

func validationErrors(err error) (identity.ValidationErrors, bool) {
	var errs identity.ValidationErrors
	if errors.As(err, &errs) && len(errs) > 0 {
		return errs, true
	}
	return nil, false
}

func passwordPolicyMessage(err error) (string, bool) {
	var policy *identity.PasswordPolicyError
	if errors.As(err, &policy) {
		return policy.Error(), true
	}
	return "", false
}

func writeServerError(c *gin.Context, logger *slog.Logger, message string, err error) {
	logger.Error(message,
		"request_id", c.GetString(middleware.ContextKeyRequestID),
		"path", c.FullPath(),
		"error", err,
	)
	httpx.InternalError(c)
}
