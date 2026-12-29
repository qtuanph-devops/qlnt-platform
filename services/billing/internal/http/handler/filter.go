package handler

import (
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"

	domain "github.com/qtuanph-devops/qlnt-platform/services/billing/internal/domain"
	"github.com/qtuanph-devops/qlnt-platform/services/billing/internal/platform"
)

type filterParseError struct {
	field   string
	message string
}

func (e *filterParseError) Error() string {
	return e.field + ": " + e.message
}

func parseFilter(c *gin.Context) (domain.Filter, error) {
	filter := domain.Filter{
		ApartmentNumber: strings.TrimSpace(c.Query("apartmentNumber")),
		Description:     strings.TrimSpace(c.Query("description")),
		Logic:           "AND",
	}

	if strings.EqualFold(strings.TrimSpace(c.Query("filterLogic")), "OR") {
		filter.Logic = "OR"
	}

	if raw := strings.TrimSpace(c.Query("minAmount")); raw != "" {
		value, err := decimal.NewFromString(raw)
		if err != nil {
			return domain.Filter{}, &filterParseError{field: "minAmount", message: "must be a number"}
		}
		filter.MinAmount = &value
	}
	if raw := strings.TrimSpace(c.Query("maxAmount")); raw != "" {
		value, err := decimal.NewFromString(raw)
		if err != nil {
			return domain.Filter{}, &filterParseError{field: "maxAmount", message: "must be a number"}
		}
		filter.MaxAmount = &value
	}

	filter.BillTypes = parseEnumTokens(c.Query("billType"), domain.IsValidBillType)
	filter.Statuses = parseEnumTokens(c.Query("status"), domain.IsValidBillStatus)
	filter.Floors = parseFloors(c.Query("floors"))

	if raw := strings.TrimSpace(c.Query("fromDueDate")); raw != "" {
		value, err := time.Parse("2006-01-02", raw)
		if err != nil {
			return domain.Filter{}, &filterParseError{field: "fromDueDate", message: "must be an ISO date"}
		}
		filter.FromDueDate = &value
	}
	if raw := strings.TrimSpace(c.Query("toDueDate")); raw != "" {
		value, err := time.Parse("2006-01-02", raw)
		if err != nil {
			return domain.Filter{}, &filterParseError{field: "toDueDate", message: "must be an ISO date"}
		}
		filter.ToDueDate = &value
	}

	return filter, nil
}

func parseEnumTokens(raw string, valid func(string) bool) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	values := make([]string, 0)
	for _, part := range strings.Split(raw, "|") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if valid(part) {
			values = append(values, part)
		}
	}
	return values
}

func parseFloors(raw string) []int32 {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	// The contract uses commas; older admin builds sent pipes and semicolons.
	normalized := strings.NewReplacer("|", ",", ";", ",").Replace(raw)
	floors := make([]int32, 0)
	for _, part := range strings.Split(normalized, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		value, err := strconv.ParseInt(part, 10, 32)
		if err == nil {
			floors = append(floors, int32(value))
		}
	}
	return floors
}

func parseBillDTO(dto BillDTO) (domain.BillType, decimal.Decimal, *time.Time, *string, string, error) {
	if dto.ApartmentNumber == nil {
		return "", decimal.Zero, nil, nil, "", &domain.ValidationError{Field: "apartmentNumber", Message: "must not be null"}
	}
	if dto.BillType == nil {
		return "", decimal.Zero, nil, nil, "", &domain.ValidationError{Field: "billType", Message: "must not be null"}
	}
	if dto.Amount == nil {
		return "", decimal.Zero, nil, nil, "", &domain.ValidationError{Field: "amount", Message: "must not be null"}
	}
	if dto.Description == nil {
		return "", decimal.Zero, nil, nil, "", &domain.ValidationError{Field: "description", Message: "must not be null"}
	}
	if dto.DueDate == nil {
		return "", decimal.Zero, nil, nil, "", &domain.ValidationError{Field: "dueDate", Message: "must not be null"}
	}
	dueDate, err := time.Parse("2006-01-02", strings.TrimSpace(*dto.DueDate))
	if err != nil {
		return "", decimal.Zero, nil, nil, "", &domain.ValidationError{Field: "dueDate", Message: "must be an ISO date"}
	}
	return domain.BillType(*dto.BillType), *dto.Amount, &dueDate, dto.Description, *dto.ApartmentNumber, nil
}

func writeFilterError(c *gin.Context, err error) {
	var parseErr *filterParseError
	if errors.As(err, &parseErr) {
		platform.AbortWithSpringError(c, 400, "Bad Request")
		return
	}
	platform.AbortWithSpringError(c, 400, "Bad Request")
}
