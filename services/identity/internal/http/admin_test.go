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

func TestAdminUsersRoleMatrix(t *testing.T) {
	admin := &fakeAdminService{
		createFn: func(context.Context, string, identity.CreateUserInput) (*identity.Account, error) {
			return nil, errors.New("not implemented")
		},
	}
	router := newTestRouter(t, httpapi.Services{Admin: admin})
	userToken := signToken(t, "alice", testRoleUser)
	adminToken := signToken(t, "admin", testRoleAdmin)

	endpoints := []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodGet, "/api/admin/users", ""},
		{http.MethodPost, "/api/admin/users/add", `{}`},
		{http.MethodPost, "/api/admin/users/delete/1", ""},
		{http.MethodPost, "/api/admin/users/deactivate/1", ""},
		{http.MethodPost, "/api/admin/users/edit/1", `{}`},
		{http.MethodGet, "/api/admin/users/edit/1", ""},
		{http.MethodPost, "/api/admin/users/activate/1", ""},
		{http.MethodGet, "/api/admin/users/resident-info/1", ""},
		{http.MethodPost, "/api/admin/users/batch/delete", `{"ids":[1]}`},
		{http.MethodPost, "/api/admin/users/batch/activate", `{"ids":[1]}`},
	}
	for _, endpoint := range endpoints {
		name := endpoint.method + " " + endpoint.path

		anonymous := doRequest(t, router, endpoint.method, endpoint.path, requestOptions{body: endpoint.body})
		if anonymous.Code != http.StatusUnauthorized {
			t.Fatalf("%s anonymous status = %d", name, anonymous.Code)
		}

		asUser := doRequest(t, router, endpoint.method, endpoint.path, requestOptions{
			token: userToken,
			body:  endpoint.body,
		})
		if asUser.Code != http.StatusForbidden {
			t.Fatalf("%s user status = %d, body=%s", name, asUser.Code, asUser.Body.String())
		}

		asAdmin := doRequest(t, router, endpoint.method, endpoint.path, requestOptions{
			token: adminToken,
			body:  endpoint.body,
		})
		if asAdmin.Code == http.StatusUnauthorized || asAdmin.Code == http.StatusForbidden {
			t.Fatalf("%s admin status = %d, body=%s", name, asAdmin.Code, asAdmin.Body.String())
		}
		if strings.Contains(asAdmin.Body.String(), "passwordHash") {
			t.Fatalf("%s leaked a password hash: %s", name, asAdmin.Body.String())
		}
	}
}

func TestAdminUserListShape(t *testing.T) {
	admin := &fakeAdminService{
		listFn: func(context.Context, string) ([]identity.UserSummary, error) {
			return []identity.UserSummary{
				{
					ID:               1,
					Name:             "admin",
					Role:             identity.RoleAdmin,
					Activation:       true,
					CanEdit:          false,
					FullName:         "Admin User",
					ApartmentNumbers: []string{},
				},
				{
					ID:               3,
					Name:             "alice",
					Role:             identity.RoleUser,
					Activation:       true,
					CanEdit:          true,
					FullName:         "Alice Nguyen",
					ApartmentNumbers: []string{"A101"},
					Email:            "alice@example.com",
					Phone:            strPtr("0901234567"),
					Age:              int64Ptr(30),
					Status:           strPtr(identity.StatusThuongTru),
				},
			}, nil
		},
	}
	router := newTestRouter(t, httpapi.Services{Admin: admin})
	recorder := doRequest(t, router, http.MethodGet, "/api/admin/users", requestOptions{
		token: signToken(t, "admin", testRoleAdmin),
	})
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", recorder.Code, recorder.Body.String())
	}
	var body []map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(body) != 2 {
		t.Fatalf("items = %d", len(body))
	}
	if body[0]["canEdit"] != false || body[1]["canEdit"] != true {
		t.Fatalf("canEdit = %v/%v", body[0]["canEdit"], body[1]["canEdit"])
	}
	if body[1]["fullName"] != "Alice Nguyen" || body[1]["email"] != "alice@example.com" {
		t.Fatalf("item = %v", body[1])
	}
	apartments, ok := body[1]["apartmentNumbers"].([]any)
	if !ok || len(apartments) != 1 || apartments[0] != "A101" {
		t.Fatalf("apartments = %v", body[1]["apartmentNumbers"])
	}
	if strings.Contains(recorder.Body.String(), "passwordHash") {
		t.Fatalf("response leaked a password hash: %s", recorder.Body.String())
	}
}

