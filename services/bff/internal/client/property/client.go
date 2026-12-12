// Package property is the HTTP client for the Property internal API.
package property

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"time"

	"github.com/qtuanph-devops/qlnt-platform/services/bff/internal/client/transport"
	"github.com/qtuanph-devops/qlnt-platform/services/bff/internal/model"
)

// Client calls Property /internal/v1 with X-Internal-Token.
type Client struct {
	http *transport.Client
}

// New creates a Property client.
func New(baseURL, token string, timeout time.Duration) *Client {
	return &Client{http: transport.New("property", baseURL, token, timeout)}
}

// GetApartmentByNumber returns an apartment by its unique number.
func (c *Client) GetApartmentByNumber(ctx context.Context, number string) (*model.Apartment, error) {
	var apartment model.Apartment
	path := "/internal/v1/apartments/by-number/" + url.PathEscape(number)
	if err := c.http.Get(ctx, "get apartment by number", path, nil, &apartment); err != nil {
		return nil, err
	}
	return &apartment, nil
}

// ListApartments returns every apartment. The BFF uses it to translate floor
// filters into apartment numbers.
func (c *Client) ListApartments(ctx context.Context) ([]model.Apartment, error) {
	var raw json.RawMessage
	if err := c.http.Get(ctx, "list apartments", "/internal/v1/apartments", nil, &raw); err != nil {
		return nil, err
	}
	items, err := transport.DecodeList(raw, "apartments")
	if err != nil {
		return nil, fmt.Errorf("decode apartments: %w", err)
	}
	apartments := make([]model.Apartment, 0, len(items))
	for _, item := range items {
		var apartment model.Apartment
		if err := json.Unmarshal(item, &apartment); err != nil {
			return nil, fmt.Errorf("decode apartment: %w", err)
		}
		apartments = append(apartments, apartment)
	}
	return apartments, nil
}

// ListOccupants returns the ACTIVE occupants of an apartment.
func (c *Client) ListOccupants(ctx context.Context, apartmentID int64) ([]model.Occupant, error) {
	var raw json.RawMessage
	path := "/internal/v1/apartments/" + strconv.FormatInt(apartmentID, 10) + "/occupants"
	if err := c.http.Get(ctx, "list occupants", path, nil, &raw); err != nil {
		return nil, err
	}
	items, err := transport.DecodeList(raw, "occupants")
	if err != nil {
		return nil, fmt.Errorf("decode occupants: %w", err)
	}
	occupants := make([]model.Occupant, 0, len(items))
	for _, item := range items {
		var occupant model.Occupant
		if err := json.Unmarshal(item, &occupant); err != nil {
			return nil, fmt.Errorf("decode occupant: %w", err)
		}
		occupants = append(occupants, occupant)
	}
	return occupants, nil
}

// UpsertProjection writes the resident read model used by Property.
func (c *Client) UpsertProjection(ctx context.Context, projection model.Projection) error {
	path := "/internal/v1/residents/" + strconv.FormatInt(projection.ResidentID, 10) + "/projection"
	return c.http.Send(ctx, "PUT", "upsert resident projection", path, projection, nil)
}

// DeleteProjection removes the resident read model. Property treats it as
// idempotent.
func (c *Client) DeleteProjection(ctx context.Context, residentID int64) error {
	path := "/internal/v1/residents/" + strconv.FormatInt(residentID, 10) + "/projection"
	return c.http.Send(ctx, "DELETE", "delete resident projection", path, nil, nil)
}

// SyncResidentApartments replaces the resident's whole apartment set and
// returns which apartments need first-occupancy bills.
func (c *Client) SyncResidentApartments(ctx context.Context, residentID int64, apartmentNumbers []string) (*model.SyncResult, error) {
	if apartmentNumbers == nil {
		apartmentNumbers = []string{}
	}
	body := struct {
		ApartmentNumbers []string `json:"apartmentNumbers"`
	}{ApartmentNumbers: apartmentNumbers}

	var result model.SyncResult
	path := "/internal/v1/residents/" + strconv.FormatInt(residentID, 10) + "/apartments"
	if err := c.http.Send(ctx, "PUT", "sync resident apartments", path, body, &result); err != nil {
		return nil, err
	}
	if result.Added == nil {
		result.Added = []string{}
	}
	if result.Removed == nil {
		result.Removed = []string{}
	}
	if result.FirstOccupancyApartmentNumbers == nil {
		result.FirstOccupancyApartmentNumbers = []string{}
	}
	if result.FirstOccupancy == nil {
		result.FirstOccupancy = []model.FirstOccupancy{}
	}
	return &result, nil
}

// MarkBillingComplete acknowledges that Billing created the initial bills for
// the resident's first occupancy in the apartment. Property keeps the
// occupancy PENDING until this call succeeds.
func (c *Client) MarkBillingComplete(ctx context.Context, residentID int64, apartmentNumber string) error {
	path := "/internal/v1/residents/" + strconv.FormatInt(residentID, 10) +
		"/apartments/" + url.PathEscape(apartmentNumber) + "/billing-complete"
	return c.http.Send(ctx, "POST", "mark first-occupancy billing complete", path, nil, nil)
}
