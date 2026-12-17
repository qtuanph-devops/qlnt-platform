package handler

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/qtuanph-devops/qlnt-platform/services/bff/internal/service"
)

// parseResidentFilter reads the shared resident filter query. Repeated and
// comma-separated values are both accepted, matching Spring's List binding.
func parseResidentFilter(c *gin.Context) (service.ResidentFilterQuery, error) {
	query := service.ResidentFilterQuery{
		FullName:    firstNonEmpty(c.Query("fullName"), c.Query("fullname")),
		Username:    c.Query("username"),
		Role:        c.Query("role"),
		FilterLogic: c.Query("filterLogic"),
	}

	if raw := strings.TrimSpace(c.Query("floor")); raw != "" {
		floor, err := strconv.ParseInt(raw, 10, 32)
		if err != nil {
			return query, fmt.Errorf("%w: floor must be an integer", service.ErrInvalidInput)
		}
		value := int32(floor)
		query.Floor = &value
	}

	floors, err := parseFloors(c.QueryArray("floors"))
	if err != nil {
		return query, err
	}
	query.Floors = floors
	query.ApartmentNumbers = splitValues(c.QueryArray("apartment"), ",", "|")
	query.ResidentStatuses = splitValues(c.QueryArray("residentStatus"), "|", ",")

	if raw := strings.TrimSpace(c.Query("status")); raw != "" {
		value, err := strconv.ParseBool(raw)
		if err != nil {
			return query, fmt.Errorf("%w: status must be true or false", service.ErrInvalidInput)
		}
		query.Activation = &value
	}

	return query, nil
}

func parseFloors(rawValues []string) ([]int32, error) {
	values := splitValues(rawValues, ",", "|")
	floors := make([]int32, 0, len(values))
	for _, value := range values {
		parsed, err := strconv.ParseInt(value, 10, 32)
		if err != nil {
			return nil, fmt.Errorf("%w: floors must be integers", service.ErrInvalidInput)
		}
		floors = append(floors, int32(parsed))
	}
	return floors, nil
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func splitValues(rawValues []string, separators ...string) []string {
	result := make([]string, 0, len(rawValues))
	for _, raw := range rawValues {
		parts := []string{raw}
		for _, separator := range separators {
			next := make([]string, 0, len(parts))
			for _, part := range parts {
				next = append(next, strings.Split(part, separator)...)
			}
			parts = next
		}
		for _, part := range parts {
			if trimmed := strings.TrimSpace(part); trimmed != "" {
				result = append(result, trimmed)
			}
		}
	}
	return result
}

func parsePathID(c *gin.Context) (int64, error) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, errors.New("invalid user id")
	}
	return id, nil
}
