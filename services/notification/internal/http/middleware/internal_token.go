package middleware

import (
	"crypto/sha256"
	"crypto/subtle"
	"log/slog"
	"net/http"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"

	"github.com/qtuanph-devops/qlnt-platform/services/notification/internal/httpx"
)

const (
	// HeaderInternalToken is the shared secret header used by internal callers.
	HeaderInternalToken = "X-Internal-Token"
	// MinInternalTokenLength is the recommended minimum length of the shared
	// internal token. Shorter configured values produce a startup warning.
	MinInternalTokenLength = 16
)

var warnShortInternalToken sync.Once

// InternalToken enforces the X-Internal-Token shared secret.
// When no token is configured, every internal request is rejected.
func InternalToken(expected string) gin.HandlerFunc {
	expected = strings.TrimSpace(expected)
	if expected != "" && len(expected) < MinInternalTokenLength {
		warnShortInternalToken.Do(func() {
			slog.Warn("internal token is shorter than recommended",
				"minimum_length", MinInternalTokenLength,
			)
		})
	}
	expectedDigest := sha256.Sum256([]byte(expected))

	return func(c *gin.Context) {
		provided := strings.TrimSpace(c.GetHeader(HeaderInternalToken))
		if expected == "" || provided == "" {
			httpx.AbortWithError(c, http.StatusUnauthorized, "unauthorized")
			return
		}
		providedDigest := sha256.Sum256([]byte(provided))
		if subtle.ConstantTimeCompare(expectedDigest[:], providedDigest[:]) != 1 {
			httpx.AbortWithError(c, http.StatusUnauthorized, "unauthorized")
			return
		}
		c.Next()
	}
}
