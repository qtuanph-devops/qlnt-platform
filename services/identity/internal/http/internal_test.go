package httpapi_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	identity "github.com/qtuanph-devops/qlnt-platform/services/identity/internal/domain"
	httpapi "github.com/qtuanph-devops/qlnt-platform/services/identity/internal/http"
	"github.com/qtuanph-devops/qlnt-platform/services/identity/internal/http/handler"
)

func internalOptions(options requestOptions) requestOptions {
	if options.headers == nil {
		options.headers = make(map[string]string)
	}
	options.headers["X-Internal-Token"] = testInternalToken
	return options
}

func internalMutationOptions(actor string, options requestOptions) requestOptions {
	options = internalOptions(options)
	options.headers[handler.HeaderActorSubject] = actor
	return options
}

func TestInternalRoutesRequireToken(t *testing.T) {
	internal := &fakeInternalService{}
	router := newTestRouter(t, httpapi.Services{Internal: internal})

	for _, path := range []string{
		"/internal/v1/users/1",
		"/internal/v1/users",
		"/internal/v1/residents",
		"/internal/v1/residents/7",
	} {
		missing := doRequest(t, router, http.MethodGet, path, requestOptions{})
		if missing.Code != http.StatusUnauthorized {
			t.Fatalf("%s missing token status = %d", path, missing.Code)
		}
		wrong := doRequest(t, router, http.MethodGet, path, requestOptions{
			headers: map[string]string{"X-Internal-Token": "wrong"},
		})
		if wrong.Code != http.StatusUnauthorized {
			t.Fatalf("%s wrong token status = %d", path, wrong.Code)
		}
	}
}

