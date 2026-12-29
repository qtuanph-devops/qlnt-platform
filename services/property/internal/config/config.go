package config

import (
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
)

const (
	defaultPort              = "8080"
	defaultCORSAllowedOrigin = "http://localhost:3000"
)

// Config holds runtime configuration loaded from environment variables.
type Config struct {
	Port               string
	DatabaseURL        string
	JWTSecret          string
	CORSAllowedOrigins []string
	InternalToken      string
	IdentityBaseURL    string
	RedisURL           string
}

// Load reads configuration from the environment and validates required values.
func Load() (*Config, error) {
	cfg := &Config{
		Port:               envOrDefault("PORT", defaultPort),
		DatabaseURL:        strings.TrimSpace(os.Getenv("DATABASE_URL")),
		JWTSecret:          strings.TrimSpace(os.Getenv("APP_JWT_SECRET")),
		CORSAllowedOrigins: splitCSV(envOrDefault("APP_CORS_ALLOWED_ORIGINS", defaultCORSAllowedOrigin)),
		InternalToken:      strings.TrimSpace(os.Getenv("PROPERTY_INTERNAL_TOKEN")),
		IdentityBaseURL:    strings.TrimRight(strings.TrimSpace(os.Getenv("IDENTITY_BASE_URL")), "/"),
		RedisURL:           strings.TrimSpace(os.Getenv("REDIS_URL")),
	}

	var missing []string
	if cfg.DatabaseURL == "" {
		missing = append(missing, "DATABASE_URL")
	}
	if cfg.JWTSecret == "" {
		missing = append(missing, "APP_JWT_SECRET")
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

	return cfg, nil
}

// JWTKey decodes APP_JWT_SECRET the same way as the Spring core (standard base64).
func (c *Config) JWTKey() ([]byte, error) {
	key, err := decodeBase64(c.JWTSecret)
	if err != nil {
		return nil, fmt.Errorf("APP_JWT_SECRET must be valid base64: %w", err)
	}
	if len(key) < 32 {
		return nil, fmt.Errorf("APP_JWT_SECRET must decode to at least 32 bytes, got %d", len(key))
	}
	return key, nil
}

func decodeBase64(value string) ([]byte, error) {
	if decoded, err := base64.StdEncoding.DecodeString(value); err == nil {
		return decoded, nil
	}
	decoded, err := base64.RawStdEncoding.DecodeString(value)
	if err != nil {
		return nil, errors.New("invalid standard base64 encoding")
	}
	return decoded, nil
}

func validatePort(value string) error {
	port, err := strconv.Atoi(value)
	if err != nil || port < 1 || port > 65535 {
		return fmt.Errorf("PORT must be an integer between 1 and 65535, got %q", value)
	}
	return nil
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
