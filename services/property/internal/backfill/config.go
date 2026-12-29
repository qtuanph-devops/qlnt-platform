package backfill

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
)

const (
	// DefaultBatchSize is the number of rows written per transaction.
	DefaultBatchSize = 500
	// MinBatchSize is the smallest accepted write batch.
	MinBatchSize = 500
	// MaxBatchSize is the largest accepted write batch.
	MaxBatchSize = 1000
)

// Config holds the runtime configuration of the backfill job.
type Config struct {
	// CoreDatabaseURL points at the legacy core database (bluemoon_db).
	CoreDatabaseURL string
	// PropertyDatabaseURL points at the property service database.
	PropertyDatabaseURL string
	// DryRun reads and reports but performs no writes.
	DryRun bool
	// BatchSize is the number of rows per write transaction.
	BatchSize int
}

// LoadConfigFromEnv reads CORE_DATABASE_URL, PROPERTY_DATABASE_URL, DRY_RUN
// and BATCH_SIZE from the process environment.
func LoadConfigFromEnv() (Config, error) {
	cfg := Config{
		CoreDatabaseURL:     strings.TrimSpace(os.Getenv("CORE_DATABASE_URL")),
		PropertyDatabaseURL: strings.TrimSpace(os.Getenv("PROPERTY_DATABASE_URL")),
		BatchSize:           DefaultBatchSize,
	}

	var missing []string
	if cfg.CoreDatabaseURL == "" {
		missing = append(missing, "CORE_DATABASE_URL")
	}
	if cfg.PropertyDatabaseURL == "" {
		missing = append(missing, "PROPERTY_DATABASE_URL")
	}
	if len(missing) > 0 {
		return Config{}, fmt.Errorf("missing required environment variables: %s", strings.Join(missing, ", "))
	}

	dryRun, err := parseBoolEnv("DRY_RUN", false)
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
	if strings.TrimSpace(c.PropertyDatabaseURL) == "" {
		problems = append(problems, "property database URL is empty")
	}
	if c.BatchSize < MinBatchSize || c.BatchSize > MaxBatchSize {
		problems = append(problems, fmt.Sprintf("batch size must be between %d and %d", MinBatchSize, MaxBatchSize))
	}
	if len(problems) > 0 {
		return errors.New(strings.Join(problems, "; "))
	}
	return nil
}
