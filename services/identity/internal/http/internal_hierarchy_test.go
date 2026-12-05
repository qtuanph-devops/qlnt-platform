package httpapi_test

import (
	"context"
	"net/http"
	"testing"

	"golang.org/x/crypto/bcrypt"

	identity "github.com/qtuanph-devops/qlnt-platform/services/identity/internal/domain"
	httpapi "github.com/qtuanph-devops/qlnt-platform/services/identity/internal/http"
	"github.com/qtuanph-devops/qlnt-platform/services/identity/internal/security"
)

type actorActivation struct {
	id     int64
	active bool
}

type actorRepository struct {
	identity.Repository
	accounts    map[string]*identity.Account
	updates     map[int64]identity.AccountUpdate
	deleted     []int64
	activations []actorActivation
}

func (r *actorRepository) GetAccountByUsername(_ context.Context, name string) (*identity.Account, error) {
	account, ok := r.accounts[name]
	if !ok {
		return nil, identity.ErrNotFound
	}
	copied := *account
	return &copied, nil
}

func (r *actorRepository) GetAccountByID(_ context.Context, id int64) (*identity.Account, error) {
	for _, account := range r.accounts {
		if account.User.ID == id {
			copied := *account
			return &copied, nil
		}
	}
	return nil, identity.ErrNotFound
}

func (r *actorRepository) UpdateAccount(_ context.Context, id int64, input identity.AccountUpdate) (*identity.Account, error) {
	r.updates[id] = input
	for _, account := range r.accounts {
		if account.User.ID == id {
			return account, nil
		}
	}
	return nil, identity.ErrNotFound
}

func (r *actorRepository) DeleteAccount(_ context.Context, id int64) error {
	r.deleted = append(r.deleted, id)
	return nil
}

func (r *actorRepository) SetActivation(_ context.Context, id int64, active bool) error {
	r.activations = append(r.activations, actorActivation{id: id, active: active})
	return nil
}

func (r *actorRepository) NameExists(context.Context, string) (bool, error)  { return false, nil }
func (r *actorRepository) EmailExists(context.Context, string) (bool, error) { return false, nil }

type actorFixture struct {
	repository *actorRepository
	router     http.Handler
}

func newActorFixture(t *testing.T) *actorFixture {
	t.Helper()
	hasher, err := security.NewPasswordHasherWithCost(bcrypt.MinCost)
	if err != nil {
		t.Fatalf("hasher: %v", err)
	}
	accounts := make(map[string]*identity.Account)
	for _, account := range []*identity.Account{
		newActorAccount(1, "admin", identity.RoleAdmin),
		newActorAccount(2, "admin2", identity.RoleAdmin),
		newActorAccount(4, "admin3", identity.RoleAdmin),
		newActorAccount(3, "alice", identity.RoleUser),
	} {
		hash, err := hasher.Hash("OldPass1!")
		if err != nil {
			t.Fatalf("hash: %v", err)
		}
		account.User.PasswordHash = hash
		accounts[account.User.Name] = account
	}
	repository := &actorRepository{
		accounts: accounts,
		updates:  make(map[int64]identity.AccountUpdate),
	}
	issuer, err := security.NewJWTIssuer([]byte(testSecret), security.TokenTTL)
	if err != nil {
		t.Fatalf("issuer: %v", err)
	}
	service, err := identity.NewService(identity.Dependencies{
		Repository:      repository,
		Hasher:          hasher,
		Tokens:          issuer,
		Registrations:   ownershipRegistrationStore{},
		OTPs:            ownershipOTPStore{},
		Mailer:          ownershipMailer{},
		OTPGenerator:    security.NewOTPGenerator(),
		RegistrationIDs: security.NewRegistrationIDGenerator(),
	})
	if err != nil {
		t.Fatalf("service: %v", err)
	}
	return &actorFixture{
		repository: repository,
		router:     newTestRouter(t, httpapi.Services{Internal: service}),
	}
}

func newActorAccount(id int64, name, role string) *identity.Account {
	return &identity.Account{
		User: identity.User{
			ID:         id,
			Name:       name,
			Role:       role,
			Activation: true,
			ResidentID: &id,
		},
		Resident: &identity.Resident{
			ID:               id,
			FullName:         name,
			Email:            name + "@example.com",
			ApartmentNumbers: []string{},
		},
	}
}

