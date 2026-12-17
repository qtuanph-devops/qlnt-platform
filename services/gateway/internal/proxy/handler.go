package proxy

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"time"

	"github.com/qtuanph-devops/qlnt-platform/services/gateway/internal/http/middleware"
	"github.com/qtuanph-devops/qlnt-platform/services/gateway/internal/httpx"
)

const upstreamUnavailable = "upstream unavailable"

// dialContextForTransport is a test seam for the internal transport dialer.
var dialContextForTransport = func(timeout time.Duration) func(context.Context, string, string) (net.Conn, error) {
	dialer := &net.Dialer{Timeout: timeout, KeepAlive: 30 * time.Second}
	return dialer.DialContext
}

// Handler forwards public requests to the selected upstream service.
type Handler struct {
	table   *Table
	proxies map[Service]*httputil.ReverseProxy
	logger  *slog.Logger
}

// NewHandler builds a reverse-proxy handler for every configured upstream.
func NewHandler(upstreams Upstreams, timeout time.Duration, logger *slog.Logger) (*Handler, error) {
	if timeout <= 0 {
		return nil, fmt.Errorf("gateway timeout must be positive, got %s", timeout)
	}
	if logger == nil {
		logger = slog.Default()
	}

	table, err := NewTable(upstreams, StandardRoutes())
	if err != nil {
		return nil, err
	}

	transport := newTransport(timeout)
	handler := &Handler{
		table:   table,
		proxies: make(map[Service]*httputil.ReverseProxy, len(upstreams)),
		logger:  logger,
	}
	for service, base := range upstreams {
		handler.proxies[service] = newReverseProxy(base, transport)
	}
	for service := range handler.proxies {
		handler.proxies[service].ErrorHandler = handler.upstreamError(service)
	}

	return handler, nil
}

// ServeHTTP resolves the request path and forwards it unchanged to its service.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	destination, ok := h.table.Resolve(r.Method, r.URL.Path)
	if !ok {
		writeJSONError(w, http.StatusNotFound, "not found")
		return
	}

	reverseProxy, ok := h.proxies[destination.Service]
	if !ok {
		h.logger.Error("resolved upstream has no proxy",
			"upstream", destination.Service,
			"method", r.Method,
			"path", r.URL.Path,
		)
		writeJSONError(w, http.StatusBadGateway, upstreamUnavailable)
		return
	}

	reverseProxy.ServeHTTP(w, r)
}

func newReverseProxy(base *url.URL, transport http.RoundTripper) *httputil.ReverseProxy {
	reverseProxy := httputil.NewSingleHostReverseProxy(base)
	reverseProxy.Transport = transport
	// Rewrite replaces Director (the two cannot both be set). It preserves the
	// inbound method, path, query, Authorization and X-Request-ID, strips
	// client-controlled forwarding headers, and sets the upstream Host.
	reverseProxy.Director = nil
	reverseProxy.Rewrite = func(request *httputil.ProxyRequest) {
		request.SetURL(base)
		request.Out.Host = base.Host
		for _, name := range []string{
			"Forwarded",
			"X-Forwarded-For",
			"X-Forwarded-Host",
			"X-Forwarded-Proto",
			middleware.HeaderInternalToken,
		} {
			request.Out.Header.Del(name)
		}
		request.SetXForwarded()
	}
	reverseProxy.ModifyResponse = stripUpstreamEdgeHeaders
	return reverseProxy
}

// stripUpstreamEdgeHeaders makes the gateway the only CORS and request-ID
// authority. Upstreams also run CORS middleware, so their values would
// otherwise be added alongside the gateway's response headers.
func stripUpstreamEdgeHeaders(response *http.Response) error {
	for name := range response.Header {
		lower := strings.ToLower(name)
		if strings.HasPrefix(lower, "access-control-") || lower == "x-request-id" {
			response.Header.Del(name)
		}
	}
	return nil
}

func newTransport(timeout time.Duration) *http.Transport {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	// Internal service traffic must never traverse HTTP_PROXY/HTTPS_PROXY.
	transport.Proxy = nil
	transport.DialContext = dialContextForTransport(timeout)
	transport.ResponseHeaderTimeout = timeout
	transport.MaxIdleConnsPerHost = 32
	return transport
}

func (h *Handler) upstreamError(service Service) func(http.ResponseWriter, *http.Request, error) {
	return func(w http.ResponseWriter, r *http.Request, err error) {
		h.logger.ErrorContext(r.Context(), "upstream request failed",
			"upstream", service,
			"method", r.Method,
			"path", r.URL.Path,
			"request_id", r.Header.Get(middleware.HeaderRequestID),
			"error", err,
		)
		writeJSONError(w, http.StatusBadGateway, upstreamUnavailable)
	}
}

func writeJSONError(w http.ResponseWriter, status int, message string) {
	body, _ := json.Marshal(httpx.ErrorResponse{Error: message})
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}
