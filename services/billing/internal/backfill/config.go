package backfill

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
)

const (
	// DefaultBatchSize is the number of bills written per transaction.
	DefaultBatchSize = 500
	// MinBatchSize is the smallest accepted write batch.
	MinBatchSize = 1
	// MaxBatchSize is the largest accepted write batch.
	MaxBatchSize = 10000
)

// Config holds the runtime configuration of the billing backfill job.
type Config struct {
	// CoreDatabaseURL points at the legacy core database (bluemoon_db).
	CoreDatabaseURL string
	// TargetDatabaseURL points at the billing service database (qlnt_billing).
	TargetDatabaseURL string
	// PropertyDatabaseURL optionally points at the property service database.
	// It is only used by the orphan-bill reconciliation check.
	PropertyDatabaseURL string
	// DryRun reads and reports but performs no writes. It defaults to true.
	DryRun bool
	// BatchSize is the number of rows per write transaction.
	BatchSize int
}

// LoadConfigFromEnv reads the environment used by cmd/backfill.
//
// Required:
//   - CORE_DATABASE_URL
//   - BILLING_DATABASE_URL
//
// Optional:
//   - PROPERTY_DATABASE_URL points at the property service database for the
//     orphan-bill check. It is never used as the billing target.
//   - PROPERTY_SERVICE_DATABASE_URL is an explicit alias for the same property
//     database and takes precedence when both are set.
//   - DRY_RUN (default true), BATCH_SIZE (default 500).
func LoadConfigFromEnv() (Config, error) {
	coreURL := strings.TrimSpace(os.Getenv("CORE_DATABASE_URL"))
	billingURL := strings.TrimSpace(os.Getenv("BILLING_DATABASE_URL"))
	propertyURL := strings.TrimSpace(os.Getenv("PROPERTY_DATABASE_URL"))
	propertyServiceURL := strings.TrimSpace(os.Getenv("PROPERTY_SERVICE_DATABASE_URL"))

	propertyDatabaseURL := propertyServiceURL
	if propertyDatabaseURL == "" {
		propertyDatabaseURL = propertyURL
	}

	cfg := Config{
		CoreDatabaseURL:     coreURL,
		TargetDatabaseURL:   billingURL,
		PropertyDatabaseURL: propertyDatabaseURL,
		BatchSize:           DefaultBatchSize,
	}

	var missing []string
	if cfg.CoreDatabaseURL == "" {
		missing = append(missing, "CORE_DATABASE_URL")
	}
	if cfg.TargetDatabaseURL == "" {
		missing = append(missing, "BILLING_DATABASE_URL")
	}
	if len(missing) > 0 {
		return Config{}, fmt.Errorf("missing required environment variables: %s", strings.Join(missing, ", "))
	}

	dryRun, err := parseBoolEnv("DRY_RUN", true)
	if err != nil {
		return Config{}, err
	}
	cfg.DryRun = dryRun

	rawBatch := strings.TrimSpace(os.Getenv("BATCH_SIZE"))
	if rawBatch != "" {
		size, err := strconv.Atoi(rawBatch)
		if err != nil {
			return Config{}, fmt.Errorf("BATCH_SIZE must be an integer: %w", err)
		}
		if size < MinBatchSize || size > MaxBatchSize {
			return Config{}, fmt.Errorf("BATCH_SIZE must be between %d and %d, got %d", MinBatchSize, MaxBatchSize, size)
		}
		cfg.BatchSize = size
	}

	return cfg, nil
}

func parseBoolEnv(name string, fallback bool) (bool, error) {
	raw := strings.TrimSpace(os.Getenv(name))
	if raw == "" {
		return fallback, nil
	}
	value, err := strconv.ParseBool(raw)
	if err != nil {
		return false, fmt.Errorf("%s must be a boolean (true/false/1/0): %w", name, err)
	}
	return value, nil
}

// validate guards programmatic callers that do not use LoadConfigFromEnv.
func (c Config) validate() error {
	var problems []string
	if strings.TrimSpace(c.CoreDatabaseURL) == "" {
		problems = append(problems, "core database URL is empty")
	}
	if strings.TrimSpace(c.TargetDatabaseURL) == "" {
		problems = append(problems, "billing target database URL is empty")
	}
	if c.BatchSize < MinBatchSize || c.BatchSize > MaxBatchSize {
		problems = append(problems, fmt.Sprintf("batch size must be between %d and %d", MinBatchSize, MaxBatchSize))
	}
	if len(problems) > 0 {
		return errors.New(strings.Join(problems, "; "))
	}
	return nil
}
