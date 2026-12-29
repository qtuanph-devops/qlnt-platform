package client

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/qtuanph-devops/qlnt-platform/services/reporting/internal/service"
)

// IdentityClient reads users and residents from Identity's internal API.
type IdentityClient struct {
	http *Transport
}

// NewIdentityClient creates an Identity internal API client.
func NewIdentityClient(baseURL, token string, timeout time.Duration) *IdentityClient {
	return &IdentityClient{http: NewTransport("identity", baseURL, token, timeout)}
}

// ListUsers returns all users from Identity.
func (c *IdentityClient) ListUsers(ctx context.Context) ([]service.UserRecord, error) {
	var raw json.RawMessage
	if err := c.http.Get(ctx, "list users", "/internal/v1/users", &raw); err != nil {
		return nil, err
	}
	items, err := decodeList[service.UserRecord](raw, "users")
	if err != nil {
		return nil, fmt.Errorf("identity decode users: %w", err)
	}
	return items, nil
}

// ListResidents returns all residents from Identity.
func (c *IdentityClient) ListResidents(ctx context.Context) ([]service.ResidentRecord, error) {
	var raw json.RawMessage
	if err := c.http.Get(ctx, "list residents", "/internal/v1/residents", &raw); err != nil {
		return nil, err
	}
	items, err := decodeList[service.ResidentRecord](raw, "residents")
	if err != nil {
		return nil, fmt.Errorf("identity decode residents: %w", err)
	}
	return items, nil
}
