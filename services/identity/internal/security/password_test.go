package security

import (
	"strings"
	"testing"
)

func TestBCryptHasher(t *testing.T) {
	hasher := NewPasswordHasher()
	hash, err := hasher.Hash("Xk9!mQ2z")
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	if !strings.HasPrefix(hash, "$2a$") && !strings.HasPrefix(hash, "$2b$") {
		t.Fatalf("hash is not bcrypt: %q", hash)
	}
	if !hasher.Verify(hash, "Xk9!mQ2z") {
		t.Fatal("correct password rejected")
	}
	if hasher.Verify(hash, "wrong") {
		t.Fatal("wrong password accepted")
	}
	if hasher.Verify("", "Xk9!mQ2z") {
		t.Fatal("empty hash accepted")
	}

	second, err := hasher.Hash("Xk9!mQ2z")
	if err != nil {
		t.Fatalf("second hash: %v", err)
	}
	if second == hash {
		t.Fatal("bcrypt salt was not applied")
	}
	if _, err := hasher.Hash(""); err == nil {
		t.Fatal("empty password accepted")
	}
}

func TestPasswordHasherCostValidation(t *testing.T) {
	if _, err := NewPasswordHasherWithCost(3); err == nil {
		t.Fatal("cost below minimum accepted")
	}
	if _, err := NewPasswordHasherWithCost(32); err == nil {
		t.Fatal("cost above maximum accepted")
	}
	hasher, err := NewPasswordHasherWithCost(4)
	if err != nil {
		t.Fatalf("cost 4: %v", err)
	}
	hash, err := hasher.Hash("Xk9!mQ2z")
	if err != nil || !hasher.Verify(hash, "Xk9!mQ2z") {
		t.Fatalf("cost 4 round trip failed: %v", err)
	}
}
