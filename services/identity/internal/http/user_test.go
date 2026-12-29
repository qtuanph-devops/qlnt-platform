package httpapi_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	identity "github.com/qtuanph-devops/qlnt-platform/services/identity/internal/domain"
	httpapi "github.com/qtuanph-devops/qlnt-platform/services/identity/internal/http"
)

func TestUserHome(t *testing.T) {
	user := &fakeUserService{
		getFn: func(_ context.Context, name string) (*identity.Account, error) {
			if name != "alice" {
				t.Fatalf("subject = %q", name)
			}
			account := sampleAccount()
			return &account, nil
		},
	}
	router := newTestRouter(t, httpapi.Services{User: user})

	unauthorized := doRequest(t, router, http.MethodGet, "/api/user/home", requestOptions{})
	if unauthorized.Code != http.StatusUnauthorized {
		t.Fatalf("no token status = %d", unauthorized.Code)
	}

	recorder := doRequest(t, router, http.MethodGet, "/api/user/home", requestOptions{
		token: signToken(t, "alice", testRoleUser),
	})
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", recorder.Code, recorder.Body.String())
	}
	var body struct {
		Username string `json:"username"`
		Resident struct {
			ID               int64    `json:"id"`
			FullName         string   `json:"fullName"`
			Email            string   `json:"email"`
			ApartmentNumbers []string `json:"apartmentNumbers"`
			Role             string   `json:"role"`
		} `json:"resident"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Username != "alice" || body.Resident.FullName != "Alice Nguyen" || body.Resident.Email != "alice@example.com" {
		t.Fatalf("body = %+v", body)
	}
	if len(body.Resident.ApartmentNumbers) != 1 || body.Resident.ApartmentNumbers[0] != "A101" {
		t.Fatalf("apartments = %v", body.Resident.ApartmentNumbers)
	}
	if body.Resident.Role != identity.ResidentRole {
		t.Fatalf("resident role = %q", body.Resident.Role)
	}
	if strings.Contains(recorder.Body.String(), "passwordHash") || strings.Contains(recorder.Body.String(), "$2a$") {
		t.Fatalf("home response leaked a password hash: %s", recorder.Body.String())
	}

	user.getFn = func(context.Context, string) (*identity.Account, error) {
		return nil, identity.ErrNotFound
	}
	missing := doRequest(t, router, http.MethodGet, "/api/user/home", requestOptions{
		token: signToken(t, "alice", testRoleUser),
	})
	if missing.Code != http.StatusUnauthorized {
		t.Fatalf("missing account status = %d", missing.Code)
	}
}

func TestUserChangePassword(t *testing.T) {
	user := &fakeUserService{
		getFn: func(context.Context, string) (*identity.Account, error) {
			account := sampleAccount()
			return &account, nil
		},
	}
	router := newTestRouter(t, httpapi.Services{User: user})
	token := signToken(t, "alice", testRoleUser)

	id := doRequest(t, router, http.MethodGet, "/api/user/change-password", requestOptions{token: token})
	if id.Code != http.StatusOK || !strings.Contains(id.Body.String(), `"userId":7`) {
		t.Fatalf("user id status = %d, body=%s", id.Code, id.Body.String())
	}

	for _, body := range []string{
		`{"userId":7,"oldPassword":"OldPass1!","newPassword":"Np8#rT4w"}`,
		`{"userId":"7","oldPassword":"OldPass1!","newPassword":"Np8#rT4w"}`,
	} {
		recorder := doRequest(t, router, http.MethodPost, "/api/user/change-password", requestOptions{
			token: token,
			body:  body,
		})
		if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), `"message":"success"`) {
			t.Fatalf("status = %d, body=%s", recorder.Code, recorder.Body.String())
		}
		if user.lastChange.UserID != 7 {
			t.Fatalf("user id = %d", user.lastChange.UserID)
		}
	}

	user.changeFn = func(context.Context, string, identity.ChangePasswordInput) error {
		return identity.ErrWrongPassword
	}
	wrong := doRequest(t, router, http.MethodPost, "/api/user/change-password", requestOptions{
		token: token,
		body:  `{"userId":7,"oldPassword":"wrong","newPassword":"Np8#rT4w"}`,
	})
	if wrong.Code != http.StatusBadRequest || !strings.Contains(wrong.Body.String(), "error_wrong_old_password") {
		t.Fatalf("wrong status = %d, body=%s", wrong.Code, wrong.Body.String())
	}

	user.changeFn = func(context.Context, string, identity.ChangePasswordInput) error {
		return identity.ErrForbidden
	}
	forbidden := doRequest(t, router, http.MethodPost, "/api/user/change-password", requestOptions{
		token: token,
		body:  `{"userId":8,"oldPassword":"OldPass1!","newPassword":"Np8#rT4w"}`,
	})
	if forbidden.Code != http.StatusForbidden {
		t.Fatalf("forbidden status = %d", forbidden.Code)
	}

	user.changeFn = func(context.Context, string, identity.ChangePasswordInput) error {
		return &identity.PasswordPolicyError{Problems: []string{"password must contain at least one digit"}}
	}
	policy := doRequest(t, router, http.MethodPost, "/api/user/change-password", requestOptions{
		token: token,
		body:  `{"userId":7,"oldPassword":"OldPass1!","newPassword":"weak"}`,
	})
	if policy.Code != http.StatusBadRequest || !strings.Contains(policy.Body.String(), "error_invalid_new_password") {
		t.Fatalf("policy status = %d, body=%s", policy.Code, policy.Body.String())
	}

	user.changeFn = func(context.Context, string, identity.ChangePasswordInput) error {
		return errors.New("boom")
	}
	internal := doRequest(t, router, http.MethodPost, "/api/user/change-password", requestOptions{
		token: token,
		body:  `{"userId":7,"oldPassword":"OldPass1!","newPassword":"Np8#rT4w"}`,
	})
	if internal.Code != http.StatusInternalServerError {
		t.Fatalf("internal status = %d", internal.Code)
	}
}

func TestAdminHomeAndChangePassword(t *testing.T) {
	admin := &fakeAdminService{
		getNameFn: func(_ context.Context, name string) (*identity.Account, error) {
			account := sampleAccount()
			account.User.Name = name
			account.User.Role = identity.RoleAdmin
			account.User.ID = 1
			return &account, nil
		},
		listFn: func(context.Context, string) ([]identity.UserSummary, error) {
			return []identity.UserSummary{{
				ID:               1,
				Name:             "admin",
				Role:             identity.RoleAdmin,
				Activation:       true,
				ApartmentNumbers: []string{},
			}}, nil
		},
	}
	router := newTestRouter(t, httpapi.Services{Admin: admin})
	userToken := signToken(t, "alice", testRoleUser)
	for _, endpoint := range []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodGet, "/admin/home", ""},
		{http.MethodGet, "/admin/change-password", ""},
		{http.MethodPost, "/admin/change-password", `{"userId":1,"oldPassword":"x","newPassword":"y"}`},
	} {
		recorder := doRequest(t, router, endpoint.method, endpoint.path, requestOptions{token: userToken, body: endpoint.body})
		if recorder.Code != http.StatusForbidden {
			t.Fatalf("%s %s user status = %d", endpoint.method, endpoint.path, recorder.Code)
		}
	}

	token := signToken(t, "admin", testRoleAdmin)

	home := doRequest(t, router, http.MethodGet, "/admin/home", requestOptions{token: token})
	if home.Code != http.StatusOK || !strings.Contains(home.Body.String(), `"name":"admin"`) {
		t.Fatalf("home status = %d, body=%s", home.Code, home.Body.String())
	}

	id := doRequest(t, router, http.MethodGet, "/admin/change-password", requestOptions{token: token})
	if id.Code != http.StatusOK || !strings.Contains(id.Body.String(), `"userId":1`) {
		t.Fatalf("id status = %d, body=%s", id.Code, id.Body.String())
	}

	success := doRequest(t, router, http.MethodPost, "/admin/change-password", requestOptions{
		token: token,
		body:  `{"userId":"1","oldPassword":"OldPass1!","newPassword":"Np8#rT4w"}`,
	})
	if success.Code != http.StatusOK || !strings.Contains(success.Body.String(), `"message":"success"`) {
		t.Fatalf("success status = %d, body=%s", success.Code, success.Body.String())
	}

	admin.changeFn = func(context.Context, string, identity.ChangePasswordInput) error {
		return identity.ErrWrongPassword
	}
	wrong := doRequest(t, router, http.MethodPost, "/admin/change-password", requestOptions{
		token: token,
		body:  `{"userId":1,"oldPassword":"wrong","newPassword":"Np8#rT4w"}`,
	})
	if wrong.Code != http.StatusOK || !strings.Contains(wrong.Body.String(), "error_wrong_old_password") {
		t.Fatalf("wrong status = %d, body=%s", wrong.Code, wrong.Body.String())
	}

	invalidBody := doRequest(t, router, http.MethodPost, "/admin/change-password", requestOptions{
		token: token,
		body:  `{}`,
	})
	if invalidBody.Code != http.StatusOK || !strings.Contains(invalidBody.Body.String(), `"message":"error"`) {
		t.Fatalf("invalid status = %d, body=%s", invalidBody.Code, invalidBody.Body.String())
	}
}
