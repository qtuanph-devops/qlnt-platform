// Package config loads the identity service environment.
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	libconfig "github.com/qtuanph-devops/qlnt-platform/services/go-common/config"
)

const (
	defaultPort              = "8082"
	defaultCORSAllowedOrigin = "http://localhost:3000"
	defaultSMTPPort          = 587
)

// Config holds runtime configuration loaded from environment variables.
type Config struct {
	Port                     string
	DatabaseURL              string
	JWTSecret                string
	CORSAllowedOrigins       []string
	InternalToken            string
	RedisURL                 string
	AdminPassword            string
	SMTPHost                 string
	SMTPPort                 int
	SMTPUsername             string
	SMTPPassword             string
	SMTPFrom                 string
	SMTPStartTLS             bool
	RegistrationCookieSecure bool
}

// Load reads configuration and validates required values.
func Load() (*Config, error) {
	smtpPort, err := libconfig.Int("SMTP_PORT", defaultSMTPPort)
	if err != nil {
		return nil, err
	}
	if smtpPort < 1 || smtpPort > 65535 {
		return nil, fmt.Errorf("SMTP_PORT must be between 1 and 65535, got %d", smtpPort)
	}

	secureCookie, err := boolEnv("REGISTRATION_COOKIE_SECURE", false)
	if err != nil {
		return nil, err
	}
	smtpStartTLS, err := boolEnv("SMTP_STARTTLS", true)
	if err != nil {
		return nil, err
	}

	cfg := &Config{
		Port:                     libconfig.String("PORT", defaultPort),
		DatabaseURL:              libconfig.String("DATABASE_URL", ""),
		JWTSecret:                libconfig.String("APP_JWT_SECRET", ""),
		CORSAllowedOrigins:       libconfig.CSV("APP_CORS_ALLOWED_ORIGINS", defaultCORSAllowedOrigin),
		InternalToken:            libconfig.String("IDENTITY_INTERNAL_TOKEN", ""),
		RedisURL:                 libconfig.String("REDIS_URL", ""),
		AdminPassword:            os.Getenv("APP_ADMIN_PASSWORD"),
		SMTPHost:                 libconfig.String("SMTP_HOST", ""),
		SMTPPort:                 smtpPort,
		SMTPUsername:             libconfig.String("SMTP_USERNAME", ""),
		SMTPPassword:             os.Getenv("SMTP_PASSWORD"),
		SMTPFrom:                 libconfig.String("SMTP_FROM", ""),
		SMTPStartTLS:             smtpStartTLS,
		RegistrationCookieSecure: secureCookie,
	}

	var missing []string
	if cfg.DatabaseURL == "" {
		missing = append(missing, "DATABASE_URL")
	}
	if cfg.JWTSecret == "" {
		missing = append(missing, "APP_JWT_SECRET")
	}
	if cfg.RedisURL == "" {
		missing = append(missing, "REDIS_URL")
	}
	if cfg.AdminPassword == "" {
		missing = append(missing, "APP_ADMIN_PASSWORD")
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

// JWTKey decodes APP_JWT_SECRET the same way as the shared services.
func (c *Config) JWTKey() ([]byte, error) {
	key, err := libconfig.Base64Key(c.JWTSecret)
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

func boolEnv(key string, fallback bool) (bool, error) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback, nil
	}
	value, err := strconv.ParseBool(raw)
	if err != nil {
		return false, fmt.Errorf("%s must be a boolean: %w", key, err)
	}
	return value, nil
}
