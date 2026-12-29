package middleware_test

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/qtuanph-devops/qlnt-platform/services/notification/internal/http/middleware"
)

var uuidPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

func TestRequestID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(middleware.RequestID())
	router.GET("/", func(c *gin.Context) {
		c.String(http.StatusOK, c.GetString(middleware.ContextKeyRequestID))
	})

	tests := []struct {
		name          string
		inbound       string
		wantExact     string
		wantGenerated bool
	}{
		{name: "generated when absent", wantGenerated: true},
		{name: "propagated", inbound: "client-request.123_A", wantExact: "client-request.123_A"},
		{name: "propagated and trimmed", inbound: "  client-request.123_A  ", wantExact: "client-request.123_A"},
		{name: "generated for space", inbound: "invalid request id", wantGenerated: true},
		{name: "generated for unsafe characters", inbound: "<script>", wantGenerated: true},
		{name: "generated for slash", inbound: "a/b", wantGenerated: true},
		{name: "generated for oversized", inbound: strings.Repeat("a", 129), wantGenerated: true},
		{name: "accepts maximum length", inbound: strings.Repeat("a", 128), wantExact: strings.Repeat("a", 128)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/", nil)
			if tt.inbound != "" {
				request.Header.Set(middleware.HeaderRequestID, tt.inbound)
			}
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, request)

			body := recorder.Body.String()
			responseValues := recorder.Header().Values(middleware.HeaderRequestID)
			if len(responseValues) != 1 {
				t.Fatalf("response X-Request-ID values = %v, want exactly one", responseValues)
			}
			if responseValues[0] != body {
				t.Fatalf("response X-Request-ID = %q, context/body = %q", responseValues[0], body)
			}
			if tt.wantGenerated {
				if !uuidPattern.MatchString(body) {
					t.Fatalf("generated request id = %q, want UUID v4", body)
				}
				if body == tt.inbound {
					t.Fatalf("invalid inbound ID %q was echoed", tt.inbound)
				}
				return
			}
			if body != tt.wantExact {
				t.Fatalf("request id = %q, want %q", body, tt.wantExact)
			}
		})
	}
}
