package billing

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/shopspring/decimal"
)

const maxRequestIDLength = 128

// Service applies billing rules on top of a Repository and the property
// internal client.
type Service struct {
	repository Repository
	property   PropertyClient
	qrBaseURL  string
	now        func() time.Time
}

// NewService creates a billing service.
func NewService(repository Repository, property PropertyClient, qrBaseURL string) *Service {
	return &Service{
		repository: repository,
		property:   property,
		qrBaseURL:  qrBaseURL,
		now:        func() time.Time { return time.Now().UTC() },
	}
}

func (s *Service) repositoryOrError() (Repository, error) {
	if s.repository == nil {
		return nil, ErrRepositoryNotConfigured
	}
	return s.repository, nil
}

// List returns every bill ordered by ID.
func (s *Service) List(ctx context.Context) ([]Bill, error) {
	repository, err := s.repositoryOrError()
	if err != nil {
		return nil, err
	}
	return repository.ListAll(ctx)
}

// Filter resolves floor numbers through property and returns matching bills.
func (s *Service) Filter(ctx context.Context, filter Filter) ([]Bill, error) {
	repository, err := s.repositoryOrError()
	if err != nil {
		return nil, err
	}

	if filter.IsOR() && !filter.HasConditions() {
		return make([]Bill, 0), nil
	}

	resolved := ResolvedFilter{Filter: filter}
	if len(filter.Floors) > 0 {
		if s.property == nil {
			return nil, ErrPropertyUnavailable
		}
		apartments, err := s.property.ListApartmentsByFloors(ctx, filter.Floors)
		if err != nil {
			return nil, err
		}
		resolved.FloorRequested = true
		resolved.FloorApartmentNumbers = make([]string, 0, len(apartments))
		for _, apartment := range apartments {
			resolved.FloorApartmentNumbers = append(resolved.FloorApartmentNumbers, apartment.ApartmentNumber)
		}
	}

	// AND with a floor condition that matches no apartment is empty, even if
	// other conditions would match.
	if !filter.IsOR() && resolved.FloorRequested && len(resolved.FloorApartmentNumbers) == 0 {
		return make([]Bill, 0), nil
	}

	// OR with only an unmatched floor condition has no branch to evaluate.
	if filter.IsOR() && resolved.FloorRequested && len(resolved.FloorApartmentNumbers) == 0 && !filter.HasNonFloorConditions() {
		return make([]Bill, 0), nil
	}

	return repository.List(ctx, resolved)
}

// Get returns one bill or ErrNotFound.
func (s *Service) Get(ctx context.Context, id int64) (*Bill, error) {
	repository, err := s.repositoryOrError()
	if err != nil {
		return nil, err
	}
	if id <= 0 {
		return nil, ErrNotFound
	}
	return repository.GetByID(ctx, id)
}

// Delete removes a bill idempotently.
func (s *Service) Delete(ctx context.Context, id int64) error {
	repository, err := s.repositoryOrError()
	if err != nil {
		return err
	}
	return repository.Delete(ctx, id)
}

// MarkPaid sets a bill to PAID. It is a compatibility endpoint; it does not
// write a payment ledger row or lastCheckTime (core behavior).
func (s *Service) MarkPaid(ctx context.Context, id int64) (*Bill, error) {
	repository, err := s.repositoryOrError()
	if err != nil {
		return nil, err
	}
	if id <= 0 {
		return nil, ErrNotFound
	}
	return repository.MarkPaid(ctx, id)
}

// Create validates and inserts an admin bill.
func (s *Service) Create(ctx context.Context, input CreateBillInput) (*Bill, error) {
	if err := s.validateBillInput(ctx, &input.ApartmentNumber, &input.ApartmentID, input.BillType, input.Amount, input.DueDate, input.Description); err != nil {
		return nil, err
	}
	repository, err := s.repositoryOrError()
	if err != nil {
		return nil, err
	}
	return repository.Create(ctx, input)
}

// Update validates and edits an admin bill. Status is not changed.
func (s *Service) Update(ctx context.Context, id int64, input UpdateBillInput) (*Bill, error) {
	if err := s.validateBillInput(ctx, &input.ApartmentNumber, &input.ApartmentID, input.BillType, input.Amount, input.DueDate, input.Description); err != nil {
		return nil, err
	}
	repository, err := s.repositoryOrError()
	if err != nil {
		return nil, err
	}
	if id <= 0 {
		return nil, ErrNotFound
	}
	return repository.Update(ctx, id, input)
}

