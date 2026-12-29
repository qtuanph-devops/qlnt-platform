package handler

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	domain "github.com/qtuanph-devops/qlnt-platform/services/billing/internal/domain"
)

// FeeUnitHandler serves the public admin fee-unit API.
type FeeUnitHandler struct {
	service *domain.Service
	logger  *slog.Logger
}

// NewFeeUnitHandler creates a fee-unit handler.
func NewFeeUnitHandler(service *domain.Service, logger *slog.Logger) *FeeUnitHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &FeeUnitHandler{service: service, logger: logger}
}

// FeeUnitOptionResponse is one per-type entry used by the admin fee-unit
// dropdown. The raw rates are promoted so clients can inspect the singleton
// without a second request.
type FeeUnitOptionResponse struct {
	ID     int64  `json:"id"`
	Code   string `json:"code"`
	Name   string `json:"name"`
	Price  int64  `json:"price"`
	Unit   string `json:"unit"`
	Active bool   `json:"active"`
	FeeUnitRates
}

// FeeUnitRates is the raw singleton rate set.
type FeeUnitRates struct {
	ApartmentPricePerM2        int64 `json:"apartmentPricePerM2"`
	ServiceFeePerM2            int64 `json:"serviceFeePerM2"`
	MotorbikeParkingFeeByMonth int64 `json:"motorbikeParkingFeeByMonth"`
	MotorbikeParkingFeeByHour  int64 `json:"motorbikeParkingFeeByHour"`
	CarParkingFeeByMonth       int64 `json:"carParkingFeeByMonth"`
	CarParkingFeeByHour        int64 `json:"carParkingFeeByHour"`
	WaterFeePerM3              int64 `json:"waterFeePerM3"`
	ElectricityFeePerKWh       int64 `json:"electricityFeePerKWh"`
}

// FeeUnitDTO is the full singleton body. Pointers distinguish an omitted rate
// from a legitimate zero.
type FeeUnitDTO struct {
	ID                         *int64 `json:"id"`
	ApartmentPricePerM2        *int64 `json:"apartmentPricePerM2"`
	ServiceFeePerM2            *int64 `json:"serviceFeePerM2"`
	MotorbikeParkingFeeByMonth *int64 `json:"motorbikeParkingFeeByMonth"`
	MotorbikeParkingFeeByHour  *int64 `json:"motorbikeParkingFeeByHour"`
	CarParkingFeeByMonth       *int64 `json:"carParkingFeeByMonth"`
	CarParkingFeeByHour        *int64 `json:"carParkingFeeByHour"`
	WaterFeePerM3              *int64 `json:"waterFeePerM3"`
	ElectricityFeePerKWh       *int64 `json:"electricityFeePerKWh"`
}

// List handles GET /api/fee-units. The Java-compatible frontend expects one
// entry per selectable utility type, ordered WATER then ELECTRICITY.
func (h *FeeUnitHandler) List(c *gin.Context) {
	unit, err := h.service.FeeUnit(c.Request.Context())
	if err != nil {
		writeServiceError(c, h.logger, err)
		return
	}
	c.JSON(http.StatusOK, toFeeUnitOptions(*unit))
}

func toFeeUnitOptions(unit domain.FeeUnit) []FeeUnitOptionResponse {
	rates := FeeUnitRates{
		ApartmentPricePerM2:        unit.ApartmentPricePerM2,
		ServiceFeePerM2:            unit.ServiceFeePerM2,
		MotorbikeParkingFeeByMonth: unit.MotorbikeParkingFeeByMonth,
		MotorbikeParkingFeeByHour:  unit.MotorbikeParkingFeeByHour,
		CarParkingFeeByMonth:       unit.CarParkingFeeByMonth,
		CarParkingFeeByHour:        unit.CarParkingFeeByHour,
		WaterFeePerM3:              unit.WaterFeePerM3,
		ElectricityFeePerKWh:       unit.ElectricityFeePerKWh,
	}
	return []FeeUnitOptionResponse{
		{
			ID:           1,
			Code:         string(domain.TypeWater),
			Name:         "Nước",
			Price:        unit.WaterFeePerM3,
			Unit:         "m³",
			Active:       true,
			FeeUnitRates: rates,
		},
		{
			ID:           2,
			Code:         string(domain.TypeElectricity),
			Name:         "Điện",
			Price:        unit.ElectricityFeePerKWh,
			Unit:         "kWh",
			Active:       true,
			FeeUnitRates: rates,
		},
	}
}

// Update handles PUT /api/fee-units.
func (h *FeeUnitHandler) Update(c *gin.Context) {
	var dto FeeUnitDTO
	if err := c.ShouldBindJSON(&dto); err != nil {
		writeServiceError(c, h.logger, &domain.ValidationError{Field: "body", Message: "must be a JSON object"})
		return
	}
	unit, err := dto.toDomain()
	if err != nil {
		writeServiceError(c, h.logger, err)
		return
	}
	updated, err := h.service.UpdateFeeUnit(c.Request.Context(), unit)
	if err != nil {
		writeServiceError(c, h.logger, err)
		return
	}
	c.JSON(http.StatusOK, updated)
}

func (dto FeeUnitDTO) toDomain() (domain.FeeUnit, error) {
	apartmentPrice, err := requiredRate("apartmentPricePerM2", dto.ApartmentPricePerM2)
	if err != nil {
		return domain.FeeUnit{}, err
	}
	serviceFee, err := requiredRate("serviceFeePerM2", dto.ServiceFeePerM2)
	if err != nil {
		return domain.FeeUnit{}, err
	}
	motorbikeMonth, err := requiredRate("motorbikeParkingFeeByMonth", dto.MotorbikeParkingFeeByMonth)
	if err != nil {
		return domain.FeeUnit{}, err
	}
	motorbikeHour, err := requiredRate("motorbikeParkingFeeByHour", dto.MotorbikeParkingFeeByHour)
	if err != nil {
		return domain.FeeUnit{}, err
	}
	carMonth, err := requiredRate("carParkingFeeByMonth", dto.CarParkingFeeByMonth)
	if err != nil {
		return domain.FeeUnit{}, err
	}
	carHour, err := requiredRate("carParkingFeeByHour", dto.CarParkingFeeByHour)
	if err != nil {
		return domain.FeeUnit{}, err
	}
	water, err := requiredRate("waterFeePerM3", dto.WaterFeePerM3)
	if err != nil {
		return domain.FeeUnit{}, err
	}
	electricity, err := requiredRate("electricityFeePerKWh", dto.ElectricityFeePerKWh)
	if err != nil {
		return domain.FeeUnit{}, err
	}

	return domain.FeeUnit{
		ID:                         1,
		ApartmentPricePerM2:        apartmentPrice,
		ServiceFeePerM2:            serviceFee,
		MotorbikeParkingFeeByMonth: motorbikeMonth,
		MotorbikeParkingFeeByHour:  motorbikeHour,
		CarParkingFeeByMonth:       carMonth,
		CarParkingFeeByHour:        carHour,
		WaterFeePerM3:              water,
		ElectricityFeePerKWh:       electricity,
	}, nil
}

func requiredRate(field string, value *int64) (int64, error) {
	if value == nil {
		return 0, &domain.ValidationError{Field: field, Message: "must not be null"}
	}
	return *value, nil
}
