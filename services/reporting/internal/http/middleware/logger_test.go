package middleware_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/qtuanph-devops/qlnt-platform/services/reporting/internal/http/middleware"
)

func TestRequestLoggerEmitsStructuredRecord(t *testing.T) {
	gin.SetMode(gin.TestMode)

	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))

	router := gin.New()
	router.Use(middleware.RequestID())
	router.Use(middleware.RequestLogger(logger))
	router.GET("/ok", func(c *gin.Context) { c.String(http.StatusOK, "hello") })
	router.GET("/bad", func(c *gin.Context) { c.Status(http.StatusBadRequest) })
	router.GET("/boom", func(c *gin.Context) { c.Status(http.StatusInternalServerError) })

	for _, tc := range []struct {
		path      string
		wantLevel string
		wantCode  int
	}{
		{path: "/ok", wantLevel: "INFO", wantCode: http.StatusOK},
		{path: "/bad", wantLevel: "WARN", wantCode: http.StatusBadRequest},
		{path: "/boom", wantLevel: "ERROR", wantCode: http.StatusInternalServerError},
	} {
		buf.Reset()
		req := httptest.NewRequest(http.MethodGet, tc.path, nil)
		req.Header.Set(middleware.HeaderRequestID, "req-test-123")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		var entry map[string]any
		if err := json.Unmarshal(buf.Bytes(), &entry); err != nil {
			t.Fatalf("unmarshal log %q: %v", buf.String(), err)
		}
		if entry["level"] != tc.wantLevel {
			t.Errorf("%s level = %v, want %s", tc.path, entry["level"], tc.wantLevel)
		}
		if int(entry["status"].(float64)) != tc.wantCode {
			t.Errorf("%s status = %v, want %d", tc.path, entry["status"], tc.wantCode)
		}
	}
}
