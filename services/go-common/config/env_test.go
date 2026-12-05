package config_test

import (
	"encoding/base64"
	"testing"

	"github.com/qtuanph-devops/qlnt-platform/services/go-common/config"
)

func TestBase64KeyAcceptsStandardAndRawEncoding(t *testing.T) {
	raw := "0123456789abcdef0123456789abcdef"
	for name, encoded := range map[string]string{
		"standard": base64.StdEncoding.EncodeToString([]byte(raw)),
		"raw":      base64.RawStdEncoding.EncodeToString([]byte(raw)),
	} {
		t.Run(name, func(t *testing.T) {
			key, err := config.Base64Key(encoded)
			if err != nil {
				t.Fatalf("Base64Key() error = %v", err)
			}
			if string(key) != raw {
				t.Fatalf("key = %q, want %q", key, raw)
			}
		})
	}
}

func TestBase64KeyRejectsShortKey(t *testing.T) {
	encoded := base64.StdEncoding.EncodeToString([]byte("too-short"))
	if _, err := config.Base64Key(encoded); err == nil {
		t.Fatal("Base64Key() error = nil, want short-key error")
	}
}

func TestBase64KeyRejectsInvalidBase64(t *testing.T) {
	if _, err := config.Base64Key("not base64!"); err == nil {
		t.Fatal("Base64Key() error = nil, want decode error")
	}
}
