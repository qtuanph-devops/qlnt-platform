package billing

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/shopspring/decimal"
)

const (
	waterReadingPrefix       = "water_"
	electricityReadingPrefix = "electricity_"
)

// CreateBatch validates the request, resolves every apartment through the
// property internal API and creates all bills atomically. The admin batch
// dropdown only offers WATER and ELECTRICITY, so every amount is derived from
// the matching fee-unit rate and a caller cannot supply its own price.
func (s *Service) CreateBatch(ctx context.Context, input BatchBillInput) ([]Bill, error) {
	if err := validateBatchBillType(input.BillType); err != nil {
		return nil, err
	}
	if err := s.validateFutureDueDate(input.DueDate); err != nil {
		return nil, err
	}
	if len(input.Apartments) == 0 {
		return nil, &ValidationError{Field: "apartments", Message: "must not be empty"}
	}

	repository, err := s.repositoryOrError()
	if err != nil {
		return nil, err
	}
	feeUnit, err := repository.GetFeeUnit(ctx)
	if err != nil {
		return nil, err
	}

	plans, err := s.batchBillPlans(ctx, input, *feeUnit)
	if err != nil {
		return nil, err
	}
	bills, err := repository.CreateBatch(ctx, plans)
	if err != nil {
		return nil, err
	}
	s.bumpCache(ctx)
	return bills, nil
}

func (s *Service) batchBillPlans(ctx context.Context, input BatchBillInput, feeUnit FeeUnit) ([]CreateBillInput, error) {
	if s.property == nil {
		return nil, ErrPropertyUnavailable
	}

	plans := make([]CreateBillInput, 0, len(input.Apartments))
	seenApartments := make(map[int64]int, len(input.Apartments))
	for index, item := range input.Apartments {
		fieldPrefix := fmt.Sprintf("apartments[%d]", index)
		if item.ApartmentID <= 0 {
			return nil, &ValidationError{Field: fieldPrefix + ".apartmentId", Message: "must be greater than 0"}
		}
		if firstIndex, exists := seenApartments[item.ApartmentID]; exists {
			return nil, &ValidationError{
				Field:   fieldPrefix + ".apartmentId",
				Message: fmt.Sprintf("duplicate apartmentId; already used at apartments[%d]", firstIndex),
			}
		}
		seenApartments[item.ApartmentID] = index
		apartment, err := s.property.GetApartmentByID(ctx, item.ApartmentID)
		if err != nil {
			if errors.Is(err, ErrApartmentNotFound) {
				return nil, &ValidationError{Field: fieldPrefix + ".apartmentId", Message: "apartment does not exist"}
			}
			return nil, err
		}

		amount, err := batchBillAmount(input.BillType, item, feeUnit, fieldPrefix)
		if err != nil {
			return nil, err
		}
		description := batchBillDescription(input.BillType, apartment.ApartmentNumber)
		apartmentID := apartment.ID
		plans = append(plans, CreateBillInput{
			ApartmentNumber: apartment.ApartmentNumber,
			ApartmentID:     &apartmentID,
			BillType:        input.BillType,
			Amount:          amount,
			DueDate:         input.DueDate,
			Description:     &description,
		})
	}
	return plans, nil
}

func validateBatchBillType(billType BillType) error {
	switch billType {
	case TypeWater, TypeElectricity:
		return nil
	default:
		return &ValidationError{Field: "billType", Message: "must be WATER or ELECTRICITY"}
	}
}

