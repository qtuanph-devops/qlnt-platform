package middleware

import (
	"crypto/subtle"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/qtuanph-devops/qlnt-platform/services/property/internal/platform"
)

// HeaderInternalToken is the shared secret header used by internal callers.
const HeaderInternalToken = "X-Internal-Token"

// InternalToken enforces the X-Internal-Token shared secret.
// When no token is configured, every internal request is rejected.
func InternalToken(expected string) gin.HandlerFunc {
	expected = strings.TrimSpace(expected)

	return func(c *gin.Context) {
		provided := strings.TrimSpace(c.GetHeader(HeaderInternalToken))
		if expected == "" || provided == "" || subtle.ConstantTimeCompare([]byte(provided), []byte(expected)) != 1 {
			platform.AbortWithError(c, http.StatusUnauthorized, "unauthorized")
			return
		}
		c.Next()
	}
}
