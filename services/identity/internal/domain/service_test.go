package identity_test

import (
	"context"
	"errors"
	"testing"
	"time"

	identity "github.com/qtuanph-devops/qlnt-platform/services/identity/internal/domain"
)

func TestLogin(t *testing.T) {
	harness := newHarness()
	account := accountFixture(7, "alice", identity.RoleAdmin, "alice@example.com")
	harness.repo.getByNameFn = func(_ context.Context, name string) (*identity.Account, error) {
		if name == "alice" {
			return &account, nil
		}
		return nil, identity.ErrNotFound
	}

	token, err := harness.service.Login(context.Background(), "alice", "OldPass1!")
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	if token != "token:alice" {
		t.Fatalf("token = %q", token)
	}
	if harness.tokens.role != identity.RoleAdmin {
		t.Fatalf("role = %q", harness.tokens.role)
	}

	if _, err := harness.service.Login(context.Background(), "alice", "wrong"); !errors.Is(err, identity.ErrInvalidCredentials) {
		t.Fatalf("wrong password error = %v", err)
	}
	if _, err := harness.service.Login(context.Background(), "missing", "OldPass1!"); !errors.Is(err, identity.ErrInvalidCredentials) {
		t.Fatalf("missing user error = %v", err)
	}

	inactive := account
	inactive.User.Activation = false
	harness.repo.getByNameFn = func(context.Context, string) (*identity.Account, error) {
		return &inactive, nil
	}
	if _, err := harness.service.Login(context.Background(), "alice", "OldPass1!"); !errors.Is(err, identity.ErrInvalidCredentials) {
		t.Fatalf("inactive error = %v", err)
	}

	// Unknown usernames must run a dummy bcrypt comparison, not return early.
	harness.repo.getByNameFn = func(context.Context, string) (*identity.Account, error) {
		return nil, identity.ErrNotFound
	}
	before := len(harness.hasher.verificationHashes())
	if _, err := harness.service.Login(context.Background(), "ghost", "OldPass1!"); !errors.Is(err, identity.ErrInvalidCredentials) {
		t.Fatalf("unknown user error = %v", err)
	}
	calls := harness.hasher.verificationHashes()[before:]
	foundDummy := false
	for _, hash := range calls {
		if hash == "hash(identity-login-dummy-password)" {
			foundDummy = true
		}
	}
	if !foundDummy {
		t.Fatalf("unknown login did not verify the dummy hash: %v", calls)
	}

	// Email login (case-insensitive) should fall back to GetAccountByEmail.
	harness.repo.getByEmailFn = func(_ context.Context, email string) (*identity.Account, error) {
		if email == "alice@example.com" {
			return &account, nil
		}
		return nil, identity.ErrNotFound
	}
	emailToken, err := harness.service.Login(context.Background(), "ALICE@Example.COM", "OldPass1!")
	if err != nil {
		t.Fatalf("email login: %v", err)
	}
	if emailToken != "token:alice" {
		t.Fatalf("email token = %q", emailToken)
	}
}

