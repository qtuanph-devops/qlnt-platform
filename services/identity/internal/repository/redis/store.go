// Package redisstore implements identity.RegistrationStore and identity.OTPStore
// on top of Redis.
package redisstore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"

	identity "github.com/qtuanph-devops/qlnt-platform/services/identity/internal/domain"
)

const (
	defaultPrefix = "identity"
	pingTimeout   = 5 * time.Second
)

// Stores bundles the Redis-backed ports built over one client.
type Stores struct {
	Registrations *RegistrationStore
	OTPs          *OTPStore
	Cache         *Cache
}

// New builds the stores. A non-empty prefix isolates environments and tests.
func New(client *redis.Client, prefix string) (*Stores, error) {
	if client == nil {
		return nil, errors.New("redis client is required")
	}
	prefix = strings.Trim(strings.TrimSpace(prefix), ":")
	if prefix == "" {
		prefix = defaultPrefix
	}
	keys := keys{prefix: prefix}
	return &Stores{
		Registrations: &RegistrationStore{client: client, keys: keys},
		OTPs:          &OTPStore{client: client, keys: keys},
		Cache:         &Cache{client: client, keys: keys},
	}, nil
}

// NewClient parses REDIS_URL and verifies connectivity.
func NewClient(ctx context.Context, rawURL string) (*redis.Client, error) {
	options, err := redis.ParseURL(strings.TrimSpace(rawURL))
	if err != nil {
		return nil, fmt.Errorf("parse REDIS_URL: %w", err)
	}
	options.DialTimeout = 2 * time.Second
	options.ReadTimeout = 500 * time.Millisecond
	options.WriteTimeout = 500 * time.Millisecond
	options.PoolSize = 20
	options.MinIdleConns = 2
	options.MaxRetries = 1
	client := redis.NewClient(options)

	pingCtx, cancel := context.WithTimeout(ctx, pingTimeout)
	defer cancel()
	if err := client.Ping(pingCtx).Err(); err != nil {
		_ = client.Close()
		return nil, fmt.Errorf("ping redis: %w", err)
	}
	return client, nil
}

type keys struct {
	prefix string
}

func (k keys) key(parts ...string) string {
	return k.prefix + ":" + strings.Join(parts, ":")
}

func (k keys) email(email string) string {
	return k.normalized(email)
}

func (k keys) normalized(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}

// RegistrationStore persists registration sessions for their short TTL.
type RegistrationStore struct {
	client *redis.Client
	keys   keys
}

// Save stores a registration session for ttl.
func (s *RegistrationStore) Save(ctx context.Context, id string, session identity.RegistrationSession, ttl time.Duration) error {
	if strings.TrimSpace(id) == "" {
		return errors.New("registration id is required")
	}
	if ttl <= 0 {
		return errors.New("registration ttl must be positive")
	}
	payload, err := json.Marshal(session)
	if err != nil {
		return fmt.Errorf("encode registration session: %w", err)
	}
	if err := s.client.Set(ctx, s.keys.key("registration", id), payload, ttl).Err(); err != nil {
		return fmt.Errorf("save registration session: %w", err)
	}
	return nil
}

// Get loads a registration session or returns identity.ErrNotFound.
func (s *RegistrationStore) Get(ctx context.Context, id string) (identity.RegistrationSession, error) {
	var session identity.RegistrationSession
	payload, err := s.client.Get(ctx, s.keys.key("registration", id)).Bytes()
	if errors.Is(err, redis.Nil) {
		return session, identity.ErrNotFound
	}
	if err != nil {
		return session, fmt.Errorf("load registration session: %w", err)
	}
	if err := json.Unmarshal(payload, &session); err != nil {
		return session, fmt.Errorf("decode registration session: %w", err)
	}
	return session, nil
}

// Delete removes a registration session.
func (s *RegistrationStore) Delete(ctx context.Context, id string) error {
	if err := s.client.Del(ctx, s.keys.key("registration", id)).Err(); err != nil {
		return fmt.Errorf("delete registration session: %w", err)
	}
	return nil
}

// OTPStore persists hashed OTPs and the per-email send counter.
type OTPStore struct {
	client *redis.Client
	keys   keys
}

