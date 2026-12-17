package config_test

import (
	"encoding/base64"
	"strings"
	"testing"

	"github.com/qtuanph-devops/qlnt-platform/services/reporting/internal/config"
)

func setValidEnv(t *testing.T) {
	t.Helper()
	t.Setenv("PORT", "")
	t.Setenv("APP_JWT_SECRET", base64.StdEncoding.EncodeToString([]byte("0123456789abcdef0123456789abcdef")))
	t.Setenv("APP_CORS_ALLOWED_ORIGINS", "")
	t.Setenv("IDENTITY_BASE_URL", "http://identity:8082/")
	t.Setenv("IDENTITY_INTERNAL_TOKEN", "id-token")
	t.Setenv("PROPERTY_BASE_URL", "http://property:8080/")
	t.Setenv("PROPERTY_INTERNAL_TOKEN", "prop-token")
	t.Setenv("BILLING_BASE_URL", "http://billing:8081/")
	t.Setenv("BILLING_INTERNAL_TOKEN", "bill-token")
	t.Setenv("REPORTING_REQUEST_TIMEOUT_SECONDS", "")
}

func TestLoadDefaults(t *testing.T) {
	setValidEnv(t)
	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Port != "8083" {
		t.Errorf("Port = %q, want 8083", cfg.Port)
	}
	if cfg.RequestTimeoutSeconds != 15 {
		t.Errorf("RequestTimeoutSeconds = %d, want 15", cfg.RequestTimeoutSeconds)
	}
	if cfg.BillingBaseURL != "http://billing:8081" {
		t.Errorf("BillingBaseURL = %q, want trailing slash trimmed", cfg.BillingBaseURL)
	}
}

func TestLoadRejectsMissingEnv(t *testing.T) {
	setValidEnv(t)
	t.Setenv("BILLING_INTERNAL_TOKEN", "")
	_, err := config.Load()
	if err == nil || !strings.Contains(err.Error(), "BILLING_INTERNAL_TOKEN") {
		t.Fatalf("Load() error = %v, want BILLING_INTERNAL_TOKEN", err)
	}
}

func TestLoadRejectsInvalidTimeout(t *testing.T) {
	setValidEnv(t)
	t.Setenv("REPORTING_REQUEST_TIMEOUT_SECONDS", "999")
	if _, err := config.Load(); err == nil {
		t.Fatal("Load() accepted out-of-range timeout")
	}
}
