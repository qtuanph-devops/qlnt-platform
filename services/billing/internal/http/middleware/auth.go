package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"

	"github.com/qtuanph-devops/qlnt-platform/services/billing/internal/platform"
)

const (
	// ContextKeySubject is the gin context key holding the JWT subject (username).
	ContextKeySubject = "subject"
	// ContextKeyRole is the gin context key holding the JWT role claim.
	ContextKeyRole = "role"
)

// Claims is the JWT payload issued by the identity/core service.
type Claims struct {
	Role string `json:"role"`
	jwt.RegisteredClaims
}

// Auth verifies the HS256 bearer token and stores subject/role in the context.
func Auth(secret []byte) gin.HandlerFunc {
	return func(c *gin.Context) {
		rawToken, ok := bearerToken(c.GetHeader("Authorization"))
		if !ok {
			platform.AbortWithError(c, http.StatusUnauthorized, "unauthorized")
			return
		}

		claims := &Claims{}
		token, err := jwt.ParseWithClaims(
			rawToken,
			claims,
			func(*jwt.Token) (any, error) { return secret, nil },
			jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
			jwt.WithExpirationRequired(),
		)
		if err != nil || token == nil || !token.Valid || claims.Subject == "" || claims.Role == "" {
			platform.AbortWithError(c, http.StatusUnauthorized, "unauthorized")
			return
		}

		c.Set(ContextKeySubject, claims.Subject)
		c.Set(ContextKeyRole, claims.Role)
		c.Next()
	}
}

// RequireRole rejects authenticated users that do not have the required role.
// A valid token with the wrong role uses the Spring AccessDenied body shape.
func RequireRole(role string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.GetString(ContextKeyRole) != role {
			platform.AbortWithSpringError(c, http.StatusForbidden, "Forbidden")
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