// batchBillAmount applies the batch formulas:
//
//	WATER       meterReading * waterFeePerM3
//	ELECTRICITY meterReading * electricityFeePerKWh
func batchBillAmount(billType BillType, item BatchBillItem, feeUnit FeeUnit, fieldPrefix string) (decimal.Decimal, error) {
	if item.MeterReading == nil {
		return decimal.Zero, &ValidationError{Field: fieldPrefix + ".meterReading", Message: "must not be null"}
	}
	if item.MeterReading.IsNegative() {
		return decimal.Zero, &ValidationError{Field: fieldPrefix + ".meterReading", Message: "must be greater than or equal to 0"}
	}

	rate := feeUnit.WaterFeePerM3
	if billType == TypeElectricity {
		rate = feeUnit.ElectricityFeePerKWh
	}
	amount := item.MeterReading.Mul(decimal.NewFromInt(rate))
	if amount.LessThan(decimal.NewFromInt(1)) {
		return decimal.Zero, &ValidationError{Field: fieldPrefix + ".amount", Message: "must be greater than or equal to 1"}
	}
	return amount, nil
}

func batchBillDescription(billType BillType, apartmentNumber string) string {
	if billType == TypeElectricity {
		return "phí điện căn hộ " + apartmentNumber
	}
	return "phí nước căn hộ " + apartmentNumber
}

// UpdateStatuses validates the status update and applies it atomically. The
// repository emits bill.updated only for bills whose status actually changes.
func (s *Service) UpdateStatuses(ctx context.Context, input BatchStatusUpdateInput) (int, error) {
	if !IsValidBillStatus(string(input.Status)) {
		return 0, &ValidationError{Field: "status", Message: "must be UNPAID or PAID"}
	}
	if len(input.IDs) == 0 {
		return 0, &ValidationError{Field: "ids", Message: "must not be empty"}
	}
	for _, id := range input.IDs {
		if id <= 0 {
			return 0, &ValidationError{Field: "ids", Message: "must contain positive bill IDs"}
		}
	}

	repository, err := s.repositoryOrError()
	if err != nil {
		return 0, err
	}
	confirmedBy := strings.TrimSpace(input.ConfirmedBy)
	if confirmedBy == "" {
		confirmedBy = "batch-status"
	}
	updated, err := repository.UpdateStatusBatch(ctx, input.IDs, input.Status, confirmedBy)
	if err != nil {
		return 0, err
	}
	s.bumpCache(ctx)
	return updated, nil
}

// UtilityOverview returns the apartments, rates and default due date used by
// the admin utility-bill form.
func (s *Service) UtilityOverview(ctx context.Context) (UtilityOverview, error) {
	repository, err := s.repositoryOrError()
	if err != nil {
		return UtilityOverview{}, err
	}
	if s.property == nil {
		return UtilityOverview{}, ErrPropertyUnavailable
	}

	apartments, err := s.property.ListApartments(ctx)
	if err != nil {
		return UtilityOverview{}, err
	}
	if apartments == nil {
		apartments = make([]ApartmentSnapshot, 0)
	}
	feeUnit, err := repository.GetFeeUnit(ctx)
	if err != nil {
		return UtilityOverview{}, err
	}
	return UtilityOverview{
		Apartments:     apartments,
		FeeUnit:        *feeUnit,
		DefaultDueDate: s.defaultDueDate(),
	}, nil
}

// GenerateUtilityBills creates WATER and ELECTRICITY bills for positive
// readings. Zero or missing readings are skipped, and all created bills share
// one transaction.
func (s *Service) GenerateUtilityBills(ctx context.Context, input UtilityGenerationInput) (UtilityGenerationResult, error) {
	repository, err := s.repositoryOrError()
	if err != nil {
		return UtilityGenerationResult{}, err
	}
	if err := s.validateFutureDueDate(input.DueDate); err != nil {
		return UtilityGenerationResult{}, err
	}
	if s.property == nil {
		return UtilityGenerationResult{}, ErrPropertyUnavailable
	}

	feeUnit, err := repository.GetFeeUnit(ctx)
	if err != nil {
		return UtilityGenerationResult{}, err
	}

	plans, err := s.utilityBillPlans(ctx, input, *feeUnit)
	if err != nil {
		return UtilityGenerationResult{}, err
	}
	if len(plans) == 0 {
		return UtilityGenerationResult{Bills: make([]Bill, 0)}, nil
	}

	bills, err := repository.CreateBatch(ctx, plans)
	if err != nil {
		return UtilityGenerationResult{}, err
	}
	s.bumpCache(ctx)
	return UtilityGenerationResult{Bills: bills}, nil
}

