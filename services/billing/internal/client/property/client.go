// Package property is the HTTP client for the property service internal API.
package property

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

	"github.com/shopspring/decimal"

	domain "github.com/qtuanph-devops/qlnt-platform/services/billing/internal/domain"
)

const maxResponseBytes = 2 << 20

// Client calls the property internal API with X-Internal-Token.
type Client struct {
	baseURL string
	token   string
	http    *http.Client
}

// New creates a property client. baseURL must not include a trailing slash.
func New(baseURL, token string) *Client {
	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		token:   token,
		http: &http.Client{
			Timeout: 5 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				// Never forward X-Internal-Token to a redirect target.
				return http.ErrUseLastResponse
			},
			Transport: &http.Transport{
				DialContext: (&net.Dialer{
					Timeout:   2 * time.Second,
					KeepAlive: 30 * time.Second,
				}).DialContext,
				TLSHandshakeTimeout:   3 * time.Second,
				ResponseHeaderTimeout: 5 * time.Second,
				MaxIdleConns:          20,
				IdleConnTimeout:       60 * time.Second,
			},
		},
	}
}

type apartmentResponse struct {
	ID              int64            `json:"id"`
	ApartmentNumber string           `json:"apartmentNumber"`
	RoomNumber      string           `json:"roomNumber"`
	Floor           *int32           `json:"floor"`
	Area            *decimal.Decimal `json:"area"`
	Status          *string          `json:"status"`
	Type            *string          `json:"type"`
}

// GetApartmentByNumber returns an apartment or domain.ErrApartmentNotFound.
func (c *Client) GetApartmentByNumber(ctx context.Context, number string) (*domain.ApartmentSnapshot, error) {
	path := "/internal/v1/apartments/by-number/" + url.PathEscape(number)
	var item apartmentResponse
	if err := c.get(ctx, path, &item); err != nil {
		return nil, err
	}
	return toSnapshot(item), nil
}

// GetApartmentByID returns an apartment or domain.ErrApartmentNotFound.
func (c *Client) GetApartmentByID(ctx context.Context, id int64) (*domain.ApartmentSnapshot, error) {
	path := "/internal/v1/apartments/" + strconv.FormatInt(id, 10)
	var item apartmentResponse
	if err := c.get(ctx, path, &item); err != nil {
		return nil, err
	}
	return toSnapshot(item), nil
}

// ListApartments returns every apartment ordered by ID.
func (c *Client) ListApartments(ctx context.Context) ([]domain.ApartmentSnapshot, error) {
	var items []apartmentResponse
	if err := c.get(ctx, "/internal/v1/apartments", &items); err != nil {
		return nil, err
	}
	snapshots := make([]domain.ApartmentSnapshot, 0, len(items))
	for _, item := range items {
		snapshots = append(snapshots, *toSnapshot(item))
	}
	return snapshots, nil
}

// ListApartmentsByFloors returns apartments on the given floors.
func (c *Client) ListApartmentsByFloors(ctx context.Context, floors []int32) ([]domain.ApartmentSnapshot, error) {
	parts := make([]string, 0, len(floors))
	for _, floor := range floors {
		parts = append(parts, strconv.FormatInt(int64(floor), 10))
	}
	query := url.Values{}
	query.Set("floors", strings.Join(parts, ","))
	path := "/internal/v1/apartments/by-floor?" + query.Encode()

	var items []apartmentResponse
	if err := c.get(ctx, path, &items); err != nil {
		return nil, err
	}
	snapshots := make([]domain.ApartmentSnapshot, 0, len(items))
	for _, item := range items {
		snapshots = append(snapshots, *toSnapshot(item))
	}
	return snapshots, nil
}

func (c *Client) get(ctx context.Context, path string, target any) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+path, nil)
	if err != nil {
		return fmt.Errorf("create property request: %w", err)
	}
	request.Header.Set("Accept", "application/json")
	if c.token != "" {
		request.Header.Set("X-Internal-Token", c.token)
	}

	response, err := c.http.Do(request)
	if err != nil {
		return fmt.Errorf("%w: %v", domain.ErrPropertyUnavailable, err)
	}
	defer func() {
		_ = response.Body.Close()
	}()

	body, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes))
	if err != nil {
		return fmt.Errorf("%w: read property response: %v", domain.ErrPropertyUnavailable, err)
	}

	switch response.StatusCode {
	case http.StatusOK:
		if err := json.Unmarshal(body, target); err != nil {
			return fmt.Errorf("%w: decode property response: %v", domain.ErrPropertyUnavailable, err)
		}
		return nil
	case http.StatusNotFound:
		return domain.ErrApartmentNotFound
	case http.StatusUnauthorized, http.StatusForbidden:
		return domain.ErrPropertyUnauthorized
	default:
		return fmt.Errorf("%w: property status %d", domain.ErrPropertyUnavailable, response.StatusCode)
	}
}

func toSnapshot(item apartmentResponse) *domain.ApartmentSnapshot {
	return &domain.ApartmentSnapshot{
		ID:              item.ID,
		ApartmentNumber: item.ApartmentNumber,
		Floor:           item.Floor,
		Area:            item.Area,
		Status:          item.Status,
		Type:            item.Type,
	}
}
