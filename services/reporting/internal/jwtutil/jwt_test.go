package jwtutil_test

import (
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/qtuanph-devops/qlnt-platform/services/reporting/internal/jwtutil"
)

var testKey = []byte("0123456789abcdef0123456789abcdef")

func TestGenerateAndParse(t *testing.T) {
	token, err := jwtutil.Generate("alice", jwtutil.RoleAdmin, testKey, time.Hour)
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}

	claims, err := jwtutil.Parse(token, testKey)
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if claims.Subject != "alice" || claims.Role != jwtutil.RoleAdmin {
		t.Fatalf("claims = %+v", claims)
	}
}

func TestParseRejectsExpiredToken(t *testing.T) {
	now := time.Now().UTC()
	claims := jwtutil.Claims{
		Role: jwtutil.RoleUser,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   "alice",
			IssuedAt:  jwt.NewNumericDate(now.Add(-2 * time.Hour)),
			ExpiresAt: jwt.NewNumericDate(now.Add(-time.Minute)),
		},
	}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(testKey)
	if err != nil {
		t.Fatalf("SignedString() error = %v", err)
	}
	if _, err := jwtutil.Parse(token, testKey); err == nil {
		t.Fatal("Parse() error = nil, want expired-token error")
	}
}