func (s *Service) utilityBillPlans(ctx context.Context, input UtilityGenerationInput, feeUnit FeeUnit) ([]CreateBillInput, error) {
	keys := sortedReadingKeys(input.Readings)
	apartments := make(map[string]*ApartmentSnapshot)
	seenReadings := make(map[string]string, len(keys))
	plans := make([]CreateBillInput, 0, len(keys))

	for _, key := range keys {
		billType, apartmentNumber, ok := parseUtilityReadingKey(key)
		if !ok {
			return nil, &ValidationError{
				Field:   "formData." + key,
				Message: "must be water_<apartmentNumber> or electricity_<apartmentNumber>",
			}
		}
		normalizedKey := string(billType) + ":" + apartmentNumber
		if firstKey, exists := seenReadings[normalizedKey]; exists {
			return nil, &ValidationError{
				Field:   "formData." + key,
				Message: "duplicate utility reading; already provided by formData." + firstKey,
			}
		}
		seenReadings[normalizedKey] = key

		reading := input.Readings[key]
		if reading.IsNegative() {
			return nil, &ValidationError{Field: "formData." + key, Message: "must be greater than or equal to 0"}
		}

		// Validate the apartment even for a zero reading. A zero reading for a
		// typo apartment must be a 400, not a silent no-op.
		apartment, err := s.apartmentForUtility(ctx, apartmentNumber, apartments)
		if err != nil {
			if errors.Is(err, ErrApartmentNotFound) {
				return nil, &ValidationError{Field: "formData." + key, Message: "apartment does not exist"}
			}
			return nil, err
		}
		if reading.IsZero() {
			continue
		}

		rate := feeUnit.WaterFeePerM3
		if billType == TypeElectricity {
			rate = feeUnit.ElectricityFeePerKWh
		}
		amount := reading.Mul(decimal.NewFromInt(rate))
		if amount.LessThan(decimal.NewFromInt(1)) {
			return nil, &ValidationError{Field: "formData." + key, Message: "amount must be greater than or equal to 1"}
		}

		description := batchBillDescription(billType, apartment.ApartmentNumber)
		apartmentID := apartment.ID
		plans = append(plans, CreateBillInput{
			ApartmentNumber: apartment.ApartmentNumber,
			ApartmentID:     &apartmentID,
			BillType:        billType,
			Amount:          amount,
			DueDate:         input.DueDate,
			Description:     &description,
		})
	}
	return plans, nil
}

func (s *Service) apartmentForUtility(ctx context.Context, apartmentNumber string, cache map[string]*ApartmentSnapshot) (*ApartmentSnapshot, error) {
	if apartment, ok := cache[apartmentNumber]; ok {
		return apartment, nil
	}
	apartment, err := s.property.GetApartmentByNumber(ctx, apartmentNumber)
	if err != nil {
		return nil, err
	}
	cache[apartmentNumber] = apartment
	return apartment, nil
}

func parseUtilityReadingKey(key string) (BillType, string, bool) {
	if strings.HasPrefix(key, waterReadingPrefix) {
		if number := strings.TrimSpace(strings.TrimPrefix(key, waterReadingPrefix)); number != "" {
			return TypeWater, number, true
		}
	}
	if strings.HasPrefix(key, electricityReadingPrefix) {
		if number := strings.TrimSpace(strings.TrimPrefix(key, electricityReadingPrefix)); number != "" {
			return TypeElectricity, number, true
		}
	}
	return "", "", false
}

func sortedReadingKeys(readings map[string]decimal.Decimal) []string {
	keys := make([]string, 0, len(readings))
	for key := range readings {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