func TestAdminAddUser(t *testing.T) {
	var captured identity.CreateUserInput
	admin := &fakeAdminService{
		createFn: func(_ context.Context, actor string, input identity.CreateUserInput) (*identity.Account, error) {
			if actor != "admin" {
				t.Fatalf("actor = %q", actor)
			}
			captured = input
			return &identity.Account{}, nil
		},
	}
	router := newTestRouter(t, httpapi.Services{Admin: admin})
	token := signToken(t, "admin", testRoleAdmin)

	body := `{"name":"bob","password":"Xk9!mQ2z","role":"USER","fullName":"Bob Tran","phone":"0901234567","email":"bob@example.com","apartmentNumbers":["B202"],"status":"THUONGTRU"}`
	recorder := doRequest(t, router, http.MethodPost, "/api/admin/users/add", requestOptions{token: token, body: body})
	if recorder.Code != http.StatusOK || recorder.Body.String() != "User added successfully" {
		t.Fatalf("status = %d, body=%q", recorder.Code, recorder.Body.String())
	}
	if captured.Name != "bob" || captured.Email != "bob@example.com" || captured.FullName != "Bob Tran" {
		t.Fatalf("captured = %+v", captured)
	}
	if captured.Activation != nil {
		t.Fatalf("public admin create must leave activation nil, got %v", *captured.Activation)
	}
	if admin.lastActor != "admin" {
		t.Fatalf("add actor = %q", admin.lastActor)
	}

	admin.createFn = func(context.Context, string, identity.CreateUserInput) (*identity.Account, error) {
		return nil, identity.ValidationErrors{"name": "Name is required"}
	}
	invalid := doRequest(t, router, http.MethodPost, "/api/admin/users/add", requestOptions{token: token, body: `{}`})
	if invalid.Code != http.StatusBadRequest || !strings.Contains(invalid.Body.String(), `"name":"Name is required"`) {
		t.Fatalf("invalid status = %d, body=%s", invalid.Code, invalid.Body.String())
	}

	admin.createFn = func(context.Context, string, identity.CreateUserInput) (*identity.Account, error) {
		return nil, identity.ErrUsernameTaken
	}
	conflict := doRequest(t, router, http.MethodPost, "/api/admin/users/add", requestOptions{token: token, body: body})
	if conflict.Code != http.StatusBadRequest || !strings.Contains(conflict.Body.String(), "Name already exists") {
		t.Fatalf("conflict status = %d, body=%s", conflict.Code, conflict.Body.String())
	}
}

