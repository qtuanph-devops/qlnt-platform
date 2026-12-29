package backfill

import (
	"strings"
	"testing"
)

func setConfigEnv(t *testing.T, core, billing, property, propertyService string) {
	t.Helper()
	t.Setenv("CORE_DATABASE_URL", core)
	t.Setenv("BILLING_DATABASE_URL", billing)
	t.Setenv("PROPERTY_DATABASE_URL", property)
	t.Setenv("PROPERTY_SERVICE_DATABASE_URL", propertyService)
	t.Setenv("DRY_RUN", "")
	t.Setenv("BATCH_SIZE", "")
}

func TestLoadConfigFromEnvRequiresBillingURL(t *testing.T) {
	// PROPERTY_DATABASE_URL must never be used as a fallback billing target.
	setConfigEnv(t, "postgres://core", "", "postgres://property", "")

	_, err := LoadConfigFromEnv()
	if err == nil {
		t.Fatal("LoadConfigFromEnv() error = nil, want missing BILLING_DATABASE_URL")
	}
	if !strings.Contains(err.Error(), "BILLING_DATABASE_URL") {
		t.Errorf("error = %q, want BILLING_DATABASE_URL", err)
	}
}

func TestLoadConfigFromEnvBillingTargetAndPropertyCheck(t *testing.T) {
	setConfigEnv(t, "postgres://core", "postgres://billing", "postgres://property", "")

	cfg, err := LoadConfigFromEnv()
	if err != nil {
		t.Fatalf("LoadConfigFromEnv() error = %v", err)
	}
	if cfg.TargetDatabaseURL != "postgres://billing" {
		t.Errorf("TargetDatabaseURL = %q, want postgres://billing", cfg.TargetDatabaseURL)
	}
	if cfg.PropertyDatabaseURL != "postgres://property" {
		t.Errorf("PropertyDatabaseURL = %q, want postgres://property", cfg.PropertyDatabaseURL)
	}
	if !cfg.DryRun {
		t.Error("DryRun = false, want true by default")
	}
	if cfg.BatchSize != DefaultBatchSize {
		t.Errorf("BatchSize = %d, want %d", cfg.BatchSize, DefaultBatchSize)
	}
}

func TestLoadConfigFromEnvPropertyServiceAliasWins(t *testing.T) {
	setConfigEnv(t, "postgres://core", "postgres://billing", "postgres://property", "postgres://property-service")

	cfg, err := LoadConfigFromEnv()
	if err != nil {
		t.Fatalf("LoadConfigFromEnv() error = %v", err)
	}
	if cfg.PropertyDatabaseURL != "postgres://property-service" {
		t.Errorf("PropertyDatabaseURL = %q, want postgres://property-service", cfg.PropertyDatabaseURL)
	}
}
