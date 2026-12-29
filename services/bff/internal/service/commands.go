package service

import (
	"context"
	"fmt"
	"net/mail"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/qtuanph-devops/qlnt-platform/services/bff/internal/client/clienterr"
	"github.com/qtuanph-devops/qlnt-platform/services/bff/internal/model"
)

var (
	validUserRoles      = map[string]struct{}{"ADMIN": {}, "USER": {}}
	validResidentStatus = map[string]struct{}{"THUONGTRU": {}, "TAMTRU": {}, "TAMVANG": {}}
)

// AddUser creates an Identity user+resident, writes the Property projection,
// syncs occupancies and creates first-occupancy bills.
func (s *Service) AddUser(ctx context.Context, actor string, input ManualUserInput) error {
	actor, err := normalizeActor(actor)
	if err != nil {
		return err
	}
	normalized, err := normalizeManualUserInput(input)
	if err != nil {
		return err
	}
	if err := s.validateApartmentNumbers(ctx, normalized.ApartmentNumbers); err != nil {
		return err
	}

	inactive := false
	created, err := s.identity.CreateUser(ctx, actor, model.CreateUserInput{
		Name:             normalized.Name,
		Password:         normalized.Password,
		Role:             normalized.Role,
		FullName:         normalized.FullName,
		Age:              normalized.Age,
		Phone:            normalized.Phone,
		Email:            normalized.Email,
		ApartmentNumbers: normalized.ApartmentNumbers,
		Status:           normalized.Status,
		Activation:       &inactive,
	})
	if err != nil {
		return err
	}

	resident, err := s.resolveResident(ctx, created)
	if err != nil {
		return err
	}
	if err := s.syncResidentProperty(ctx, resident, normalized.ApartmentNumbers); err != nil {
		return err
	}
	// Activate only after Identity creation, projection, occupancy and Billing
	// have succeeded. A failure before this point leaves the account inactive.
	if err := s.identity.ActivateUser(ctx, actor, created.ID); err != nil {
		return err
	}
	s.bumpCache(ctx)
	return nil
}

// EditUser updates Identity, rewrites the projection and syncs occupancies. It
// creates first-occupancy bills only for apartments Property reports as newly
// occupied.
func (s *Service) EditUser(ctx context.Context, actor string, userID int64, input ResidentUpdateInput) error {
	actor, err := normalizeActor(actor)
	if err != nil {
		return err
	}
	normalized, err := normalizeResidentUpdate(input)
	if err != nil {
		return err
	}
	if err := s.validateApartmentNumbers(ctx, normalized.ApartmentNumbers); err != nil {
		return err
	}

	user, resident, err := s.loadUserResident(ctx, userID)
	if err != nil {
		return err
	}

	role := normalized.Role
	if role == "" {
		role = strings.TrimSpace(user.Role)
	}
	if role == "" {
		return fmt.Errorf("user %d has no role", userID)
	}

	if err := s.identity.UpdateUser(ctx, actor, userID, model.UpdateUserInput{
		FullName:         normalized.FullName,
		Age:              normalized.Age,
		Phone:            normalized.Phone,
		Role:             role,
		ApartmentNumbers: normalized.ApartmentNumbers,
		Status:           normalized.Status,
	}); err != nil {
		return err
	}

	updated := *resident
	updated.FullName = normalized.FullName
	if normalized.Age != nil {
		updated.Age = normalized.Age
	}
	if normalized.Phone != nil {
		updated.Phone = normalized.Phone
	}
	if normalized.Status != nil {
		updated.Status = normalized.Status
	}
	updated.ApartmentNumbers = normalized.ApartmentNumbers

	if err := s.syncResidentProperty(ctx, &updated, normalized.ApartmentNumbers); err != nil {
		return err
	}
	s.bumpCache(ctx)
	return nil
}

// ActivateUser prepares the projection, occupancy and first-occupancy bills
// first, then activates the Identity account. A Property/Billing failure leaves
// the account inactive, so M4's activation gate blocks access and the whole
// operation can be retried safely.
func (s *Service) ActivateUser(ctx context.Context, actor string, userID int64) error {
	actor, err := normalizeActor(actor)
	if err != nil {
		return err
	}
	_, resident, err := s.loadUserResident(ctx, userID)
	if err != nil {
		return err
	}
	if err := s.validateApartmentNumbers(ctx, resident.ApartmentNumbers); err != nil {
		return err
	}
	if err := s.syncResidentProperty(ctx, resident, resident.ApartmentNumbers); err != nil {
		return err
	}
	if err := s.identity.ActivateUser(ctx, actor, userID); err != nil {
		return err
	}
	s.bumpCache(ctx)
	return nil
}

