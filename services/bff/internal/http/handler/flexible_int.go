package handler

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// flexibleInt64 accepts either a JSON number or a quoted decimal integer. The
// current admin UI sometimes sends age as an input string, while the API
// contract and other clients send a number.
type flexibleInt64 int64

// UnmarshalJSON implements json.Unmarshaler.
func (f *flexibleInt64) UnmarshalJSON(data []byte) error {
	raw := strings.TrimSpace(string(data))
	if raw == "" || raw == "null" {
		return nil
	}
	if strings.HasPrefix(raw, `"`) {
		var text string
		if err := json.Unmarshal(data, &text); err != nil {
			return fmt.Errorf("age must be an integer: %w", err)
		}
		raw = strings.TrimSpace(text)
	}
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return fmt.Errorf("age must be an integer: %w", err)
	}
	*f = flexibleInt64(value)
	return nil
}

// Int64 returns nil for an absent/null value and a pointer otherwise.
func (f *flexibleInt64) Int64() *int64 {
	if f == nil {
		return nil
	}
	value := int64(*f)
	return &value
}
