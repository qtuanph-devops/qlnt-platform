// Package config loads the gateway's environment configuration.
package config

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	defaultPort              = "9090"
	defaultCORSAllowedOrigin = "http://localhost:3000"
	defaultGatewayTimeout    = 30 * time.Second
	defaultRateLimitAPI      = 300
	defaultRateLimitAuth     = 60
	defaultRateLimitWindow   = 60 * time.Second
)

// Config holds the gateway runtime configuration.
type Config struct {
	Port               string
	CORSAllowedOrigins []string
	IdentityURL        *url.URL
	PropertyURL        *url.URL
	BillingURL         *url.URL
	NotificationURL    *url.URL
	BFFURL             *url.URL
	ReportingURL       *url.URL
	GatewayTimeout     time.Duration
	RedisURL           string
	RateLimitAPI       int
	RateLimitAuth      int
	RateLimitWindow    time.Duration
}

// Load reads and validates the gateway environment.
func Load() (*Config, error) {
	cfg := &Config{
		Port:               envString("PORT", defaultPort),
		CORSAllowedOrigins: envCSV("APP_CORS_ALLOWED_ORIGINS", defaultCORSAllowedOrigin),
		RedisURL:           strings.TrimSpace(envString("REDIS_URL", "")),
	}

	timeout, err := envDuration("GATEWAY_TIMEOUT", defaultGatewayTimeout)
	if err != nil {
		return nil, fmt.Errorf("GATEWAY_TIMEOUT must be a duration: %w", err)
	}
	if timeout <= 0 {
		return nil, fmt.Errorf("GATEWAY_TIMEOUT must be positive, got %s", timeout)
	}
	cfg.GatewayTimeout = timeout

	rateWindow, err := envDuration("GATEWAY_RATE_LIMIT_WINDOW", defaultRateLimitWindow)
	if err != nil {
		return nil, fmt.Errorf("GATEWAY_RATE_LIMIT_WINDOW must be a duration: %w", err)
	}
	if rateWindow <= 0 {
		return nil, fmt.Errorf("GATEWAY_RATE_LIMIT_WINDOW must be positive, got %s", rateWindow)
	}
	cfg.RateLimitWindow = rateWindow

	rateAPI, err := strconv.Atoi(envString("GATEWAY_RATE_LIMIT_API", strconv.Itoa(defaultRateLimitAPI)))
	if err != nil || rateAPI < 1 {
		return nil, fmt.Errorf("GATEWAY_RATE_LIMIT_API must be a positive integer")
	}
	cfg.RateLimitAPI = rateAPI

	rateAuth, err := strconv.Atoi(envString("GATEWAY_RATE_LIMIT_AUTH", strconv.Itoa(defaultRateLimitAuth)))
	if err != nil || rateAuth < 1 {
		return nil, fmt.Errorf("GATEWAY_RATE_LIMIT_AUTH must be a positive integer")
	}
	cfg.RateLimitAuth = rateAuth

	if err := validatePort(cfg.Port); err != nil {
		return nil, err
	}

	upstreams := []struct {
		env    string
		target **url.URL
	}{
		{env: "IDENTITY_URL", target: &cfg.IdentityURL},
		{env: "PROPERTY_URL", target: &cfg.PropertyURL},
		{env: "BILLING_URL", target: &cfg.BillingURL},
		{env: "NOTIFICATION_URL", target: &cfg.NotificationURL},
		{env: "BFF_URL", target: &cfg.BFFURL},
		{env: "REPORTING_URL", target: &cfg.ReportingURL},
	}

	raw := make([]string, len(upstreams))
	var missing []string
	for i, upstream := range upstreams {
		raw[i] = strings.TrimSpace(envString(upstream.env, ""))
		if raw[i] == "" {
			missing = append(missing, upstream.env)
		}
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("missing required environment variables: %s", strings.Join(missing, ", "))
	}

	for i, upstream := range upstreams {
		parsed, err := parseUpstream(upstream.env, raw[i])
		if err != nil {
			return nil, err
		}
		*upstream.target = parsed
	}

	return cfg, nil
}

func parseUpstream(env, raw string) (*url.URL, error) {
	parsed, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("%s must be a valid URL: %w", env, err)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return nil, fmt.Errorf("%s must use http or https, got %q", env, parsed.Scheme)
	}
	if parsed.Host == "" {
		return nil, fmt.Errorf("%s must include a host", env)
	}
	if parsed.User != nil {
		return nil, fmt.Errorf("%s must not include userinfo", env)
	}
	if parsed.RawQuery != "" || parsed.Fragment != "" {
		return nil, fmt.Errorf("%s must not include a query or fragment", env)
	}
	parsed.Path = strings.TrimRight(parsed.Path, "/")
	parsed.RawPath = ""
	return parsed, nil
}

func validatePort(value string) error {
	port, err := strconv.Atoi(value)
	if err != nil || port < 1 || port > 65535 {
		return fmt.Errorf("PORT must be an integer between 1 and 65535, got %q", value)
	}
	return nil
}