var incrementScript = redis.NewScript(`
local current = redis.call('INCR', KEYS[1])
if current == 1 then
  redis.call('PEXPIRE', KEYS[1], ARGV[1])
end
return current
`)

var consumeScript = redis.NewScript(`
local current = redis.call('GET', KEYS[1])
if not current then
  return 0
end
if current ~= ARGV[1] then
  return 0
end
redis.call('DEL', KEYS[1])
return 1
`)

// Save stores the bcrypt hash of the current OTP.
func (s *OTPStore) Save(ctx context.Context, email, hash string, ttl time.Duration) error {
	if ttl <= 0 {
		return errors.New("otp ttl must be positive")
	}
	if err := s.client.Set(ctx, s.keys.key("otp", s.keys.email(email)), hash, ttl).Err(); err != nil {
		return fmt.Errorf("save otp: %w", err)
	}
	return nil
}

// Get loads the current OTP hash or returns identity.ErrNotFound.
func (s *OTPStore) Get(ctx context.Context, email string) (string, error) {
	hash, err := s.client.Get(ctx, s.keys.key("otp", s.keys.email(email))).Result()
	if errors.Is(err, redis.Nil) {
		return "", identity.ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("load otp: %w", err)
	}
	return hash, nil
}

// Delete removes the current OTP hash.
func (s *OTPStore) Delete(ctx context.Context, email string) error {
	if err := s.client.Del(ctx, s.keys.key("otp", s.keys.email(email))).Err(); err != nil {
		return fmt.Errorf("delete otp: %w", err)
	}
	return nil
}

// IncrementAttempts increments the send counter and applies the window TTL on
// the first increment only.
func (s *OTPStore) IncrementAttempts(ctx context.Context, email string, window time.Duration) (int64, error) {
	if window <= 0 {
		return 0, errors.New("otp window must be positive")
	}
	count, err := incrementScript.Run(ctx, s.client,
		[]string{s.keys.key("otp-attempts", s.keys.email(email))},
		window.Milliseconds(),
	).Int64()
	if err != nil {
		return 0, fmt.Errorf("increment otp attempts: %w", err)
	}
	return count, nil
}

// IncrementVerifyAttempts increments the failed-verification counter for the
// currently issued OTP.
func (s *OTPStore) IncrementVerifyAttempts(ctx context.Context, email string, window time.Duration) (int64, error) {
	if window <= 0 {
		return 0, errors.New("otp verify window must be positive")
	}
	count, err := incrementScript.Run(ctx, s.client,
		[]string{s.keys.key("otp-verify-attempts", s.keys.email(email))},
		window.Milliseconds(),
	).Int64()
	if err != nil {
		return 0, fmt.Errorf("increment otp verify attempts: %w", err)
	}
	return count, nil
}

// ClearVerifyAttempts resets the failed-verification counter.
func (s *OTPStore) ClearVerifyAttempts(ctx context.Context, email string) error {
	if err := s.client.Del(ctx, s.keys.key("otp-verify-attempts", s.keys.email(email))).Err(); err != nil {
		return fmt.Errorf("clear otp verify attempts: %w", err)
	}
	return nil
}

// IncrementForgotAttempts counts forgot-password requests per normalized
// username, before any account lookup.
func (s *OTPStore) IncrementForgotAttempts(ctx context.Context, username string, window time.Duration) (int64, error) {
	if window <= 0 {
		return 0, errors.New("forgot-password window must be positive")
	}
	count, err := incrementScript.Run(ctx, s.client,
		[]string{s.keys.key("forgot-password-attempts", s.keys.normalized(username))},
		window.Milliseconds(),
	).Int64()
	if err != nil {
		return 0, fmt.Errorf("increment forgot-password attempts: %w", err)
	}
	return count, nil
}

// Consume atomically deletes the OTP only when it still contains expectedHash.
func (s *OTPStore) Consume(ctx context.Context, email, expectedHash string) (bool, error) {
	if expectedHash == "" {
		return false, nil
	}
	consumed, err := consumeScript.Run(ctx, s.client,
		[]string{s.keys.key("otp", s.keys.email(email))},
		expectedHash,
	).Int64()
	if err != nil {
		return false, fmt.Errorf("consume otp: %w", err)
	}
	return consumed == 1, nil
}
