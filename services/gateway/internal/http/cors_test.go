package httpapi_test

import (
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

const gatewayAllowedOrigin = "http://localhost:3000"

func TestGatewayOwnsCORSResponseHeaders(t *testing.T) {
	gin.SetMode(gin.TestMode)

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Credentials", "true")
		w.Header().Set("Access-Control-Allow-Headers", "*")
		w.Header().Set("Access-Control-Allow-Methods", "*")
		w.Header().Set("Access-Control-Expose-Headers", "X-Upstream-Secret")
		w.Header().Set("X-Request-ID", "upstream-request-id")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"proxied":true}`))
	}))
	defer upstream.Close()

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler, err := proxy.NewHandler(upstreamsFor(t, upstream.URL), time.Second, logger)
	if err != nil {
		t.Fatalf("proxy.NewHandler() error = %v", err)
	}
	router := httpapi.NewRouter(httpapi.Dependencies{
		Config:   &config.Config{CORSAllowedOrigins: []string{gatewayAllowedOrigin}},
		Logger:   logger,
		Upstream: handler,
	})
	gatewayServer := httptest.NewServer(router)
	defer gatewayServer.Close()

	t.Run("allowed origin gets exactly the gateway values", func(t *testing.T) {
		request, err := http.NewRequest(http.MethodGet, gatewayServer.URL+"/api/apartments/list", nil)
		if err != nil {
			t.Fatalf("NewRequest() error = %v", err)
		}
		request.Header.Set("Origin", gatewayAllowedOrigin)
		response, err := gatewayServer.Client().Do(request)
		if err != nil {
			t.Fatalf("client.Do() error = %v", err)
		}
		defer func() { _ = response.Body.Close() }()
		_, _ = io.ReadAll(response.Body)

		assertExactlyOneHeader(t, response.Header, "Access-Control-Allow-Origin", gatewayAllowedOrigin)
		assertExactlyOneHeader(t, response.Header, "Access-Control-Allow-Credentials", "true")
		if got := response.Header.Get("Access-Control-Allow-Headers"); got != "Authorization, Content-Type, Accept, X-Request-ID, X-Internal-Token" {
			t.Errorf("Access-Control-Allow-Headers = %q, want gateway value", got)
		}
		if got := response.Header.Get("Access-Control-Expose-Headers"); got != "Content-Disposition" {
			t.Errorf("Access-Control-Expose-Headers = %q, want gateway value", got)
		}
		assertExactlyOneHeader(t, response.Header, "X-Request-ID", "")
		if got := response.Header.Get("X-Request-ID"); got == "upstream-request-id" || got == "" {
			t.Errorf("X-Request-ID = %q, want gateway-generated value", got)
		}
	})

	t.Run("disallowed origin gets no CORS grant even when upstream sends one", func(t *testing.T) {
		request, err := http.NewRequest(http.MethodGet, gatewayServer.URL+"/api/apartments/list", nil)
		if err != nil {
			t.Fatalf("NewRequest() error = %v", err)
		}
		request.Header.Set("Origin", "http://evil.example")
		response, err := gatewayServer.Client().Do(request)
		if err != nil {
			t.Fatalf("client.Do() error = %v", err)
		}
		defer func() { _ = response.Body.Close() }()
		_, _ = io.ReadAll(response.Body)

		if values := response.Header.Values("Access-Control-Allow-Origin"); len(values) != 0 {
			t.Errorf("Access-Control-Allow-Origin = %v, want none", values)
		}
		if values := response.Header.Values("Access-Control-Allow-Credentials"); len(values) != 0 {
			t.Errorf("Access-Control-Allow-Credentials = %v, want none", values)
		}
		if got := response.Header.Get("X-Request-ID"); got == "upstream-request-id" || got == "" {
			t.Errorf("X-Request-ID = %q, want gateway-generated value", got)
		}
		if !strings.Contains(strings.Join(response.Header.Values("Vary"), ", "), "Origin") {
			t.Errorf("Vary = %v, want Origin", response.Header.Values("Vary"))
		}
	})
}

func TestGatewayPreflightUsesExplicitHeaderList(t *testing.T) {
	gin.SetMode(gin.TestMode)

	calls := 0
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(http.StatusOK)
	}))
	defer upstream.Close()

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler, err := proxy.NewHandler(upstreamsFor(t, upstream.URL), time.Second, logger)
	if err != nil {
		t.Fatalf("proxy.NewHandler() error = %v", err)
	}
	router := httpapi.NewRouter(httpapi.Dependencies{
		Config:   &config.Config{CORSAllowedOrigins: []string{gatewayAllowedOrigin}},
		Logger:   logger,
		Upstream: handler,
	})
	gatewayServer := httptest.NewServer(router)
	defer gatewayServer.Close()

	request, err := http.NewRequest(http.MethodOptions, gatewayServer.URL+"/api/auth/login", nil)
	if err != nil {
		t.Fatalf("NewRequest() error = %v", err)
	}
	request.Header.Set("Origin", gatewayAllowedOrigin)
	request.Header.Set("Access-Control-Request-Method", http.MethodPost)
	request.Header.Set("Access-Control-Request-Headers", "content-type, authorization")
	response, err := gatewayServer.Client().Do(request)
	if err != nil {
		t.Fatalf("client.Do() error = %v", err)
	}
	defer func() { _ = response.Body.Close() }()
	_, _ = io.ReadAll(response.Body)

	if response.StatusCode != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", response.StatusCode)
	}
	if calls != 0 {
		t.Fatalf("upstream calls = %d, want 0", calls)
	}
	assertExactlyOneHeader(t, response.Header, "Access-Control-Allow-Origin", gatewayAllowedOrigin)
	assertExactlyOneHeader(t, response.Header, "Access-Control-Allow-Credentials", "true")
	if got := response.Header.Get("Access-Control-Allow-Headers"); got != "Authorization, Content-Type, Accept, X-Request-ID, X-Internal-Token" {
		t.Errorf("Access-Control-Allow-Headers = %q, want explicit list", got)
	}
	vary := strings.Join(response.Header.Values("Vary"), ", ")
	for _, want := range []string{"Origin", "Access-Control-Request-Headers"} {
		if !strings.Contains(vary, want) {
			t.Errorf("Vary = %q, want %q", vary, want)
		}
	}
}

func assertExactlyOneHeader(t *testing.T, header http.Header, name, want string) {
	t.Helper()
	values := header.Values(name)
	if want == "" {
		if len(values) != 1 || values[0] == "" {
			t.Fatalf("%s values = %v, want exactly one non-empty value", name, values)
		}
		return
	}
	if len(values) != 1 || values[0] != want {
		t.Fatalf("%s values = %v, want exactly [%s]", name, values, want)
	}
}
