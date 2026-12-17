package config

import (
	"encoding/base64"
	"strings"
	"testing"
)

func setRequiredEnv(t *testing.T) {
	t.Helper()
	t.Setenv("DATABASE_URL", "postgres://user:pass@localhost:5432/qlnt_billing")
	t.Setenv("APP_JWT_SECRET", base64.StdEncoding.EncodeToString([]byte("0123456789abcdef0123456789abcdef")))
	t.Setenv("PROPERTY_BASE_URL", "http://localhost:8080")
	t.Setenv("BILLING_REMINDER_HOUR", "")
	t.Setenv("BILLING_REMINDER_ENABLED", "")
}

func TestLoadReminderDefaults(t *testing.T) {
	setRequiredEnv(t)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if !cfg.ReminderEnabled {
		t.Fatal("ReminderEnabled = false, want true by default")
	}
	if cfg.ReminderHour != 8 {
		t.Fatalf("ReminderHour = %d, want 8", cfg.ReminderHour)
	}
}

func TestLoadReminderOverrides(t *testing.T) {
	setRequiredEnv(t)
	t.Setenv("BILLING_REMINDER_HOUR", "19")
	t.Setenv("BILLING_REMINDER_ENABLED", "false")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if cfg.ReminderEnabled {
		t.Fatal("ReminderEnabled = true, want false")
	}
	if cfg.ReminderHour != 19 {
		t.Fatalf("ReminderHour = %d, want 19", cfg.ReminderHour)
	}
}

func TestLoadRejectsInvalidReminderSettings(t *testing.T) {
	setRequiredEnv(t)
	t.Setenv("BILLING_REMINDER_HOUR", "24")

	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "BILLING_REMINDER_HOUR") {
		t.Fatalf("hour error = %v", err)
	}

	t.Setenv("BILLING_REMINDER_HOUR", "8")
	t.Setenv("BILLING_REMINDER_ENABLED", "sometimes")
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "BILLING_REMINDER_ENABLED") {
		t.Fatalf("enabled error = %v", err)
	}
}
