package identity_test

import (
	"context"
	"errors"
	"testing"

	identity "github.com/qtuanph-devops/qlnt-platform/services/identity/internal/domain"
)

func TestOTPVerifyAttemptLimit(t *testing.T) {
	harness := newHarness()
	created := false
	harness.repo.createFn = func(context.Context, identity.NewAccount) (*identity.Account, error) {
		created = true
		return &identity.Account{}, nil
	}
	ctx := context.Background()

	registrationID, err := harness.service.StartRegistration(ctx, validRegistrationInput())
	if err != nil {
		t.Fatalf("start registration: %v", err)
	}
	if err := harness.service.SendRegistrationOTP(ctx, registrationID); err != nil {
		t.Fatalf("send otp: %v", err)
	}

	for attempt := 1; attempt <= identity.MaxOTPVerifyAttempts; attempt++ {
		err := harness.service.VerifyRegistrationOTP(ctx, registrationID, "000000")
		if !errors.Is(err, identity.ErrOTPInvalid) {
			t.Fatalf("attempt %d error = %v", attempt, err)
		}
	}
	err = harness.service.VerifyRegistrationOTP(ctx, registrationID, "123456")
	if !errors.Is(err, identity.ErrOTPTooManyRequests) {
		t.Fatalf("attempt over limit error = %v", err)
	}
	if created {
		t.Fatal("account created despite the attempt limit")
	}

	// A resend starts a new OTP window and resets the verification counter.
	if err := harness.service.SendRegistrationOTP(ctx, registrationID); err != nil {
		t.Fatalf("resend otp: %v", err)
	}
	if err := harness.service.VerifyRegistrationOTP(ctx, registrationID, "123456"); err != nil {
		t.Fatalf("verify after resend: %v", err)
	}
	if !created {
		t.Fatal("account was not created after a valid OTP")
	}
	if _, exists := harness.otps.verifyAttempts["alice@example.com"]; exists {
		t.Fatal("verification counter was not cleared")
	}
}

func TestResetPasswordVerifyAttemptLimit(t *testing.T) {
	harness := newHarness()
	account := accountFixture(7, "alice", identity.RoleUser, "alice@example.com")
	harness.repo.getByNameFn = func(context.Context, string) (*identity.Account, error) {
		return &account, nil
	}
	updated := false
	harness.repo.updateFn = func(context.Context, int64, identity.AccountUpdate) (*identity.Account, error) {
		updated = true
		return &account, nil
	}
	ctx := context.Background()

	if err := harness.service.ForgotPassword(ctx, "alice"); err != nil {
		t.Fatalf("forgot password: %v", err)
	}
	for attempt := 1; attempt <= identity.MaxOTPVerifyAttempts; attempt++ {
		err := harness.service.ResetPassword(ctx, identity.ResetPasswordInput{
			Username:    "alice",
			Email:       "alice@example.com",
			OTP:         "000000",
			NewPassword: "Np8#rT4w",
		})
		if !errors.Is(err, identity.ErrOTPInvalid) {
			t.Fatalf("attempt %d error = %v", attempt, err)
		}
	}
	err := harness.service.ResetPassword(ctx, identity.ResetPasswordInput{
		Username:    "alice",
		Email:       "alice@example.com",
		OTP:         "123456",
		NewPassword: "Np8#rT4w",
	})
	if !errors.Is(err, identity.ErrOTPTooManyRequests) {
		t.Fatalf("attempt over limit error = %v", err)
	}
	if updated {
		t.Fatal("password updated despite the attempt limit")
	}
}
