// Package config loads and validates the BFF runtime configuration.
package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
)

const (
	defaultPort              = "8085"
	defaultCORSAllowedOrigin = "http://localhost:3000"
)

// Config holds runtime configuration loaded from environment variables.
type Config struct {
	Port               string
	JWTSecret          string
	CORSAllowedOrigins []string

	IdentityBaseURL       string
	IdentityInternalToken string
	PropertyBaseURL       string
	PropertyInternalToken string
	BillingBaseURL        string
	BillingInternalToken  string

	RequestTimeoutSeconds int
	RedisURL              string
}

// Load reads configuration from the environment and validates required values.
func Load() (*Config, error) {
	cfg := &Config{
		Port:                  envOrDefault("PORT", defaultPort),
		JWTSecret:             strings.TrimSpace(os.Getenv("APP_JWT_SECRET")),
		CORSAllowedOrigins:    splitCSV(envOrDefault("APP_CORS_ALLOWED_ORIGINS", defaultCORSAllowedOrigin)),
		IdentityBaseURL:       trimURL(os.Getenv("IDENTITY_BASE_URL")),
		IdentityInternalToken: strings.TrimSpace(os.Getenv("IDENTITY_INTERNAL_TOKEN")),
		PropertyBaseURL:       trimURL(os.Getenv("PROPERTY_BASE_URL")),
		PropertyInternalToken: strings.TrimSpace(os.Getenv("PROPERTY_INTERNAL_TOKEN")),
		BillingBaseURL:        trimURL(os.Getenv("BILLING_BASE_URL")),
		BillingInternalToken:  strings.TrimSpace(os.Getenv("BILLING_INTERNAL_TOKEN")),
		RedisURL:              strings.TrimSpace(os.Getenv("REDIS_URL")),
	}

	timeout, err := strconv.Atoi(envOrDefault("BFF_REQUEST_TIMEOUT_SECONDS", "10"))
	if err != nil || timeout < 1 || timeout > 120 {
		return nil, fmt.Errorf("BFF_REQUEST_TIMEOUT_SECONDS must be an integer between 1 and 120")
	}
	cfg.RequestTimeoutSeconds = timeout

	var missing []string
	for name, value := range map[string]string{
		"APP_JWT_SECRET":          cfg.JWTSecret,
		"IDENTITY_BASE_URL":       cfg.IdentityBaseURL,
		"IDENTITY_INTERNAL_TOKEN": cfg.IdentityInternalToken,
		"PROPERTY_BASE_URL":       cfg.PropertyBaseURL,
		"PROPERTY_INTERNAL_TOKEN": cfg.PropertyInternalToken,
		"BILLING_BASE_URL":        cfg.BillingBaseURL,
		"BILLING_INTERNAL_TOKEN":  cfg.BillingInternalToken,
	} {
		if value == "" {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("missing required environment variables: %s", strings.Join(sortedStrings(missing), ", "))
	}

	if err := validatePort(cfg.Port); err != nil {
		return nil, err
	}
	if _, err := cfg.JWTKey(); err != nil {
		return nil, err
	}
	for name, value := range map[string]string{
		"IDENTITY_BASE_URL": cfg.IdentityBaseURL,
		"PROPERTY_BASE_URL": cfg.PropertyBaseURL,
		"BILLING_BASE_URL":  cfg.BillingBaseURL,
	} {
		if err := validateURL(value); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
	}

	return cfg, nil
}

// JWTKey decodes APP_JWT_SECRET the same way as the Spring core
// (standard base64) and enforces a minimum of 32 bytes.
func (c *Config) JWTKey() ([]byte, error) {
	return parseBase64Key(c.JWTSecret)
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

func trimURL(value string) string {
	return strings.TrimRight(strings.TrimSpace(value), "/")
}

func envOrDefault(key, fallback string) string {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	return value
}

func splitCSV(value string) []string {
	parts := strings.Split(value, ",")
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			result = append(result, trimmed)
		}
	}
	return result
}

func sortedStrings(values []string) []string {
	result := append([]string(nil), values...)
	for i := 1; i < len(result); i++ {
		for j := i; j > 0 && result[j] < result[j-1]; j-- {
			result[j], result[j-1] = result[j-1], result[j]
		}
	}
	return result
}
