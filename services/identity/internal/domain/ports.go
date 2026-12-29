package identity

import (
	"context"
	"time"
)

// PasswordHasher hashes and verifies passwords at rest.
type PasswordHasher interface {
	Hash(password string) (string, error)
	Verify(hash, password string) bool
}

// TokenIssuer signs the shared HS256 access token.
type TokenIssuer interface {
	Issue(subject, role string) (string, error)
}

// CodeGenerator produces the 6-digit OTP sent by mail.
type CodeGenerator interface {
	Generate() (string, error)
}

// RegistrationIDGenerator produces the unguessable registration session ID.
type RegistrationIDGenerator interface {
	NewID() (string, error)
}

// Mailer delivers an OTP. Implementations must not log the code.
type Mailer interface {
	SendOTP(ctx context.Context, to, otp string) error
}

// RegistrationStore persists registration sessions for their short TTL.
type RegistrationStore interface {
	Save(ctx context.Context, id string, session RegistrationSession, ttl time.Duration) error
	Get(ctx context.Context, id string) (RegistrationSession, error)
	Delete(ctx context.Context, id string) error
}

// OTPStore persists hashed OTPs and the per-email send counter.
type OTPStore interface {
	Save(ctx context.Context, email, hash string, ttl time.Duration) error
	Get(ctx context.Context, email string) (string, error)
	Delete(ctx context.Context, email string) error
	// IncrementAttempts increments the send counter and returns its new value.
	// The window TTL is applied by the store exactly once per window.
	IncrementAttempts(ctx context.Context, email string, window time.Duration) (int64, error)
	// IncrementVerifyAttempts increments the failed-verification counter for
	// the currently issued OTP and returns its new value.
	IncrementVerifyAttempts(ctx context.Context, email string, window time.Duration) (int64, error)
	// ClearVerifyAttempts resets the failed-verification counter.
	ClearVerifyAttempts(ctx context.Context, email string) error
	// IncrementForgotAttempts counts forgot-password requests per normalized
	// username before the existence lookup.
	IncrementForgotAttempts(ctx context.Context, username string, window time.Duration) (int64, error)
	// Consume atomically deletes the OTP only when its stored hash equals
	// expectedHash. It reports whether this caller consumed it.
	Consume(ctx context.Context, email, expectedHash string) (bool, error)
}

// CacheStore provides optional fail-open read-through caching with epoch invalidation.
type CacheStore interface {
	Epoch(ctx context.Context) string
	BumpEpoch(ctx context.Context)
	Get(ctx context.Context, key string, dst any) bool
	Set(ctx context.Context, key string, val any, ttl time.Duration)
	Del(ctx context.Context, keys ...string)
}

// Repository is the persistence port for accounts and residents. Writes that
// span users, residents and apartment numbers are transactional.
type Repository interface {
	GetAccountByID(ctx context.Context, id int64) (*Account, error)
	GetAccountByUsername(ctx context.Context, name string) (*Account, error)
	GetAccountByEmail(ctx context.Context, email string) (*Account, error)
	ListAccounts(ctx context.Context) ([]Account, error)
	CreateAccount(ctx context.Context, input NewAccount) (*Account, error)
	UpdateAccount(ctx context.Context, id int64, input AccountUpdate) (*Account, error)
	DeleteAccount(ctx context.Context, id int64) error
	SetActivation(ctx context.Context, id int64, active bool) error
	NameExists(ctx context.Context, name string) (bool, error)
	EmailExists(ctx context.Context, email string) (bool, error)
	GetResidentByID(ctx context.Context, id int64) (*Resident, error)
	GetResidentByUserID(ctx context.Context, userID int64) (*Resident, error)
	ListResidents(ctx context.Context, filter ResidentFilter) ([]ResidentWithUser, error)
	GetResidentsByIDs(ctx context.Context, ids []int64) ([]Resident, error)
	// EnsureAdminAccount creates the built-in admin when users.name='admin'
	// does not exist. It reports whether a new account was inserted.
	EnsureAdminAccount(ctx context.Context, input NewAccount) (bool, error)
}
