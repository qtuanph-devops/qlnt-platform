package config

import (
	"encoding/base64"
	"strings"
	"testing"
)

func validJWTSecret() string {
	return base64.StdEncoding.EncodeToString([]byte("0123456789abcdef0123456789abcdef"))
}

func setRequiredEnv(t *testing.T) {
	t.Helper()
	t.Setenv("APP_JWT_SECRET", validJWTSecret())
	t.Setenv("IDENTITY_BASE_URL", "http://identity:8082")
	t.Setenv("IDENTITY_INTERNAL_TOKEN", "identity-token")
	t.Setenv("PROPERTY_BASE_URL", "http://property:8080/")
	t.Setenv("PROPERTY_INTERNAL_TOKEN", "property-token")
	t.Setenv("BILLING_BASE_URL", "http://billing:8081")
	t.Setenv("BILLING_INTERNAL_TOKEN", "billing-token")
	t.Setenv("PORT", "")
	t.Setenv("APP_CORS_ALLOWED_ORIGINS", "")
	t.Setenv("BFF_REQUEST_TIMEOUT_SECONDS", "")
}

func TestLoadDefaults(t *testing.T) {
	setRequiredEnv(t)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.Port != "8085" {
		t.Fatalf("port = %q", cfg.Port)
	}
	if cfg.PropertyBaseURL != "http://property:8080" {
		t.Fatalf("property url = %q", cfg.PropertyBaseURL)
	}
	if len(cfg.CORSAllowedOrigins) != 1 || cfg.CORSAllowedOrigins[0] != "http://localhost:3000" {
		t.Fatalf("cors = %v", cfg.CORSAllowedOrigins)
	}
	if cfg.RequestTimeoutSeconds != 10 {
		t.Fatalf("timeout = %d", cfg.RequestTimeoutSeconds)
	}
	if _, err := cfg.JWTKey(); err != nil {
		t.Fatalf("jwt key: %v", err)
	}
}

func TestLoadMissingRequiredValue(t *testing.T) {
	setRequiredEnv(t)
	t.Setenv("BILLING_INTERNAL_TOKEN", "")

	_, err := Load()
	if err == nil || !strings.Contains(err.Error(), "BILLING_INTERNAL_TOKEN") {
		t.Fatalf("err = %v", err)
	}
}

func TestLoadRejectsInvalidURL(t *testing.T) {
	setRequiredEnv(t)
	t.Setenv("IDENTITY_BASE_URL", "identity:8082")

	_, err := Load()
	if err == nil || !strings.Contains(err.Error(), "IDENTITY_BASE_URL") {
		t.Fatalf("err = %v", err)
	}
}

func TestLoadRejectsShortJWTKey(t *testing.T) {
	setRequiredEnv(t)
	t.Setenv("APP_JWT_SECRET", base64.StdEncoding.EncodeToString([]byte("short")))

	_, err := Load()
	if err == nil || !strings.Contains(err.Error(), "at least 32 bytes") {
		t.Fatalf("err = %v", err)
	}
}

func TestLoadRejectsInvalidTimeout(t *testing.T) {
	setRequiredEnv(t)
	t.Setenv("BFF_REQUEST_TIMEOUT_SECONDS", "0")

	_, err := Load()
	if err == nil || !strings.Contains(err.Error(), "BFF_REQUEST_TIMEOUT_SECONDS") {
		t.Fatalf("err = %v", err)
	}
}
