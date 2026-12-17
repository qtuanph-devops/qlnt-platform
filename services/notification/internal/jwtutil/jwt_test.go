package jwtutil_test

import (
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/qtuanph-devops/qlnt-platform/services/notification/internal/jwtutil"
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
	if claims.Subject != "alice" {
		t.Errorf("subject = %q, want alice", claims.Subject)
	}
	if claims.Role != jwtutil.RoleAdmin {
		t.Errorf("role = %q, want %q", claims.Role, jwtutil.RoleAdmin)
	}
	if claims.ExpiresAt == nil || !claims.ExpiresAt.After(time.Now()) {
		t.Errorf("expiry = %v, want future time", claims.ExpiresAt)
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

func TestParseRejectsWrongKey(t *testing.T) {
	token, err := jwtutil.Generate("alice", jwtutil.RoleUser, testKey, time.Hour)
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}

	otherKey := []byte("abcdef0123456789abcdef0123456789")
	if _, err := jwtutil.Parse(token, otherKey); err == nil {
		t.Fatal("Parse() error = nil, want signature error")
	}
}

func TestGenerateRejectsShortKey(t *testing.T) {
	if _, err := jwtutil.Generate("alice", jwtutil.RoleUser, []byte("short"), time.Hour); err == nil {
		t.Fatal("Generate() error = nil, want short-key error")
	}
}

func TestGenerateRejectsEmptySubject(t *testing.T) {
	if _, err := jwtutil.Generate("", jwtutil.RoleUser, testKey, time.Hour); err == nil {
		t.Fatal("Generate() error = nil, want empty-subject error")
	}
	if _, err := jwtutil.Generate("   ", jwtutil.RoleUser, testKey, time.Hour); err == nil {
		t.Fatal("Generate() error = nil, want whitespace-subject error")
	}
}

func TestGenerateRejectsUnknownRole(t *testing.T) {
	for _, role := range []string{"ADMIN", "USER", "ROLE_SUPERADMIN", "  "} {
		t.Run(role, func(t *testing.T) {
			if _, err := jwtutil.Generate("alice", role, testKey, time.Hour); err == nil {
				t.Fatalf("Generate() accepted role %q", role)
			}
		})
	}
}

func TestParseRejectsUnknownRole(t *testing.T) {
	now := time.Now().UTC()
	claims := jwtutil.Claims{
		Role: "ROLE_SUPERADMIN",
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   "alice",
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(time.Hour)),
		},
	}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(testKey)
	if err != nil {
		t.Fatalf("SignedString() error = %v", err)
	}
	if _, err := jwtutil.Parse(token, testKey); err == nil {
		t.Fatal("Parse() accepted an unknown role")
	}
}

func TestParseTrimsSubjectAndRole(t *testing.T) {
	now := time.Now().UTC()
	claims := jwtutil.Claims{
		Role: " ROLE_USER ",
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   " alice ",
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(time.Hour)),
		},
	}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(testKey)
	if err != nil {
		t.Fatalf("SignedString() error = %v", err)
	}
	parsed, err := jwtutil.Parse(token, testKey)
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if parsed.Subject != "alice" || parsed.Role != jwtutil.RoleUser {
		t.Fatalf("claims = %+v", parsed)
	}
}
