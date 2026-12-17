package security

import (
	"regexp"
	"testing"
)

func TestOTPGenerator(t *testing.T) {
	generator := NewOTPGenerator()
	pattern := regexp.MustCompile(`^[0-9]{6}$`)
	seen := make(map[string]struct{}, 200)

	for index := 0; index < 200; index++ {
		code, err := generator.Generate()
		if err != nil {
			t.Fatalf("generate: %v", err)
		}
		if !pattern.MatchString(code) {
			t.Fatalf("code = %q", code)
		}
		seen[code] = struct{}{}
	}
	if len(seen) < 100 {
		t.Fatalf("only %d distinct codes in 200 draws", len(seen))
	}
}

func TestRegistrationIDGenerator(t *testing.T) {
	generator := NewRegistrationIDGenerator()
	first, err := generator.NewID()
	if err != nil {
		t.Fatalf("new id: %v", err)
	}
	second, err := generator.NewID()
	if err != nil {
		t.Fatalf("new id: %v", err)
	}
	if len(first) != 64 || len(second) != 64 {
		t.Fatalf("id lengths = %d/%d", len(first), len(second))
	}
	if first == second {
		t.Fatal("ids are not random")
	}
	if _, err := regexp.MatchString(`^[0-9a-f]{64}$`, first); err != nil {
		t.Fatalf("regex: %v", err)
	}
	if matched, _ := regexp.MatchString(`^[0-9a-f]{64}$`, first); !matched {
		t.Fatalf("id is not hex: %q", first)
	}
}
