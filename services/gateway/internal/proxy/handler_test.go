package proxy

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/qtuanph-devops/qlnt-platform/services/gateway/internal/httpx"
)

func TestHandlerForwardsRequest(t *testing.T) {
	type captured struct {
		method        string
		path          string
		query         string
		authorization string
		requestID     string
		body          string
	}
	var got captured

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		got = captured{
			method:        r.Method,
			path:          r.URL.Path,
			query:         r.URL.RawQuery,
			authorization: r.Header.Get("Authorization"),
			requestID:     r.Header.Get("X-Request-ID"),
			body:          string(body),
		}
		w.Header().Set("X-Upstream", "billing")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer upstream.Close()

	handler, err := NewHandler(upstreamsFor(upstream.URL), 2*time.Second, discardLogger())
	if err != nil {
		t.Fatalf("NewHandler() error = %v", err)
	}

	request := httptest.NewRequest(http.MethodPost, "/api/bills/batch?limit=5&sort=asc", strings.NewReader(`{"items":[]}`))
	request.Header.Set("Authorization", "Bearer test-token")
	request.Header.Set("X-Request-ID", "request-123")
	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusCreated)
	}
	if body := recorder.Body.String(); body != `{"ok":true}` {
		t.Errorf("body = %q, want upstream body", body)
	}
	if header := recorder.Header().Get("X-Upstream"); header != "billing" {
		t.Errorf("X-Upstream = %q, want billing", header)
	}
	if got.method != http.MethodPost {
		t.Errorf("upstream method = %q, want POST", got.method)
	}
	if got.path != "/api/bills/batch" {
		t.Errorf("upstream path = %q, want /api/bills/batch", got.path)
	}
	if got.query != "limit=5&sort=asc" {
		t.Errorf("upstream query = %q, want limit=5&sort=asc", got.query)
	}
	if got.authorization != "Bearer test-token" {
		t.Errorf("upstream Authorization = %q, want Bearer test-token", got.authorization)
	}
	if got.requestID != "request-123" {
		t.Errorf("upstream X-Request-ID = %q, want request-123", got.requestID)
	}
	if got.body != `{"items":[]}` {
		t.Errorf("upstream body = %q, want request body", got.body)
	}
}

func TestHandlerReturnsBadGatewayWhenUpstreamIsDown(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	deadURL := upstream.URL
	upstream.Close()

	handler, err := NewHandler(upstreamsFor(deadURL), time.Second, discardLogger())
	if err != nil {
		t.Fatalf("NewHandler() error = %v", err)
	}

	request := httptest.NewRequest(http.MethodGet, "/api/apartments/list", nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusBadGateway {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusBadGateway)
	}
	if body := recorder.Body.String(); body != `{"error":"upstream unavailable"}` {
		t.Errorf("body = %q, want upstream unavailable JSON", body)
	}
	if contentType := recorder.Header().Get("Content-Type"); !strings.HasPrefix(contentType, "application/json") {
		t.Errorf("Content-Type = %q, want application/json", contentType)
	}
}

func TestHandlerReturnsBadGatewayOnResponseTimeout(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer upstream.Close()

	handler, err := NewHandler(upstreamsFor(upstream.URL), 100*time.Millisecond, discardLogger())
	if err != nil {
		t.Fatalf("NewHandler() error = %v", err)
	}

	request := httptest.NewRequest(http.MethodGet, "/api/bills/list", nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusBadGateway {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusBadGateway)
	}
	var response httpx.ErrorResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if response.Error != upstreamUnavailable {
		t.Errorf("error = %q, want %q", response.Error, upstreamUnavailable)
	}
}

func TestHandlerDoesNotRouteInternalPaths(t *testing.T) {
	calls := 0
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(http.StatusOK)
	}))
	defer upstream.Close()

	handler, err := NewHandler(upstreamsFor(upstream.URL), time.Second, discardLogger())
	if err != nil {
		t.Fatalf("NewHandler() error = %v", err)
	}

	for _, path := range []string{"/internal/v1/users", "/internal/v1/residents", "/healthz", "/readyz"} {
		t.Run(path, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
			if recorder.Code != http.StatusNotFound {
				t.Errorf("status = %d, want %d", recorder.Code, http.StatusNotFound)
			}
			if body := recorder.Body.String(); body != `{"error":"not found"}` {
				t.Errorf("body = %q, want not found JSON", body)
			}
		})
	}
	if calls != 0 {
		t.Errorf("upstream calls = %d, want 0", calls)
	}
}

