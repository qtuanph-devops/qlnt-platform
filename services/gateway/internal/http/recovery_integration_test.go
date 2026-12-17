package httpapi_test

import (
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/qtuanph-devops/qlnt-platform/services/gateway/internal/config"
	httpapi "github.com/qtuanph-devops/qlnt-platform/services/gateway/internal/http"
	"github.com/qtuanph-devops/qlnt-platform/services/gateway/internal/proxy"
)

func TestGatewayAbortsTruncatedUpstreamBody(t *testing.T) {
	gin.SetMode(gin.TestMode)

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hijacker, ok := w.(http.Hijacker)
		if !ok {
			http.Error(w, "hijacking unsupported", http.StatusInternalServerError)
			return
		}
		connection, buffer, err := hijacker.Hijack()
		if err != nil {
			return
		}
		defer func() {
			_ = connection.Close()
		}()
		// Declare 100 bytes but flush only part of the body, then close. The
		// gateway must abort rather than append a JSON error to the payload.
		_, _ = buffer.WriteString("HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nContent-Length: 100\r\n\r\n{\"partial\":true")
		_ = buffer.Flush()
	}))
	defer upstream.Close()

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler, err := proxy.NewHandler(upstreamsFor(t, upstream.URL), time.Second, logger)
	if err != nil {
		t.Fatalf("proxy.NewHandler() error = %v", err)
	}
	router := httpapi.NewRouter(httpapi.Dependencies{
		Config:   &config.Config{CORSAllowedOrigins: []string{"http://localhost:3000"}},
		Logger:   logger,
		Upstream: handler,
	})
	gatewayServer := httptest.NewServer(router)
	defer gatewayServer.Close()

	request, err := http.NewRequest(http.MethodGet, gatewayServer.URL+"/api/apartments/list", nil)
	if err != nil {
		t.Fatalf("NewRequest() error = %v", err)
	}
	response, err := gatewayServer.Client().Do(request)
	if err != nil {
		if !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Fatalf("client.Do() error = %v, want an aborted response", err)
		}
		return
	}
	body, readErr := io.ReadAll(response.Body)
	_ = response.Body.Close()

	if readErr == nil {
		t.Fatalf("expected a truncated-body read error, got body %q", string(body))
	}
	if strings.Contains(string(body), "internal server error") {
		t.Fatalf("gateway appended a JSON error to the truncated body: %q", string(body))
	}
}
