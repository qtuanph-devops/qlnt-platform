package client

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/qtuanph-devops/qlnt-platform/services/reporting/internal/service"
)

// PropertyClient reads apartments from Property's internal API.
type PropertyClient struct {
	http *Transport
}

// NewPropertyClient creates a Property internal API client.
func NewPropertyClient(baseURL, token string, timeout time.Duration) *PropertyClient {
	return &PropertyClient{http: NewTransport("property", baseURL, token, timeout)}
}

// ListApartments returns all apartments from Property.
func (c *PropertyClient) ListApartments(ctx context.Context) ([]service.ApartmentRecord, error) {
	var raw json.RawMessage
	if err := c.http.Get(ctx, "list apartments", "/internal/v1/apartments", &raw); err != nil {
		return nil, err
	}
	items, err := decodeList[service.ApartmentRecord](raw, "apartments")
	if err != nil {
		return nil, fmt.Errorf("property decode apartments: %w", err)
	}
	return items, nil
}
