// Package identity is the HTTP client for Identity's internal user API.
package identity

import (
	"bytes"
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

// Client calls Identity with X-Internal-Token.
type Client struct {
	baseURL string
	token   string
	http    *http.Client
}

// New creates an Identity client. baseURL must not include a trailing slash.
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

type userResponse struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	ResidentID *int64 `json:"residentId"`
}

type residentResponse struct {
	ID int64 `json:"id"`
}

// FindUserByUsername returns the Identity user or domain.ErrUserNotFound.
func (c *Client) FindUserByUsername(ctx context.Context, username string) (*domain.User, error) {
	path := "/internal/v1/users/by-username/" + url.PathEscape(strings.TrimSpace(username))
	return c.getUser(ctx, path)
}

// FindUserByID returns the Identity user or domain.ErrUserNotFound.
func (c *Client) FindUserByID(ctx context.Context, userID int64) (*domain.User, error) {
	path := "/internal/v1/users/" + strconv.FormatInt(userID, 10)
	return c.getUser(ctx, path)
}

// ResidentsByIDs returns the subset of resident IDs that exist in Identity.
func (c *Client) ResidentsByIDs(ctx context.Context, residentIDs []int64) ([]int64, error) {
	if len(residentIDs) == 0 {
		return []int64{}, nil
	}

	var payload []residentResponse
	request := map[string][]int64{"ids": residentIDs}
	if err := c.do(ctx, http.MethodPost, "/internal/v1/residents/batch-get", request, &payload); err != nil {
		return nil, err
	}
	found := make([]int64, 0, len(payload))
	for _, resident := range payload {
		if resident.ID > 0 {
			found = append(found, resident.ID)
		}
	}
	return found, nil
}

func (c *Client) getUser(ctx context.Context, path string) (*domain.User, error) {
	var payload userResponse
	if err := c.get(ctx, path, &payload); err != nil {
		return nil, err
	}
	return &domain.User{
		ID:         payload.ID,
		Name:       payload.Name,
		ResidentID: payload.ResidentID,
	}, nil
}

func (c *Client) get(ctx context.Context, path string, target any) error {
	return c.do(ctx, http.MethodGet, path, nil, target)
}

func (c *Client) do(ctx context.Context, method, path string, payload, target any) error {
	var body io.Reader
	if payload != nil {
		encoded, err := json.Marshal(payload)
		if err != nil {
			return fmt.Errorf("encode identity request: %w", err)
		}
		body = bytes.NewReader(encoded)
	}

	request, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, body)
	if err != nil {
		return fmt.Errorf("create identity request: %w", err)
	}
	request.Header.Set("Accept", "application/json")
	if payload != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	if c.token != "" {
		request.Header.Set("X-Internal-Token", c.token)
	}

	response, err := c.http.Do(request)
	if err != nil {
		return fmt.Errorf("%w: %w", domain.ErrIdentityUnavailable, err)
	}
	defer func() {
		_ = response.Body.Close()
	}()

	responseBody, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes))
	if err != nil {
		return fmt.Errorf("%w: %w", domain.ErrIdentityUnavailable, err)
	}

	switch response.StatusCode {
	case http.StatusOK:
		if err := json.Unmarshal(responseBody, target); err != nil {
			return fmt.Errorf("%w: %w", domain.ErrIdentityUnavailable, err)
		}
		return nil
	case http.StatusNotFound:
		return domain.ErrUserNotFound
	case http.StatusUnauthorized, http.StatusForbidden:
		return domain.ErrIdentityUnauthorized
	default:
		return fmt.Errorf("%w: identity status %d", domain.ErrIdentityUnavailable, response.StatusCode)
	}
}
