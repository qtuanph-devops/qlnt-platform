package platform

import (
	"fmt"
	"strings"
	"time"
)

// FormatSpringTimestamp formats a time like Spring Boot's default error body,
// for example 2026-12-05T08:20:12.957+00:00.
func FormatSpringTimestamp(value time.Time) string {
	return value.UTC().Format("2006-01-02T15:04:05.000-07:00")
}

// FormatDate renders a date-only value like the Java LocalDate JSON output.
func FormatDate(value time.Time) string {
	return value.UTC().Format("2006-01-02")
}

// FormatDateTime renders a java.time.LocalDateTime JSON value. Java emits an
// optional fractional part with trailing zeros removed.
func FormatDateTime(value time.Time) string {
	value = value.UTC()
	base := value.Format("2006-01-02T15:04:05")
	nanos := value.Nanosecond()
	if nanos == 0 {
		return base
	}
	fraction := strings.TrimRight(fmt.Sprintf("%09d", nanos), "0")
	return base + "." + fraction
}

// DateOnly truncates a time to its UTC calendar date.
func DateOnly(value time.Time) time.Time {
	utc := value.UTC()
	return time.Date(utc.Year(), utc.Month(), utc.Day(), 0, 0, 0, 0, time.UTC)
}

// ParseDate parses the ISO date accepted by the core.
func ParseDate(value string) (time.Time, error) {
	return time.Parse("2006-01-02", value)
}
