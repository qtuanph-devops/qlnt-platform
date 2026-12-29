package platform

import "github.com/shopspring/decimal"

// ParseDecimal parses a numeric string from PostgreSQL.
func ParseDecimal(value string) (decimal.Decimal, error) {
	return decimal.NewFromString(value)
}
