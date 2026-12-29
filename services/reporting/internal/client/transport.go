// Package client implements downstream HTTP clients for Identity, Property and Billing.
package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
)

const (
	headerInternalToken = "X-Internal-Token"
	headerRequestID     = "X-Request-ID"
	maxResponseBytes    = 8 << 20
	maxErrorMessage     = 300
)

type contextKey string

const requestIDContextKey contextKey = "request_id"

// ErrUpstream indicates a downstream service failed or returned an invalid response.
var ErrUpstream = errors.New("upstream service error")

// UpstreamError captures a non-2xx or transport failure from a downstream service.
type UpstreamError struct {
	Service    string
	StatusCode int
	Message    string
	Err        error
}

func (e *UpstreamError) Error() string {
	if e.StatusCode > 0 {
		return fmt.Sprintf("%s returned %d: %s", e.Service, e.StatusCode, e.Message)
	}
	return fmt.Sprintf("%s unavailable: %v", e.Service, e.Err)
}

func (e *UpstreamError) Unwrap() error {
	if e.Err != nil {
		return e.Err
	}
	return ErrUpstream
}

func (e *UpstreamError) Is(target error) bool {
	return target == ErrUpstream
}

// WithRequestID attaches the inbound request ID to ctx for outbound propagation.
func WithRequestID(ctx context.Context, requestID string) context.Context {
	if strings.TrimSpace(requestID) == "" {
		return ctx
	}
	return context.WithValue(ctx, requestIDContextKey, requestID)
}

// RequestIDFromContext retrieves the request ID stored by WithRequestID.
func RequestIDFromContext(ctx context.Context) string {
	value, _ := ctx.Value(requestIDContextKey).(string)
	return value
}

// Transport executes authenticated internal GET requests against a downstream service.
type Transport struct {
	service string
	baseURL string
	token   string
	http    *http.Client
}

// NewTransport constructs an internal HTTP transport with Proxy bypassed.
func NewTransport(service, baseURL, token string, timeout time.Duration) *Transport {
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	return &Transport{
		service: service,
		baseURL: strings.TrimRight(baseURL, "/"),
		token:   token,
		http: &http.Client{
			Timeout: timeout,
			Transport: &http.Transport{
				Proxy: nil,
				DialContext: (&net.Dialer{
					Timeout:   2 * time.Second,
					KeepAlive: 30 * time.Second,
				}).DialContext,
				TLSHandshakeTimeout:   3 * time.Second,
				ResponseHeaderTimeout: timeout,
				MaxIdleConns:          32,
				MaxIdleConnsPerHost:   10,
				IdleConnTimeout:       60 * time.Second,
			},
		},
	}
}

// Get performs an internal GET request and decodes the JSON array or object into target.
func (t *Transport) Get(ctx context.Context, operation, path string, target any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, t.baseURL+path, nil)
	if err != nil {
		return fmt.Errorf("%s %s: build request: %w", t.service, operation, err)
	}
	req.Header.Set("Accept", "application/json")
	if t.token != "" {
		req.Header.Set(headerInternalToken, t.token)
	}
	if requestID := RequestIDFromContext(ctx); requestID != "" {
		req.Header.Set(headerRequestID, requestID)
	}

	resp, err := t.http.Do(req)
	if err != nil {
		return &UpstreamError{Service: t.service, Err: err}
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return &UpstreamError{Service: t.service, Err: err}
	}
	if len(body) > maxResponseBytes {
		return &UpstreamError{Service: t.service, StatusCode: resp.StatusCode, Message: "response too large"}
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := strings.TrimSpace(string(body))
		if len(msg) > maxErrorMessage {
			msg = msg[:maxErrorMessage]
		}
		return &UpstreamError{Service: t.service, StatusCode: resp.StatusCode, Message: msg}
	}

	if target != nil {
		if err := json.Unmarshal(body, target); err != nil {
			return &UpstreamError{Service: t.service, Err: fmt.Errorf("decode %s: %w", operation, err)}
		}
	}
	return nil
}

func decodeList[T any](raw json.RawMessage, field string) ([]T, error) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return []T{}, nil
	}
	if strings.HasPrefix(trimmed, "[") {
		var items []T
		if err := json.Unmarshal(raw, &items); err != nil {
			return nil, err
		}
		return items, nil
	}
	var wrapper map[string]json.RawMessage
	if err := json.Unmarshal(raw, &wrapper); err != nil {
		return nil, err
	}
	if inner, ok := wrapper[field]; ok {
		var items []T
		if err := json.Unmarshal(inner, &items); err != nil {
			return nil, err
		}
		return items, nil
	}
	return nil, fmt.Errorf("unexpected response envelope for %s", field)
}