func TestInternalUserEndpoints(t *testing.T) {
	account := sampleAccount()
	internal := &fakeInternalService{
		getIDFn: func(_ context.Context, id int64) (*identity.Account, error) {
			if id != 7 {
				t.Fatalf("id = %d", id)
			}
			return &account, nil
		},
		getNameFn: func(_ context.Context, name string) (*identity.Account, error) {
			if name != "alice" {
				t.Fatalf("name = %q", name)
			}
			return &account, nil
		},
		listFn: func(context.Context) ([]identity.Account, error) {
			return []identity.Account{account}, nil
		},
	}
	router := newTestRouter(t, httpapi.Services{Internal: internal})

	byID := doRequest(t, router, http.MethodGet, "/internal/v1/users/7", internalOptions(requestOptions{}))
	if byID.Code != http.StatusOK {
		t.Fatalf("by id status = %d, body=%s", byID.Code, byID.Body.String())
	}
	var body struct {
		ID         int64  `json:"id"`
		Name       string `json:"name"`
		Role       string `json:"role"`
		Activation bool   `json:"activation"`
		ResidentID *int64 `json:"residentId"`
		Resident   struct {
			FullName string `json:"fullName"`
			Email    string `json:"email"`
		} `json:"resident"`
	}
	if err := json.Unmarshal(byID.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.ID != 7 || body.Name != "alice" || body.ResidentID == nil || *body.ResidentID != 7 {
		t.Fatalf("body = %+v", body)
	}
	if body.Resident.FullName != "Alice Nguyen" || body.Resident.Email != "alice@example.com" {
		t.Fatalf("resident = %+v", body.Resident)
	}
	if strings.Contains(byID.Body.String(), "passwordHash") || strings.Contains(byID.Body.String(), "$2a$") {
		t.Fatalf("internal user leaked a password hash: %s", byID.Body.String())
	}

	byName := doRequest(t, router, http.MethodGet, "/internal/v1/users/by-username/alice", internalOptions(requestOptions{}))
	if byName.Code != http.StatusOK {
		t.Fatalf("by name status = %d, body=%s", byName.Code, byName.Body.String())
	}

	list := doRequest(t, router, http.MethodGet, "/internal/v1/users", internalOptions(requestOptions{}))
	if list.Code != http.StatusOK || !strings.Contains(list.Body.String(), `"name":"alice"`) {
		t.Fatalf("list status = %d, body=%s", list.Code, list.Body.String())
	}
}

func TestInternalUserWrites(t *testing.T) {
	var created identity.CreateUserInput
	var updated identity.UpdateUserInput
	internal := &fakeInternalService{
		createFn: func(_ context.Context, actor string, input identity.CreateUserInput) (*identity.Account, error) {
			if actor != "admin" {
				t.Fatalf("create actor = %q", actor)
			}
			created = input
			account := sampleAccount()
			return &account, nil
		},
		updateFn: func(_ context.Context, actor string, id int64, input identity.UpdateUserInput) (*identity.Account, error) {
			if actor != "admin" || id != 7 {
				t.Fatalf("update actor/id = %q/%d", actor, id)
			}
			updated = input
			account := sampleAccount()
			return &account, nil
		},
		deleteFn: func(_ context.Context, actor string, id int64) error {
			if actor != "admin" || id != 7 {
				t.Fatalf("delete actor/id = %q/%d", actor, id)
			}
			return nil
		},
		activateFn: func(_ context.Context, actor string, id int64, active bool) error {
			if actor != "admin" || id != 7 {
				t.Fatalf("activation actor/id = %q/%d", actor, id)
			}
			return nil
		},
	}
	router := newTestRouter(t, httpapi.Services{Internal: internal})

	create := doRequest(t, router, http.MethodPost, "/internal/v1/users", internalMutationOptions("admin", requestOptions{
		body: `{"name":"bob","password":"Xk9!mQ2z","role":"USER","activation":false,"fullName":"Bob Tran","phone":"0901234567","email":"bob@example.com","apartmentNumbers":["B202"],"status":"THUONGTRU"}`,
	}))
	if create.Code != http.StatusCreated {
		t.Fatalf("create status = %d, body=%s", create.Code, create.Body.String())
	}
	if created.Name != "bob" || created.Email != "bob@example.com" || len(created.ApartmentNumbers) != 1 {
		t.Fatalf("created = %+v", created)
	}
	if created.Activation == nil || *created.Activation {
		t.Fatalf("created activation = %v, want false", created.Activation)
	}

	update := doRequest(t, router, http.MethodPut, "/internal/v1/users/7", internalMutationOptions("admin", requestOptions{
		body: `{"fullName":"Alice Updated","activation":false,"apartmentNumbers":[]}`,
	}))
	if update.Code != http.StatusOK {
		t.Fatalf("update status = %d, body=%s", update.Code, update.Body.String())
	}
	if updated.FullName == nil || *updated.FullName != "Alice Updated" || updated.Activation == nil || *updated.Activation {
		t.Fatalf("updated = %+v", updated)
	}
	if updated.ApartmentNumbers == nil || len(*updated.ApartmentNumbers) != 0 {
		t.Fatalf("updated apartments = %v", updated.ApartmentNumbers)
	}

	deleted := doRequest(t, router, http.MethodDelete, "/internal/v1/users/7", internalMutationOptions("admin", requestOptions{}))
	if deleted.Code != http.StatusNoContent {
		t.Fatalf("delete status = %d", deleted.Code)
	}

	activate := doRequest(t, router, http.MethodPost, "/internal/v1/users/7/activate", internalMutationOptions("admin", requestOptions{}))
	if activate.Code != http.StatusOK || !strings.Contains(activate.Body.String(), `"activation":true`) {
		t.Fatalf("activate status = %d, body=%s", activate.Code, activate.Body.String())
	}
	deactivate := doRequest(t, router, http.MethodPost, "/internal/v1/users/7/deactivate", internalMutationOptions("admin", requestOptions{}))
	if deactivate.Code != http.StatusOK || !strings.Contains(deactivate.Body.String(), `"activation":false`) {
		t.Fatalf("deactivate status = %d, body=%s", deactivate.Code, deactivate.Body.String())
	}

	internal.createFn = func(context.Context, string, identity.CreateUserInput) (*identity.Account, error) {
		return nil, identity.ValidationErrors{"name": "Name is required"}
	}
	invalid := doRequest(t, router, http.MethodPost, "/internal/v1/users", internalMutationOptions("admin", requestOptions{body: `{}`}))
	if invalid.Code != http.StatusBadRequest || !strings.Contains(invalid.Body.String(), `"error"`) {
		t.Fatalf("invalid status = %d, body=%s", invalid.Code, invalid.Body.String())
	}

	internal.createFn = func(context.Context, string, identity.CreateUserInput) (*identity.Account, error) {
		return nil, identity.ErrUsernameTaken
	}
	conflict := doRequest(t, router, http.MethodPost, "/internal/v1/users", internalMutationOptions("admin", requestOptions{body: `{}`}))
	if conflict.Code != http.StatusConflict {
		t.Fatalf("conflict status = %d", conflict.Code)
	}

	internal.getIDFn = func(context.Context, int64) (*identity.Account, error) {
		return nil, identity.ErrNotFound
	}
	missing := doRequest(t, router, http.MethodGet, "/internal/v1/users/99", internalOptions(requestOptions{}))
	if missing.Code != http.StatusNotFound {
		t.Fatalf("missing status = %d", missing.Code)
	}
}

func TestInternalMutationsRequireActor(t *testing.T) {
	internal := &fakeInternalService{
		createFn: func(context.Context, string, identity.CreateUserInput) (*identity.Account, error) {
			t.Fatal("create must not reach the service without an actor")
			return nil, nil
		},
		updateFn: func(context.Context, string, int64, identity.UpdateUserInput) (*identity.Account, error) {
			t.Fatal("update must not reach the service without an actor")
			return nil, nil
		},
		deleteFn: func(context.Context, string, int64) error {
			t.Fatal("delete must not reach the service without an actor")
			return nil
		},
		activateFn: func(context.Context, string, int64, bool) error {
			t.Fatal("activation must not reach the service without an actor")
			return nil
		},
	}
	router := newTestRouter(t, httpapi.Services{Internal: internal})

	cases := []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodPost, "/internal/v1/users", `{}`},
		{http.MethodPut, "/internal/v1/users/1", `{}`},
		{http.MethodDelete, "/internal/v1/users/1", ""},
		{http.MethodPost, "/internal/v1/users/1/activate", ""},
		{http.MethodPost, "/internal/v1/users/1/deactivate", ""},
	}
	for _, testCase := range cases {
		for name, headers := range map[string]map[string]string{
			"missing": nil,
			"blank":   {handler.HeaderActorSubject: "   "},
		} {
			options := requestOptions{body: testCase.body, headers: headers}
			recorder := doRequest(t, router, testCase.method, testCase.path, internalOptions(options))
			if recorder.Code != http.StatusForbidden || !strings.Contains(recorder.Body.String(), `"error":"forbidden"`) {
				t.Fatalf("%s %s %s actor = %d %s", name, testCase.method, testCase.path, recorder.Code, recorder.Body.String())
			}
		}
	}
}

