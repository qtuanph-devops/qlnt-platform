// Package identity is the HTTP client for the Identity internal API.
package identity

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/qtuanph-devops/qlnt-platform/services/bff/internal/client/transport"
	"github.com/qtuanph-devops/qlnt-platform/services/bff/internal/model"
)

// HeaderActorSubject carries the authenticated JWT subject to Identity so its
// internal mutation endpoints can enforce the admin hierarchy.
const HeaderActorSubject = "X-Actor-Subject"

// Client calls Identity /internal/v1 with X-Internal-Token.
type Client struct {
	http *transport.Client
}

// New creates an Identity client.
func New(baseURL, token string, timeout time.Duration) *Client {
	return &Client{http: transport.New("identity", baseURL, token, timeout)}
}

type createUserResponse struct {
	ID         int64           `json:"id"`
	Name       string          `json:"name"`
	Role       string          `json:"role"`
	Activation bool            `json:"activation"`
	ResidentID *int64          `json:"residentId"`
	Resident   *model.Resident `json:"resident"`
	User       *model.User     `json:"user"`
}

// GetUser returns a user by ID.
func (c *Client) GetUser(ctx context.Context, id int64) (*model.User, error) {
	var user model.User
	path := "/internal/v1/users/" + strconv.FormatInt(id, 10)
	if err := c.http.Get(ctx, "get user", path, nil, &user); err != nil {
		return nil, err
	}
	return &user, nil
}

// GetUserByUsername returns a user by login name.
func (c *Client) GetUserByUsername(ctx context.Context, username string) (*model.User, error) {
	var user model.User
	path := "/internal/v1/users/by-username/" + url.PathEscape(username)
	if err := c.http.Get(ctx, "get user by username", path, nil, &user); err != nil {
		return nil, err
	}
	return &user, nil
}

// ListUsers returns every Identity user.
func (c *Client) ListUsers(ctx context.Context) ([]model.User, error) {
	var raw json.RawMessage
	if err := c.http.Get(ctx, "list users", "/internal/v1/users", nil, &raw); err != nil {
		return nil, err
	}
	return decodeList[model.User](raw, "users")
}

// CreateUser creates a user together with its resident.
func (c *Client) CreateUser(ctx context.Context, actor string, input model.CreateUserInput) (*model.User, error) {
	headers, err := mutationHeaders(actor)
	if err != nil {
		return nil, err
	}
	var response createUserResponse
	if err := c.http.SendWithHeaders(ctx, "POST", "create user", "/internal/v1/users", input, &response, headers); err != nil {
		return nil, err
	}

	user := &model.User{
		ID:         response.ID,
		Name:       response.Name,
		Role:       response.Role,
		Activation: response.Activation,
		ResidentID: response.ResidentID,
		Resident:   response.Resident,
	}
	if response.User != nil {
		user = response.User
		if user.Resident == nil {
			user.Resident = response.Resident
		}
	}
	if user.ID == 0 {
		return nil, fmt.Errorf("identity create user: response has no user id")
	}
	if user.Resident != nil && user.ResidentID == nil {
		residentID := user.Resident.ID
		user.ResidentID = &residentID
	}
	return user, nil
}

// UpdateUser updates a user and its resident.
func (c *Client) UpdateUser(ctx context.Context, actor string, id int64, input model.UpdateUserInput) error {
	headers, err := mutationHeaders(actor)
	if err != nil {
		return err
	}
	path := "/internal/v1/users/" + strconv.FormatInt(id, 10)
	return c.http.SendWithHeaders(ctx, "PUT", "update user", path, input, nil, headers)
}

// DeleteUser deletes a user and its resident.
func (c *Client) DeleteUser(ctx context.Context, actor string, id int64) error {
	headers, err := mutationHeaders(actor)
	if err != nil {
		return err
	}
	path := "/internal/v1/users/" + strconv.FormatInt(id, 10)
	return c.http.SendWithHeaders(ctx, "DELETE", "delete user", path, nil, nil, headers)
}

// ActivateUser sets activation=true.
func (c *Client) ActivateUser(ctx context.Context, actor string, id int64) error {
	headers, err := mutationHeaders(actor)
	if err != nil {
		return err
	}
	path := "/internal/v1/users/" + strconv.FormatInt(id, 10) + "/activate"
	return c.http.SendWithHeaders(ctx, "POST", "activate user", path, nil, nil, headers)
}

