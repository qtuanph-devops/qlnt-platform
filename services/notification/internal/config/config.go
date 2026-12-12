// Package config loads notification service configuration from the environment.
package config

import (
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	sharedconfig "github.com/qtuanph-devops/qlnt-platform/services/go-common/config"
)

const (
	defaultPort              = "8084"
	defaultCORSAllowedOrigin = "http://localhost:3000"
	defaultOutboxPoll        = 2 * time.Second
)

// Config holds runtime configuration loaded from environment variables.
type Config struct {
	Port                  string
	DatabaseURL           string
	JWTSecret             string
	CORSAllowedOrigins    []string
	InternalToken         string
	IdentityBaseURL       string
	IdentityInternalToken string
	PropertyBaseURL       string
	PropertyInternalToken string
	BillingBaseURL        string
	BillingInternalToken  string
	OutboxPollInterval    time.Duration
}

// Load reads configuration from the environment and validates required values.
func Load() (*Config, error) {
	pollInterval, err := sharedconfig.Duration("OUTBOX_POLL_INTERVAL", defaultOutboxPoll)
	if err != nil {
		return nil, err
	}

	cfg := &Config{
		Port:                  sharedconfig.String("PORT", defaultPort),
		DatabaseURL:           strings.TrimSpace(sharedconfig.String("DATABASE_URL", "")),
		JWTSecret:             strings.TrimSpace(sharedconfig.String("APP_JWT_SECRET", "")),
		CORSAllowedOrigins:    sharedconfig.CSV("APP_CORS_ALLOWED_ORIGINS", defaultCORSAllowedOrigin),
		InternalToken:         strings.TrimSpace(sharedconfig.String("NOTIFICATION_INTERNAL_TOKEN", "")),
		IdentityBaseURL:       trimBaseURL(sharedconfig.String("IDENTITY_BASE_URL", "")),
		IdentityInternalToken: strings.TrimSpace(sharedconfig.String("IDENTITY_INTERNAL_TOKEN", "")),
		PropertyBaseURL:       trimBaseURL(sharedconfig.String("PROPERTY_BASE_URL", "")),
		PropertyInternalToken: strings.TrimSpace(sharedconfig.String("PROPERTY_INTERNAL_TOKEN", "")),
		BillingBaseURL:        trimBaseURL(sharedconfig.String("BILLING_BASE_URL", "")),
		BillingInternalToken:  strings.TrimSpace(sharedconfig.String("BILLING_INTERNAL_TOKEN", "")),
		OutboxPollInterval:    pollInterval,
	}

	missing := make([]string, 0, 5)
	for _, item := range []struct{ name, value string }{
		{name: "DATABASE_URL", value: cfg.DatabaseURL},
		{name: "APP_JWT_SECRET", value: cfg.JWTSecret},
		{name: "IDENTITY_BASE_URL", value: cfg.IdentityBaseURL},
		{name: "PROPERTY_BASE_URL", value: cfg.PropertyBaseURL},
		{name: "BILLING_BASE_URL", value: cfg.BillingBaseURL},
	} {
		if item.value == "" {
			missing = append(missing, item.name)
		}
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("missing required environment variables: %s", strings.Join(missing, ", "))
	}

	if err := validatePort(cfg.Port); err != nil {
		return nil, err
	}
	if _, err := cfg.JWTKey(); err != nil {
		return nil, err
	}
	for _, item := range []struct{ name, value string }{
		{name: "IDENTITY_BASE_URL", value: cfg.IdentityBaseURL},
		{name: "PROPERTY_BASE_URL", value: cfg.PropertyBaseURL},
		{name: "BILLING_BASE_URL", value: cfg.BillingBaseURL},
	} {
		if err := validateURL(item.value); err != nil {
			return nil, fmt.Errorf("%s: %w", item.name, err)
		}
	}
	if cfg.OutboxPollInterval <= 0 {
		return nil, errors.New("OUTBOX_POLL_INTERVAL must be positive")
	}

	return cfg, nil
}

// JWTKey decodes APP_JWT_SECRET like Identity and the Java core (standard
// base64, at least 32 decoded bytes).
func (c *Config) JWTKey() ([]byte, error) {
	key, err := sharedconfig.Base64Key(c.JWTSecret)
	if err != nil {
		return nil, fmt.Errorf("APP_JWT_SECRET: %w", err)
	}
	return key, nil
}

func validatePort(value string) error {
	port, err := strconv.Atoi(value)
	if err != nil || port < 1 || port > 65535 {
		return fmt.Errorf("PORT must be an integer between 1 and 65535, got %q", value)
	}
	return nil
}

func validateURL(value string) error {
	parsed, err := url.Parse(value)
	if err != nil {
		return err
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return fmt.Errorf("must use http or https, got %q", parsed.Scheme)
	}
	if parsed.Host == "" {
		return errors.New("must include a host")
	}
	return nil
}

func trimBaseURL(value string) string {
	return strings.TrimRight(strings.TrimSpace(value), "/")
}
