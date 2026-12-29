package middleware_test

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/qtuanph-devops/qlnt-platform/services/notification/internal/http/middleware"
	"github.com/qtuanph-devops/qlnt-platform/services/notification/internal/httpx"
)

func TestRecoveryPanicBeforeWriteReturnsJSON500(t *testing.T) {
	recorder, recovered := serveWithRecovery(t, func(*gin.Context) {
		panic("boom")
	})

	if recovered != nil {
		t.Fatalf("panic escaped Recovery: %v", recovered)
	}
	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", recorder.Code)
	}
	var body httpx.ErrorResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode error response: %v", err)
	}
	if body.Error != "internal server error" {
		t.Fatalf("error = %q, want internal server error", body.Error)
	}
}

func TestRecoveryRepanicsAbortHandler(t *testing.T) {
	recorder, recovered := serveWithRecovery(t, func(*gin.Context) {
		panic(http.ErrAbortHandler)
	})

	if recovered != http.ErrAbortHandler {
		t.Fatalf("recovered = %v, want http.ErrAbortHandler", recovered)
	}
	if recorder.Body.Len() != 0 {
		t.Fatalf("body = %q, want empty", recorder.Body.String())
	}
}

func TestRecoveryAbortsAfterWriterStarted(t *testing.T) {
	recorder, recovered := serveWithRecovery(t, func(c *gin.Context) {
		c.String(http.StatusOK, "partial")
		panic("after write")
	})

	if recovered != http.ErrAbortHandler {
		t.Fatalf("recovered = %v, want http.ErrAbortHandler", recovered)
	}
	if body := recorder.Body.String(); body != "partial" {
		t.Fatalf("body = %q, want only the already-written payload", body)
	}
	if strings.Contains(recorder.Body.String(), "internal server error") {
		t.Fatal("JSON 500 was appended after the response started")
	}
}

func TestRecoveryAbortsAfterHeaderWritten(t *testing.T) {
	recorder, recovered := serveWithRecovery(t, func(c *gin.Context) {
		c.Status(http.StatusAccepted)
		c.Writer.WriteHeaderNow()
		panic("after header")
	})

	if recovered != http.ErrAbortHandler {
		t.Fatalf("recovered = %v, want http.ErrAbortHandler", recovered)
	}
	if recorder.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want 202", recorder.Code)
	}
	if recorder.Body.Len() != 0 {
		t.Fatalf("body = %q, want empty", recorder.Body.String())
	}
}

func serveWithRecovery(t *testing.T, handler gin.HandlerFunc) (recorder *httptest.ResponseRecorder, recovered any) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(middleware.Recovery(slog.New(slog.NewTextHandler(io.Discard, nil))))
	router.GET("/", handler)

	recorder = httptest.NewRecorder()
	defer func() {
		recovered = recover()
	}()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/", nil))
	return recorder, recovered
}
