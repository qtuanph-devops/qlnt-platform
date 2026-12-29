package httpapi_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	identity "github.com/qtuanph-devops/qlnt-platform/services/identity/internal/domain"
	httpapi "github.com/qtuanph-devops/qlnt-platform/services/identity/internal/http"
	"github.com/qtuanph-devops/qlnt-platform/services/identity/internal/security"
)

// ownershipRepository is a focused in-memory repository for the
// change-password ownership test. Other repository methods are unused.
type ownershipRepository struct {
	identity.Repository
	accounts map[string]*identity.Account
	updates  map[int64]identity.AccountUpdate
}

func (r *ownershipRepository) GetAccountByUsername(_ context.Context, name string) (*identity.Account, error) {
	account, ok := r.accounts[name]
	if !ok {
		return nil, identity.ErrNotFound
	}
	copied := *account
	return &copied, nil
}

func (r *ownershipRepository) UpdateAccount(_ context.Context, id int64, input identity.AccountUpdate) (*identity.Account, error) {
	r.updates[id] = input
	for _, account := range r.accounts {
		if account.User.ID != id {
			continue
		}
		if input.PasswordHash != nil {
			account.User.PasswordHash = *input.PasswordHash
		}
		return account, nil
	}
	return nil, identity.ErrNotFound
}

type ownershipRegistrationStore struct{}

func (ownershipRegistrationStore) Save(context.Context, string, identity.RegistrationSession, time.Duration) error {
	return nil
}
func (ownershipRegistrationStore) Get(context.Context, string) (identity.RegistrationSession, error) {
	return identity.RegistrationSession{}, identity.ErrNotFound
}
func (ownershipRegistrationStore) Delete(context.Context, string) error { return nil }

type ownershipOTPStore struct{}

func (ownershipOTPStore) Save(context.Context, string, string, time.Duration) error { return nil }
func (ownershipOTPStore) Get(context.Context, string) (string, error) {
	return "", identity.ErrNotFound
}
func (ownershipOTPStore) Delete(context.Context, string) error { return nil }
func (ownershipOTPStore) IncrementAttempts(context.Context, string, time.Duration) (int64, error) {
	return 0, nil
}
func (ownershipOTPStore) IncrementVerifyAttempts(context.Context, string, time.Duration) (int64, error) {
	return 0, nil
}
func (ownershipOTPStore) ClearVerifyAttempts(context.Context, string) error { return nil }
func (ownershipOTPStore) IncrementForgotAttempts(context.Context, string, time.Duration) (int64, error) {
	return 0, nil
}
func (ownershipOTPStore) Consume(context.Context, string, string) (bool, error) {
	return false, nil
}

type ownershipMailer struct{}

func (ownershipMailer) SendOTP(context.Context, string, string) error { return nil }

