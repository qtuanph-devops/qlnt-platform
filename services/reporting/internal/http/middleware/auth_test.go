package middleware_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/qtuanph-devops/qlnt-platform/services/reporting/internal/http/middleware"
	"github.com/qtuanph-devops/qlnt-platform/services/reporting/internal/jwtutil"
)

var testKey = []byte("0123456789abcdef0123456789abcdef")

func newRouter(role string) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/private", middleware.Auth(testKey), middleware.RequireRole(role), func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"subject": c.GetString(middleware.ContextKeySubject),
			"role":    c.GetString(middleware.ContextKeyRole),
		})
	})
	return router
}

func request(t *testing.T, router *gin.Engine, token string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/private", nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)
	return recorder
}

func TestAuthAcceptsValidToken(t *testing.T) {
	token, err := jwtutil.Generate("alice", jwtutil.RoleAdmin, testKey, time.Hour)
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}
	if rec := request(t, newRouter(jwtutil.RoleAdmin), token); rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
}

func TestAuthRejectsMissingToken(t *testing.T) {
	if rec := request(t, newRouter(jwtutil.RoleAdmin), ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec.Code)
	}
}

func TestRequireRoleRejectsWrongRole(t *testing.T) {
	token, err := jwtutil.Generate("bob", jwtutil.RoleUser, testKey, time.Hour)
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}
	if rec := request(t, newRouter(jwtutil.RoleAdmin), token); rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", rec.Code)
	}
}
