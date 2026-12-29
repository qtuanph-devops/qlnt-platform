package identity_test

import (
	"context"
	"encoding/json"
	"strconv"
	"testing"
	"time"

	identity "github.com/qtuanph-devops/qlnt-platform/services/identity/internal/domain"
)

type fakeCache struct {
	epoch   int
	entries map[string][]byte
	hits    int
	sets    int
	bumps   int
	dels    []string
}

func newFakeCache() *fakeCache {
	return &fakeCache{entries: make(map[string][]byte)}
}

func (c *fakeCache) Epoch(context.Context) string {
	return strconv.Itoa(c.epoch)
}

func (c *fakeCache) BumpEpoch(context.Context) {
	c.epoch++
	c.bumps++
}

func (c *fakeCache) Get(_ context.Context, key string, dst any) bool {
	raw, ok := c.entries[key]
	if !ok {
		return false
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		return false
	}
	c.hits++
	return true
}

func (c *fakeCache) Set(_ context.Context, key string, val any, _ time.Duration) {
	raw, err := json.Marshal(val)
	if err != nil {
		return
	}
	c.entries[key] = raw
	c.sets++
}

func (c *fakeCache) Del(_ context.Context, keys ...string) {
	for _, k := range keys {
		delete(c.entries, k)
		c.dels = append(c.dels, k)
	}
}

func TestAccountCacheHitDeleteAndEpochInvalidation(t *testing.T) {
	ctx := context.Background()
	resID := int64(10)
	account := &identity.Account{
		User: identity.User{
			ID:           1,
			Name:         "an.nguyen",
			PasswordHash: "hash(Secret1!)",
			Role:         identity.RoleUser,
			Activation:   true,
			ResidentID:   &resID,
		},
		Resident: &identity.Resident{
			ID:       resID,
			FullName: "Nguyen Van An",
			Email:    "an@example.com",
		},
	}
	repo := &stubRepository{
		getByIDFn: func(context.Context, int64) (*identity.Account, error) {
			return account, nil
		},
		getByNameFn: func(context.Context, string) (*identity.Account, error) {
			return account, nil
		},
		updateFn: func(context.Context, int64, identity.AccountUpdate) (*identity.Account, error) {
			return account, nil
		},
		deleteFn: func(context.Context, int64) error {
			return nil
		},
	}
	cache := newFakeCache()
	svc, err := identity.NewService(identity.Dependencies{
		Repository:      repo,
		Hasher:          &fakeHasher{},
		Tokens:          &fakeTokens{},
		Registrations:   newFakeRegistrationStore(),
		OTPs:            newFakeOTPStore(),
		Mailer:          &fakeMailer{},
		OTPGenerator:    &fakeGenerator{},
		RegistrationIDs: &fakeIDs{},
		Cache:           cache,
	})
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}

	// First read misses cache and populates it.
	acc1, err := svc.GetAccountByID(ctx, 1)
	if err != nil || acc1.User.Name != "an.nguyen" {
		t.Fatalf("GetAccountByID 1: acc=%v err=%v", acc1, err)
	}
	if cache.sets != 1 || cache.hits != 0 {
		t.Fatalf("expected 1 set / 0 hits, got sets=%d hits=%d", cache.sets, cache.hits)
	}

	// Second read hits cache and never caches PasswordHash.
	acc2, err := svc.GetAccountByID(ctx, 1)
	if err != nil || acc2.User.Name != "an.nguyen" || cache.hits != 1 {
		t.Fatalf("expected cache hit, got hits=%d err=%v", cache.hits, err)
	}
	if acc2.User.PasswordHash != "" {
		t.Fatalf("expected cached PasswordHash empty, got %q", acc2.User.PasswordHash)
	}

	// ChangePassword still reads PasswordHash from repository and bumps epoch.
	if err := svc.ChangePassword(ctx, "an.nguyen", identity.ChangePasswordInput{
		UserID:      1,
		OldPassword: "Secret1!",
		NewPassword: "NewSecret2!",
	}); err != nil {
		t.Fatalf("ChangePassword: %v", err)
	}
	if cache.bumps != 1 {
		t.Fatalf("expected 1 epoch bump, got %d", cache.bumps)
	}

	// Reload populates new epoch.
	if _, err := svc.GetAccountByID(ctx, 1); err != nil {
		t.Fatalf("GetAccountByID after bump: %v", err)
	}
	if cache.sets != 2 {
		t.Fatalf("expected 2 sets after epoch bump, got %d", cache.sets)
	}

	// DeleteOwnedUser calls explicit Del AND bumps epoch.
	if err := svc.DeleteOwnedUser(ctx, 1); err != nil {
		t.Fatalf("DeleteOwnedUser: %v", err)
	}
	if len(cache.dels) < 4 {
		t.Fatalf("expected explicit key deletes on DeleteOwnedUser, got %v", cache.dels)
	}
	if cache.bumps != 2 {
		t.Fatalf("expected 2 epoch bumps after delete, got %d", cache.bumps)
	}
}