// DeactivateUser deactivates the Identity account first, then clears the
// occupancies. If Property cleanup fails the user stays deactivated; the
// returned error is retryable and the account is not re-activated.
func (s *Service) DeactivateUser(ctx context.Context, actor string, userID int64) error {
	actor, err := normalizeActor(actor)
	if err != nil {
		return err
	}
	_, resident, err := s.loadUserResident(ctx, userID)
	if err != nil {
		return err
	}
	if err := s.identity.DeactivateUser(ctx, actor, userID); err != nil {
		return err
	}
	if _, err := s.property.SyncResidentApartments(ctx, resident.ID, []string{}); err != nil {
		return &CleanupError{UserID: userID, Command: "deactivated", Err: err}
	}
	s.bumpCache(ctx)
	return nil
}

// DeleteUser deletes the Identity user+resident first, then removes occupancies
// and the projection. If Property cleanup fails the user stays deleted; the
// returned error is retryable and the account is not restored.
func (s *Service) DeleteUser(ctx context.Context, actor string, userID int64) error {
	actor, err := normalizeActor(actor)
	if err != nil {
		return err
	}
	_, resident, err := s.loadUserResident(ctx, userID)
	if err != nil {
		return err
	}
	if err := s.identity.DeleteUser(ctx, actor, userID); err != nil {
		return err
	}
	if _, err := s.property.SyncResidentApartments(ctx, resident.ID, []string{}); err != nil {
		return &CleanupError{UserID: userID, Command: "deleted", Err: err}
	}
	if err := s.property.DeleteProjection(ctx, resident.ID); err != nil {
		return &CleanupError{UserID: userID, Command: "deleted", Err: err}
	}
	s.bumpCache(ctx)
	return nil
}

// BatchActivate activates users concurrently (bounded) and reports failures.
func (s *Service) BatchActivate(ctx context.Context, actor string, ids []int64) (*BatchActivateResult, error) {
	actor, err := normalizeActor(actor)
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return nil, fmt.Errorf("%w: no users selected", ErrInvalidInput)
	}
	result := &BatchActivateResult{FailedIDs: []int64{}, FailedReasons: make(map[int64]string)}
	sem := make(chan struct{}, 5)
	var (
		mu sync.Mutex
		wg sync.WaitGroup
	)
	for _, id := range ids {
		id := id
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			err := s.ActivateUser(ctx, actor, id)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				result.FailedIDs = append(result.FailedIDs, id)
				result.FailedReasons[id] = err.Error()
				return
			}
			result.ActivatedCount++
		}()
	}
	wg.Wait()
	sort.Slice(result.FailedIDs, func(i, j int) bool { return result.FailedIDs[i] < result.FailedIDs[j] })
	result.Success = result.ActivatedCount > 0
	if result.ActivatedCount > 0 {
		s.bumpCache(ctx)
	}
	return result, nil
}

// BatchDelete deletes users concurrently (bounded) and reports failures.
func (s *Service) BatchDelete(ctx context.Context, actor string, ids []int64) (*BatchDeleteResult, error) {
	actor, err := normalizeActor(actor)
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return nil, fmt.Errorf("%w: no users selected", ErrInvalidInput)
	}
	result := &BatchDeleteResult{FailedIDs: []int64{}, FailedReasons: make(map[int64]string)}
	sem := make(chan struct{}, 5)
	var (
		mu sync.Mutex
		wg sync.WaitGroup
	)
	for _, id := range ids {
		id := id
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			err := s.DeleteUser(ctx, actor, id)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				result.FailedIDs = append(result.FailedIDs, id)
				result.FailedReasons[id] = err.Error()
				return
			}
			result.DeletedCount++
		}()
	}
	wg.Wait()
	sort.Slice(result.FailedIDs, func(i, j int) bool { return result.FailedIDs[i] < result.FailedIDs[j] })
	result.Success = len(result.FailedIDs) == 0
	if result.DeletedCount > 0 {
		s.bumpCache(ctx)
	}
	return result, nil
}

