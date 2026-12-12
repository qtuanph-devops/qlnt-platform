package platform

import (
	"log/slog"
	"os"
)

// ServiceName is attached to every log record.
const ServiceName = "property"

// NewLogger returns a JSON logger writing to stdout.
func NewLogger() *slog.Logger {
	handler := slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo})
	return slog.New(handler).With("service", ServiceName)
}
