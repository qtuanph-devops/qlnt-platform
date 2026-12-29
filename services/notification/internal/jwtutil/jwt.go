// Package jwtutil issues and verifies the HS256 tokens used by the notification service.
package jwtutil

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const (
	// RoleAdmin is the role claim value for administrators.
	RoleAdmin = "ROLE_ADMIN"
	// RoleUser is the role claim value for regular users.
	RoleUser = "ROLE_USER"
)

var (
	// ErrInvalidToken means the token is malformed, expired or has bad claims.
	ErrInvalidToken = errors.New("invalid token")
	// ErrInvalidKey means the HMAC key is missing or too short.
	ErrInvalidKey = errors.New("jwt key must contain at least 32 bytes")
)

// Claims is the JWT payload issued by Identity and accepted by Notification.
type Claims struct {
	Role string `json:"role"`
	jwt.RegisteredClaims
}

// IsValidRole reports whether role is accepted by the auth contract.
func IsValidRole(role string) bool {
	return role == RoleAdmin || role == RoleUser
}

// Parse verifies an HS256 token and requires a valid subject, role and expiry.
func Parse(raw string, key []byte) (*Claims, error) {
	if len(key) < 32 {
		return nil, ErrInvalidKey
	}

	claims := &Claims{}
	token, err := jwt.ParseWithClaims(
		raw,
		claims,
		func(*jwt.Token) (any, error) { return key, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithExpirationRequired(),
		jwt.WithLeeway(30*time.Second),
	)
	if err != nil || token == nil || !token.Valid {
		return nil, ErrInvalidToken
	}

	claims.Subject = strings.TrimSpace(claims.Subject)
	claims.Role = strings.TrimSpace(claims.Role)
	if claims.Subject == "" || !IsValidRole(claims.Role) {
		return nil, ErrInvalidToken
	}
	return claims, nil
}

// Generate signs an HS256 token with the standard claims shape.
func Generate(subject, role string, key []byte, ttl time.Duration) (string, error) {
	if len(key) < 32 {
		return "", ErrInvalidKey
	}
	subject = strings.TrimSpace(subject)
	role = strings.TrimSpace(role)
	if subject == "" {
		return "", fmt.Errorf("subject is required")
	}
	if !IsValidRole(role) {
		return "", fmt.Errorf("role must be %s or %s", RoleAdmin, RoleUser)
	}
	if ttl <= 0 {
		return "", fmt.Errorf("ttl must be positive")
	}

	now := time.Now().UTC()
	claims := Claims{
		Role: role,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   subject,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
		},
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(key)
}