func (s *Service) loadUserResident(ctx context.Context, userID int64) (*model.User, *model.Resident, error) {
	if userID <= 0 {
		return nil, nil, fmt.Errorf("%w: invalid user id", ErrInvalidInput)
	}

	user, err := s.identity.GetUser(ctx, userID)
	if err != nil {
		if clienterr.IsNotFound(err) {
			return nil, nil, fmt.Errorf("%w: user %d", ErrNotFound, userID)
		}
		return nil, nil, err
	}

	if user.Resident != nil && user.Resident.ID > 0 {
		return user, user.Resident, nil
	}

	var resident *model.Resident
	if user.ResidentID != nil && *user.ResidentID > 0 {
		resident, err = s.identity.GetResident(ctx, *user.ResidentID)
	} else {
		resident, err = s.identity.GetResidentByUser(ctx, userID)
	}
	if err != nil {
		if clienterr.IsNotFound(err) {
			return nil, nil, fmt.Errorf("%w: resident of user %d", ErrNotFound, userID)
		}
		return nil, nil, err
	}
	return user, resident, nil
}

func (s *Service) resolveResident(ctx context.Context, user *model.User) (*model.Resident, error) {
	if user.Resident != nil && user.Resident.ID > 0 {
		return user.Resident, nil
	}
	if user.ResidentID != nil && *user.ResidentID > 0 {
		return s.identity.GetResident(ctx, *user.ResidentID)
	}
	return s.identity.GetResidentByUser(ctx, user.ID)
}

func (s *Service) validateApartmentNumbers(ctx context.Context, apartmentNumbers []string) error {
	numbers := uniqueNonEmpty(apartmentNumbers)
	if len(numbers) == 0 {
		return nil
	}
	apartments, err := s.property.ListApartments(ctx)
	if err != nil {
		return err
	}
	existing := make(map[string]struct{}, len(apartments))
	for _, apartment := range apartments {
		existing[apartment.ApartmentNumber] = struct{}{}
	}
	for _, number := range numbers {
		if _, ok := existing[number]; !ok {
			return fmt.Errorf("%w: apartment %s does not exist", ErrInvalidInput, number)
		}
	}
	return nil
}

// syncResidentProperty runs the Property/Billing part of the activation flow
// shared by add, edit and activate.
func (s *Service) syncResidentProperty(ctx context.Context, resident *model.Resident, apartmentNumbers []string) error {
	if resident.ID <= 0 {
		return fmt.Errorf("resident id is missing")
	}
	if err := s.property.UpsertProjection(ctx, projectionFromResident(resident)); err != nil {
		return err
	}
	sync, err := s.property.SyncResidentApartments(ctx, resident.ID, apartmentNumbers)
	if err != nil {
		return err
	}
	entries := sync.FirstOccupancy
	if len(entries) == 0 && len(sync.FirstOccupancyApartmentNumbers) > 0 {
		// Compatibility fallback for an older Property build that does not
		// return occupancy refs. It cannot distinguish re-occupancy; this
		// should not happen in the current repo.
		for _, number := range uniqueNonEmpty(sync.FirstOccupancyApartmentNumbers) {
			entries = append(entries, model.FirstOccupancy{ApartmentNumber: number})
		}
	}
	return s.createFirstOccupancyBills(ctx, resident.ID, entries)
}

func (s *Service) createFirstOccupancyBills(ctx context.Context, residentID int64, entries []model.FirstOccupancy) error {
	seen := make(map[string]struct{}, len(entries))
	for _, entry := range entries {
		apartmentNumber := strings.TrimSpace(entry.ApartmentNumber)
		if apartmentNumber == "" {
			continue
		}
		key := apartmentNumber + ":" + strconv.FormatInt(entry.OccupancyID, 10)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}

		requestID := legacyFirstOccupancyRequestID(apartmentNumber, residentID)
		if entry.OccupancyID > 0 {
			requestID = firstOccupancyRequestID(apartmentNumber, residentID, entry.OccupancyID)
		}
		if err := s.billing.CreateFirstOccupancyBills(ctx, apartmentNumber, requestID); err != nil {
			return &BillingError{ApartmentNumber: apartmentNumber, RequestID: requestID, Err: err}
		}
		if err := s.property.MarkBillingComplete(ctx, residentID, apartmentNumber); err != nil {
			return fmt.Errorf(
				"first-occupancy billing succeeded for apartment %s but property acknowledgement failed: %w",
				apartmentNumber,
				err,
			)
		}
	}
	return nil
}

