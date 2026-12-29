// Package billing is the HTTP client for Billing's internal outbox API.
package billing

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	domain "github.com/qtuanph-devops/qlnt-platform/services/notification/internal/domain"
	"github.com/qtuanph-devops/qlnt-platform/services/notification/internal/events"
)

const (
	maxResponseBytes = 4 << 20
	defaultLimit     = 50
)

// Client reads and acknowledges Billing outbox events.
type Client struct {
	baseURL string
	token   string
	http    *http.Client
}

// New creates a Billing client. baseURL must not include a trailing slash.
func New(baseURL, token string) *Client {
	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		token:   token,
		http: &http.Client{
			Timeout: 10 * time.Second,
			Transport: &http.Transport{
				DialContext: (&net.Dialer{
					Timeout:   2 * time.Second,
					KeepAlive: 30 * time.Second,
				}).DialContext,
				TLSHandshakeTimeout:   3 * time.Second,
				ResponseHeaderTimeout: 10 * time.Second,
				MaxIdleConns:          20,
				IdleConnTimeout:       60 * time.Second,
			},
		},
	}
}

// PendingEvents returns the next unacked events.
func (c *Client) PendingEvents(ctx context.Context, limit int) ([]events.Envelope, error) {
	if limit <= 0 {
		limit = defaultLimit
	}
	query := url.Values{}
	query.Set("limit", strconv.Itoa(limit))

	var rows []outboxEvent
	if err := c.do(ctx, http.MethodGet, "/internal/v1/outbox?"+query.Encode(), &rows); err != nil {
		return nil, err
	}
	envelopes := make([]events.Envelope, 0, len(rows))
	for _, row := range rows {
		envelopes = append(envelopes, row.envelope())
	}
	return envelopes, nil
}

// AckEvent marks one event as published.
func (c *Client) AckEvent(ctx context.Context, eventID int64) error {
	path := "/internal/v1/outbox/" + strconv.FormatInt(eventID, 10) + "/ack"
	return c.do(ctx, http.MethodPost, path, nil)
}

type outboxEvent struct {
	ID            int64           `json:"id"`
	AggregateType string          `json:"aggregateType"`
	AggregateID   int64           `json:"aggregateId"`
	Type          string          `json:"type"`
	Payload       json.RawMessage `json:"payload"`
	CreatedAt     string          `json:"createdAt"`
}

// envelope converts Billing's LocalDateTime-shaped createdAt into the shared
// envelope type. The consumer does not depend on the timestamp, so an
// unparseable value is left zero instead of failing the whole batch.
func (e outboxEvent) envelope() events.Envelope {
	return events.Envelope{
		ID:            e.ID,
		AggregateType: e.AggregateType,
		AggregateID:   e.AggregateID,
		Type:          e.Type,
		Payload:       e.Payload,
		CreatedAt:     parseOutboxTime(e.CreatedAt),
	}
}

func parseOutboxTime(raw string) time.Time {
	raw = strings.TrimSpace(raw)
	for _, layout := range []string{
		time.RFC3339Nano,
		"2006-01-02T15:04:05.999999999",
		"2006-01-02T15:04:05",
	} {
		if parsed, err := time.Parse(layout, raw); err == nil {
			return parsed.UTC()
		}
	}
	return time.Time{}
}

func (c *Client) do(ctx context.Context, method, path string, target any) error {
	request, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, nil)
	if err != nil {
		return fmt.Errorf("create billing request: %w", err)
	}
	request.Header.Set("Accept", "application/json")
	if c.token != "" {
		request.Header.Set("X-Internal-Token", c.token)
	}

	response, err := c.http.Do(request)
	if err != nil {
		return fmt.Errorf("%w: %w", domain.ErrBillingUnavailable, err)
	}
	defer func() {
		_ = response.Body.Close()
	}()

	body, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes))
	if err != nil {
		return fmt.Errorf("%w: %w", domain.ErrBillingUnavailable, err)
	}

	switch response.StatusCode {
	case http.StatusOK, http.StatusNoContent:
		if target == nil || len(body) == 0 {
			return nil
		}
		if err := json.Unmarshal(body, target); err != nil {
			return fmt.Errorf("%w: %w", domain.ErrBillingUnavailable, err)
		}
		return nil
	case http.StatusNotFound:
		return domain.ErrOutboxEventNotFound
	case http.StatusUnauthorized, http.StatusForbidden:
		return domain.ErrBillingUnauthorized
	default:
		return fmt.Errorf("%w: billing status %d", domain.ErrBillingUnavailable, response.StatusCode)
	}
}
