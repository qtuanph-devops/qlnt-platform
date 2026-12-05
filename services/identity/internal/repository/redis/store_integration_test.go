package redisstore

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	identity "github.com/qtuanph-devops/qlnt-platform/services/identity/internal/domain"
)

func TestStoreIntegration(t *testing.T) {
	rawURL := os.Getenv("REDIS_URL")
	if rawURL == "" {
		t.Skip("REDIS_URL is not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	client, err := NewClient(ctx, rawURL)
	if err != nil {
		t.Fatalf("connect redis: %v", err)
	}
	defer func() {
		_ = client.Close()
	}()

	prefix := fmt.Sprintf("identity-test:%d", time.Now().UnixNano())
	stores, err := New(client, prefix)
	if err != nil {
		t.Fatalf("stores: %v", err)
	}
	defer func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanupCancel()
		keys, _ := client.Keys(cleanupCtx, prefix+"*").Result()
		if len(keys) > 0 {
			_ = client.Del(cleanupCtx, keys...).Err()
		}
	}()

	session := identity.RegistrationSession{
		Name:             "alice",
		PasswordHash:     "hash",
		FullName:         "Alice Nguyen",
		Phone:            "0901234567",
		Email:            "alice@example.com",
		ApartmentNumbers: []string{"A101"},
		CreatedAt:        time.Now().UTC(),
	}
	if err := stores.Registrations.Save(ctx, "reg-1", session, 15*time.Minute); err != nil {
		t.Fatalf("save registration: %v", err)
	}
	loaded, err := stores.Registrations.Get(ctx, "reg-1")
	if err != nil {
		t.Fatalf("get registration: %v", err)
	}
	if loaded.Name != "alice" || loaded.PasswordHash != "hash" || len(loaded.ApartmentNumbers) != 1 {
		t.Fatalf("loaded session = %+v", loaded)
	}
	ttl, err := client.TTL(ctx, prefix+":registration:reg-1").Result()
	if err != nil || ttl <= 0 || ttl > 15*time.Minute {
		t.Fatalf("registration ttl = %v/%v", ttl, err)
	}
	if err := stores.Registrations.Delete(ctx, "reg-1"); err != nil {
		t.Fatalf("delete registration: %v", err)
	}
	if _, err := stores.Registrations.Get(ctx, "reg-1"); !errors.Is(err, identity.ErrNotFound) {
		t.Fatalf("missing registration error = %v", err)
	}

	if err := stores.OTPs.Save(ctx, "alice@example.com", "otp-hash", 5*time.Minute); err != nil {
		t.Fatalf("save otp: %v", err)
	}
	hash, err := stores.OTPs.Get(ctx, "Alice@Example.com")
	if err != nil || hash != "otp-hash" {
		t.Fatalf("get otp = %q/%v", hash, err)
	}
	if err := stores.OTPs.Delete(ctx, "alice@example.com"); err != nil {
		t.Fatalf("delete otp: %v", err)
	}
	if _, err := stores.OTPs.Get(ctx, "alice@example.com"); !errors.Is(err, identity.ErrNotFound) {
		t.Fatalf("missing otp error = %v", err)
	}

	for want := int64(1); want <= 3; want++ {
		count, err := stores.OTPs.IncrementAttempts(ctx, "alice@example.com", 15*time.Minute)
		if err != nil || count != want {
			t.Fatalf("send attempt %d = %d/%v", want, count, err)
		}
	}
	windowTTL, err := client.TTL(ctx, prefix+":otp-attempts:alice@example.com").Result()
	if err != nil || windowTTL <= 0 || windowTTL > 15*time.Minute {
		t.Fatalf("attempt ttl = %v/%v", windowTTL, err)
	}

	for want := int64(1); want <= 3; want++ {
		count, err := stores.OTPs.IncrementVerifyAttempts(ctx, "alice@example.com", 5*time.Minute)
		if err != nil || count != want {
			t.Fatalf("verify attempt %d = %d/%v", want, count, err)
		}
	}
	if err := stores.OTPs.ClearVerifyAttempts(ctx, "alice@example.com"); err != nil {
		t.Fatalf("clear verify attempts: %v", err)
	}
	count, err := stores.OTPs.IncrementVerifyAttempts(ctx, "alice@example.com", 5*time.Minute)
	if err != nil || count != 1 {
		t.Fatalf("verify attempt after clear = %d/%v", count, err)
	}

	for want := int64(1); want <= 3; want++ {
		count, err := stores.OTPs.IncrementForgotAttempts(ctx, "Ghost", 15*time.Minute)
		if err != nil || count != want {
			t.Fatalf("forgot attempt %d = %d/%v", want, count, err)
		}
	}
	forgotTTL, err := client.TTL(ctx, prefix+":forgot-password-attempts:ghost").Result()
	if err != nil || forgotTTL <= 0 || forgotTTL > 15*time.Minute {
		t.Fatalf("forgot attempt ttl = %v/%v", forgotTTL, err)
	}

	if err := stores.OTPs.Save(ctx, "consume@example.com", "consume-hash", 5*time.Minute); err != nil {
		t.Fatalf("save consume otp: %v", err)
	}
	consumed, err := stores.OTPs.Consume(ctx, "consume@example.com", "wrong-hash")
	if err != nil || consumed {
		t.Fatalf("wrong consume = %v/%v", consumed, err)
	}
	consumed, err = stores.OTPs.Consume(ctx, "consume@example.com", "consume-hash")
	if err != nil || !consumed {
		t.Fatalf("first consume = %v/%v", consumed, err)
	}
	consumed, err = stores.OTPs.Consume(ctx, "consume@example.com", "consume-hash")
	if err != nil || consumed {
		t.Fatalf("second consume = %v/%v", consumed, err)
	}
}
