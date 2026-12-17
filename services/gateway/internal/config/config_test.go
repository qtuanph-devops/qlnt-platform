package config

import (
	"strings"
	"testing"
	"time"
)

func TestLoadDefaults(t *testing.T) {
	setValidUpstreams(t, "http://identity:8082/")
	t.Setenv("PORT", "")
	t.Setenv("APP_CORS_ALLOWED_ORIGINS", "")
	t.Setenv("GATEWAY_TIMEOUT", "")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if cfg.Port != "9090" {
		t.Errorf("Port = %q, want 9090", cfg.Port)
	}
	if cfg.GatewayTimeout != 30*time.Second {
		t.Errorf("GatewayTimeout = %s, want 30s", cfg.GatewayTimeout)
	}
	if len(cfg.CORSAllowedOrigins) != 1 || cfg.CORSAllowedOrigins[0] != "http://localhost:3000" {
		t.Errorf("CORSAllowedOrigins = %v, want [http://localhost:3000]", cfg.CORSAllowedOrigins)
	}
	if got := cfg.IdentityURL.String(); got != "http://identity:8082" {
		t.Errorf("IdentityURL = %q, want trailing slash trimmed", got)
	}
	if got := cfg.BFFURL.String(); got != "http://bff:8085" {
		t.Errorf("BFFURL = %q, want http://bff:8085", got)
	}
}

func TestLoadRequiresEveryUpstream(t *testing.T) {
	setValidUpstreams(t, "http://identity:8082")
	t.Setenv("BFF_URL", "")

	_, err := Load()
	if err == nil {
		t.Fatal("Load() error = nil, want missing BFF_URL error")
	}
	if !strings.Contains(err.Error(), "BFF_URL") {
		t.Errorf("Load() error = %q, want BFF_URL", err)
	}
}

func TestLoadRejectsInvalidValues(t *testing.T) {
	tests := []struct {
		name    string
		key     string
		value   string
		wantErr string
	}{
		{name: "port not a number", key: "PORT", value: "nine", wantErr: "PORT"},
		{name: "port out of range", key: "PORT", value: "70000", wantErr: "PORT"},
		{name: "timeout not a duration", key: "GATEWAY_TIMEOUT", value: "soon", wantErr: "GATEWAY_TIMEOUT"},
		{name: "timeout zero", key: "GATEWAY_TIMEOUT", value: "0s", wantErr: "positive"},
		{name: "upstream scheme", key: "IDENTITY_URL", value: "ftp://identity:8082", wantErr: "http or https"},
		{name: "upstream host", key: "PROPERTY_URL", value: "http://", wantErr: "host"},
		{name: "upstream userinfo", key: "IDENTITY_URL", value: "http://user:secret@identity:8082", wantErr: "userinfo"},
		{name: "upstream query", key: "BILLING_URL", value: "http://billing:8081?x=1", wantErr: "query"},
		{name: "upstream invalid", key: "NOTIFICATION_URL", value: "://notification", wantErr: "NOTIFICATION_URL"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setValidUpstreams(t, "http://identity:8082")
			t.Setenv("PORT", "9090")
			t.Setenv("GATEWAY_TIMEOUT", "30s")
			t.Setenv(tt.key, tt.value)

			_, err := Load()
			if err == nil {
				t.Fatal("Load() error = nil, want validation error")
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("Load() error = %q, want substring %q", err, tt.wantErr)
			}
		})
	}
}

func setValidUpstreams(t *testing.T, identityURL string) {
	t.Helper()
	t.Setenv("IDENTITY_URL", identityURL)
	t.Setenv("PROPERTY_URL", "http://property:8080")
	t.Setenv("BILLING_URL", "http://billing:8081")
	t.Setenv("NOTIFICATION_URL", "http://notification:8084")
	t.Setenv("BFF_URL", "http://bff:8085")
	t.Setenv("REPORTING_URL", "http://reporting:8083")
}
