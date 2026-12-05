package config

import (
	"encoding/base64"
	"strings"
	"testing"
	"time"
)

func validJWTSecret() string {
	return base64.StdEncoding.EncodeToString([]byte("0123456789abcdef0123456789abcdef"))
}

func setValidEnv(t *testing.T) {
	t.Helper()
	t.Setenv("PORT", "")
	t.Setenv("DATABASE_URL", "postgres://user:pass@localhost:5432/qlnt_notification")
	t.Setenv("APP_JWT_SECRET", validJWTSecret())
	t.Setenv("APP_CORS_ALLOWED_ORIGINS", "")
	t.Setenv("NOTIFICATION_INTERNAL_TOKEN", "internal")
	t.Setenv("IDENTITY_BASE_URL", "http://localhost:8082/")
	t.Setenv("IDENTITY_INTERNAL_TOKEN", "identity-token")
	t.Setenv("PROPERTY_BASE_URL", "http://localhost:8080")
	t.Setenv("PROPERTY_INTERNAL_TOKEN", "property-token")
	t.Setenv("BILLING_BASE_URL", "http://localhost:8081")
	t.Setenv("BILLING_INTERNAL_TOKEN", "billing-token")
	t.Setenv("OUTBOX_POLL_INTERVAL", "")
}

func TestLoadDefaults(t *testing.T) {
	setValidEnv(t)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.Port != "8084" {
		t.Fatalf("port = %q", cfg.Port)
	}
	if cfg.OutboxPollInterval != 2*time.Second {
		t.Fatalf("poll = %s", cfg.OutboxPollInterval)
	}
	if cfg.IdentityBaseURL != "http://localhost:8082" {
		t.Fatalf("identity url = %q", cfg.IdentityBaseURL)
	}
	if len(cfg.CORSAllowedOrigins) != 1 || cfg.CORSAllowedOrigins[0] != "http://localhost:3000" {
		t.Fatalf("cors = %v", cfg.CORSAllowedOrigins)
	}
	key, err := cfg.JWTKey()
	if err != nil {
		t.Fatalf("jwt key: %v", err)
	}
	if len(key) != 32 {
		t.Fatalf("key length = %d", len(key))
	}
}

func TestLoadOverrides(t *testing.T) {
	setValidEnv(t)
	t.Setenv("PORT", "9094")
	t.Setenv("APP_CORS_ALLOWED_ORIGINS", "http://a, http://b")
	t.Setenv("OUTBOX_POLL_INTERVAL", "5s")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.Port != "9094" || cfg.OutboxPollInterval != 5*time.Second {
		t.Fatalf("cfg = %+v", cfg)
	}
	if len(cfg.CORSAllowedOrigins) != 2 || cfg.CORSAllowedOrigins[1] != "http://b" {
		t.Fatalf("cors = %v", cfg.CORSAllowedOrigins)
	}
}

func TestLoadValidation(t *testing.T) {
	t.Run("missing database", func(t *testing.T) {
		setValidEnv(t)
		t.Setenv("DATABASE_URL", "")
		_, err := Load()
		if err == nil || !strings.Contains(err.Error(), "DATABASE_URL") {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("invalid poll interval", func(t *testing.T) {
		setValidEnv(t)
		t.Setenv("OUTBOX_POLL_INTERVAL", "soon")
		if _, err := Load(); err == nil {
			t.Fatal("expected error")
		}
	})

	t.Run("zero poll interval", func(t *testing.T) {
		setValidEnv(t)
		t.Setenv("OUTBOX_POLL_INTERVAL", "0s")
		if _, err := Load(); err == nil {
			t.Fatal("expected error")
		}
	})

	t.Run("short jwt secret", func(t *testing.T) {
		setValidEnv(t)
		t.Setenv("APP_JWT_SECRET", base64.StdEncoding.EncodeToString([]byte("short")))
		if _, err := Load(); err == nil {
			t.Fatal("expected error")
		}
	})

	t.Run("invalid base url", func(t *testing.T) {
		setValidEnv(t)
		t.Setenv("PROPERTY_BASE_URL", "localhost:8080")
		if _, err := Load(); err == nil {
			t.Fatal("expected error")
		}
	})

	t.Run("invalid port", func(t *testing.T) {
		setValidEnv(t)
		t.Setenv("PORT", "70000")
		if _, err := Load(); err == nil {
			t.Fatal("expected error")
		}
	})
}
