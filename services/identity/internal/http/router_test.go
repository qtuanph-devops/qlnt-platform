package httpapi_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	httpapi "github.com/qtuanph-devops/qlnt-platform/services/identity/internal/http"
)

func TestHealthAndReadiness(t *testing.T) {
	router := newTestRouter(t, httpapi.Services{})

	health := doRequest(t, router, http.MethodGet, "/healthz", requestOptions{})
	if health.Code != http.StatusOK || !strings.Contains(health.Body.String(), `"status":"ok"`) {
		t.Fatalf("health status = %d, body=%s", health.Code, health.Body.String())
	}

	ready := doRequest(t, router, http.MethodGet, "/readyz", requestOptions{})
	if ready.Code != http.StatusOK {
		t.Fatalf("ready status = %d", ready.Code)
	}

	failing := newTestRouter(t, httpapi.Services{}, routerOptions{
		ready: func(context.Context) error { return errors.New("redis down") },
	})
	notReady := doRequest(t, failing, http.MethodGet, "/readyz", requestOptions{})
	if notReady.Code != http.StatusServiceUnavailable || !strings.Contains(notReady.Body.String(), "not ready") {
		t.Fatalf("not ready status = %d, body=%s", notReady.Code, notReady.Body.String())
	}
}

func TestUnknownRouteAndMethod(t *testing.T) {
	router := newTestRouter(t, httpapi.Services{})

	notFound := doRequest(t, router, http.MethodGet, "/api/unknown", requestOptions{})
	if notFound.Code != http.StatusNotFound || !strings.Contains(notFound.Body.String(), `"error":"not found"`) {
		t.Fatalf("not found status = %d, body=%s", notFound.Code, notFound.Body.String())
	}

	notAllowed := doRequest(t, router, http.MethodDelete, "/healthz", requestOptions{})
	if notAllowed.Code != http.StatusMethodNotAllowed {
		t.Fatalf("method status = %d", notAllowed.Code)
	}
}

func TestCORSPreflight(t *testing.T) {
	router := newTestRouter(t, httpapi.Services{})
	recorder := doRequest(t, router, http.MethodOptions, "/api/auth/login", requestOptions{
		headers: map[string]string{"Origin": "http://localhost:3000"},
	})
	if recorder.Code != http.StatusNoContent {
		t.Fatalf("preflight status = %d", recorder.Code)
	}
	if recorder.Header().Get("Access-Control-Allow-Origin") != "http://localhost:3000" {
		t.Fatalf("allow origin = %q", recorder.Header().Get("Access-Control-Allow-Origin"))
	}
	if !strings.Contains(recorder.Header().Get("Access-Control-Allow-Methods"), "POST") {
		t.Fatalf("allow methods = %q", recorder.Header().Get("Access-Control-Allow-Methods"))
	}
}
