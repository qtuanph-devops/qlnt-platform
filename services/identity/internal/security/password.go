// Package security adapts the identity ports to bcrypt, JWT, OTP generation and
// SMTP.
package security

import (
	"errors"
	"fmt"

	"golang.org/x/crypto/bcrypt"
)

// BCryptHasher implements identity.PasswordHasher with Spring-compatible
// bcrypt (cost 10 by default).
type BCryptHasher struct {
	cost int
}

// NewPasswordHasher returns a bcrypt hasher with the default cost.
func NewPasswordHasher() *BCryptHasher {
	return &BCryptHasher{cost: bcrypt.DefaultCost}
}

// NewPasswordHasherWithCost returns a hasher with an explicit cost. Tests use
// a lower cost to stay fast.
func NewPasswordHasherWithCost(cost int) (*BCryptHasher, error) {
	if cost < bcrypt.MinCost || cost > bcrypt.MaxCost {
		return nil, fmt.Errorf("bcrypt cost must be between %d and %d", bcrypt.MinCost, bcrypt.MaxCost)
	}
	return &BCryptHasher{cost: cost}, nil
}

// Hash returns a salted bcrypt hash.
func (h *BCryptHasher) Hash(password string) (string, error) {
	if password == "" {
		return "", errors.New("password must not be empty")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), h.cost)
	if err != nil {
		return "", fmt.Errorf("bcrypt hash: %w", err)
	}
	return string(hash), nil
}

// Verify reports whether password matches the stored bcrypt hash.
func (h *BCryptHasher) Verify(hash, password string) bool {
	if hash == "" || password == "" {
		return false
	}
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}
