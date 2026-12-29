package httpapi_test

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/qtuanph-devops/qlnt-platform/services/gateway/internal/config"
	httpapi "github.com/qtuanph-devops/qlnt-platform/services/gateway/internal/http"
	"github.com/qtuanph-devops/qlnt-platform/services/gateway/internal/http/middleware"
	"github.com/qtuanph-devops/qlnt-platform/services/gateway/internal/httpx"
	"github.com/qtuanph-devops/qlnt-platform/services/gateway/internal/proxy"
)

func TestRouterProxiesPublicPathsAndProtectsInternalPaths(t *testing.T) {
	gin.SetMode(gin.TestMode)

	backend := newBackendRecorder()
	backendServer := httptest.NewServer(backend)
	defer backendServer.Close()

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler, err := proxy.NewHandler(upstreamsFor(t, backendServer.URL), time.Second, logger)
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

	tests := []struct {
		name       string
		method     string
		path       string
		wantStatus int
		wantCalls  int
	}{
		{name: "gateway healthz", method: http.MethodGet, path: "/healthz", wantStatus: http.StatusOK, wantCalls: 0},
		{name: "healthz is get only", method: http.MethodPost, path: "/healthz", wantStatus: http.StatusNotFound, wantCalls: 0},
		{name: "gateway readyz", method: http.MethodGet, path: "/readyz", wantStatus: http.StatusOK, wantCalls: 0},
		{name: "internal base not exposed", method: http.MethodGet, path: "/internal", wantStatus: http.StatusNotFound, wantCalls: 0},
		{name: "internal users not exposed", method: http.MethodGet, path: "/internal/v1/users", wantStatus: http.StatusNotFound, wantCalls: 0},
		{name: "internal residents not exposed", method: http.MethodGet, path: "/internal/v1/residents/1", wantStatus: http.StatusNotFound, wantCalls: 0},
		{name: "apartments proxied", method: http.MethodGet, path: "/api/apartments/list", wantStatus: http.StatusOK, wantCalls: 1},
		{name: "users export proxied", method: http.MethodGet, path: "/api/export/users", wantStatus: http.StatusOK, wantCalls: 1},
		{name: "unknown path", method: http.MethodGet, path: "/api/unknown", wantStatus: http.StatusNotFound, wantCalls: 0},
	}

	client := gatewayServer.Client()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before := backend.snapshot()
			request, err := http.NewRequest(tt.method, gatewayServer.URL+tt.path, nil)
			if err != nil {
				t.Fatalf("NewRequest() error = %v", err)
			}
			response, err := client.Do(request)
			if err != nil {
				t.Fatalf("client.Do() error = %v", err)
			}
			body, err := io.ReadAll(response.Body)
			_ = response.Body.Close()
			if err != nil {
				t.Fatalf("read body: %v", err)
			}

			if response.StatusCode != tt.wantStatus {
				t.Fatalf("status = %d, want %d", response.StatusCode, tt.wantStatus)
			}
			after := backend.snapshot()
			if got := after.calls - before.calls; got != tt.wantCalls {
				t.Errorf("backend calls = %d, want %d", got, tt.wantCalls)
			}
			if tt.wantStatus == http.StatusNotFound {
				var responseBody httpx.ErrorResponse
				if err := json.Unmarshal(body, &responseBody); err != nil {
					t.Fatalf("decode body: %v", err)
				}
				if responseBody.Error != "not found" {
					t.Errorf("error = %q, want not found", responseBody.Error)
				}
			}
			if tt.wantCalls == 1 {
				if after.lastPath != tt.path {
					t.Errorf("forwarded path = %q, want %q", after.lastPath, tt.path)
				}
				if after.lastRequestID == "" {
					t.Error("forwarded X-Request-ID is empty")
				}
				if got := response.Header.Get(middleware.HeaderRequestID); got != after.lastRequestID {
					t.Errorf("response X-Request-ID = %q, want forwarded ID %q", got, after.lastRequestID)
				}
			}
		})
	}
}

func TestRouterReadyzRequiresConfiguredUpstream(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := httpapi.NewRouter(httpapi.Dependencies{
		Config: &config.Config{CORSAllowedOrigins: []string{"http://localhost:3000"}},
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", recorder.Code)
	}
	var response httpx.ErrorResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if response.Error != "not ready" {
		t.Errorf("error = %q, want not ready", response.Error)
	}
}

type backendState struct {
	mu            sync.Mutex
	calls         int
	lastPath      string
	lastRequestID string
}

func newBackendRecorder() *backendState {
	return &backendState{}
}

func (b *backendState) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b.mu.Lock()
	b.calls++
	b.lastPath = r.URL.Path
	b.lastRequestID = r.Header.Get(middleware.HeaderRequestID)
	b.mu.Unlock()

	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"proxied":true}`))
}

func (b *backendState) snapshot() backendSnapshot {
	b.mu.Lock()
	defer b.mu.Unlock()
	return backendSnapshot{
		calls:         b.calls,
		lastPath:      b.lastPath,
		lastRequestID: b.lastRequestID,
	}
}

type backendSnapshot struct {
	calls         int
	lastPath      string
	lastRequestID string
}

func upstreamsFor(t *testing.T, rawURL string) proxy.Upstreams {
	t.Helper()
	base, err := url.Parse(rawURL)
	if err != nil {
		t.Fatalf("url.Parse(%q) error = %v", rawURL, err)
	}
	return proxy.Upstreams{
		proxy.Identity:     base,
		proxy.Property:     base,
		proxy.Billing:      base,
		proxy.Notification: base,
		proxy.BFF:          base,
		proxy.Reporting:    base,
	}
}