func firstOccupancyRequestID(apartmentNumber string, residentID, occupancyID int64) string {
	return fmt.Sprintf("first-occupancy:%s:%d:%d", apartmentNumber, residentID, occupancyID)
}

// legacyFirstOccupancyRequestID is used only when Property returns the legacy
// apartment-number list without occupancy refs. It has no tenancy component and
// therefore cannot distinguish a re-occupancy.
func legacyFirstOccupancyRequestID(apartmentNumber string, residentID int64) string {
	return fmt.Sprintf("first-occupancy:%s:%d", apartmentNumber, residentID)
}

func projectionFromResident(resident *model.Resident) model.Projection {
	role := strings.TrimSpace(resident.Role)
	if role == "" {
		role = "RESIDENT"
	}
	email := resident.Email
	return model.Projection{
		ResidentID: resident.ID,
		FullName:   resident.FullName,
		Email:      &email,
		Phone:      resident.Phone,
		Age:        resident.Age,
		Gender:     resident.Gender,
		Status:     resident.Status,
		Role:       &role,
	}
}

func normalizeActor(actor string) (string, error) {
	actor = strings.TrimSpace(actor)
	if actor == "" {
		return "", fmt.Errorf("%w: actor subject is required", ErrForbidden)
	}
	return actor, nil
}

func normalizeManualUserInput(input ManualUserInput) (ManualUserInput, error) {
	input.Name = strings.TrimSpace(input.Name)
	input.Role = strings.ToUpper(strings.TrimSpace(input.Role))
	input.FullName = strings.TrimSpace(input.FullName)
	input.Email = strings.TrimSpace(input.Email)
	input.Phone = trimOptional(input.Phone)
	input.Status = normalizeStatus(input.Status)
	input.ApartmentNumbers = uniqueNonEmpty(input.ApartmentNumbers)

	if input.Name == "" {
		return input, fmt.Errorf("%w: name is required", ErrInvalidInput)
	}
	if input.FullName == "" {
		return input, fmt.Errorf("%w: fullName is required", ErrInvalidInput)
	}
	if len(input.Password) < 8 {
		return input, fmt.Errorf("%w: password must be at least 8 characters", ErrInvalidInput)
	}
	if input.Email == "" {
		return input, fmt.Errorf("%w: email is required", ErrInvalidInput)
	}
	if err := validateEmail(input.Email); err != nil {
		return input, err
	}
	if input.Role == "" {
		input.Role = "USER"
	}
	if _, ok := validUserRoles[input.Role]; !ok {
		return input, fmt.Errorf("%w: role must be ADMIN or USER", ErrInvalidInput)
	}
	if err := validateStatus(input.Status); err != nil {
		return input, err
	}
	return input, nil
}

func normalizeResidentUpdate(input ResidentUpdateInput) (ResidentUpdateInput, error) {
	input.FullName = strings.TrimSpace(input.FullName)
	input.Role = strings.ToUpper(strings.TrimSpace(input.Role))
	input.Phone = trimOptional(input.Phone)
	input.Status = normalizeStatus(input.Status)
	input.ApartmentNumbers = uniqueNonEmpty(input.ApartmentNumbers)

	if input.FullName == "" {
		return input, fmt.Errorf("%w: fullName is required", ErrInvalidInput)
	}
	if input.Role != "" {
		if _, ok := validUserRoles[input.Role]; !ok {
			return input, fmt.Errorf("%w: role must be ADMIN or USER", ErrInvalidInput)
		}
	}
	if err := validateStatus(input.Status); err != nil {
		return input, err
	}
	return input, nil
}

func validateEmail(value string) error {
	parsed, err := mail.ParseAddress(value)
	if err != nil || parsed.Address != value {
		return fmt.Errorf("%w: email is invalid", ErrInvalidInput)
	}
	return nil
}

func validateStatus(status *string) error {
	if status == nil {
		return nil
	}
	if _, ok := validResidentStatus[*status]; !ok {
		return fmt.Errorf("%w: status must be THUONGTRU, TAMTRU or TAMVANG", ErrInvalidInput)
	}
	return nil
}

func normalizeStatus(status *string) *string {
	if status == nil {
		return nil
	}
	trimmed := strings.ToUpper(strings.TrimSpace(*status))
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func trimOptional(value *string) *string {
	if value == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*value)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}