func TestInternalResidentEndpoints(t *testing.T) {
	account := sampleAccount()
	internal := &fakeInternalService{
		residentFn: func(_ context.Context, id int64) (*identity.Resident, error) {
			if id != 7 {
				t.Fatalf("resident id = %d", id)
			}
			return account.Resident, nil
		},
		userResFn: func(_ context.Context, userID int64) (*identity.Resident, error) {
			if userID != 7 {
				t.Fatalf("user id = %d", userID)
			}
			return account.Resident, nil
		},
		listResFn: func(_ context.Context, filter identity.ResidentFilter) ([]identity.ResidentWithUser, error) {
			return []identity.ResidentWithUser{{
				Resident:   *account.Resident,
				Username:   strPtr("alice"),
				Activation: boolPtr(true),
			}}, nil
		},
		batchResFn: func(_ context.Context, ids []int64) ([]identity.Resident, error) {
			if len(ids) == 0 {
				return make([]identity.Resident, 0), nil
			}
			return []identity.Resident{*account.Resident}, nil
		},
	}
	router := newTestRouter(t, httpapi.Services{Internal: internal})

	byID := doRequest(t, router, http.MethodGet, "/internal/v1/residents/7", internalOptions(requestOptions{}))
	if byID.Code != http.StatusOK || !strings.Contains(byID.Body.String(), "Alice Nguyen") {
		t.Fatalf("resident status = %d, body=%s", byID.Code, byID.Body.String())
	}
	if strings.Contains(byID.Body.String(), "passwordHash") {
		t.Fatalf("resident leaked a password hash: %s", byID.Body.String())
	}

	byUser := doRequest(t, router, http.MethodGet, "/internal/v1/residents/by-user/7", internalOptions(requestOptions{}))
	if byUser.Code != http.StatusOK {
		t.Fatalf("resident by user status = %d, body=%s", byUser.Code, byUser.Body.String())
	}

	list := doRequest(t, router, http.MethodGet,
		"/internal/v1/residents?fullName=ali&username=alice&role=USER&status=THUONGTRU&filterLogic=or&activation=true",
		internalOptions(requestOptions{}))
	if list.Code != http.StatusOK {
		t.Fatalf("list status = %d, body=%s", list.Code, list.Body.String())
	}
	filter := internal.lastFilter
	if filter.FullName != "ali" || filter.Username != "alice" || filter.Role != "USER" ||
		filter.Status != "THUONGTRU" || filter.Logic != "OR" || filter.Activation == nil || !*filter.Activation {
		t.Fatalf("filter = %+v", filter)
	}
	if !strings.Contains(list.Body.String(), `"username":"alice"`) || !strings.Contains(list.Body.String(), `"activation":true`) {
		t.Fatalf("list body = %s", list.Body.String())
	}

	invalidLogic := doRequest(t, router, http.MethodGet, "/internal/v1/residents?filterLogic=XOR", internalOptions(requestOptions{}))
	if invalidLogic.Code != http.StatusBadRequest {
		t.Fatalf("invalid logic status = %d", invalidLogic.Code)
	}
	invalidActivation := doRequest(t, router, http.MethodGet, "/internal/v1/residents?activation=maybe", internalOptions(requestOptions{}))
	if invalidActivation.Code != http.StatusBadRequest {
		t.Fatalf("invalid activation status = %d", invalidActivation.Code)
	}

	emptyBatch := doRequest(t, router, http.MethodPost, "/internal/v1/residents/batch-get", internalOptions(requestOptions{
		body: `{"ids":[]}`,
	}))
	if emptyBatch.Code != http.StatusOK || strings.TrimSpace(emptyBatch.Body.String()) != "[]" {
		t.Fatalf("empty batch status = %d, body=%s", emptyBatch.Code, emptyBatch.Body.String())
	}

	batch := doRequest(t, router, http.MethodPost, "/internal/v1/residents/batch-get", internalOptions(requestOptions{
		body: `{"ids":[7,8]}`,
	}))
	if batch.Code != http.StatusOK || len(internal.lastBatch) != 2 {
		t.Fatalf("batch status = %d, ids = %v", batch.Code, internal.lastBatch)
	}

	internal.userResFn = func(context.Context, int64) (*identity.Resident, error) {
		return nil, identity.ErrNotFound
	}
	missing := doRequest(t, router, http.MethodGet, "/internal/v1/residents/by-user/99", internalOptions(requestOptions{}))
	if missing.Code != http.StatusNotFound {
		t.Fatalf("missing status = %d", missing.Code)
	}
}

func boolPtr(value bool) *bool {
	return &value
}
