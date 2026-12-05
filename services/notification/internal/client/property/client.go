// Package property is the HTTP client for Property's internal apartment API.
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

	domain "github.com/qtuanph-devops/qlnt-platform/services/notification/internal/domain"
)

const maxResponseBytes = 2 << 20

// Client calls Property with X-Internal-Token.
type Client struct {
	baseURL string
	token   string
	http    *http.Client
}

// New creates a Property client. baseURL must not include a trailing slash.
func New(baseURL, token string) *Client {
	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		token:   token,
		http: &http.Client{
			Timeout: 5 * time.Second,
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
	ID int64 `json:"id"`
}

type occupantResponse struct {
	ResidentID int64 `json:"residentId"`
}

// ResidentIDsForApartment resolves the active occupants of one apartment in
// two Property calls. Duplicate resident IDs are removed.
func (c *Client) ResidentIDsForApartment(ctx context.Context, apartmentNumber string) ([]int64, error) {
	number := strings.TrimSpace(apartmentNumber)
	if number == "" {
		return nil, domain.ErrApartmentNotFound
	}

	var apartment apartmentResponse
	if err := c.get(ctx, "/internal/v1/apartments/by-number/"+url.PathEscape(number), &apartment); err != nil {
		return nil, err
	}
	if apartment.ID <= 0 {
		return nil, domain.ErrApartmentNotFound
	}

	var occupants []occupantResponse
	path := "/internal/v1/apartments/" + strconv.FormatInt(apartment.ID, 10) + "/occupants"
	if err := c.get(ctx, path, &occupants); err != nil {
		return nil, err
	}

	residentIDs := make([]int64, 0, len(occupants))
	seen := make(map[int64]struct{}, len(occupants))
	for _, occupant := range occupants {
		if occupant.ResidentID <= 0 {
			continue
		}
		if _, exists := seen[occupant.ResidentID]; exists {
			continue
		}
		seen[occupant.ResidentID] = struct{}{}
		residentIDs = append(residentIDs, occupant.ResidentID)
	}
	return residentIDs, nil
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
		return fmt.Errorf("%w: %w", domain.ErrPropertyUnavailable, err)
	}
	defer func() {
		_ = response.Body.Close()
	}()

	body, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes))
	if err != nil {
		return fmt.Errorf("%w: %w", domain.ErrPropertyUnavailable, err)
	}

	switch response.StatusCode {
	case http.StatusOK:
		if err := json.Unmarshal(body, target); err != nil {
			return fmt.Errorf("%w: %w", domain.ErrPropertyUnavailable, err)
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
