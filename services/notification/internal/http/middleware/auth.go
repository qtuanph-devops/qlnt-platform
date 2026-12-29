package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/qtuanph-devops/qlnt-platform/services/notification/internal/httpx"
	"github.com/qtuanph-devops/qlnt-platform/services/notification/internal/jwtutil"
)

const (
	// ContextKeySubject is the gin context key holding the JWT subject.
	ContextKeySubject = "subject"
	// ContextKeyRole is the gin context key holding the JWT role.
	ContextKeyRole = "role"
)

// Auth verifies the bearer token and stores subject/role in the context.
func Auth(key []byte) gin.HandlerFunc {
	return func(c *gin.Context) {
		rawToken, ok := bearerToken(c.GetHeader("Authorization"))
		if !ok {
			httpx.AbortWithError(c, http.StatusUnauthorized, "unauthorized")
			return
		}
		claims, err := jwtutil.Parse(rawToken, key)
		if err != nil {
			httpx.AbortWithError(c, http.StatusUnauthorized, "unauthorized")
			return
		}
		c.Set(ContextKeySubject, claims.Subject)
		c.Set(ContextKeyRole, claims.Role)
		c.Next()
	}
}

// RequireRole rejects authenticated users that do not have the required role.
func RequireRole(role string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.GetString(ContextKeyRole) != role {
			httpx.AbortWithError(c, http.StatusForbidden, "forbidden")
			return
		}
		c.Next()
	}
}

func bearerToken(header string) (string, bool) {
	parts := strings.SplitN(strings.TrimSpace(header), " ", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return "", false
	}
	token := strings.TrimSpace(parts[1])
	if token == "" {
		return "", false
	}
	return token, true
}
