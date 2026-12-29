package middleware

import (
	"log/slog"
	"net/http"
	"runtime/debug"

	"github.com/gin-gonic/gin"

	"github.com/qtuanph-devops/qlnt-platform/services/notification/internal/httpx"
)

// Recovery recovers panics, logs them and returns a JSON 500 response when the
// response has not started. Once bytes have been written the response is
// aborted instead, because appending a JSON body would corrupt the payload.
func Recovery(logger *slog.Logger) gin.HandlerFunc {
	if logger == nil {
		logger = slog.Default()
	}
	return func(c *gin.Context) {
		defer func() {
			recovered := recover()
			if recovered == nil {
				return
			}
			if recovered == http.ErrAbortHandler {
				panic(recovered)
			}

			logger.Error("panic recovered",
				"request_id", c.GetString(ContextKeyRequestID),
				"method", c.Request.Method,
				"path", c.Request.URL.Path,
				"panic", recovered,
				"stack", string(debug.Stack()),
			)
			if c.Writer.Written() {
				panic(http.ErrAbortHandler)
			}
			httpx.InternalError(c)
		}()
		c.Next()
	}
}
