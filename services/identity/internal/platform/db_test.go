package platform

import (
	"context"
	"testing"
)

func TestNewDBPoolRejectsInvalidURL(t *testing.T) {
	if _, err := NewDBPool(context.Background(), "not a database URL"); err == nil {
		t.Fatal("NewDBPool() error = nil, want parse error")
	}
}

func TestPingDBNilPool(t *testing.T) {
	if err := PingDB(context.Background(), nil); err == nil {
		t.Fatal("PingDB(nil) error = nil, want configuration error")
	}
}

func TestCloseDBPoolNil(t *testing.T) {
	CloseDBPool(nil)
}
