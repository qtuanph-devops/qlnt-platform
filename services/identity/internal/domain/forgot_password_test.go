package identity_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"

	identity "github.com/qtuanph-devops/qlnt-platform/services/identity/internal/domain"
)

func TestForgotPasswordUnknownUsernameIsRateLimited(t *testing.T) {
	harness := newHarness()
	harness.repo.getByNameFn = func(context.Context, string) (*identity.Account, error) {
		return nil, identity.ErrNotFound
	}
	ctx := context.Background()

	for attempt := 1; attempt <= identity.MaxForgotPasswordAttempts; attempt++ {
		if err := harness.service.ForgotPassword(ctx, "ghost"); !errors.Is(err, identity.ErrNotFound) {
			t.Fatalf("attempt %d error = %v", attempt, err)
		}
	}
	if err := harness.service.ForgotPassword(ctx, "ghost"); !errors.Is(err, identity.ErrOTPTooManyRequests) {
		t.Fatalf("attempt over limit error = %v", err)
	}
	if len(harness.mailer.sent) != 0 {
		t.Fatalf("unknown username sent mail: %+v", harness.mailer.sent)
	}
}

func TestForgotPasswordMailFailureDoesNotLeak(t *testing.T) {
	harness := newHarness()
	account := accountFixture(7, "alice", identity.RoleUser, "alice@example.com")
	harness.repo.getByNameFn = func(context.Context, string) (*identity.Account, error) {
		return &account, nil
	}
	harness.mailer.err = errors.New("smtp down")

	err := harness.service.ForgotPassword(context.Background(), "alice")
	if !errors.Is(err, identity.ErrMailDelivery) {
		t.Fatalf("error = %v", err)
	}
	if _, exists := harness.otps.hashes["alice@example.com"]; exists {
		t.Fatal("failed mail left an OTP behind")
	}
}

func TestResetPasswordConsumesOTPAtomically(t *testing.T) {
	harness := newHarness()
	account := accountFixture(7, "alice", identity.RoleUser, "alice@example.com")
	harness.repo.getByNameFn = func(context.Context, string) (*identity.Account, error) {
		return &account, nil
	}
	var updates atomic.Int32
	harness.repo.updateFn = func(context.Context, int64, identity.AccountUpdate) (*identity.Account, error) {
		updates.Add(1)
		return &account, nil
	}
	ctx := context.Background()
	if err := harness.service.ForgotPassword(ctx, "alice"); err != nil {
		t.Fatalf("forgot password: %v", err)
	}

	const workers = 2
	start := make(chan struct{})
	errs := make([]error, workers)
	var wait sync.WaitGroup
	for index := 0; index < workers; index++ {
		wait.Add(1)
		go func(index int) {
			defer wait.Done()
			<-start
			errs[index] = harness.service.ResetPassword(ctx, identity.ResetPasswordInput{
				Username:    "alice",
				Email:       "alice@example.com",
				OTP:         "123456",
				NewPassword: "Np8#rT4w",
			})
		}(index)
	}
	close(start)
	wait.Wait()

	successes, invalid := 0, 0
	for _, err := range errs {
		switch {
		case err == nil:
			successes++
		case errors.Is(err, identity.ErrOTPInvalid):
			invalid++
		default:
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if successes != 1 || invalid != 1 {
		t.Fatalf("successes/invalid = %d/%d, errors = %v", successes, invalid, errs)
	}
	if updates.Load() != 1 {
		t.Fatalf("password updates = %d", updates.Load())
	}

	// A replay after the winning request must fail.
	if err := harness.service.ResetPassword(ctx, identity.ResetPasswordInput{
		Username:    "alice",
		Email:       "alice@example.com",
		OTP:         "123456",
		NewPassword: "Np8#rT4w",
	}); !errors.Is(err, identity.ErrOTPInvalid) {
		t.Fatalf("replay error = %v", err)
	}
	if updates.Load() != 1 {
		t.Fatalf("replay changed the password: %d", updates.Load())
	}
}
