package config

import (
	"encoding/base64"
	"testing"
)

func setRequiredEnv(t *testing.T) {
	t.Helper()
	t.Setenv("PORT", "")
	t.Setenv("DATABASE_URL", "postgres://user:pass@localhost:5432/qlnt_identity")
	t.Setenv("APP_JWT_SECRET", base64.StdEncoding.EncodeToString([]byte("0123456789abcdef0123456789abcdef")))
	t.Setenv("REDIS_URL", "redis://localhost:6379/0")
	t.Setenv("APP_ADMIN_PASSWORD", "AdminPass1!")
	t.Setenv("SMTP_PORT", "")
	t.Setenv("SMTP_HOST", "")
	t.Setenv("REGISTRATION_COOKIE_SECURE", "")
}

func TestLoadSucceedsWithoutAdminPassword(t *testing.T) {
	setRequiredEnv(t)
	t.Setenv("APP_ADMIN_PASSWORD", "")

	if _, err := Load(); err != nil {
		t.Fatalf("load without APP_ADMIN_PASSWORD failed: %v", err)
	}
}

func TestLoadSMTPStartTLSDefaultsToTrue(t *testing.T) {
	setRequiredEnv(t)
	t.Setenv("SMTP_STARTTLS", "")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if !cfg.SMTPStartTLS {
		t.Fatal("SMTP_STARTTLS default is not true")
	}
	if cfg.Port != "8082" {
		t.Fatalf("port = %q", cfg.Port)
	}
	if cfg.SMTPPort != 587 {
		t.Fatalf("smtp port = %d", cfg.SMTPPort)
	}
}

func TestLoadSMTPStartTLSFalseForMailHog(t *testing.T) {
	setRequiredEnv(t)
	t.Setenv("SMTP_STARTTLS", "false")
	t.Setenv("SMTP_HOST", "localhost")
	t.Setenv("SMTP_PORT", "1025")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.SMTPStartTLS {
		t.Fatal("SMTP_STARTTLS=false was not applied")
	}
	if cfg.SMTPHost != "localhost" || cfg.SMTPPort != 1025 {
		t.Fatalf("smtp config = %s:%d", cfg.SMTPHost, cfg.SMTPPort)
	}
}

func TestLoadRejectsInvalidSMTPStartTLS(t *testing.T) {
	setRequiredEnv(t)
	t.Setenv("SMTP_STARTTLS", "maybe")

	if _, err := Load(); err == nil {
		t.Fatal("invalid SMTP_STARTTLS accepted")
	}
}
