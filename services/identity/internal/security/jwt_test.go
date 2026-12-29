package security

import (
	"testing"
	"time"

	"github.com/qtuanph-devops/qlnt-platform/services/identity/internal/jwtutil"
)

var testKey = []byte("0123456789abcdef0123456789abcdef")

func TestJWTIssuerRolesAndExpiry(t *testing.T) {
	issuer, err := NewJWTIssuer(testKey, TokenTTL)
	if err != nil {
		t.Fatalf("new issuer: %v", err)
	}

	token, err := issuer.Issue("alice", "ADMIN")
	if err != nil {
		t.Fatalf("issue admin: %v", err)
	}
	claims, err := jwtutil.Parse(token, testKey)
	if err != nil {
		t.Fatalf("parse admin token: %v", err)
	}
	if claims.Subject != "alice" || claims.Role != jwtutil.RoleAdmin {
		t.Fatalf("claims = %+v", claims)
	}
	if claims.ExpiresAt == nil || claims.IssuedAt == nil {
		t.Fatal("missing timestamps")
	}
	lifetime := claims.ExpiresAt.Sub(claims.IssuedAt.Time)
	if lifetime < TokenTTL-time.Minute || lifetime > TokenTTL+time.Minute {
		t.Fatalf("lifetime = %v", lifetime)
	}

	userToken, err := issuer.Issue("bob", "USER")
	if err != nil {
		t.Fatalf("issue user: %v", err)
	}
	userClaims, err := jwtutil.Parse(userToken, testKey)
	if err != nil {
		t.Fatalf("parse user token: %v", err)
	}
	if userClaims.Role != jwtutil.RoleUser {
		t.Fatalf("role = %q", userClaims.Role)
	}

	alreadyPrefixed, err := issuer.Issue("carol", jwtutil.RoleAdmin)
	if err != nil {
		t.Fatalf("issue prefixed role: %v", err)
	}
	prefixedClaims, err := jwtutil.Parse(alreadyPrefixed, testKey)
	if err != nil || prefixedClaims.Role != jwtutil.RoleAdmin {
		t.Fatalf("prefixed role claims = %+v, err = %v", prefixedClaims, err)
	}
}

func TestJWTIssuerRejectsBadInput(t *testing.T) {
	if _, err := NewJWTIssuer([]byte("short"), TokenTTL); err == nil {
		t.Fatal("short key accepted")
	}
	if _, err := NewJWTIssuer(testKey, 0); err == nil {
		t.Fatal("zero ttl accepted")
	}
	issuer, err := NewJWTIssuer(testKey, TokenTTL)
	if err != nil {
		t.Fatalf("new issuer: %v", err)
	}
	if _, err := issuer.Issue("alice", "SUPERUSER"); err == nil {
		t.Fatal("unknown role accepted")
	}
	if _, err := issuer.Issue("", "ADMIN"); err == nil {
		t.Fatal("empty subject accepted")
	}
}
