// Package transport implements the small JSON-over-HTTP helper shared by the
// Identity, Property and Billing clients.
package transport

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/qtuanph-devops/qlnt-platform/services/bff/internal/client/clienterr"
)

const (
	headerInternalToken = "X-Internal-Token"
	headerRequestID     = "X-Request-ID"
	maxResponseBytes    = 4 << 20
	maxErrorMessage     = 300
)

// contextKey is unexported so only this package can attach request metadata.
type contextKey string

const requestIDContextKey contextKey = "request_id"

// WithRequestID stores the inbound request ID so every downstream call can
// propagate it.
func WithRequestID(ctx context.Context, requestID string) context.Context {
	if strings.TrimSpace(requestID) == "" {
		return ctx
	}
	return context.WithValue(ctx, requestIDContextKey, requestID)
}

// RequestIDFromContext returns the request ID stored by WithRequestID.
func RequestIDFromContext(ctx context.Context) string {
	value, _ := ctx.Value(requestIDContextKey).(string)
	return value
}

// Client is an HTTP client bound to one downstream service.
type Client struct {
	service string
	baseURL string
	token   string
	http    *http.Client
}

// New creates a client. The base URL must not include a trailing slash.
func New(service, baseURL, token string, timeout time.Duration) *Client {
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	return &Client{
		service: service,
		baseURL: strings.TrimRight(baseURL, "/"),
		token:   token,
		http: &http.Client{
			Timeout: timeout,
			Transport: &http.Transport{
				DialContext: (&net.Dialer{
					Timeout:   2 * time.Second,
					KeepAlive: 30 * time.Second,
				}).DialContext,
				TLSHandshakeTimeout:   3 * time.Second,
				ResponseHeaderTimeout: timeout,
				MaxIdleConns:          50,
				MaxIdleConnsPerHost:   10,
				IdleConnTimeout:       60 * time.Second,
			},
		},
	}
}

// Get performs a GET request and decodes the JSON response into target.
func (c *Client) Get(ctx context.Context, operation, path string, query url.Values, target any) error {
	return c.do(ctx, http.MethodGet, operation, path, query, nil, nil, target)
}

// Send performs a request with an optional JSON body and decodes the response
// into target. A nil target ignores the response body.
func (c *Client) Send(ctx context.Context, method, operation, path string, body, target any) error {
	return c.SendWithHeaders(ctx, method, operation, path, body, target, nil)
}

// SendWithHeaders is Send with extra request headers, used for trusted actor
// propagation on internal mutations.
func (c *Client) SendWithHeaders(
	ctx context.Context,
	method, operation, path string,
	body, target any,
	headers http.Header,
) error {
	return c.do(ctx, method, operation, path, nil, headers, body, target)
}

func (c *Client) do(
	ctx context.Context,
	method, operation, path string,
	query url.Values,
	headers http.Header,
	body, target any,
) error {
	requestURL := c.baseURL + path
	if len(query) > 0 {
		requestURL += "?" + query.Encode()
	}

	var payload io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("%s %s: encode request: %w", c.service, operation, err)
		}
		payload = bytes.NewReader(encoded)
	}

	request, err := http.NewRequestWithContext(ctx, method, requestURL, payload)
	if err != nil {
		return fmt.Errorf("%s %s: create request: %w", c.service, operation, err)
	}
	request.Header.Set("Accept", "application/json")
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	if c.token != "" {
		request.Header.Set(headerInternalToken, c.token)
	}
	for name, values := range headers {
		for _, value := range values {
			request.Header.Add(name, value)
		}
	}
	if requestID := RequestIDFromContext(ctx); requestID != "" {
		request.Header.Set(headerRequestID, requestID)
	}

	response, err := c.http.Do(request)
	if err != nil {
		return &clienterr.Error{
			Service:   c.service,
			Operation: operation,
			Message:   "service unreachable",
			Err:       fmt.Errorf("%w: %w", clienterr.ErrUnavailable, err),
		}
	}
	defer func() {
		_ = response.Body.Close()
	}()

	responseBody, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes))
	if err != nil {
		return &clienterr.Error{
			Service:   c.service,
			Operation: operation,
			Message:   "read response failed",
			Err:       fmt.Errorf("%w: %w", clienterr.ErrUnavailable, err),
		}
	}

	if response.StatusCode < 200 || response.StatusCode > 299 {
		return newStatusError(c.service, operation, response.StatusCode, responseBody)
	}
	if target == nil || len(responseBody) == 0 {
		return nil
	}
	if err := json.Unmarshal(responseBody, target); err != nil {
		return &clienterr.Error{
			Service:    c.service,
			Operation:  operation,
			StatusCode: response.StatusCode,
			Message:    "decode response failed",
			Err:        fmt.Errorf("%w: %w", clienterr.ErrUnavailable, err),
		}
	}
	return nil
}

func newStatusError(service, operation string, statusCode int, body []byte) error {
	message := extractErrorMessage(body)
	base := &clienterr.Error{
		Service:    service,
		Operation:  operation,
		StatusCode: statusCode,
		Message:    message,
	}

	switch statusCode {
	case http.StatusBadRequest, http.StatusUnprocessableEntity:
		base.Err = clienterr.ErrInvalid
	case http.StatusNotFound:
		base.Err = clienterr.ErrNotFound
	case http.StatusConflict:
		base.Err = clienterr.ErrConflict
	case http.StatusUnauthorized:
		base.Err = clienterr.ErrUnauthorized
	case http.StatusForbidden:
		base.Err = clienterr.ErrForbidden
	default:
		base.Err = fmt.Errorf("%w: status %d", clienterr.ErrUnavailable, statusCode)
	}
	return base
}

func extractErrorMessage(body []byte) string {
	var envelope struct {
		Error   string `json:"error"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(body, &envelope); err == nil {
		for _, candidate := range []string{envelope.Error, envelope.Message} {
			if trimmed := strings.TrimSpace(candidate); trimmed != "" {
				return truncate(trimmed, maxErrorMessage)
			}
		}
	}
	return truncate(strings.TrimSpace(string(body)), maxErrorMessage)
}

func truncate(value string, limit int) string {
	if len(value) <= limit {
		return value
	}
	return value[:limit] + "..."
}

// DecodeList accepts either a bare JSON array or an object with a single
// array property (for example {"users":[...]}). This keeps the BFF tolerant of
// the two shapes the Identity internal API may use.
func DecodeList(raw json.RawMessage, wrapperKey string) ([]json.RawMessage, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil, nil
	}
	if trimmed[0] == '[' {
		var items []json.RawMessage
		if err := json.Unmarshal(trimmed, &items); err != nil {
			return nil, err
		}
		return items, nil
	}

	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &envelope); err != nil {
		return nil, err
	}
	value, ok := envelope[wrapperKey]
	if !ok {
		return nil, fmt.Errorf("response has no %q array", wrapperKey)
	}
	var items []json.RawMessage
	if err := json.Unmarshal(value, &items); err != nil {
		return nil, err
	}
	return items, nil
}