func TestAdminUserMutations(t *testing.T) {
	admin := &fakeAdminService{}
	router := newTestRouter(t, httpapi.Services{Admin: admin})
	token := signToken(t, "admin", testRoleAdmin)

	missing := doRequest(t, router, http.MethodPost, "/api/admin/users/delete/99", requestOptions{token: token})
	if missing.Code != http.StatusNotFound || missing.Body.String() != "User not found" {
		t.Fatalf("missing delete status = %d, body=%q", missing.Code, missing.Body.String())
	}

	admin.deleteFn = func(_ context.Context, actor string, id int64) error {
		if actor != "admin" || id != 3 {
			t.Fatalf("delete actor/id = %q/%d", actor, id)
		}
		return nil
	}
	deleted := doRequest(t, router, http.MethodPost, "/api/admin/users/delete/3", requestOptions{token: token})
	if deleted.Code != http.StatusOK || deleted.Body.String() != "success" {
		t.Fatalf("delete status = %d, body=%q", deleted.Code, deleted.Body.String())
	}

	var activation *bool
	admin.activateFn = func(_ context.Context, actor string, id int64, active bool) error {
		if actor != "admin" || id != 3 {
			t.Fatalf("activation actor/id = %q/%d", actor, id)
		}
		activation = &active
		return nil
	}
	activated := doRequest(t, router, http.MethodPost, "/api/admin/users/activate/3", requestOptions{token: token})
	if activated.Code != http.StatusOK || activation == nil || !*activation {
		t.Fatalf("activate status = %d, active = %v", activated.Code, activation)
	}
	deactivated := doRequest(t, router, http.MethodPost, "/api/admin/users/deactivate/3", requestOptions{token: token})
	if deactivated.Code != http.StatusOK || activation == nil || *activation {
		t.Fatalf("deactivate status = %d, active = %v", deactivated.Code, activation)
	}

	account := sampleAccount()
	admin.getIDFn = func(context.Context, int64) (*identity.Account, error) {
		return &account, nil
	}
	edit := doRequest(t, router, http.MethodGet, "/api/admin/users/edit/7", requestOptions{token: token})
	if edit.Code != http.StatusOK {
		t.Fatalf("edit get status = %d, body=%s", edit.Code, edit.Body.String())
	}
	var editBody struct {
		Resident struct {
			FullName         string   `json:"fullName"`
			Role             string   `json:"role"`
			ApartmentNumbers []string `json:"apartmentNumbers"`
			Status           *string  `json:"status"`
		} `json:"resident"`
	}
	if err := json.Unmarshal(edit.Body.Bytes(), &editBody); err != nil {
		t.Fatalf("decode edit: %v", err)
	}
	if editBody.Resident.FullName != "Alice Nguyen" || editBody.Resident.Role != identity.RoleUser {
		t.Fatalf("edit body = %+v", editBody)
	}
	if len(editBody.Resident.ApartmentNumbers) != 1 {
		t.Fatalf("edit apartments = %v", editBody.Resident.ApartmentNumbers)
	}

	var update identity.UpdateResidentInput
	admin.updateFn = func(_ context.Context, actor string, id int64, input identity.UpdateResidentInput) (*identity.Account, error) {
		if actor != "admin" || id != 7 {
			t.Fatalf("update actor/id = %q/%d", actor, id)
		}
		update = input
		return &account, nil
	}
	edited := doRequest(t, router, http.MethodPost, "/api/admin/users/edit/7", requestOptions{
		token: token,
		body:  `{"fullName":"Alice Updated","role":"USER","apartmentNumbers":[],"status":"TAMTRU"}`,
	})
	if edited.Code != http.StatusOK || edited.Body.String() != "updated" {
		t.Fatalf("edit post status = %d, body=%q", edited.Code, edited.Body.String())
	}
	if update.FullName == nil || *update.FullName != "Alice Updated" || update.ApartmentNumbers == nil || len(*update.ApartmentNumbers) != 0 {
		t.Fatalf("update input = %+v", update)
	}

	admin.updateFn = func(context.Context, string, int64, identity.UpdateResidentInput) (*identity.Account, error) {
		return nil, identity.ValidationErrors{"role": "Role must be ADMIN or USER"}
	}
	invalidEdit := doRequest(t, router, http.MethodPost, "/api/admin/users/edit/7", requestOptions{
		token: token,
		body:  `{"role":"ROOT"}`,
	})
	if invalidEdit.Code != http.StatusBadRequest || !strings.Contains(invalidEdit.Body.String(), `"errors"`) {
		t.Fatalf("invalid edit status = %d, body=%s", invalidEdit.Code, invalidEdit.Body.String())
	}

	admin.residentFn = func(context.Context, int64) (*identity.Resident, error) {
		return account.Resident, nil
	}
	info := doRequest(t, router, http.MethodGet, "/api/admin/users/resident-info/7", requestOptions{token: token})
	if info.Code != http.StatusOK || !strings.Contains(info.Body.String(), "Alice Nguyen") {
		t.Fatalf("resident info status = %d, body=%s", info.Code, info.Body.String())
	}
	if strings.Contains(info.Body.String(), "passwordHash") {
		t.Fatalf("resident info leaked a password hash: %s", info.Body.String())
	}
}