func TestInternalActorHierarchy(t *testing.T) {
	cases := []struct {
		name           string
		method         string
		path           string
		actor          string
		body           string
		wantStatus     int
		wantUpdateID   int64
		wantDeleteID   int64
		wantActiveID   int64
		wantRole       string
		wantNoMutation bool
	}{
		{
			name: "non-super cannot edit super admin", method: http.MethodPut, path: "/internal/v1/users/1",
			actor: "admin2", body: `{"fullName":"Hacked"}`, wantStatus: http.StatusForbidden,
			wantNoMutation: true,
		},
		{
			name: "non-super cannot edit another admin", method: http.MethodPut, path: "/internal/v1/users/4",
			actor: "admin2", body: `{"fullName":"Hacked"}`, wantStatus: http.StatusForbidden,
			wantNoMutation: true,
		},
		{
			name: "non-super cannot edit self", method: http.MethodPut, path: "/internal/v1/users/2",
			actor: "admin2", body: `{"fullName":"Hacked"}`, wantStatus: http.StatusForbidden,
			wantNoMutation: true,
		},
		{
			name: "super can edit other admin", method: http.MethodPut, path: "/internal/v1/users/2",
			actor: "admin", body: `{"fullName":"Managed admin"}`, wantStatus: http.StatusOK,
			wantUpdateID: 2,
		},
		{
			name: "super cannot edit self", method: http.MethodPut, path: "/internal/v1/users/1",
			actor: "admin", body: `{"fullName":"Hacked"}`, wantStatus: http.StatusForbidden,
			wantNoMutation: true,
		},
		{
			name: "non-super can edit user", method: http.MethodPut, path: "/internal/v1/users/3",
			actor: "admin2", body: `{"fullName":"Alias"}`, wantStatus: http.StatusOK,
			wantUpdateID: 3,
		},
		{
			name: "non-super cannot promote user", method: http.MethodPut, path: "/internal/v1/users/3",
			actor: "admin2", body: `{"role":"ADMIN"}`, wantStatus: http.StatusForbidden,
			wantNoMutation: true,
		},
		{
			name: "super can promote user", method: http.MethodPut, path: "/internal/v1/users/3",
			actor: "admin", body: `{"role":"ADMIN"}`, wantStatus: http.StatusOK,
			wantUpdateID: 3, wantRole: identity.RoleAdmin,
		},
		{
			name: "non-super cannot delete super admin", method: http.MethodDelete, path: "/internal/v1/users/1",
			actor: "admin2", wantStatus: http.StatusForbidden, wantNoMutation: true,
		},
		{
			name: "non-super cannot delete another admin", method: http.MethodDelete, path: "/internal/v1/users/4",
			actor: "admin2", wantStatus: http.StatusForbidden, wantNoMutation: true,
		},
		{
			name: "super can delete other admin", method: http.MethodDelete, path: "/internal/v1/users/4",
			actor: "admin", wantStatus: http.StatusNoContent, wantDeleteID: 4,
		},
		{
			name: "non-super cannot deactivate super admin", method: http.MethodPost, path: "/internal/v1/users/1/deactivate",
			actor: "admin2", wantStatus: http.StatusForbidden, wantNoMutation: true,
		},
		{
			name: "super can deactivate other admin", method: http.MethodPost, path: "/internal/v1/users/2/deactivate",
			actor: "admin", wantStatus: http.StatusOK, wantActiveID: 2,
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			fixture := newActorFixture(t)
			options := internalMutationOptions(testCase.actor, requestOptions{body: testCase.body})
			recorder := doRequest(t, fixture.router, testCase.method, testCase.path, options)
			if recorder.Code != testCase.wantStatus {
				t.Fatalf("status = %d, body=%s", recorder.Code, recorder.Body.String())
			}
			if testCase.wantNoMutation {
				if len(fixture.repository.updates) != 0 || len(fixture.repository.deleted) != 0 || len(fixture.repository.activations) != 0 {
					t.Fatalf("forbidden mutation: updates=%v deleted=%v activations=%v",
						fixture.repository.updates, fixture.repository.deleted, fixture.repository.activations)
				}
				return
			}
			if testCase.wantUpdateID != 0 {
				update, ok := fixture.repository.updates[testCase.wantUpdateID]
				if !ok {
					t.Fatalf("update %d not recorded", testCase.wantUpdateID)
				}
				if testCase.wantRole != "" && (update.Role == nil || *update.Role != testCase.wantRole) {
					t.Fatalf("role = %v, want %s", update.Role, testCase.wantRole)
				}
			}
			if testCase.wantDeleteID != 0 {
				if len(fixture.repository.deleted) != 1 || fixture.repository.deleted[0] != testCase.wantDeleteID {
					t.Fatalf("deleted = %v", fixture.repository.deleted)
				}
			}
			if testCase.wantActiveID != 0 {
				if len(fixture.repository.activations) != 1 || fixture.repository.activations[0].id != testCase.wantActiveID {
					t.Fatalf("activations = %v", fixture.repository.activations)
				}
			}
		})
	}
}