func TestRegistrationSessionFlow(t *testing.T) {
	harness := newHarness()
	var created identity.NewAccount
	harness.repo.createFn = func(_ context.Context, input identity.NewAccount) (*identity.Account, error) {
		created = input
		return &identity.Account{}, nil
	}
	ctx := context.Background()

	registrationID, err := harness.service.StartRegistration(ctx, validRegistrationInput())
	if err != nil {
		t.Fatalf("start registration: %v", err)
	}
	if registrationID != "registration-id" {
		t.Fatalf("registration id = %q", registrationID)
	}

	session, ok := harness.registrations.sessions[registrationID]
	if !ok {
		t.Fatal("registration session was not stored")
	}
	if harness.registrations.ttls[registrationID] != identity.RegistrationTTL {
		t.Fatalf("registration ttl = %v", harness.registrations.ttls[registrationID])
	}
	if session.PasswordHash != "hash(Xk9!mQ2z)" {
		t.Fatalf("session password hash = %q", session.PasswordHash)
	}
	if session.Email != "alice@example.com" {
		t.Fatalf("session email = %q", session.Email)
	}
	if len(session.ApartmentNumbers) != 1 || session.ApartmentNumbers[0] != "A101" {
		t.Fatalf("session apartments = %v", session.ApartmentNumbers)
	}

	if err := harness.service.SendRegistrationOTP(ctx, registrationID); err != nil {
		t.Fatalf("send otp: %v", err)
	}
	if len(harness.mailer.sent) != 1 || harness.mailer.sent[0].otp != "123456" {
		t.Fatalf("sent mail = %+v", harness.mailer.sent)
	}
	if harness.otps.hashes["alice@example.com"] != "hash(123456)" {
		t.Fatalf("stored otp hash = %q", harness.otps.hashes["alice@example.com"])
	}
	if harness.otps.ttls["alice@example.com"] != identity.OTPTTL {
		t.Fatalf("otp ttl = %v", harness.otps.ttls["alice@example.com"])
	}

	for send := 2; send <= identity.MaxOTPSends; send++ {
		if err := harness.service.SendRegistrationOTP(ctx, registrationID); err != nil {
			t.Fatalf("send %d: %v", send, err)
		}
	}
	if err := harness.service.SendRegistrationOTP(ctx, registrationID); !errors.Is(err, identity.ErrOTPTooManyRequests) {
		t.Fatalf("fourth send error = %v", err)
	}
	if len(harness.mailer.sent) != identity.MaxOTPSends {
		t.Fatalf("mail count = %d", len(harness.mailer.sent))
	}

	if err := harness.service.VerifyRegistrationOTP(ctx, registrationID, "000000"); !errors.Is(err, identity.ErrOTPInvalid) {
		t.Fatalf("wrong otp error = %v", err)
	}
	if created.Name != "" {
		t.Fatal("account created before a valid OTP")
	}

	if err := harness.service.VerifyRegistrationOTP(ctx, registrationID, "123456"); err != nil {
		t.Fatalf("verify otp: %v", err)
	}
	if created.Name != "alice" || created.Email != "alice@example.com" {
		t.Fatalf("created account = %+v", created)
	}
	if created.PasswordHash != session.PasswordHash {
		t.Fatalf("created password hash = %q", created.PasswordHash)
	}
	if created.Role != identity.RoleUser || !created.Activation {
		t.Fatalf("created role/activation = %q/%v", created.Role, created.Activation)
	}
	if created.DateCreated != "05/12/2026" {
		t.Fatalf("date created = %q", created.DateCreated)
	}
	if _, exists := harness.otps.hashes["alice@example.com"]; exists {
		t.Fatal("otp was not deleted")
	}
	if _, exists := harness.registrations.sessions[registrationID]; exists {
		t.Fatal("registration session was not deleted")
	}
	if err := harness.service.VerifyRegistrationOTP(ctx, registrationID, "123456"); !errors.Is(err, identity.ErrSessionExpired) {
		t.Fatalf("replay error = %v", err)
	}
}

func TestRegistrationSessionExpired(t *testing.T) {
	harness := newHarness()
	ctx := context.Background()

	if err := harness.service.SendRegistrationOTP(ctx, "missing"); !errors.Is(err, identity.ErrSessionExpired) {
		t.Fatalf("missing session error = %v", err)
	}

	harness.registrations.sessions["old"] = identity.RegistrationSession{
		Name:         "alice",
		PasswordHash: "hash(Xk9!mQ2z)",
		Email:        "alice@example.com",
		CreatedAt:    testNow.Add(-identity.RegistrationTTL - time.Minute),
	}
	if err := harness.service.VerifyRegistrationOTP(ctx, "old", "123456"); !errors.Is(err, identity.ErrSessionExpired) {
		t.Fatalf("expired session error = %v", err)
	}
	if _, exists := harness.registrations.sessions["old"]; exists {
		t.Fatal("expired session was not deleted")
	}
}

