package handler

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	identity "github.com/qtuanph-devops/qlnt-platform/services/identity/internal/domain"
	"github.com/qtuanph-devops/qlnt-platform/services/identity/internal/httpx"
)

// RegistrationCookieName is the HttpOnly cookie carrying the registration ID.
const RegistrationCookieName = "registration_id"

// AuthHandler serves /api/auth/**.
type AuthHandler struct {
	service       AuthService
	logger        *slog.Logger
	secureCookies bool
}

// NewAuthHandler creates the auth handler.
func NewAuthHandler(service AuthService, logger *slog.Logger, secureCookies bool) *AuthHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &AuthHandler{service: service, logger: logger, secureCookies: secureCookies}
}

// Login handles POST /api/auth/login. It accepts {name}, {username}, or {email}
// and returns the raw JWT string like the core.
func (h *AuthHandler) Login(c *gin.Context) {
	var request loginRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		httpx.AbortWithError(c, http.StatusBadRequest, "invalid request")
		return
	}

	identifier := ""
	if request.Name != nil {
		identifier = strings.TrimSpace(*request.Name)
	}
	if identifier == "" && request.Username != nil {
		identifier = strings.TrimSpace(*request.Username)
	}
	if identifier == "" && request.Email != nil {
		identifier = strings.TrimSpace(*request.Email)
	}
	if identifier == "" || request.Password == "" {
		httpx.AbortWithError(c, http.StatusBadRequest, "name, username, or email and password are required")
		return
	}

	token, err := h.service.Login(c.Request.Context(), identifier, request.Password)
	switch {
	case errors.Is(err, identity.ErrInvalidCredentials):
		httpx.AbortWithError(c, http.StatusUnauthorized, "invalid username or password")
	case err != nil:
		writeServerError(c, h.logger, "login failed", err)
	default:
		c.String(http.StatusOK, token)
	}
}

// Register handles POST /api/auth/register.
func (h *AuthHandler) Register(c *gin.Context) {
	var request registerRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		httpx.AbortWithError(c, http.StatusBadRequest, "invalid request")
		return
	}

	id, err := h.service.StartRegistration(c.Request.Context(), request.input())
	if err != nil {
		if errs, ok := validationErrors(err); ok {
			writeValidationErrors(c, errs)
			return
		}
		if errors.Is(err, identity.ErrUsernameTaken) {
			writeFieldError(c, "name", "Name already exists")
			return
		}
		if errors.Is(err, identity.ErrEmailTaken) {
			writeFieldError(c, "email", "Email already exists")
			return
		}
		writeServerError(c, h.logger, "registration failed", err)
		return
	}

	h.setRegistrationCookie(c, id)
	writeMessage(c, http.StatusOK, messageRegistrationStored)
}

// SendOTP handles GET /api/auth/send-otp.
func (h *AuthHandler) SendOTP(c *gin.Context) {
	registrationID, ok := h.registrationID(c)
	if !ok {
		writeMessage(c, http.StatusBadRequest, messageSessionExpired)
		return
	}
	h.writeOTPResult(c, h.service.SendRegistrationOTP(c.Request.Context(), registrationID), messageOTPSent)
}

// ResendOTP handles POST /api/auth/resend-otp.
func (h *AuthHandler) ResendOTP(c *gin.Context) {
	registrationID, ok := h.registrationID(c)
	if !ok {
		writeMessage(c, http.StatusBadRequest, messageEmailMissing)
		return
	}
	h.writeOTPResult(c, h.service.ResendRegistrationOTP(c.Request.Context(), registrationID), messageOTPResent)
}

// VerifyOTP handles POST /api/auth/verify-otp.
func (h *AuthHandler) VerifyOTP(c *gin.Context) {
	registrationID, ok := h.registrationID(c)
	if !ok {
		writeMessage(c, http.StatusBadRequest, messageSessionExpired)
		return
	}
	var request verifyOTPRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		writeMessage(c, http.StatusBadRequest, messageOTPInvalid)
		return
	}

	err := h.service.VerifyRegistrationOTP(c.Request.Context(), registrationID, request.OTP)
	switch {
	case err == nil:
		h.clearRegistrationCookie(c)
		writeMessage(c, http.StatusOK, messageOTPVerified)
	case errors.Is(err, identity.ErrSessionExpired):
		h.clearRegistrationCookie(c)
		writeMessage(c, http.StatusBadRequest, messageSessionExpired)
	case errors.Is(err, identity.ErrOTPInvalid):
		writeMessage(c, http.StatusBadRequest, messageOTPInvalid)
	case errors.Is(err, identity.ErrOTPTooManyRequests):
		writeMessage(c, http.StatusTooManyRequests, messageOTPVerifyTooMany)
	default:
		if errs, ok := validationErrors(err); ok {
			writeValidationErrors(c, errs)
			return
		}
		if errors.Is(err, identity.ErrUsernameTaken) {
			writeFieldError(c, "name", "Name already exists")
			return
		}
		if errors.Is(err, identity.ErrEmailTaken) {
			writeFieldError(c, "email", "Email already exists")
			return
		}
		writeServerError(c, h.logger, "otp verification failed", err)
	}
}

