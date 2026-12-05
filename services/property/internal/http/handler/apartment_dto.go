package handler

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	domain "github.com/qtuanph-devops/qlnt-platform/services/property/internal/domain/apartment"
)

// JSONFloat marshals a float64 the way Java Jackson marshals a Double: an
// integral value keeps a decimal part (20.0, not 20).
type JSONFloat float64

// MarshalJSON implements json.Marshaler.
func (f JSONFloat) MarshalJSON() ([]byte, error) {
	value := float64(f)
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return nil, fmt.Errorf("json: unsupported float value %v", value)
	}

	encoded := strconv.FormatFloat(value, 'f', -1, 64)
	if !strings.ContainsRune(encoded, '.') {
		encoded += ".0"
	}
	return []byte(encoded), nil
}

// ApartmentListItem is the public DTO for GET /api/apartments/list and
// /filter. Field names and nullability mirror the core's Map-based DTO.
type ApartmentListItem struct {
	ID              int64      `json:"id"`
	ApartmentNumber string     `json:"apartmentNumber"`
	RoomNumber      string     `json:"roomNumber"`
	Floor           *int32     `json:"floor"`
	Area            *JSONFloat `json:"area"`
	Status          string     `json:"status"`
	Type            string     `json:"type"`
	ResidentName    string     `json:"residentName"`
}

// BatchUpdateStatusRequest is the body of POST
// /api/apartments/batch-update-status.
type BatchUpdateStatusRequest struct {
	IDs    []int64 `json:"ids"`
	Status string  `json:"status"`
}

// BatchUpdateStatusResponse is the success body of POST
// /api/apartments/batch-update-status.
type BatchUpdateStatusResponse struct {
	Success      bool   `json:"success"`
	Message      string `json:"message"`
	UpdatedCount int64  `json:"updatedCount"`
}

// toApartmentListItems converts domain apartments to the public DTO.
//
// The core calls apartment.getStatus().name() and apartment.getType().name()
// in convertToDto, so a null status/type throws a NullPointerException and the
// endpoint returns 500. Returning ok=false reproduces that behavior instead of
// emitting "status": null. Seed data never has nulls.
func toApartmentListItems(apartments []domain.Apartment) ([]ApartmentListItem, bool) {
	items := make([]ApartmentListItem, 0, len(apartments))
	for _, item := range apartments {
		if item.Status == nil || item.Type == nil {
			return nil, false
		}

		dto := ApartmentListItem{
			ID:              item.ID,
			ApartmentNumber: item.ApartmentNumber,
			RoomNumber:      item.RoomNumber,
			Status:          *item.Status,
			Type:            *item.Type,
			ResidentName:    item.ResidentName,
		}
		if item.Floor != nil {
			floor := *item.Floor
			dto.Floor = &floor
		}
		if item.Area != nil {
			area := JSONFloat(*item.Area)
			dto.Area = &area
		}
		items = append(items, dto)
	}
	return items, true
}