func TestForgotPasswordAndReset(t *testing.T) {
	harness := newHarness()
	account := accountFixture(7, "alice", identity.RoleUser, "alice@example.com")
	harness.repo.getByNameFn = func(_ context.Context, name string) (*identity.Account, error) {
		if name == "alice" {
			return &account, nil
		}
		return nil, identity.ErrNotFound
	}
	var updated identity.AccountUpdate
	harness.repo.updateFn = func(_ context.Context, id int64, input identity.AccountUpdate) (*identity.Account, error) {
		if id != 7 {
			t.Fatalf("updated id = %d", id)
		}
		updated = input
		return &account, nil
	}
	ctx := context.Background()

	if err := harness.service.ForgotPassword(ctx, "alice"); err != nil {
		t.Fatalf("forgot password: %v", err)
	}
	if len(harness.mailer.sent) != 1 || harness.mailer.sent[0].to != "alice@example.com" {
		t.Fatalf("mail = %+v", harness.mailer.sent)
	}

	if err := harness.service.ForgotPassword(ctx, "bob"); !errors.Is(err, identity.ErrNotFound) {
		t.Fatalf("unknown forgot password error = %v", err)
	}

	err := harness.service.ResetPassword(ctx, identity.ResetPasswordInput{
		Username:    "alice",
		Email:       "wrong@example.com",
		OTP:         "123456",
		NewPassword: "Np8#rT4w",
	})
	if !errors.Is(err, identity.ErrOTPInvalid) {
		t.Fatalf("wrong email error = %v", err)
	}
	if updated.PasswordHash != nil {
		t.Fatal("password changed with the wrong email")
	}

	err = harness.service.ResetPassword(ctx, identity.ResetPasswordInput{
		Username:    "alice",
		Email:       "alice@example.com",
		OTP:         "123456",
		NewPassword: "weak",
	})
	var policy *identity.PasswordPolicyError
	if !errors.As(err, &policy) {
		t.Fatalf("weak password error = %v", err)
	}

	err = harness.service.ResetPassword(ctx, identity.ResetPasswordInput{
		Username:    "alice",
		Email:       "ALICE@example.com",
		OTP:         "123456",
		NewPassword: "Np8#rT4w",
	})
	if err != nil {
		t.Fatalf("reset password: %v", err)
	}
	if updated.PasswordHash == nil || *updated.PasswordHash != "hash(Np8#rT4w)" {
		t.Fatalf("updated hash = %v", updated.PasswordHash)
	}
	if _, exists := harness.otps.hashes["alice@example.com"]; exists {
		t.Fatal("reset otp was not deleted")
	}
}

func TestCreateUserValidationAndNormalization(t *testing.T) {
	harness := newHarness()
	ctx := context.Background()
	input := identity.CreateUserInput{
		Name:             " bob ",
		Password:         "Xk9!mQ2z",
		FullName:         " Bob Tran ",
		Age:              int64Ptr(22),
		Phone:            "0901234567",
		Email:            "Bob@Example.com",
		ApartmentNumbers: []string{" B202 ", "B202"},
	}

	harness.repo.nameExistsFn = func(context.Context, string) (bool, error) { return true, nil }
	_, err := harness.service.CreateUser(ctx, input)
	if !isValidationError(err, "name", "already exists") {
		t.Fatalf("duplicate name error = %v", err)
	}

	harness.repo.nameExistsFn = func(context.Context, string) (bool, error) { return false, nil }
	invalidRole := input
	invalidRole.Role = "admin"
	if _, err := harness.service.CreateUser(ctx, invalidRole); !isValidationError(err, "role", "ADMIN or USER") {
		t.Fatalf("invalid role error = %v", err)
	}

	var created identity.NewAccount
	harness.repo.createFn = func(_ context.Context, newAccount identity.NewAccount) (*identity.Account, error) {
		created = newAccount
		return &identity.Account{}, nil
	}
	if _, err := harness.service.CreateUser(ctx, input); err != nil {
		t.Fatalf("create user: %v", err)
	}
	if created.Name != "bob" || created.FullName != "Bob Tran" {
		t.Fatalf("created name = %q/%q", created.Name, created.FullName)
	}
	if created.Email != "bob@example.com" {
		t.Fatalf("created email = %q", created.Email)
	}
	if created.Role != identity.RoleUser {
		t.Fatalf("created role = %q", created.Role)
	}
	if created.PasswordHash != "hash(Xk9!mQ2z)" {
		t.Fatalf("created hash = %q", created.PasswordHash)
	}
	if created.Phone == nil || *created.Phone != "0901234567" {
		t.Fatalf("created phone = %v", created.Phone)
	}
	if len(created.ApartmentNumbers) != 1 || created.ApartmentNumbers[0] != "B202" {
		t.Fatalf("created apartments = %v", created.ApartmentNumbers)
	}
}