func TestChangePasswordCannotTargetAnotherUser(t *testing.T) {
	hasher, err := security.NewPasswordHasherWithCost(bcrypt.MinCost)
	if err != nil {
		t.Fatalf("hasher: %v", err)
	}
	aliceHash, err := hasher.Hash("OldPass1!")
	if err != nil {
		t.Fatalf("hash alice: %v", err)
	}
	bobHash, err := hasher.Hash("BobPass1!")
	if err != nil {
		t.Fatalf("hash bob: %v", err)
	}
	adminHash, err := hasher.Hash("RootPass1!")
	if err != nil {
		t.Fatalf("hash admin: %v", err)
	}
	aliceResidentID, bobResidentID := int64(7), int64(8)
	repository := &ownershipRepository{
		accounts: map[string]*identity.Account{
			"alice": {
				User: identity.User{
					ID:           7,
					Name:         "alice",
					PasswordHash: aliceHash,
					Role:         identity.RoleUser,
					Activation:   true,
					ResidentID:   &aliceResidentID,
				},
			},
			"bob": {
				User: identity.User{
					ID:           8,
					Name:         "bob",
					PasswordHash: bobHash,
					Role:         identity.RoleUser,
					Activation:   true,
					ResidentID:   &bobResidentID,
				},
			},
			"root": {
				User: identity.User{
					ID:           9,
					Name:         "root",
					PasswordHash: adminHash,
					Role:         identity.RoleAdmin,
					Activation:   true,
				},
			},
		},
		updates: make(map[int64]identity.AccountUpdate),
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
	router := newTestRouter(t, httpapi.Services{User: service, Admin: service})

	aliceToken := signToken(t, "alice", testRoleUser)
	bobToken := signToken(t, "bob", testRoleUser)
	adminToken := signToken(t, "root", testRoleAdmin)
	const newPassword = "Np8#rT4w"

	// Alice cannot change Bob's password through the user endpoint.
	crossUser := doRequest(t, router, http.MethodPost, "/api/user/change-password", requestOptions{
		token: aliceToken,
		body:  `{"userId":8,"oldPassword":"OldPass1!","newPassword":"Np8#rT4w"}`,
	})
	if crossUser.Code != http.StatusForbidden || !strings.Contains(crossUser.Body.String(), `"error":"forbidden"`) {
		t.Fatalf("cross-user status = %d, body=%s", crossUser.Code, crossUser.Body.String())
	}
	if _, updated := repository.updates[8]; updated {
		t.Fatal("Bob's password was updated by Alice")
	}

	// The admin endpoint derives identity from the token as well.
	crossAdmin := doRequest(t, router, http.MethodPost, "/admin/change-password", requestOptions{
		token: adminToken,
		body:  `{"userId":8,"oldPassword":"RootPass1!","newPassword":"Np8#rT4w"}`,
	})
	if crossAdmin.Code != http.StatusOK || !strings.Contains(crossAdmin.Body.String(), `"message":"error_forbidden"`) {
		t.Fatalf("cross-admin status = %d, body=%s", crossAdmin.Code, crossAdmin.Body.String())
	}
	if _, updated := repository.updates[8]; updated {
		t.Fatal("Bob's password was updated through the admin endpoint")
	}

	// Bob cannot use Alice's ID either.
	crossBob := doRequest(t, router, http.MethodPost, "/api/user/change-password", requestOptions{
		token: bobToken,
		body:  `{"userId":7,"oldPassword":"BobPass1!","newPassword":"Np8#rT4w"}`,
	})
	if crossBob.Code != http.StatusForbidden {
		t.Fatalf("bob cross-user status = %d", crossBob.Code)
	}

	// The owner succeeds and the stored hash is the new password.
	owner := doRequest(t, router, http.MethodPost, "/api/user/change-password", requestOptions{
		token: aliceToken,
		body:  `{"userId":7,"oldPassword":"OldPass1!","newPassword":"Np8#rT4w"}`,
	})
	if owner.Code != http.StatusOK {
		t.Fatalf("owner status = %d, body=%s", owner.Code, owner.Body.String())
	}
	update, ok := repository.updates[7]
	if !ok || update.PasswordHash == nil || !hasher.Verify(*update.PasswordHash, newPassword) {
		t.Fatalf("owner update = %+v", update)
	}

	// The admin route succeeds for the authenticated owner only.
	adminOwner := doRequest(t, router, http.MethodPost, "/admin/change-password", requestOptions{
		token: adminToken,
		body:  `{"userId":"9","oldPassword":"RootPass1!","newPassword":"Tq5$vL8n"}`,
	})
	if adminOwner.Code != http.StatusOK || !strings.Contains(adminOwner.Body.String(), `"message":"success"`) {
		t.Fatalf("admin owner status = %d, body=%s", adminOwner.Code, adminOwner.Body.String())
	}
	adminUpdate := repository.updates[9]
	if adminUpdate.PasswordHash == nil || !hasher.Verify(*adminUpdate.PasswordHash, "Tq5$vL8n") {
		t.Fatalf("admin owner update = %+v", adminUpdate)
	}

	// A missing body ID is still a mismatch, not an implicit owner change.
	missingID := doRequest(t, router, http.MethodPost, "/api/user/change-password", requestOptions{
		token: aliceToken,
		body:  `{"oldPassword":"Np8#rT4w","newPassword":"Xk9!mQ2z"}`,
	})
	if missingID.Code != http.StatusForbidden {
		t.Fatalf("missing id status = %d, body=%s", missingID.Code, missingID.Body.String())
	}

	for name, body := range map[string]string{
		"cross user":  crossUser.Body.String(),
		"cross admin": crossAdmin.Body.String(),
		"owner":       owner.Body.String(),
		"admin owner": adminOwner.Body.String(),
	} {
		if strings.Contains(body, "passwordHash") || strings.Contains(body, "$2a$") {
			t.Fatalf("%s response leaked a password hash: %s", name, body)
		}
	}
}