// DeactivateUser sets activation=false.
func (c *Client) DeactivateUser(ctx context.Context, actor string, id int64) error {
	headers, err := mutationHeaders(actor)
	if err != nil {
		return err
	}
	path := "/internal/v1/users/" + strconv.FormatInt(id, 10) + "/deactivate"
	return c.http.SendWithHeaders(ctx, "POST", "deactivate user", path, nil, nil, headers)
}

func mutationHeaders(actor string) (http.Header, error) {
	actor = strings.TrimSpace(actor)
	if actor == "" {
		return nil, fmt.Errorf("identity: actor subject is required")
	}
	headers := make(http.Header, 1)
	headers.Set(HeaderActorSubject, actor)
	return headers, nil
}

// GetResident returns a resident by ID.
func (c *Client) GetResident(ctx context.Context, id int64) (*model.Resident, error) {
	var resident model.Resident
	path := "/internal/v1/residents/" + strconv.FormatInt(id, 10)
	if err := c.http.Get(ctx, "get resident", path, nil, &resident); err != nil {
		return nil, err
	}
	normalizeResident(&resident)
	return &resident, nil
}

// GetResidentByUser returns the resident attached to a user.
func (c *Client) GetResidentByUser(ctx context.Context, userID int64) (*model.Resident, error) {
	var resident model.Resident
	path := "/internal/v1/residents/by-user/" + strconv.FormatInt(userID, 10)
	if err := c.http.Get(ctx, "get resident by user", path, nil, &resident); err != nil {
		return nil, err
	}
	normalizeResident(&resident)
	return &resident, nil
}

// ListResidents filters residents. The Identity endpoint accepts fullName,
// username, role, status and filterLogic.
func (c *Client) ListResidents(ctx context.Context, filter model.UserFilter) ([]model.Resident, error) {
	query := url.Values{}
	setIfNotEmpty(query, "fullName", filter.FullName)
	setIfNotEmpty(query, "username", filter.Username)
	setIfNotEmpty(query, "role", filter.Role)
	setIfNotEmpty(query, "status", filter.Status)
	if filter.FilterLogic != "" {
		query.Set("filterLogic", filter.FilterLogic)
	}

	var raw json.RawMessage
	if err := c.http.Get(ctx, "list residents", "/internal/v1/residents", query, &raw); err != nil {
		return nil, err
	}
	residents, err := decodeList[model.Resident](raw, "residents")
	if err != nil {
		return nil, err
	}
	for i := range residents {
		normalizeResident(&residents[i])
	}
	return residents, nil
}

// BatchGetResidents returns residents by ID.
func (c *Client) BatchGetResidents(ctx context.Context, ids []int64) ([]model.Resident, error) {
	if len(ids) == 0 {
		return []model.Resident{}, nil
	}

	body := struct {
		IDs []int64 `json:"ids"`
	}{IDs: ids}

	var raw json.RawMessage
	if err := c.http.Send(ctx, "POST", "batch get residents", "/internal/v1/residents/batch-get", body, &raw); err != nil {
		return nil, err
	}
	residents, err := decodeList[model.Resident](raw, "residents")
	if err != nil {
		return nil, err
	}
	for i := range residents {
		normalizeResident(&residents[i])
	}
	return residents, nil
}

func decodeList[T any](raw json.RawMessage, wrapperKey string) ([]T, error) {
	items, err := transport.DecodeList(raw, wrapperKey)
	if err != nil {
		return nil, fmt.Errorf("decode %s list: %w", wrapperKey, err)
	}
	result := make([]T, 0, len(items))
	for _, item := range items {
		var value T
		if err := json.Unmarshal(item, &value); err != nil {
			return nil, fmt.Errorf("decode %s item: %w", wrapperKey, err)
		}
		result = append(result, value)
	}
	return result, nil
}

func setIfNotEmpty(query url.Values, key, value string) {
	if trimmed := strings.TrimSpace(value); trimmed != "" {
		query.Set(key, trimmed)
	}
}

func normalizeResident(resident *model.Resident) {
	if resident.ApartmentNumbers == nil {
		resident.ApartmentNumbers = []string{}
	}
}