func TestCreateUserActivationDefault(t *testing.T) {
	ctx := context.Background()

	run := func(t *testing.T, activation *bool, want bool) {
		harness := newHarness()
		var created identity.NewAccount
		harness.repo.createFn = func(_ context.Context, input identity.NewAccount) (*identity.Account, error) {
			created = input
			return &identity.Account{}, nil
		}
		_, err := harness.service.CreateUser(ctx, identity.CreateUserInput{
			Name:       "bob",
			Password:   "Xk9!mQ2z",
			Role:       identity.RoleUser,
			Activation: activation,
			FullName:   "Bob Tran",
			Phone:      "0901234567",
			Email:      "bob@example.com",
		})
		if err != nil {
			t.Fatalf("create user: %v", err)
		}
		if created.Activation != want {
			t.Fatalf("activation = %v, want %v", created.Activation, want)
		}
	}

	t.Run("nil defaults active", func(t *testing.T) {
		run(t, nil, true)
	})
	t.Run("explicit false creates inactive", func(t *testing.T) {
		inactive := false
		run(t, &inactive, false)
	})
	t.Run("explicit true creates active", func(t *testing.T) {
		active := true
		run(t, &active, true)
	})
}

func TestChangePassword(t *testing.T) {
	harness := newHarness()
	account := accountFixture(7, "alice", identity.RoleUser, "alice@example.com")
	harness.repo.getByNameFn = func(context.Context, string) (*identity.Account, error) {
		return &account, nil
	}
	var updated identity.AccountUpdate
	harness.repo.updateFn = func(_ context.Context, id int64, input identity.AccountUpdate) (*identity.Account, error) {
		updated = input
		return &account, nil
	}
	ctx := context.Background()

	err := harness.service.ChangePassword(ctx, "alice", identity.ChangePasswordInput{
		UserID:      8,
		OldPassword: "OldPass1!",
		NewPassword: "Np8#rT4w",
	})
	if !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("wrong owner error = %v", err)
	}

	err = harness.service.ChangePassword(ctx, "alice", identity.ChangePasswordInput{
		UserID:      7,
		OldPassword: "wrong",
		NewPassword: "Np8#rT4w",
	})
	if !errors.Is(err, identity.ErrWrongPassword) {
		t.Fatalf("wrong old password error = %v", err)
	}

	err = harness.service.ChangePassword(ctx, "alice", identity.ChangePasswordInput{
		UserID:      7,
		OldPassword: "OldPass1!",
		NewPassword: "weak",
	})
	var policy *identity.PasswordPolicyError
	if !errors.As(err, &policy) {
		t.Fatalf("weak new password error = %v", err)
	}

	if err := harness.service.ChangePassword(ctx, "alice", identity.ChangePasswordInput{
		UserID:      7,
		OldPassword: "OldPass1!",
		NewPassword: "Np8#rT4w",
	}); err != nil {
		t.Fatalf("change password: %v", err)
	}
	if updated.PasswordHash == nil || *updated.PasswordHash != "hash(Np8#rT4w)" {
		t.Fatalf("updated hash = %v", updated.PasswordHash)
	}
}

func TestEnsureAdmin(t *testing.T) {
	harness := newHarness()
	var created identity.NewAccount
	harness.repo.ensureAdminFn = func(_ context.Context, input identity.NewAccount) (bool, error) {
		created = input
		return true, nil
	}

	inserted, err := harness.service.EnsureAdmin(context.Background(), "AdminPass1!")
	if err != nil || !inserted {
		t.Fatalf("ensure admin = %v/%v", inserted, err)
	}
	if created.Name != "admin" || created.Role != identity.RoleAdmin || !created.Activation {
		t.Fatalf("admin account = %+v", created)
	}
	if created.PasswordHash != "hash(AdminPass1!)" {
		t.Fatalf("admin hash = %q", created.PasswordHash)
	}
	if created.Email != "admin@gmail.com" || created.FullName != "Admin User" {
		t.Fatalf("admin resident = %+v", created)
	}

	if _, err := harness.service.EnsureAdmin(context.Background(), ""); err == nil {
		t.Fatal("empty admin password accepted")
	}
}

func TestListResidentsNormalizesFilter(t *testing.T) {
	harness := newHarness()
	var captured identity.ResidentFilter
	harness.repo.listResidentsFn = func(_ context.Context, filter identity.ResidentFilter) ([]identity.ResidentWithUser, error) {
		captured = filter
		return make([]identity.ResidentWithUser, 0), nil
	}

	if _, err := harness.service.ListResidents(context.Background(), identity.ResidentFilter{Logic: " or "}); err != nil {
		t.Fatalf("list residents: %v", err)
	}
	if captured.Logic != "OR" {
		t.Fatalf("or logic = %q", captured.Logic)
	}
	if _, err := harness.service.ListResidents(context.Background(), identity.ResidentFilter{}); err != nil {
		t.Fatalf("list residents: %v", err)
	}
	if captured.Logic != "AND" {
		t.Fatalf("default logic = %q", captured.Logic)
	}
}
