// Package billing is the HTTP client for the Billing internal API.
package billing

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"time"

	"github.com/qtuanph-devops/qlnt-platform/services/bff/internal/client/transport"
	"github.com/qtuanph-devops/qlnt-platform/services/bff/internal/model"
)

// Client calls Billing /internal/v1 with X-Internal-Token.
type Client struct {
	http *transport.Client
}

// New creates a Billing client.
func New(baseURL, token string, timeout time.Duration) *Client {
	return &Client{http: transport.New("billing", baseURL, token, timeout)}
}

// ListBillsByApartment returns every bill of an apartment.
func (c *Client) ListBillsByApartment(ctx context.Context, apartmentNumber string) ([]model.Bill, error) {
	query := url.Values{}
	query.Set("apartmentNumber", apartmentNumber)

	var raw json.RawMessage
	if err := c.http.Get(ctx, "list bills by apartment", "/internal/v1/bills", query, &raw); err != nil {
		return nil, err
	}
	items, err := transport.DecodeList(raw, "bills")
	if err != nil {
		return nil, fmt.Errorf("decode bills: %w", err)
	}
	bills := make([]model.Bill, 0, len(items))
	for _, item := range items {
		var bill model.Bill
		if err := json.Unmarshal(item, &bill); err != nil {
			return nil, fmt.Errorf("decode bill: %w", err)
		}
		bills = append(bills, bill)
	}
	return bills, nil
}

// CreateFirstOccupancyBills asks Billing to create the first-occupancy bills
// for an apartment. Billing deduplicates by requestID.
func (c *Client) CreateFirstOccupancyBills(ctx context.Context, apartmentNumber, requestID string) error {
	body := struct {
		ApartmentNumber string `json:"apartmentNumber"`
		RequestID       string `json:"requestId"`
	}{
		ApartmentNumber: apartmentNumber,
		RequestID:       requestID,
	}
	var result json.RawMessage
	return c.http.Send(ctx, "POST", "create first-occupancy bills", "/internal/v1/bills/first-occupancy", body, &result)
}
