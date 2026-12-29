package platform

import (
	"fmt"
	"strings"
	"time"
)

// FormatDateTime renders a java.time.LocalDateTime JSON value.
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
