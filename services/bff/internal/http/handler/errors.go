package handler

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/qtuanph-devops/qlnt-platform/services/bff/internal/client/clienterr"
	"github.com/qtuanph-devops/qlnt-platform/services/bff/internal/http/middleware"
	"github.com/qtuanph-devops/qlnt-platform/services/bff/internal/httpx"
	"github.com/qtuanph-devops/qlnt-platform/services/bff/internal/service"
)

// writeError maps orchestration and dependency errors to HTTP responses.
func writeError(c *gin.Context, logger *slog.Logger, err error) {
	var billingError *service.BillingError
	if errors.As(err, &billingError) {
		writeBillingError(c, logger, billingError)
		return
	}

	var cleanupError *service.CleanupError
	if errors.As(err, &cleanupError) {
		logger.Error("identity mutation succeeded but property cleanup failed",
			"request_id", c.GetString(middleware.ContextKeyRequestID),
			"user_id", cleanupError.UserID,
			"command", cleanupError.Command,
			"error", cleanupError.Err,
		)
		httpx.AbortWithError(c, http.StatusBadGateway, cleanupError.Error())
		return
	}

	if errors.Is(err, service.ErrInvalidInput) {
		httpx.AbortWithError(c, http.StatusBadRequest, trimErrorPrefix(err, service.ErrInvalidInput))
		return
	}
	if errors.Is(err, service.ErrForbidden) {
		httpx.AbortWithError(c, http.StatusForbidden, "forbidden")
		return
	}
	if errors.Is(err, service.ErrNotFound) {
		httpx.AbortWithError(c, http.StatusNotFound, "not found")
		return
	}

	var dependencyError *clienterr.Error
	if errors.As(err, &dependencyError) {
		logDependencyFailure(c, logger, dependencyError, err)
		switch {
		case clienterr.IsInvalid(err):
			httpx.AbortWithError(c, http.StatusBadRequest, dependencyMessage(dependencyError, "invalid request"))
		case clienterr.IsForbidden(err):
			httpx.AbortWithError(c, http.StatusForbidden, "forbidden")
		case clienterr.IsConflict(err):
			httpx.AbortWithError(c, http.StatusConflict, dependencyMessage(dependencyError, "conflict"))
		case clienterr.IsNotFound(err):
			httpx.AbortWithError(c, http.StatusNotFound, "not found")
		case clienterr.IsUnauthorized(err):
			httpx.AbortWithError(c, http.StatusBadGateway, dependencyError.Service+" service unauthorized")
		case clienterr.IsUnavailable(err):
			httpx.AbortWithError(c, http.StatusBadGateway, dependencyError.Service+" service unavailable")
		default:
			httpx.AbortWithError(c, http.StatusBadGateway, dependencyError.Service+" request failed")
		}
		return
	}

	logger.Error("bff request failed",
		"request_id", c.GetString(middleware.ContextKeyRequestID),
		"method", c.Request.Method,
		"path", c.Request.URL.Path,
		"error", err,
	)
	httpx.InternalError(c)
}

func writeBillingError(c *gin.Context, logger *slog.Logger, billingError *service.BillingError) {
	var dependencyError *clienterr.Error
	statusCode := 0
	operation := "create first-occupancy bills"
	class := "unavailable"
	if errors.As(billingError, &dependencyError) {
		statusCode = dependencyError.StatusCode
		if dependencyError.Operation != "" {
			operation = dependencyError.Operation
		}
		class = dependencyClass(billingError)
	}
	logger.Warn("first-occupancy billing failed",
		"request_id", c.GetString(middleware.ContextKeyRequestID),
		"service", "billing",
		"operation", operation,
		"target", billingError.ApartmentNumber,
		"billing_request_id", billingError.RequestID,
		"status_code", statusCode,
		"class", class,
		"error", billingError.Err,
	)

	switch {
	case clienterr.IsInvalid(billingError):
		httpx.AbortWithError(c, http.StatusBadRequest, dependencyMessage(dependencyError, "invalid billing request"))
	case clienterr.IsForbidden(billingError):
		httpx.AbortWithError(c, http.StatusForbidden, "forbidden")
	case clienterr.IsConflict(billingError):
		httpx.AbortWithError(c, http.StatusConflict, dependencyMessage(dependencyError, "billing conflict"))
	case clienterr.IsNotFound(billingError):
		httpx.AbortWithError(c, http.StatusNotFound, "not found")
	case clienterr.IsUnauthorized(billingError):
		httpx.AbortWithError(c, http.StatusBadGateway, "billing service unauthorized")
	default:
		httpx.AbortWithError(c, http.StatusBadGateway, billingError.Error())
	}
}

func logDependencyFailure(c *gin.Context, logger *slog.Logger, dependencyError *clienterr.Error, err error) {
	logger.Warn("downstream request failed",
		"request_id", c.GetString(middleware.ContextKeyRequestID),
		"service", dependencyError.Service,
		"operation", dependencyError.Operation,
		"status_code", dependencyError.StatusCode,
		"target", c.Request.URL.Path,
		"class", dependencyClass(err),
		"error", err,
	)
}

func dependencyClass(err error) string {
	switch {
	case clienterr.IsInvalid(err):
		return "invalid"
	case clienterr.IsForbidden(err):
		return "forbidden"
	case clienterr.IsConflict(err):
		return "conflict"
	case clienterr.IsNotFound(err):
		return "not_found"
	case clienterr.IsUnauthorized(err):
		return "unauthorized"
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	case clienterr.IsUnavailable(err):
		return "unavailable"
	default:
		return "unknown"
	}
}

func dependencyMessage(dependencyError *clienterr.Error, fallback string) string {
	if dependencyError != nil && dependencyError.Message != "" {
		return dependencyError.Message
	}
	return fallback
}

func trimErrorPrefix(err error, prefix error) string {
	message := strings.TrimSpace(strings.TrimPrefix(err.Error(), prefix.Error()+":"))
	if message == "" {
		return prefix.Error()
	}
	return message
}

func writeText(c *gin.Context, message string) {
	c.String(http.StatusOK, "%s", message)
}

func invalidRequest(c *gin.Context) {
	httpx.AbortWithError(c, http.StatusBadRequest, "invalid request")
}
