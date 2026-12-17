package middleware_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/qtuanph-devops/qlnt-platform/services/notification/internal/http/middleware"
)

const testInternalToken = "0123456789abcdef-internal-token"

func TestInternalToken(t *testing.T) {
	gin.SetMode(gin.TestMode)

	tests := []struct {
		name     string
		expected string
		provided string
		want     int
	}{
		{name: "empty config rejects any token", expected: "", provided: testInternalToken, want: http.StatusUnauthorized},
		{name: "missing header", expected: testInternalToken, provided: "", want: http.StatusUnauthorized},
		{name: "wrong token", expected: testInternalToken, provided: "wrong-token", want: http.StatusUnauthorized},
		{name: "correct token", expected: testInternalToken, provided: testInternalToken, want: http.StatusNoContent},
		{name: "trims configured token", expected: "  " + testInternalToken + "  ", provided: testInternalToken, want: http.StatusNoContent},
		{name: "trims provided token", expected: testInternalToken, provided: "  " + testInternalToken + "  ", want: http.StatusNoContent},
		{name: "empty provided header", expected: testInternalToken, provided: "   ", want: http.StatusUnauthorized},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			router := gin.New()
			router.Use(middleware.InternalToken(tt.expected))
			router.GET("/internal", func(c *gin.Context) {
				c.Status(http.StatusNoContent)
			})

			request := httptest.NewRequest(http.MethodGet, "/internal", nil)
			if tt.provided != "" {
				request.Header.Set(middleware.HeaderInternalToken, tt.provided)
			}
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, request)

			if recorder.Code != tt.want {
				t.Fatalf("status = %d, want %d", recorder.Code, tt.want)
			}
		})
	}
}
