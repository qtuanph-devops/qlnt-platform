package client

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/qtuanph-devops/qlnt-platform/services/reporting/internal/service"
)

// BillingClient reads bills from Billing's internal API.
type BillingClient struct {
	http *Transport
}

// NewBillingClient creates a Billing internal API client.
func NewBillingClient(baseURL, token string, timeout time.Duration) *BillingClient {
	return &BillingClient{http: NewTransport("billing", baseURL, token, timeout)}
}

// ListBills returns all bills from Billing.
func (c *BillingClient) ListBills(ctx context.Context) ([]service.BillRecord, error) {
	var raw json.RawMessage
	if err := c.http.Get(ctx, "list bills", "/internal/v1/bills/all", &raw); err != nil {
		return nil, err
	}
	items, err := decodeList[service.BillRecord](raw, "bills")
	if err != nil {
		return nil, fmt.Errorf("billing decode bills: %w", err)
	}
	return items, nil
}
