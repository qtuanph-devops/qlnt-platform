package middleware

import (
	"log/slog"
	"runtime/debug"

	"github.com/gin-gonic/gin"

	"github.com/qtuanph-devops/qlnt-platform/services/property/internal/platform"
)

// Recovery recovers panics, logs them, and returns a JSON 500 response.
func Recovery(logger *slog.Logger) gin.HandlerFunc {
	if logger == nil {
		logger = slog.Default()
	}

	return func(c *gin.Context) {
		defer func() {
			if recovered := recover(); recovered != nil {
				logger.Error("panic recovered",
					"request_id", c.GetString(ContextKeyRequestID),
					"method", c.Request.Method,
					"path", c.Request.URL.Path,
					"panic", recovered,
					"stack", string(debug.Stack()),
				)
				platform.InternalError(c)
			}
		}()

		c.Next()
	}
}