func TestAdminMutationForbiddenMapping(t *testing.T) {
	admin := &fakeAdminService{
		createFn: func(context.Context, string, identity.CreateUserInput) (*identity.Account, error) {
			return nil, identity.ErrForbidden
		},
		updateFn: func(context.Context, string, int64, identity.UpdateResidentInput) (*identity.Account, error) {
			return nil, identity.ErrForbidden
		},
		deleteFn: func(context.Context, string, int64) error {
			return identity.ErrForbidden
		},
		activateFn: func(context.Context, string, int64, bool) error {
			return identity.ErrForbidden
		},
		batchDelFn: func(context.Context, string, []int64) (identity.BatchDeleteResult, error) {
			return identity.BatchDeleteResult{}, identity.ErrForbidden
		},
		batchActFn: func(context.Context, string, []int64) (identity.BatchActivateResult, error) {
			return identity.BatchActivateResult{}, identity.ErrForbidden
		},
	}
	router := newTestRouter(t, httpapi.Services{Admin: admin})
	token := signToken(t, "admin", testRoleAdmin)

	cases := []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodPost, "/api/admin/users/add", `{}`},
		{http.MethodPost, "/api/admin/users/edit/1", `{"fullName":"X"}`},
		{http.MethodPost, "/api/admin/users/delete/1", ""},
		{http.MethodPost, "/api/admin/users/activate/1", ""},
		{http.MethodPost, "/api/admin/users/deactivate/1", ""},
		{http.MethodPost, "/api/admin/users/batch/delete", `{"ids":[1]}`},
		{http.MethodPost, "/api/admin/users/batch/activate", `{"ids":[1]}`},
	}
	for _, testCase := range cases {
		recorder := doRequest(t, router, testCase.method, testCase.path, requestOptions{token: token, body: testCase.body})
		if recorder.Code != http.StatusForbidden || !strings.Contains(recorder.Body.String(), `"error":"forbidden"`) {
			t.Fatalf("%s %s = %d %s", testCase.method, testCase.path, recorder.Code, recorder.Body.String())
		}
	}
}

func TestAdminBatchEndpoints(t *testing.T) {
	admin := &fakeAdminService{
		batchDelFn: func(_ context.Context, actor string, ids []int64) (identity.BatchDeleteResult, error) {
			if actor != "admin" {
				t.Fatalf("batch delete actor = %q", actor)
			}
			return identity.BatchDeleteResult{Success: false, DeletedCount: 1, FailedIDs: []int64{99}}, nil
		},
		batchActFn: func(_ context.Context, actor string, ids []int64) (identity.BatchActivateResult, error) {
			if actor != "admin" {
				t.Fatalf("batch activate actor = %q", actor)
			}
			return identity.BatchActivateResult{Success: true, ActivatedCount: 2, FailedIDs: []int64{}}, nil
		},
	}
	router := newTestRouter(t, httpapi.Services{Admin: admin})
	token := signToken(t, "admin", testRoleAdmin)

	empty := doRequest(t, router, http.MethodPost, "/api/admin/users/batch/delete", requestOptions{
		token: token,
		body:  `{"ids":[]}`,
	})
	if empty.Code != http.StatusBadRequest || !strings.Contains(empty.Body.String(), "No users selected") {
		t.Fatalf("empty status = %d, body=%s", empty.Code, empty.Body.String())
	}

	deleted := doRequest(t, router, http.MethodPost, "/api/admin/users/batch/delete", requestOptions{
		token: token,
		body:  `{"ids":[1,99]}`,
	})
	if deleted.Code != http.StatusOK || !strings.Contains(deleted.Body.String(), `"deletedCount":1`) ||
		!strings.Contains(deleted.Body.String(), `"failedIds":[99]`) {
		t.Fatalf("delete status = %d, body=%s", deleted.Code, deleted.Body.String())
	}

	activated := doRequest(t, router, http.MethodPost, "/api/admin/users/batch/activate", requestOptions{
		token: token,
		body:  `{"ids":[1,2]}`,
	})
	if activated.Code != http.StatusOK || !strings.Contains(activated.Body.String(), `"activatedCount":2`) ||
		!strings.Contains(activated.Body.String(), `"success":true`) {
		t.Fatalf("activate status = %d, body=%s", activated.Code, activated.Body.String())
	}
}