func (s *Service) validateBillInput(
	ctx context.Context,
	apartmentNumber *string,
	apartmentID **int64,
	billType BillType,
	amount decimal.Decimal,
	dueDate *time.Time,
	description *string,
) error {
	number := *apartmentNumber
	if strings.TrimSpace(number) == "" {
		return &ValidationError{Field: "apartmentNumber", Message: "must not be blank"}
	}
	if !IsValidBillType(string(billType)) {
		return &ValidationError{Field: "billType", Message: "must not be null"}
	}
	if amount.LessThan(decimal.NewFromInt(1)) {
		return &ValidationError{Field: "amount", Message: "must be greater than or equal to 1"}
	}
	if err := s.validateFutureDueDate(dueDate); err != nil {
		return err
	}
	if description == nil {
		return &ValidationError{Field: "description", Message: "must not be null"}
	}
	if s.property == nil {
		return ErrPropertyUnavailable
	}
	apartment, err := s.property.GetApartmentByNumber(ctx, number)
	if err != nil {
		if errors.Is(err, ErrApartmentNotFound) {
			return &ValidationError{Field: "apartmentNumber", Message: "apartment does not exist"}
		}
		return err
	}
	*apartmentNumber = apartment.ApartmentNumber
	*apartmentID = &apartment.ID
	return nil
}

// ConfirmPayment records a manual payment and returns the paid bill.
func (s *Service) ConfirmPayment(ctx context.Context, id int64, confirmedBy, requestID string) (*Bill, error) {
	repository, err := s.repositoryOrError()
	if err != nil {
		return nil, err
	}
	if id <= 0 {
		return nil, ErrNotFound
	}
	requestID, err = validateRequestID("requestId", requestID, false)
	if err != nil {
		return nil, err
	}
	return repository.ConfirmPayment(ctx, ManualPaymentInput{
		BillID:      id,
		RequestID:   requestID,
		ConfirmedBy: confirmedBy,
	})
}

func validateRequestID(field, value string, required bool) (string, error) {
	value = strings.TrimSpace(value)
	if required && value == "" {
		return "", &ValidationError{Field: field, Message: "must not be blank"}
	}
	if value != "" && utf8.RuneCountInString(value) > maxRequestIDLength {
		return "", &ValidationError{
			Field:   field,
			Message: "must be at most 128 characters",
		}
	}
	return value, nil
}

// FirstOccupancy creates the initial bills for an apartment idempotently.
func (s *Service) FirstOccupancy(ctx context.Context, apartmentNumber, requestID string) (FirstOccupancyResult, error) {
	repository, err := s.repositoryOrError()
	if err != nil {
		return FirstOccupancyResult{}, err
	}
	requestID, err = validateRequestID("requestId", requestID, true)
	if err != nil {
		return FirstOccupancyResult{}, err
	}
	if s.property == nil {
		return FirstOccupancyResult{}, ErrPropertyUnavailable
	}
	apartment, err := s.property.GetApartmentByNumber(ctx, strings.TrimSpace(apartmentNumber))
	if err != nil {
		return FirstOccupancyResult{}, err
	}
	feeUnit, err := repository.GetFeeUnit(ctx)
	if err != nil {
		return FirstOccupancyResult{}, err
	}
	return repository.FirstOccupancy(ctx, FirstOccupancyInput{
		RequestID:  requestID,
		Apartment:  *apartment,
		FeeUnit:    *feeUnit,
		OccurredAt: s.now(),
		QRBaseURL:  s.qrBaseURL,
	})
}

// ListByApartment returns bills of one apartment.
func (s *Service) ListByApartment(ctx context.Context, apartmentNumber string, statuses []string) ([]Bill, error) {
	repository, err := s.repositoryOrError()
	if err != nil {
		return nil, err
	}
	return repository.ListByApartment(ctx, apartmentNumber, statuses)
}

// ListByReference returns bills sharing a payment reference code.
func (s *Service) ListByReference(ctx context.Context, referenceCode string) ([]Bill, error) {
	repository, err := s.repositoryOrError()
	if err != nil {
		return nil, err
	}
	return repository.ListByReference(ctx, referenceCode)
}

// FeeUnit returns the singleton fee unit.
func (s *Service) FeeUnit(ctx context.Context) (*FeeUnit, error) {
	repository, err := s.repositoryOrError()
	if err != nil {
		return nil, err
	}
	return repository.GetFeeUnit(ctx)
}

// validateFutureDueDate enforces the @Future rule used by the core: the
// calendar date must be strictly after today.
func (s *Service) validateFutureDueDate(dueDate *time.Time) error {
	if dueDate == nil {
		return &ValidationError{Field: "dueDate", Message: "must not be null"}
	}
	due := dueDate.UTC()
	today := s.now().UTC()
	if !time.Date(due.Year(), due.Month(), due.Day(), 0, 0, 0, 0, time.UTC).
		After(time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.UTC)) {
		return &ValidationError{Field: "dueDate", Message: "must be a future date"}
	}
	return nil
}

// todayUTC returns the current UTC calendar date at midnight.
func (s *Service) todayUTC() time.Time {
	now := s.now().UTC()
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
}

// defaultDueDate is today plus the ten-day grace period used by the core.
func (s *Service) defaultDueDate() time.Time {
	return s.todayUTC().AddDate(0, 0, 10)
}

// RemindDueSoonBills emits bill.due-soon reminders for UNPAID bills due in
// five days. The repository stamps reminder_sent_on so repeat runs on the same
// day are no-ops.
func (s *Service) RemindDueSoonBills(ctx context.Context) (int, error) {
	repository, err := s.repositoryOrError()
	if err != nil {
		return 0, err
	}
	return repository.RemindDueSoonBills(ctx, s.todayUTC())
}