func TestHandlerSanitizesForwardingHeaders(t *testing.T) {
	type capturedHeaders struct {
		host           string
		authorization  string
		forwarded      string
		forwardedFor   string
		forwardedHost  string
		forwardedProto string
		internalToken  string
	}
	var got capturedHeaders

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = capturedHeaders{
			host:           r.Host,
			authorization:  r.Header.Get("Authorization"),
			forwarded:      r.Header.Get("Forwarded"),
			forwardedFor:   r.Header.Get("X-Forwarded-For"),
			forwardedHost:  r.Header.Get("X-Forwarded-Host"),
			forwardedProto: r.Header.Get("X-Forwarded-Proto"),
			internalToken:  r.Header.Get("X-Internal-Token"),
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer upstream.Close()

	base := mustURL(t, upstream.URL)
	handler, err := NewHandler(upstreamsFor(upstream.URL), time.Second, discardLogger())
	if err != nil {
		t.Fatalf("NewHandler() error = %v", err)
	}

	request := httptest.NewRequest(http.MethodGet, "/api/apartments/list", nil)
	request.Host = "evil.example"
	request.RemoteAddr = "203.0.113.9:5555"
	request.Header.Set("Authorization", "Bearer test-token")
	request.Header.Set("Forwarded", "for=6.6.6.6")
	request.Header.Set("X-Forwarded-For", "6.6.6.6")
	request.Header.Set("X-Forwarded-Host", "attacker.example")
	request.Header.Set("X-Forwarded-Proto", "https")
	request.Header.Set("X-Internal-Token", "leaked-internal-token")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", recorder.Code)
	}
	if got.host != base.Host {
		t.Errorf("upstream Host = %q, want %q", got.host, base.Host)
	}
	if got.authorization != "Bearer test-token" {
		t.Errorf("Authorization = %q, want Bearer test-token", got.authorization)
	}
	if got.forwarded != "" {
		t.Errorf("Forwarded = %q, want stripped", got.forwarded)
	}
	if got.forwardedFor != "203.0.113.9" {
		t.Errorf("X-Forwarded-For = %q, want 203.0.113.9", got.forwardedFor)
	}
	if got.forwardedHost != "evil.example" {
		t.Errorf("X-Forwarded-Host = %q, want evil.example", got.forwardedHost)
	}
	if got.forwardedProto != "http" {
		t.Errorf("X-Forwarded-Proto = %q, want http", got.forwardedProto)
	}
	if got.internalToken != "" {
		t.Errorf("X-Internal-Token = %q, want stripped", got.internalToken)
	}
}

func TestHandlerBypassesEnvironmentProxyForInternalUpstream(t *testing.T) {
	calls := 0
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"proxied":true}`))
	}))
	defer upstream.Close()

	t.Setenv("HTTP_PROXY", "http://127.0.0.1:1")
	t.Setenv("HTTPS_PROXY", "http://127.0.0.1:1")
	t.Setenv("NO_PROXY", "")

	base := mustURL(t, "http://identity.internal:8082")
	upstreamAddress := strings.TrimPrefix(upstream.URL, "http://")
	originalDialer := dialContextForTransport
	t.Cleanup(func() {
		dialContextForTransport = originalDialer
	})
	dialContextForTransport = func(timeout time.Duration) func(context.Context, string, string) (net.Conn, error) {
		return func(ctx context.Context, network, address string) (net.Conn, error) {
			if address != base.Host {
				return nil, fmt.Errorf("unexpected dial address %q", address)
			}
			dialer := &net.Dialer{Timeout: timeout}
			return dialer.DialContext(ctx, network, upstreamAddress)
		}
	}

	if transport := newTransport(time.Second); transport.Proxy != nil {
		t.Fatal("internal transport has an environment proxy configured")
	}

	handler, err := NewHandler(Upstreams{
		Identity:     base,
		Property:     base,
		Billing:      base,
		Notification: base,
		BFF:          base,
		Reporting:    base,
	}, time.Second, discardLogger())
	if err != nil {
		t.Fatalf("NewHandler() error = %v", err)
	}

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/api/auth/login", nil))

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", recorder.Code, recorder.Body.String())
	}
	if calls != 1 {
		t.Fatalf("upstream calls = %d, want 1", calls)
	}
}

func upstreamsFor(rawURL string) Upstreams {
	base, err := url.Parse(rawURL)
	if err != nil {
		panic(err)
	}
	return Upstreams{
		Identity:     base,
		Property:     base,
		Billing:      base,
		Notification: base,
		BFF:          base,
		Reporting:    base,
	}
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}