// ForgotPassword handles POST /api/auth/forgot-password. Every accepted
// username gets the same response, whether the account exists, is rate
// limited, or mail delivery fails.
func (h *AuthHandler) ForgotPassword(c *gin.Context) {
	var request forgotPasswordRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		writeActionResult(c, http.StatusBadRequest, "Invalid request", false)
		return
	}

	if err := h.service.ForgotPassword(c.Request.Context(), request.Username); err != nil {
		if errors.Is(err, identity.ErrOTPTooManyRequests) || errors.Is(err, identity.ErrMailDelivery) {
			h.logger.Warn("forgot password did not send",
				"path", c.FullPath(),
				"error", err,
			)
		} else {
			h.logger.Info("forgot password did not send",
				"path", c.FullPath(),
				"error", err,
			)
		}
	}
	writeActionResult(c, http.StatusOK, messageForgotGeneric, true)
}

// ResetPassword handles POST /api/auth/reset-password.
func (h *AuthHandler) ResetPassword(c *gin.Context) {
	var request resetPasswordRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		writeActionResult(c, http.StatusBadRequest, "Invalid request", false)
		return
	}

	err := h.service.ResetPassword(c.Request.Context(), identity.ResetPasswordInput{
		Username:    request.Username,
		Email:       request.Email,
		OTP:         request.OTP,
		NewPassword: request.NewPassword,
	})
	switch {
	case err == nil:
		writeActionResult(c, http.StatusOK, messageResetSuccess, true)
	case errors.Is(err, identity.ErrOTPInvalid):
		writeActionResult(c, http.StatusBadRequest, messageResetInvalid, false)
	case errors.Is(err, identity.ErrOTPTooManyRequests):
		writeActionResult(c, http.StatusTooManyRequests, messageOTPVerifyTooMany, false)
	default:
		if message, ok := passwordPolicyMessage(err); ok {
			writeActionResult(c, http.StatusBadRequest, message, false)
			return
		}
		h.logger.Error("reset password failed",
			"path", c.FullPath(),
			"error", err,
		)
		writeActionResult(c, http.StatusInternalServerError, "Internal server error", false)
	}
}

func (h *AuthHandler) writeOTPResult(c *gin.Context, err error, successMessage string) {
	switch {
	case err == nil:
		writeMessage(c, http.StatusOK, successMessage)
	case errors.Is(err, identity.ErrSessionExpired):
		h.clearRegistrationCookie(c)
		writeMessage(c, http.StatusBadRequest, messageSessionExpired)
	case errors.Is(err, identity.ErrOTPTooManyRequests):
		writeMessage(c, http.StatusTooManyRequests, messageOTPTooMany)
	case errors.Is(err, identity.ErrMailDelivery):
		writeMessage(c, http.StatusBadGateway, messageOTPMailFailed)
	case errors.Is(err, identity.ErrOTPInvalid):
		writeMessage(c, http.StatusBadRequest, messageOTPInvalid)
	default:
		writeServerError(c, h.logger, "otp request failed", err)
	}
}

func (h *AuthHandler) registrationID(c *gin.Context) (string, bool) {
	value, err := c.Cookie(RegistrationCookieName)
	if err != nil || strings.TrimSpace(value) == "" {
		return "", false
	}
	return value, true
}

func (h *AuthHandler) setRegistrationCookie(c *gin.Context, id string) {
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(RegistrationCookieName, id, int(identity.RegistrationTTL.Seconds()), "/", "", h.secureCookies, true)
}

func (h *AuthHandler) clearRegistrationCookie(c *gin.Context) {
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(RegistrationCookieName, "", -1, "/", "", h.secureCookies, true)
}
