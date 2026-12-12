package service

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"testing"

	"github.com/qtuanph-devops/qlnt-platform/services/bff/internal/client/clienterr"
	"github.com/qtuanph-devops/qlnt-platform/services/bff/internal/model"
)

type fakeIdentity struct {
	mu sync.Mutex

	getUser           func(context.Context, int64) (*model.User, error)
	getUserByUsername func(context.Context, string) (*model.User, error)
	getResident       func(context.Context, int64) (*model.Resident, error)
	getResidentByUser func(context.Context, int64) (*model.Resident, error)
	listUsers         func(context.Context) ([]model.User, error)
	createUser        func(context.Context, string, model.CreateUserInput) (*model.User, error)
	updateUser        func(context.Context, string, int64, model.UpdateUserInput) error
	deleteUser        func(context.Context, string, int64) error
	activateUser      func(context.Context, string, int64) error
	deactivateUser    func(context.Context, string, int64) error
	listResidents     func(context.Context, model.UserFilter) ([]model.Resident, error)
	batchGetResidents func(context.Context, []int64) ([]model.Resident, error)

	calls []string
}

func (f *fakeIdentity) record(call string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, call)
}

func (f *fakeIdentity) GetUser(ctx context.Context, id int64) (*model.User, error) {
	f.record("identity.getUser")
	if f.getUser == nil {
		return nil, errors.New("unexpected GetUser")
	}
	return f.getUser(ctx, id)
}

func (f *fakeIdentity) GetUserByUsername(ctx context.Context, username string) (*model.User, error) {
	f.record("identity.getUserByUsername")
	if f.getUserByUsername == nil {
		return nil, errors.New("unexpected GetUserByUsername")
	}
	return f.getUserByUsername(ctx, username)
}

func (f *fakeIdentity) GetResident(ctx context.Context, id int64) (*model.Resident, error) {
	f.record("identity.getResident")
	if f.getResident == nil {
		return nil, errors.New("unexpected GetResident")
	}
	return f.getResident(ctx, id)
}

func (f *fakeIdentity) GetResidentByUser(ctx context.Context, userID int64) (*model.Resident, error) {
	f.record("identity.getResidentByUser")
	if f.getResidentByUser == nil {
		return nil, errors.New("unexpected GetResidentByUser")
	}
	return f.getResidentByUser(ctx, userID)
}

func (f *fakeIdentity) ListUsers(ctx context.Context) ([]model.User, error) {
	f.record("identity.listUsers")
	if f.listUsers == nil {
		return []model.User{}, nil
	}
	return f.listUsers(ctx)
}

func (f *fakeIdentity) CreateUser(ctx context.Context, actor string, input model.CreateUserInput) (*model.User, error) {
	f.record("identity.createUser")
	if f.createUser == nil {
		return nil, errors.New("unexpected CreateUser")
	}
	return f.createUser(ctx, actor, input)
}

func (f *fakeIdentity) UpdateUser(ctx context.Context, actor string, id int64, input model.UpdateUserInput) error {
	f.record("identity.updateUser")
	if f.updateUser == nil {
		return errors.New("unexpected UpdateUser")
	}
	return f.updateUser(ctx, actor, id, input)
}

func (f *fakeIdentity) DeleteUser(ctx context.Context, actor string, id int64) error {
	f.record("identity.deleteUser")
	if f.deleteUser == nil {
		return errors.New("unexpected DeleteUser")
	}
	return f.deleteUser(ctx, actor, id)
}

func (f *fakeIdentity) ActivateUser(ctx context.Context, actor string, id int64) error {
	f.record("identity.activateUser")
	if f.activateUser == nil {
		return errors.New("unexpected ActivateUser")
	}
	return f.activateUser(ctx, actor, id)
}

func (f *fakeIdentity) DeactivateUser(ctx context.Context, actor string, id int64) error {
	f.record("identity.deactivateUser")
	if f.deactivateUser == nil {
		return errors.New("unexpected DeactivateUser")
	}
	return f.deactivateUser(ctx, actor, id)
}

func (f *fakeIdentity) ListResidents(ctx context.Context, filter model.UserFilter) ([]model.Resident, error) {
	f.record("identity.listResidents")
	if f.listResidents == nil {
		return []model.Resident{}, nil
	}
	return f.listResidents(ctx, filter)
}

func (f *fakeIdentity) BatchGetResidents(ctx context.Context, ids []int64) ([]model.Resident, error) {
	f.record("identity.batchGetResidents")
	if f.batchGetResidents == nil {
		return []model.Resident{}, nil
	}
	return f.batchGetResidents(ctx, ids)
}

type fakeProperty struct {
	mu sync.Mutex

	getApartmentByNumber func(context.Context, string) (*model.Apartment, error)
	listApartments       func(context.Context) ([]model.Apartment, error)
	listOccupants        func(context.Context, int64) ([]model.Occupant, error)
	upsertProjection     func(context.Context, model.Projection) error
	deleteProjection     func(context.Context, int64) error
	syncResident         func(context.Context, int64, []string) (*model.SyncResult, error)
	markBillingComplete  func(context.Context, int64, string) error

	calls        []string
	projections  []model.Projection
	syncedSets   [][]string
	deletedPIDs  []int64
	completed    []billingCompletion
	lastResident int64
}

type billingCompletion struct {
	residentID      int64
	apartmentNumber string
}

func (f *fakeProperty) record(call string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, call)
}

func (f *fakeProperty) GetApartmentByNumber(ctx context.Context, number string) (*model.Apartment, error) {
	f.record("property.getApartmentByNumber")
	if f.getApartmentByNumber == nil {
		return nil, errors.New("unexpected GetApartmentByNumber")
	}
	return f.getApartmentByNumber(ctx, number)
}

func (f *fakeProperty) ListApartments(ctx context.Context) ([]model.Apartment, error) {
	f.record("property.listApartments")
	if f.listApartments == nil {
		return []model.Apartment{}, nil
	}
	return f.listApartments(ctx)
}

func (f *fakeProperty) ListOccupants(ctx context.Context, apartmentID int64) ([]model.Occupant, error) {
	f.record("property.listOccupants")
	if f.listOccupants == nil {
		return []model.Occupant{}, nil
	}
	return f.listOccupants(ctx, apartmentID)
}

func (f *fakeProperty) UpsertProjection(ctx context.Context, projection model.Projection) error {
	f.record("property.upsertProjection")
	f.mu.Lock()
	f.projections = append(f.projections, projection)
	f.mu.Unlock()
	if f.upsertProjection == nil {
		return nil
	}
	return f.upsertProjection(ctx, projection)
}

func (f *fakeProperty) DeleteProjection(ctx context.Context, residentID int64) error {
	f.record("property.deleteProjection")
	f.mu.Lock()
	f.deletedPIDs = append(f.deletedPIDs, residentID)
	f.mu.Unlock()
	if f.deleteProjection == nil {
		return nil
	}
	return f.deleteProjection(ctx, residentID)
}

func (f *fakeProperty) SyncResidentApartments(ctx context.Context, residentID int64, apartmentNumbers []string) (*model.SyncResult, error) {
	f.record("property.syncResidentApartments")
	copied := append([]string{}, apartmentNumbers...)
	f.mu.Lock()
	f.syncedSets = append(f.syncedSets, copied)
	f.lastResident = residentID
	f.mu.Unlock()
	if f.syncResident == nil {
		return &model.SyncResult{
			Added:                          []string{},
			Removed:                        []string{},
			FirstOccupancy:                 []model.FirstOccupancy{},
			FirstOccupancyApartmentNumbers: []string{},
		}, nil
	}
	return f.syncResident(ctx, residentID, apartmentNumbers)
}

func (f *fakeProperty) MarkBillingComplete(ctx context.Context, residentID int64, apartmentNumber string) error {
	f.record("property.markBillingComplete")
	f.mu.Lock()
	f.completed = append(f.completed, billingCompletion{residentID: residentID, apartmentNumber: apartmentNumber})
	f.mu.Unlock()
	if f.markBillingComplete == nil {
		return nil
	}
	return f.markBillingComplete(ctx, residentID, apartmentNumber)
}

type billingCall struct {
	apartmentNumber string
	requestID       string
}

type fakeBilling struct {
	mu sync.Mutex

	listBills func(context.Context, string) ([]model.Bill, error)
	first     func(context.Context, string, string) error

	calls []billingCall
}

func (f *fakeBilling) ListBillsByApartment(ctx context.Context, apartmentNumber string) ([]model.Bill, error) {
	if f.listBills == nil {
		return []model.Bill{}, nil
	}
	return f.listBills(ctx, apartmentNumber)
}

func (f *fakeBilling) CreateFirstOccupancyBills(ctx context.Context, apartmentNumber, requestID string) error {
	f.mu.Lock()
	f.calls = append(f.calls, billingCall{apartmentNumber: apartmentNumber, requestID: requestID})
	f.mu.Unlock()
	if f.first == nil {
		return nil
	}
	return f.first(ctx, apartmentNumber, requestID)
}

func activeResident(id int64, fullName, email string, apartments []string, active bool) model.Resident {
	return model.Resident{
		ID:               id,
		FullName:         fullName,
		Email:            email,
		ApartmentNumbers: apartments,
		Activation:       &active,
	}
}

func ptrInt64Value(value int64) *int64 {
	return &value
}

func TestActivateUserSuccess(t *testing.T) {
	residentID := int64(42)
	synced := false
	billed := false
	completed := false
	identity := &fakeIdentity{
		getUser: func(context.Context, int64) (*model.User, error) {
			return &model.User{ID: 7, Name: "alice", Role: "USER", ResidentID: &residentID}, nil
		},
		getResident: func(_ context.Context, id int64) (*model.Resident, error) {
			if id != residentID {
				t.Fatalf("resident id = %d", id)
			}
			return &model.Resident{
				ID:               residentID,
				FullName:         "Alice Nguyen",
				Email:            "alice@example.com",
				Role:             "RESIDENT",
				ApartmentNumbers: []string{"A0001", "A0002"},
			}, nil
		},
		activateUser: func(_ context.Context, actor string, id int64) error {
			if actor != "admin" {
				t.Fatalf("actor = %q, want admin", actor)
			}
			if id != 7 {
				t.Fatalf("activate id = %d", id)
			}
			if !synced || !billed || !completed {
				t.Fatalf("activation ran before property/billing/ack: synced=%v billed=%v completed=%v", synced, billed, completed)
			}
			return nil
		},
	}
	property := &fakeProperty{
		listApartments: func(context.Context) ([]model.Apartment, error) {
			return []model.Apartment{
				{ID: 1, ApartmentNumber: "A0001"},
				{ID: 2, ApartmentNumber: "A0002"},
			}, nil
		},
		syncResident: func(_ context.Context, id int64, apartments []string) (*model.SyncResult, error) {
			if id != residentID {
				t.Fatalf("sync resident = %d", id)
			}
			if len(apartments) != 2 {
				t.Fatalf("apartments = %v", apartments)
			}
			synced = true
			return &model.SyncResult{
				Added:                          []string{"A0001"},
				Removed:                        []string{},
				FirstOccupancy:                 []model.FirstOccupancy{{ApartmentNumber: "A0001", OccupancyID: 101}},
				FirstOccupancyApartmentNumbers: []string{"A0001"},
			}, nil
		},
		markBillingComplete: func(_ context.Context, residentID int64, apartmentNumber string) error {
			if residentID != 42 || apartmentNumber != "A0001" {
				t.Fatalf("mark complete = resident %d apartment %q", residentID, apartmentNumber)
			}
			completed = true
			return nil
		},
	}
	billing := &fakeBilling{
		first: func(context.Context, string, string) error {
			billed = true
			return nil
		},
	}

	svc := New(identity, property, billing)
	if err := svc.ActivateUser(context.Background(), "admin", 7); err != nil {
		t.Fatalf("activate user: %v", err)
	}

	if len(property.projections) != 1 {
		t.Fatalf("projections = %d", len(property.projections))
	}
	projection := property.projections[0]
	if projection.ResidentID != residentID || projection.FullName != "Alice Nguyen" || projection.Role == nil || *projection.Role != "RESIDENT" {
		t.Fatalf("projection = %+v", projection)
	}
	if len(billing.calls) != 1 {
		t.Fatalf("billing calls = %+v, want only the pending first occupancy", billing.calls)
	}
	if billing.calls[0].apartmentNumber != "A0001" || billing.calls[0].requestID != "first-occupancy:A0001:42:101" {
		t.Fatalf("billing call = %+v", billing.calls[0])
	}
	if len(property.completed) != 1 || property.completed[0].apartmentNumber != "A0001" {
		t.Fatalf("completed = %+v", property.completed)
	}
}

func TestActivateUserBillingFailureLeavesRetryableState(t *testing.T) {
	residentID := int64(42)
	identity := &fakeIdentity{
		getUser: func(context.Context, int64) (*model.User, error) {
			return &model.User{ID: 7, Role: "USER", ResidentID: &residentID}, nil
		},
		getResident: func(context.Context, int64) (*model.Resident, error) {
			return &model.Resident{
				ID:               residentID,
				FullName:         "Alice Nguyen",
				Email:            "alice@example.com",
				Role:             "RESIDENT",
				ApartmentNumbers: []string{"A0001"},
			}, nil
		},
		activateUser: func(_ context.Context, actor string, _ int64) error {
			t.Fatal("identity activation must not run when billing fails")
			return nil
		},
	}
	property := &fakeProperty{
		listApartments: func(context.Context) ([]model.Apartment, error) {
			return []model.Apartment{{ID: 1, ApartmentNumber: "A0001"}}, nil
		},
		syncResident: func(context.Context, int64, []string) (*model.SyncResult, error) {
			return &model.SyncResult{
				FirstOccupancy:                 []model.FirstOccupancy{{ApartmentNumber: "A0001", OccupancyID: 101}},
				FirstOccupancyApartmentNumbers: []string{"A0001"},
			}, nil
		},
	}
	billing := &fakeBilling{
		first: func(context.Context, string, string) error {
			return &clienterr.Error{
				Service:   "billing",
				Operation: "create first-occupancy bills",
				Message:   "down",
				Err:       clienterr.ErrUnavailable,
			}
		},
	}

	svc := New(identity, property, billing)
	err := svc.ActivateUser(context.Background(), "admin", 7)
	if err == nil {
		t.Fatal("expected error")
	}

	var billingError *BillingError
	if !errors.As(err, &billingError) {
		t.Fatalf("err = %T %v, want BillingError", err, err)
	}
	if billingError.ApartmentNumber != "A0001" {
		t.Fatalf("apartment = %q", billingError.ApartmentNumber)
	}
	if !errors.Is(err, clienterr.ErrUnavailable) {
		t.Fatalf("err does not wrap ErrUnavailable: %v", err)
	}
	if len(property.syncedSets) != 1 || len(property.syncedSets[0]) != 1 {
		t.Fatalf("occupancy must stay written for retry, synced = %+v", property.syncedSets)
	}
	if len(property.completed) != 0 {
		t.Fatalf("billing-complete must not run after a billing failure: %+v", property.completed)
	}
}

func TestActivateBillingRetryRepairsSingleApartment(t *testing.T) {
	residentID := int64(42)
	attempt := 0
	activateCalls := 0
	identity := &fakeIdentity{
		getUser: func(context.Context, int64) (*model.User, error) {
			return &model.User{ID: 7, Role: "USER", ResidentID: &residentID}, nil
		},
		getResident: func(context.Context, int64) (*model.Resident, error) {
			return &model.Resident{
				ID:               residentID,
				FullName:         "Alice",
				Email:            "alice@example.com",
				Role:             "RESIDENT",
				ApartmentNumbers: []string{"A1"},
			}, nil
		},
		activateUser: func(context.Context, string, int64) error {
			activateCalls++
			return nil
		},
	}
	property := &fakeProperty{
		listApartments: func(context.Context) ([]model.Apartment, error) {
			return []model.Apartment{{ID: 1, ApartmentNumber: "A1"}}, nil
		},
		syncResident: func(context.Context, int64, []string) (*model.SyncResult, error) {
			return &model.SyncResult{FirstOccupancy: []model.FirstOccupancy{{ApartmentNumber: "A1", OccupancyID: 70}}}, nil
		},
	}
	billing := &fakeBilling{
		first: func(context.Context, string, string) error {
			attempt++
			if attempt == 1 {
				return &clienterr.Error{Service: "billing", Operation: "first-occupancy", Message: "temporary", Err: clienterr.ErrUnavailable}
			}
			return nil
		},
	}

	svc := New(identity, property, billing)
	if err := svc.ActivateUser(context.Background(), "admin", 7); err == nil {
		t.Fatal("first activation must fail")
	}
	if activateCalls != 0 {
		t.Fatalf("identity activation ran on failed attempt")
	}
	if err := svc.ActivateUser(context.Background(), "admin", 7); err != nil {
		t.Fatalf("retry activation: %v", err)
	}
	if activateCalls != 1 {
		t.Fatalf("activate calls = %d, want 1", activateCalls)
	}
	if len(billing.calls) != 2 {
		t.Fatalf("billing calls = %+v", billing.calls)
	}
	if billing.calls[0].requestID != billing.calls[1].requestID || billing.calls[1].requestID != "first-occupancy:A1:42:70" {
		t.Fatalf("request ids = %+v", billing.calls)
	}
	if len(property.completed) != 1 || property.completed[0].apartmentNumber != "A1" {
		t.Fatalf("billing-complete calls = %+v", property.completed)
	}
}

func TestActivateBillingRetryRepairsMultiApartmentPartialFailure(t *testing.T) {
	residentID := int64(42)
	attempt := 0
	activateCalls := 0
	identity := &fakeIdentity{
		getUser: func(context.Context, int64) (*model.User, error) {
			return &model.User{ID: 7, Role: "USER", ResidentID: &residentID}, nil
		},
		getResident: func(context.Context, int64) (*model.Resident, error) {
			return &model.Resident{
				ID:               residentID,
				FullName:         "Alice",
				Email:            "alice@example.com",
				Role:             "RESIDENT",
				ApartmentNumbers: []string{"A1", "A2"},
			}, nil
		},
		activateUser: func(context.Context, string, int64) error {
			activateCalls++
			return nil
		},
	}
	property := &fakeProperty{
		listApartments: func(context.Context) ([]model.Apartment, error) {
			return []model.Apartment{
				{ID: 1, ApartmentNumber: "A1"},
				{ID: 2, ApartmentNumber: "A2"},
			}, nil
		},
		syncResident: func(context.Context, int64, []string) (*model.SyncResult, error) {
			attempt++
			if attempt == 1 {
				return &model.SyncResult{FirstOccupancy: []model.FirstOccupancy{
					{ApartmentNumber: "A1", OccupancyID: 1},
					{ApartmentNumber: "A2", OccupancyID: 2},
				}}, nil
			}
			// A1 was billed and acknowledged; Property now reports only the
			// still-PENDING A2 entry.
			return &model.SyncResult{FirstOccupancy: []model.FirstOccupancy{
				{ApartmentNumber: "A2", OccupancyID: 2},
			}}, nil
		},
	}
	billing := &fakeBilling{
		first: func(_ context.Context, apartmentNumber, _ string) error {
			if attempt == 1 && apartmentNumber == "A2" {
				return &clienterr.Error{Service: "billing", Operation: "first-occupancy", Message: "temporary", Err: clienterr.ErrUnavailable}
			}
			return nil
		},
	}

	svc := New(identity, property, billing)
	if err := svc.ActivateUser(context.Background(), "admin", 7); err == nil {
		t.Fatal("first activation must fail")
	}
	if activateCalls != 0 {
		t.Fatalf("identity activation ran on failed attempt")
	}
	if err := svc.ActivateUser(context.Background(), "admin", 7); err != nil {
		t.Fatalf("retry activation: %v", err)
	}
	if activateCalls != 1 {
		t.Fatalf("activate calls = %d, want 1", activateCalls)
	}
	if len(billing.calls) != 3 {
		t.Fatalf("billing calls = %+v", billing.calls)
	}
	wantOrder := []string{"A1", "A2", "A2"}
	for index, want := range wantOrder {
		if billing.calls[index].apartmentNumber != want {
			t.Fatalf("billing calls = %+v, want order %v", billing.calls, wantOrder)
		}
	}
	if billing.calls[2].requestID != "first-occupancy:A2:42:2" {
		t.Fatalf("A2 request id = %q", billing.calls[2].requestID)
	}
	if len(property.completed) != 2 || property.completed[0].apartmentNumber != "A1" || property.completed[1].apartmentNumber != "A2" {
		t.Fatalf("billing-complete calls = %+v", property.completed)
	}
}

func TestActivateUserSyncFailureLeavesActivationUntouched(t *testing.T) {
	residentID := int64(42)
	attempt := 0
	activateCalls := 0
	identity := &fakeIdentity{
		getUser: func(context.Context, int64) (*model.User, error) {
			return &model.User{ID: 7, Role: "USER", ResidentID: &residentID}, nil
		},
		getResident: func(context.Context, int64) (*model.Resident, error) {
			return &model.Resident{
				ID:               residentID,
				FullName:         "Alice",
				Email:            "alice@example.com",
				Role:             "RESIDENT",
				ApartmentNumbers: []string{"A1"},
			}, nil
		},
		activateUser: func(context.Context, string, int64) error {
			activateCalls++
			return nil
		},
	}
	property := &fakeProperty{
		listApartments: func(context.Context) ([]model.Apartment, error) {
			return []model.Apartment{{ID: 1, ApartmentNumber: "A1"}}, nil
		},
		syncResident: func(context.Context, int64, []string) (*model.SyncResult, error) {
			attempt++
			if attempt == 1 {
				return nil, errors.New("property sync down")
			}
			return &model.SyncResult{FirstOccupancy: []model.FirstOccupancy{{ApartmentNumber: "A1", OccupancyID: 70}}}, nil
		},
	}

	svc := New(identity, property, &fakeBilling{})
	if err := svc.ActivateUser(context.Background(), "admin", 7); err == nil {
		t.Fatal("first activation must fail")
	}
	if activateCalls != 0 {
		t.Fatalf("identity activation ran on failed sync: %d", activateCalls)
	}
	if err := svc.ActivateUser(context.Background(), "admin", 7); err != nil {
		t.Fatalf("retry activation: %v", err)
	}
	if activateCalls != 1 {
		t.Fatalf("activate calls = %d, want 1", activateCalls)
	}
}

func TestActivateBillingCompleteFailureRetriesSamePendingEntry(t *testing.T) {
	residentID := int64(42)
	markAttempt := 0
	activateCalls := 0
	identity := &fakeIdentity{
		getUser: func(context.Context, int64) (*model.User, error) {
			return &model.User{ID: 7, Role: "USER", ResidentID: &residentID}, nil
		},
		getResident: func(context.Context, int64) (*model.Resident, error) {
			return &model.Resident{
				ID:               residentID,
				FullName:         "Alice",
				Email:            "alice@example.com",
				Role:             "RESIDENT",
				ApartmentNumbers: []string{"A1"},
			}, nil
		},
		activateUser: func(context.Context, string, int64) error {
			activateCalls++
			return nil
		},
	}
	property := &fakeProperty{
		listApartments: func(context.Context) ([]model.Apartment, error) {
			return []model.Apartment{{ID: 1, ApartmentNumber: "A1"}}, nil
		},
		syncResident: func(context.Context, int64, []string) (*model.SyncResult, error) {
			return &model.SyncResult{FirstOccupancy: []model.FirstOccupancy{{ApartmentNumber: "A1", OccupancyID: 70}}}, nil
		},
		markBillingComplete: func(context.Context, int64, string) error {
			markAttempt++
			if markAttempt == 1 {
				return errors.New("property mark-complete down")
			}
			return nil
		},
	}
	billing := &fakeBilling{}

	svc := New(identity, property, billing)
	if err := svc.ActivateUser(context.Background(), "admin", 7); err == nil {
		t.Fatal("first activation must fail when billing-complete fails")
	}
	if activateCalls != 0 {
		t.Fatalf("identity activation ran before billing-complete succeeded")
	}
	if err := svc.ActivateUser(context.Background(), "admin", 7); err != nil {
		t.Fatalf("retry activation: %v", err)
	}
	if activateCalls != 1 {
		t.Fatalf("activate calls = %d, want 1", activateCalls)
	}
	if len(billing.calls) != 2 || billing.calls[0].requestID != "first-occupancy:A1:42:70" || billing.calls[1].requestID != billing.calls[0].requestID {
		t.Fatalf("billing calls = %+v", billing.calls)
	}
}

func TestLegacyFirstOccupancyApartmentNumbersFallback(t *testing.T) {
	residentID := int64(42)
	identity := &fakeIdentity{
		getUser: func(context.Context, int64) (*model.User, error) {
			return &model.User{ID: 7, Role: "USER", ResidentID: &residentID}, nil
		},
		getResident: func(context.Context, int64) (*model.Resident, error) {
			return &model.Resident{
				ID:               residentID,
				FullName:         "Alice",
				Email:            "alice@example.com",
				Role:             "RESIDENT",
				ApartmentNumbers: []string{"A1"},
			}, nil
		},
		activateUser: func(context.Context, string, int64) error { return nil },
	}
	property := &fakeProperty{
		listApartments: func(context.Context) ([]model.Apartment, error) {
			return []model.Apartment{{ID: 1, ApartmentNumber: "A1"}}, nil
		},
		syncResident: func(context.Context, int64, []string) (*model.SyncResult, error) {
			return &model.SyncResult{
				FirstOccupancy:                 []model.FirstOccupancy{},
				FirstOccupancyApartmentNumbers: []string{"A1"},
			}, nil
		},
	}
	billing := &fakeBilling{}

	svc := New(identity, property, billing)
	if err := svc.ActivateUser(context.Background(), "admin", 7); err != nil {
		t.Fatalf("legacy fallback activation: %v", err)
	}
	if len(billing.calls) != 1 || billing.calls[0].requestID != "first-occupancy:A1:42" {
		t.Fatalf("billing calls = %+v", billing.calls)
	}
	if len(property.completed) != 1 {
		t.Fatalf("billing-complete calls = %+v", property.completed)
	}
}

func TestFirstOccupancyRequestIDChangesOnReoccupancy(t *testing.T) {
	residentID := int64(42)
	occupancyID := int64(100)
	identity := &fakeIdentity{
		getUser: func(context.Context, int64) (*model.User, error) {
			return &model.User{ID: 7, Role: "USER", ResidentID: &residentID}, nil
		},
		getResident: func(context.Context, int64) (*model.Resident, error) {
			return &model.Resident{
				ID:               residentID,
				FullName:         "Alice",
				Email:            "alice@example.com",
				Role:             "RESIDENT",
				ApartmentNumbers: []string{"A1"},
			}, nil
		},
		activateUser: func(context.Context, string, int64) error { return nil },
	}
	property := &fakeProperty{
		listApartments: func(context.Context) ([]model.Apartment, error) {
			return []model.Apartment{{ID: 1, ApartmentNumber: "A1"}}, nil
		},
		syncResident: func(context.Context, int64, []string) (*model.SyncResult, error) {
			entry := model.FirstOccupancy{ApartmentNumber: "A1", OccupancyID: occupancyID}
			occupancyID += 100
			return &model.SyncResult{FirstOccupancy: []model.FirstOccupancy{entry}}, nil
		},
	}
	billing := &fakeBilling{}

	svc := New(identity, property, billing)
	if err := svc.ActivateUser(context.Background(), "admin", 7); err != nil {
		t.Fatalf("first activation: %v", err)
	}
	if err := svc.ActivateUser(context.Background(), "admin", 7); err != nil {
		t.Fatalf("later activation: %v", err)
	}
	if len(billing.calls) != 2 {
		t.Fatalf("billing calls = %+v", billing.calls)
	}
	if billing.calls[0].requestID == billing.calls[1].requestID {
		t.Fatalf("re-occupancy reused request id %q", billing.calls[0].requestID)
	}
	if billing.calls[0].requestID != "first-occupancy:A1:42:100" || billing.calls[1].requestID != "first-occupancy:A1:42:200" {
		t.Fatalf("request ids = %+v", billing.calls)
	}
	if len(property.completed) != 2 {
		t.Fatalf("billing-complete calls = %+v", property.completed)
	}
}

func TestAddUserCreatesInactiveThenActivatesLast(t *testing.T) {
	residentID := int64(11)
	var createdInput model.CreateUserInput
	provisioned := false
	billed := false
	completed := false
	identity := &fakeIdentity{
		createUser: func(_ context.Context, actor string, input model.CreateUserInput) (*model.User, error) {
			if actor != "admin" {
				t.Fatalf("actor = %q, want admin", actor)
			}
			createdInput = input
			return &model.User{
				ID:         10,
				Name:       input.Name,
				Role:       input.Role,
				Activation: false,
				ResidentID: &residentID,
				Resident: &model.Resident{
					ID:               residentID,
					FullName:         input.FullName,
					Email:            input.Email,
					Role:             "RESIDENT",
					ApartmentNumbers: input.ApartmentNumbers,
				},
			}, nil
		},
		activateUser: func(_ context.Context, actor string, id int64) error {
			if actor != "admin" {
				t.Fatalf("actor = %q, want admin", actor)
			}
			if id != 10 {
				t.Fatalf("activate id = %d, want 10", id)
			}
			if !provisioned || !billed {
				t.Fatalf("activation ran before property/billing: provisioned=%v billed=%v", provisioned, billed)
			}
			if !completed {
				t.Fatal("activation ran before billing-complete acknowledgement")
			}
			return nil
		},
	}
	property := &fakeProperty{
		listApartments: func(context.Context) ([]model.Apartment, error) {
			return []model.Apartment{
				{ID: 1, ApartmentNumber: "A0001"},
				{ID: 2, ApartmentNumber: "A0002"},
			}, nil
		},
		syncResident: func(context.Context, int64, []string) (*model.SyncResult, error) {
			provisioned = true
			return &model.SyncResult{
				Added: []string{"A0001", "A0002"},
				FirstOccupancy: []model.FirstOccupancy{
					{ApartmentNumber: "A0001", OccupancyID: 1},
					{ApartmentNumber: "A0002", OccupancyID: 2},
				},
				FirstOccupancyApartmentNumbers: []string{"A0001", "A0002"},
			}, nil
		},
		markBillingComplete: func(context.Context, int64, string) error {
			completed = true
			return nil
		},
	}
	billing := &fakeBilling{
		first: func(context.Context, string, string) error {
			billed = true
			return nil
		},
	}

	svc := New(identity, property, billing)
	err := svc.AddUser(context.Background(), "admin", ManualUserInput{
		Name:             " bob ",
		Password:         "secret123",
		FullName:         "Bob Tran",
		Email:            "bob@example.com",
		ApartmentNumbers: []string{"A0001", " A0002 ", "A0002"},
	})
	if err != nil {
		t.Fatalf("add user: %v", err)
	}
	if createdInput.Role != "USER" {
		t.Fatalf("default role = %q", createdInput.Role)
	}
	if createdInput.Activation == nil || *createdInput.Activation {
		t.Fatalf("create activation = %v, want false", createdInput.Activation)
	}
	if len(createdInput.ApartmentNumbers) != 2 {
		t.Fatalf("apartments = %v", createdInput.ApartmentNumbers)
	}
	if len(billing.calls) != 2 {
		t.Fatalf("billing calls = %+v", billing.calls)
	}
	if billing.calls[0].requestID != "first-occupancy:A0001:11:1" || billing.calls[1].requestID != "first-occupancy:A0002:11:2" {
		t.Fatalf("request ids = %+v", billing.calls)
	}
}

func TestAddUserPrevalidatesApartmentsBeforeIdentity(t *testing.T) {
	identity := &fakeIdentity{
		createUser: func(context.Context, string, model.CreateUserInput) (*model.User, error) {
			t.Fatal("identity create must not run for an invalid apartment list")
			return nil, nil
		},
	}
	property := &fakeProperty{
		listApartments: func(context.Context) ([]model.Apartment, error) {
			return []model.Apartment{{ID: 1, ApartmentNumber: "A1"}}, nil
		},
	}

	svc := New(identity, property, &fakeBilling{})
	err := svc.AddUser(context.Background(), "admin", ManualUserInput{
		Name:             "bob",
		Password:         "secret123",
		FullName:         "Bob Tran",
		Email:            "bob@example.com",
		ApartmentNumbers: []string{"A404"},
	})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("err = %v, want ErrInvalidInput", err)
	}
}

func TestEditUserPrevalidatesApartmentsBeforeIdentity(t *testing.T) {
	identity := &fakeIdentity{
		getUser: func(context.Context, int64) (*model.User, error) {
			t.Fatal("identity read must not run before apartment validation")
			return nil, nil
		},
		updateUser: func(context.Context, string, int64, model.UpdateUserInput) error {
			t.Fatal("identity update must not run for an invalid apartment list")
			return nil
		},
	}
	property := &fakeProperty{
		listApartments: func(context.Context) ([]model.Apartment, error) {
			return []model.Apartment{{ID: 1, ApartmentNumber: "A1"}}, nil
		},
	}

	svc := New(identity, property, &fakeBilling{})
	err := svc.EditUser(context.Background(), "admin", 7, ResidentUpdateInput{
		FullName:         "Bob Tran",
		ApartmentNumbers: []string{"A404"},
	})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("err = %v, want ErrInvalidInput", err)
	}
}

func TestAddUserFailureLeavesAccountInactive(t *testing.T) {
	residentID := int64(11)
	var createdInput model.CreateUserInput
	identity := &fakeIdentity{
		createUser: func(_ context.Context, _ string, input model.CreateUserInput) (*model.User, error) {
			createdInput = input
			return &model.User{
				ID:         10,
				ResidentID: &residentID,
				Resident:   &model.Resident{ID: residentID, FullName: input.FullName, Email: input.Email},
			}, nil
		},
		activateUser: func(context.Context, string, int64) error {
			t.Fatal("identity activation must not run after a property failure")
			return nil
		},
	}
	property := &fakeProperty{
		listApartments: func(context.Context) ([]model.Apartment, error) {
			return []model.Apartment{{ID: 1, ApartmentNumber: "A1"}}, nil
		},
		syncResident: func(context.Context, int64, []string) (*model.SyncResult, error) {
			return nil, errors.New("property down")
		},
	}

	svc := New(identity, property, &fakeBilling{})
	err := svc.AddUser(context.Background(), "admin", ManualUserInput{
		Name:             "bob",
		Password:         "secret123",
		FullName:         "Bob Tran",
		Email:            "bob@example.com",
		ApartmentNumbers: []string{"A1"},
	})
	if err == nil {
		t.Fatal("expected add failure")
	}
	if createdInput.Activation == nil || *createdInput.Activation {
		t.Fatalf("create activation = %v, want false", createdInput.Activation)
	}
}

func TestEditUserBillsOnlyPendingFirstOccupancy(t *testing.T) {
	residentID := int64(42)
	var updated model.UpdateUserInput
	identity := &fakeIdentity{
		getUser: func(context.Context, int64) (*model.User, error) {
			return &model.User{ID: 7, Role: "ADMIN", ResidentID: &residentID}, nil
		},
		getResident: func(context.Context, int64) (*model.Resident, error) {
			return &model.Resident{
				ID:               residentID,
				FullName:         "Old Name",
				Email:            "old@example.com",
				Role:             "RESIDENT",
				ApartmentNumbers: []string{"A0001"},
			}, nil
		},
		updateUser: func(_ context.Context, actor string, id int64, input model.UpdateUserInput) error {
			if actor != "admin" {
				t.Fatalf("actor = %q, want admin", actor)
			}
			if id != 7 {
				t.Fatalf("update id = %d", id)
			}
			updated = input
			return nil
		},
	}
	property := &fakeProperty{
		listApartments: func(context.Context) ([]model.Apartment, error) {
			return []model.Apartment{
				{ID: 1, ApartmentNumber: "A0001"},
				{ID: 2, ApartmentNumber: "A0002"},
			}, nil
		},
		syncResident: func(context.Context, int64, []string) (*model.SyncResult, error) {
			return &model.SyncResult{
				Added:                          []string{"A0002"},
				FirstOccupancy:                 []model.FirstOccupancy{{ApartmentNumber: "A0002", OccupancyID: 20}},
				FirstOccupancyApartmentNumbers: []string{"A0002"},
			}, nil
		},
	}
	billing := &fakeBilling{}

	svc := New(identity, property, billing)
	err := svc.EditUser(context.Background(), "admin", 7, ResidentUpdateInput{
		FullName:         "New Name",
		ApartmentNumbers: []string{"A0001", "A0002"},
	})
	if err != nil {
		t.Fatalf("edit user: %v", err)
	}
	if updated.Role != "ADMIN" {
		t.Fatalf("role fallback = %q", updated.Role)
	}
	if len(billing.calls) != 1 || billing.calls[0].apartmentNumber != "A0002" {
		t.Fatalf("billing calls = %+v, want only pending A0002", billing.calls)
	}
	if billing.calls[0].requestID != "first-occupancy:A0002:42:20" {
		t.Fatalf("request id = %+v", billing.calls[0])
	}
	if len(property.completed) != 1 || property.completed[0].apartmentNumber != "A0002" {
		t.Fatalf("billing-complete calls = %+v", property.completed)
	}
	if len(property.projections) != 1 || property.projections[0].FullName != "New Name" {
		t.Fatalf("projection = %+v", property.projections)
	}
}

func TestIdentityForbiddenPreventsPropertyChanges(t *testing.T) {
	residentID := int64(42)

	t.Run("edit", func(t *testing.T) {
		identity := &fakeIdentity{
			getUser: func(context.Context, int64) (*model.User, error) {
				return &model.User{ID: 7, Role: "ADMIN", ResidentID: &residentID}, nil
			},
			getResident: func(context.Context, int64) (*model.Resident, error) {
				return &model.Resident{ID: residentID, FullName: "Alice", Email: "a@example.com"}, nil
			},
			updateUser: func(_ context.Context, actor string, _ int64, _ model.UpdateUserInput) error {
				if actor != "manager" {
					t.Fatalf("actor = %q, want manager", actor)
				}
				return &clienterr.Error{Service: "identity", Operation: "update user", StatusCode: http.StatusForbidden, Err: clienterr.ErrForbidden}
			},
		}
		property := &fakeProperty{
			upsertProjection: func(context.Context, model.Projection) error {
				t.Fatal("property projection must not be written after Identity 403")
				return nil
			},
		}

		svc := New(identity, property, &fakeBilling{})
		err := svc.EditUser(context.Background(), "manager", 7, ResidentUpdateInput{FullName: "Alice Updated"})
		if !errors.Is(err, clienterr.ErrForbidden) {
			t.Fatalf("err = %v, want ErrForbidden", err)
		}
		if len(property.calls) != 0 {
			t.Fatalf("property calls = %v, want none", property.calls)
		}
	})

	t.Run("delete", func(t *testing.T) {
		identity := &fakeIdentity{
			getUser: func(context.Context, int64) (*model.User, error) {
				return &model.User{ID: 7, ResidentID: &residentID}, nil
			},
			getResident: func(context.Context, int64) (*model.Resident, error) {
				return &model.Resident{ID: residentID, FullName: "Alice", Email: "a@example.com"}, nil
			},
			deleteUser: func(_ context.Context, actor string, _ int64) error {
				if actor != "manager" {
					t.Fatalf("actor = %q, want manager", actor)
				}
				return &clienterr.Error{Service: "identity", Operation: "delete user", StatusCode: http.StatusForbidden, Err: clienterr.ErrForbidden}
			},
		}
		property := &fakeProperty{
			syncResident: func(context.Context, int64, []string) (*model.SyncResult, error) {
				t.Fatal("property occupancy must not be changed after Identity 403")
				return nil, nil
			},
		}

		svc := New(identity, property, &fakeBilling{})
		err := svc.DeleteUser(context.Background(), "manager", 7)
		if !errors.Is(err, clienterr.ErrForbidden) {
			t.Fatalf("err = %v, want ErrForbidden", err)
		}
		if len(property.calls) != 0 {
			t.Fatalf("property calls = %v, want none", property.calls)
		}
	})

	t.Run("deactivate", func(t *testing.T) {
		identity := &fakeIdentity{
			getUser: func(context.Context, int64) (*model.User, error) {
				return &model.User{ID: 7, ResidentID: &residentID}, nil
			},
			getResident: func(context.Context, int64) (*model.Resident, error) {
				return &model.Resident{ID: residentID, FullName: "Alice", Email: "a@example.com"}, nil
			},
			deactivateUser: func(_ context.Context, actor string, _ int64) error {
				if actor != "manager" {
					t.Fatalf("actor = %q, want manager", actor)
				}
				return &clienterr.Error{Service: "identity", Operation: "deactivate user", StatusCode: http.StatusForbidden, Err: clienterr.ErrForbidden}
			},
		}
		property := &fakeProperty{
			syncResident: func(context.Context, int64, []string) (*model.SyncResult, error) {
				t.Fatal("property occupancy must not be changed after Identity 403")
				return nil, nil
			},
		}

		svc := New(identity, property, &fakeBilling{})
		err := svc.DeactivateUser(context.Background(), "manager", 7)
		if !errors.Is(err, clienterr.ErrForbidden) {
			t.Fatalf("err = %v, want ErrForbidden", err)
		}
		if len(property.calls) != 0 {
			t.Fatalf("property calls = %v, want none", property.calls)
		}
	})
}

func TestDeleteUserPropertyCleanupFailureIsRetryable(t *testing.T) {
	residentID := int64(42)
	identity := &fakeIdentity{
		getUser: func(context.Context, int64) (*model.User, error) {
			return &model.User{ID: 7, ResidentID: &residentID}, nil
		},
		getResident: func(context.Context, int64) (*model.Resident, error) {
			return &model.Resident{ID: residentID, FullName: "Alice", Email: "a@example.com"}, nil
		},
		deleteUser: func(context.Context, string, int64) error { return nil },
	}
	property := &fakeProperty{
		syncResident: func(context.Context, int64, []string) (*model.SyncResult, error) {
			return nil, errors.New("property down")
		},
	}

	svc := New(identity, property, &fakeBilling{})
	err := svc.DeleteUser(context.Background(), "admin", 7)
	var cleanupError *CleanupError
	if !errors.As(err, &cleanupError) {
		t.Fatalf("err = %v, want CleanupError", err)
	}
	if cleanupError.Command != "deleted" || cleanupError.UserID != 7 {
		t.Fatalf("cleanup error = %+v", cleanupError)
	}
	if len(property.deletedPIDs) != 0 {
		t.Fatalf("projection was deleted after occupancy cleanup failed: %+v", property.deletedPIDs)
	}
}

func TestDeactivateUserIdentityFirstThenClearsApartments(t *testing.T) {
	residentID := int64(42)
	deactivated := false
	identity := &fakeIdentity{
		getUser: func(context.Context, int64) (*model.User, error) {
			return &model.User{ID: 7, Role: "USER", ResidentID: &residentID}, nil
		},
		getResident: func(context.Context, int64) (*model.Resident, error) {
			return &model.Resident{ID: residentID, FullName: "Alice", Email: "a@example.com", ApartmentNumbers: []string{"A1"}}, nil
		},
		deactivateUser: func(_ context.Context, actor string, id int64) error {
			if actor != "admin" {
				t.Fatalf("actor = %q, want admin", actor)
			}
			if id != 7 {
				t.Fatalf("deactivate id = %d", id)
			}
			deactivated = true
			return nil
		},
	}
	property := &fakeProperty{
		syncResident: func(context.Context, int64, []string) (*model.SyncResult, error) {
			if !deactivated {
				t.Fatal("property occupancy cleanup ran before Identity deactivation")
			}
			return &model.SyncResult{Added: []string{}, Removed: []string{}, FirstOccupancyApartmentNumbers: []string{}}, nil
		},
	}
	billing := &fakeBilling{}

	svc := New(identity, property, billing)
	if err := svc.DeactivateUser(context.Background(), "admin", 7); err != nil {
		t.Fatalf("deactivate user: %v", err)
	}
	if len(property.syncedSets) != 1 || len(property.syncedSets[0]) != 0 {
		t.Fatalf("synced sets = %+v", property.syncedSets)
	}
	if property.syncedSets[0] == nil {
		t.Fatal("empty apartment set must be non-nil")
	}
}

func TestDeleteUserIdentityFirstThenCleansProperty(t *testing.T) {
	residentID := int64(42)
	deleted := false
	synced := false
	identity := &fakeIdentity{
		getUser: func(context.Context, int64) (*model.User, error) {
			return &model.User{ID: 7, ResidentID: &residentID}, nil
		},
		getResident: func(context.Context, int64) (*model.Resident, error) {
			return &model.Resident{ID: residentID, FullName: "Alice", Email: "a@example.com"}, nil
		},
		deleteUser: func(_ context.Context, actor string, id int64) error {
			if actor != "admin" {
				t.Fatalf("actor = %q, want admin", actor)
			}
			if id != 7 {
				t.Fatalf("delete id = %d", id)
			}
			deleted = true
			return nil
		},
	}
	property := &fakeProperty{
		syncResident: func(context.Context, int64, []string) (*model.SyncResult, error) {
			if !deleted {
				t.Fatal("property occupancy cleanup ran before Identity deletion")
			}
			synced = true
			return &model.SyncResult{Added: []string{}, Removed: []string{}, FirstOccupancyApartmentNumbers: []string{}}, nil
		},
		deleteProjection: func(context.Context, int64) error {
			if !synced {
				t.Fatal("projection deletion ran before occupancy cleanup")
			}
			return nil
		},
	}
	billing := &fakeBilling{}

	svc := New(identity, property, billing)
	if err := svc.DeleteUser(context.Background(), "admin", 7); err != nil {
		t.Fatalf("delete user: %v", err)
	}
	if len(property.deletedPIDs) != 1 || property.deletedPIDs[0] != residentID {
		t.Fatalf("deleted projections = %+v", property.deletedPIDs)
	}
}

func TestFilterResidentsANDFloorAndActivation(t *testing.T) {
	r1 := activeResident(1, "Alice", "a@example.com", []string{"A1"}, true)
	r2 := activeResident(2, "Bob", "b@example.com", []string{"A2"}, false)
	r3 := activeResident(3, "Carol", "c@example.com", []string{"A3"}, false)

	var gotFilter model.UserFilter
	identity := &fakeIdentity{
		listResidents: func(_ context.Context, filter model.UserFilter) ([]model.Resident, error) {
			gotFilter = filter
			return []model.Resident{r1, r2, r3}, nil
		},
	}
	property := &fakeProperty{
		listApartments: func(context.Context) ([]model.Apartment, error) {
			return []model.Apartment{
				{ID: 1, ApartmentNumber: "A1", Floor: floorPtr(1)},
				{ID: 2, ApartmentNumber: "A2", Floor: floorPtr(2)},
				{ID: 3, ApartmentNumber: "A3", Floor: floorPtr(1)},
			}, nil
		},
	}

	svc := New(identity, property, &fakeBilling{})
	active := true
	floor := int32(1)
	residents, err := svc.FilterResidents(context.Background(), ResidentFilterQuery{
		Floor:      &floor,
		Activation: &active,
	})
	if err != nil {
		t.Fatalf("filter: %v", err)
	}
	if len(residents) != 1 || residents[0].ID != 1 {
		t.Fatalf("residents = %+v", residents)
	}
	if gotFilter.FilterLogic != "AND" {
		t.Fatalf("filter logic = %q", gotFilter.FilterLogic)
	}
}

func TestFilterResidentsORUnionsLocalCriteria(t *testing.T) {
	r1 := activeResident(1, "An Nguyen", "an@example.com", []string{"A1"}, true)
	r2 := activeResident(2, "Bob Tran", "bob@example.com", []string{"A2"}, true)

	identity := &fakeIdentity{
		listResidents: func(_ context.Context, filter model.UserFilter) ([]model.Resident, error) {
			if filter.FilterLogic == "OR" && filter.FullName == "" && filter.Username == "" && filter.Role == "" && filter.Status == "" {
				return []model.Resident{}, nil
			}
			if filter.FullName != "" {
				if filter.FilterLogic != "OR" {
					t.Fatalf("identity filter logic = %q", filter.FilterLogic)
				}
				return []model.Resident{r1}, nil
			}
			return []model.Resident{r1, r2}, nil
		},
	}
	property := &fakeProperty{
		listApartments: func(context.Context) ([]model.Apartment, error) {
			return []model.Apartment{
				{ID: 1, ApartmentNumber: "A1", Floor: floorPtr(1)},
				{ID: 2, ApartmentNumber: "A2", Floor: floorPtr(2)},
			}, nil
		},
	}

	svc := New(identity, property, &fakeBilling{})
	floor := int32(2)
	residents, err := svc.FilterResidents(context.Background(), ResidentFilterQuery{
		FullName:    "An",
		Floor:       &floor,
		FilterLogic: "OR",
	})
	if err != nil {
		t.Fatalf("filter: %v", err)
	}
	if len(residents) != 2 || residents[0].ID != 1 || residents[1].ID != 2 {
		t.Fatalf("residents = %+v", residents)
	}
}

func TestFilterResidentsORLocalOnlyUsesAndAllRequest(t *testing.T) {
	r1 := activeResident(1, "An Nguyen", "an@example.com", []string{"A1"}, true)
	r2 := activeResident(2, "Bob Tran", "bob@example.com", []string{"A2"}, true)

	var gotFilter model.UserFilter
	identity := &fakeIdentity{
		listResidents: func(_ context.Context, filter model.UserFilter) ([]model.Resident, error) {
			gotFilter = filter
			if filter.FilterLogic == "OR" && filter.FullName == "" && filter.Username == "" && filter.Role == "" && filter.Status == "" {
				return []model.Resident{}, nil
			}
			return []model.Resident{r1, r2}, nil
		},
	}
	property := &fakeProperty{
		listApartments: func(context.Context) ([]model.Apartment, error) {
			return []model.Apartment{
				{ID: 1, ApartmentNumber: "A1", Floor: floorPtr(1)},
				{ID: 2, ApartmentNumber: "A2", Floor: floorPtr(2)},
			}, nil
		},
	}

	svc := New(identity, property, &fakeBilling{})
	floor := int32(2)
	residents, err := svc.FilterResidents(context.Background(), ResidentFilterQuery{
		Floor:       &floor,
		FilterLogic: "OR",
	})
	if err != nil {
		t.Fatalf("filter: %v", err)
	}
	if gotFilter.FilterLogic != "AND" {
		t.Fatalf("all-residents filter logic = %q, want AND", gotFilter.FilterLogic)
	}
	if len(residents) != 1 || residents[0].ID != 2 {
		t.Fatalf("residents = %+v", residents)
	}
}

func TestFilterResidentsORNoCriteriaReturnsEmpty(t *testing.T) {
	identity := &fakeIdentity{
		listResidents: func(context.Context, model.UserFilter) ([]model.Resident, error) {
			return []model.Resident{activeResident(1, "An", "an@example.com", []string{"A1"}, true)}, nil
		},
	}

	svc := New(identity, &fakeProperty{}, &fakeBilling{})
	residents, err := svc.FilterResidents(context.Background(), ResidentFilterQuery{FilterLogic: "OR"})
	if err != nil {
		t.Fatalf("filter: %v", err)
	}
	if len(residents) != 0 {
		t.Fatalf("residents = %+v, want empty", residents)
	}
}

func TestAdminFilterResidentsShape(t *testing.T) {
	residentID := int64(1)
	identity := &fakeIdentity{
		listResidents: func(context.Context, model.UserFilter) ([]model.Resident, error) {
			return []model.Resident{activeResident(residentID, "Alice", "alice@example.com", []string{"A1", "A2"}, true)}, nil
		},
		listUsers: func(context.Context) ([]model.User, error) {
			return []model.User{{ID: 9, Name: "alice", Role: "USER", Activation: true, ResidentID: &residentID}}, nil
		},
	}

	svc := New(identity, &fakeProperty{}, &fakeBilling{})
	rows, err := svc.AdminFilterResidents(context.Background(), ResidentFilterQuery{})
	if err != nil {
		t.Fatalf("admin filter: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("rows = %+v", rows)
	}
	row := rows[0]
	if row.ID != 9 || row.ResidentID != 1 {
		t.Fatalf("id/residentId = %d/%d, want 9/1", row.ID, row.ResidentID)
	}
	if row.ApartmentNumbers != "A1, A2" {
		t.Fatalf("apartmentNumbers = %q", row.ApartmentNumbers)
	}
	if row.UserID == nil || *row.UserID != 9 || row.Name == nil || *row.Name != "alice" || row.Role == nil || *row.Role != "USER" {
		t.Fatalf("user fields = %+v", row)
	}
	if row.Activation == nil || !*row.Activation {
		t.Fatalf("activation = %v", row.Activation)
	}
}

func TestAdminFilterOmitsResidentsWithoutUser(t *testing.T) {
	residentWithUser := int64(1)
	residentWithoutUser := int64(2)
	identity := &fakeIdentity{
		listResidents: func(context.Context, model.UserFilter) ([]model.Resident, error) {
			return []model.Resident{
				activeResident(residentWithUser, "Alice", "alice@example.com", []string{"A1"}, true),
				activeResident(residentWithoutUser, "Bob", "bob@example.com", []string{"A2"}, true),
			}, nil
		},
		listUsers: func(context.Context) ([]model.User, error) {
			return []model.User{{ID: 9, Name: "alice", Role: "USER", Activation: true, ResidentID: &residentWithUser}}, nil
		},
	}

	svc := New(identity, &fakeProperty{}, &fakeBilling{})
	rows, err := svc.AdminFilterResidents(context.Background(), ResidentFilterQuery{})
	if err != nil {
		t.Fatalf("admin filter: %v", err)
	}
	if len(rows) != 1 || rows[0].ID != 9 || rows[0].ResidentID != residentWithUser {
		t.Fatalf("rows = %+v, want only the resident with a user", rows)
	}
}

func TestApartmentDetailRejectsDeactivatedUser(t *testing.T) {
	identity := &fakeIdentity{
		getUserByUsername: func(context.Context, string) (*model.User, error) {
			return &model.User{
				ID:         7,
				Name:       "alice",
				Activation: false,
				ResidentID: ptrInt64Value(5),
				Resident: &model.Resident{
					ID:               5,
					FullName:         "Alice",
					Email:            "a@example.com",
					ApartmentNumbers: []string{"A1"},
				},
			}, nil
		},
	}
	property := &fakeProperty{
		getApartmentByNumber: func(context.Context, string) (*model.Apartment, error) {
			t.Fatal("property must not be read for a deactivated user")
			return nil, nil
		},
	}
	billing := &fakeBilling{
		listBills: func(context.Context, string) ([]model.Bill, error) {
			t.Fatal("billing must not be read for a deactivated user")
			return nil, nil
		},
	}

	svc := New(identity, property, billing)
	_, err := svc.ApartmentDetail(context.Background(), "alice", "A1")
	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("err = %v, want ErrForbidden", err)
	}
	if len(property.calls) != 0 {
		t.Fatalf("property calls = %v, want none", property.calls)
	}
}

func TestApartmentDetailAggregatesAndDerivesIDs(t *testing.T) {
	identity := &fakeIdentity{
		getUserByUsername: func(_ context.Context, username string) (*model.User, error) {
			if username != "alice" {
				t.Fatalf("username = %q", username)
			}
			return &model.User{
				ID:         7,
				Name:       "alice",
				Activation: true,
				ResidentID: ptrInt64Value(5),
				Resident: &model.Resident{
					ID:               5,
					FullName:         "Alice",
					Email:            "a@example.com",
					ApartmentNumbers: []string{"A1"},
				},
			}, nil
		},
		batchGetResidents: func(_ context.Context, ids []int64) ([]model.Resident, error) {
			if len(ids) != 1 || ids[0] != 5 {
				t.Fatalf("ids = %v", ids)
			}
			return []model.Resident{
				{ID: 5, FullName: "Alice", Email: "a@example.com", ApartmentNumbers: []string{"A1"}},
				{ID: 99, FullName: "Mallory", Email: "m@example.com", ApartmentNumbers: []string{"B2"}},
			}, nil
		},
	}
	property := &fakeProperty{
		getApartmentByNumber: func(_ context.Context, number string) (*model.Apartment, error) {
			if number != "A1" {
				t.Fatalf("number = %q", number)
			}
			return &model.Apartment{ID: 1, ApartmentNumber: "A1", RoomNumber: "101", Floor: floorPtr(1)}, nil
		},
		listOccupants: func(context.Context, int64) ([]model.Occupant, error) {
			return []model.Occupant{{ResidentID: 5, FullName: "Alice"}}, nil
		},
	}
	billing := &fakeBilling{
		listBills: func(context.Context, string) ([]model.Bill, error) {
			return []model.Bill{
				{ID: 100, ApartmentNumber: "A1", BillType: "WATER", Status: "UNPAID"},
				{ID: 999, ApartmentNumber: "B2", BillType: "WATER", Status: "UNPAID"},
			}, nil
		},
	}

	svc := New(identity, property, billing)
	detail, err := svc.ApartmentDetail(context.Background(), "alice", "A1")
	if err != nil {
		t.Fatalf("detail: %v", err)
	}
	if detail.Apartment.ID != 1 || detail.Apartment.ApartmentNumber != "A1" {
		t.Fatalf("apartment = %+v", detail.Apartment)
	}
	if len(detail.Apartment.BillIDs) != 1 || detail.Apartment.BillIDs[0] != 100 {
		t.Fatalf("bill ids = %v", detail.Apartment.BillIDs)
	}
	if len(detail.Bills) != 1 || detail.Bills[0].ID != 100 {
		t.Fatalf("bills = %+v", detail.Bills)
	}
	if len(detail.Apartment.ResidentIDs) != 1 || detail.Apartment.ResidentIDs[0] != 5 {
		t.Fatalf("resident ids = %v", detail.Apartment.ResidentIDs)
	}
	if len(detail.Residents) != 1 || detail.Residents[0].FullName != "Alice" {
		t.Fatalf("residents = %+v", detail.Residents)
	}
}

func TestApartmentDetailRejectsOtherResidentsApartment(t *testing.T) {
	identity := &fakeIdentity{
		getUserByUsername: func(context.Context, string) (*model.User, error) {
			return &model.User{
				ID:         7,
				Name:       "alice",
				Activation: true,
				ResidentID: ptrInt64Value(5),
				Resident: &model.Resident{
					ID:               5,
					FullName:         "Alice",
					Email:            "a@example.com",
					ApartmentNumbers: []string{"A1"},
				},
			}, nil
		},
	}
	property := &fakeProperty{
		getApartmentByNumber: func(_ context.Context, number string) (*model.Apartment, error) {
			if number != "B2" {
				t.Fatalf("number = %q", number)
			}
			return &model.Apartment{ID: 2, ApartmentNumber: "B2"}, nil
		},
		listOccupants: func(context.Context, int64) ([]model.Occupant, error) {
			return []model.Occupant{{ResidentID: 99, FullName: "Bob"}}, nil
		},
	}
	billing := &fakeBilling{
		listBills: func(context.Context, string) ([]model.Bill, error) {
			t.Fatal("billing must not be called for a forbidden apartment")
			return nil, nil
		},
	}

	svc := New(identity, property, billing)
	_, err := svc.ApartmentDetail(context.Background(), "alice", "B2")
	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("err = %v, want ErrForbidden", err)
	}
}

func TestApartmentDetailDoesNotLeakMissingApartment(t *testing.T) {
	identity := &fakeIdentity{
		getUserByUsername: func(context.Context, string) (*model.User, error) {
			return &model.User{
				ID:         7,
				Name:       "alice",
				Activation: true,
				Resident: &model.Resident{
					ID:               5,
					FullName:         "Alice",
					Email:            "a@example.com",
					ApartmentNumbers: []string{"A1"},
				},
			}, nil
		},
	}
	property := &fakeProperty{
		getApartmentByNumber: func(context.Context, string) (*model.Apartment, error) {
			return nil, &clienterr.Error{
				Service:    "property",
				Operation:  "get apartment by number",
				StatusCode: 404,
				Err:        clienterr.ErrNotFound,
			}
		},
	}

	svc := New(identity, property, &fakeBilling{})
	_, err := svc.ApartmentDetail(context.Background(), "alice", "Z9")
	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("err = %v, want ErrForbidden", err)
	}
}

func TestApartmentDetailAcceptsActiveOccupantWhenApartmentListIsStale(t *testing.T) {
	identity := &fakeIdentity{
		getUserByUsername: func(context.Context, string) (*model.User, error) {
			return &model.User{
				ID:         7,
				Name:       "alice",
				Activation: true,
				Resident: &model.Resident{
					ID:               5,
					FullName:         "Alice",
					Email:            "a@example.com",
					ApartmentNumbers: []string{},
				},
			}, nil
		},
		batchGetResidents: func(context.Context, []int64) ([]model.Resident, error) {
			return []model.Resident{{ID: 5, FullName: "Alice", Email: "a@example.com"}}, nil
		},
	}
	property := &fakeProperty{
		getApartmentByNumber: func(context.Context, string) (*model.Apartment, error) {
			return &model.Apartment{ID: 1, ApartmentNumber: "A1"}, nil
		},
		listOccupants: func(context.Context, int64) ([]model.Occupant, error) {
			return []model.Occupant{{ResidentID: 5, FullName: "Alice"}}, nil
		},
	}
	billing := &fakeBilling{listBills: func(context.Context, string) ([]model.Bill, error) {
		return []model.Bill{}, nil
	}}

	svc := New(identity, property, billing)
	detail, err := svc.ApartmentDetail(context.Background(), "alice", "A1")
	if err != nil {
		t.Fatalf("detail: %v", err)
	}
	if len(detail.Residents) != 1 || detail.Residents[0].ID != 5 {
		t.Fatalf("residents = %+v", detail.Residents)
	}
}

func TestFilterRejectsBlankApartmentNumberInDetail(t *testing.T) {
	svc := New(&fakeIdentity{}, &fakeProperty{}, &fakeBilling{})
	if _, err := svc.ApartmentDetail(context.Background(), "alice", "  "); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("err = %v", err)
	}
}

func TestFilterResidentsFansOutMultipleResidentStatuses(t *testing.T) {
	tamTru := "TAMTRU"
	thuongTru := "THUONGTRU"
	r1 := activeResident(1, "An", "an@example.com", []string{"A1"}, true)
	r1.Status = &tamTru
	r2 := activeResident(2, "Binh", "binh@example.com", []string{"A2"}, true)
	r2.Status = &thuongTru

	var statuses []string
	identity := &fakeIdentity{
		listResidents: func(_ context.Context, filter model.UserFilter) ([]model.Resident, error) {
			statuses = append(statuses, filter.Status)
			switch filter.Status {
			case "TAMTRU":
				return []model.Resident{r1}, nil
			case "THUONGTRU":
				return []model.Resident{r2}, nil
			default:
				t.Fatalf("unexpected status filter %q", filter.Status)
				return nil, nil
			}
		},
	}

	svc := New(identity, &fakeProperty{}, &fakeBilling{})
	residents, err := svc.FilterResidents(context.Background(), ResidentFilterQuery{
		ResidentStatuses: []string{"TAMTRU", "THUONGTRU"},
	})
	if err != nil {
		t.Fatalf("filter: %v", err)
	}
	if len(statuses) != 2 || statuses[0] != "TAMTRU" || statuses[1] != "THUONGTRU" {
		t.Fatalf("status filters = %v", statuses)
	}
	if len(residents) != 2 || residents[0].ID != 1 || residents[1].ID != 2 {
		t.Fatalf("residents = %+v", residents)
	}
}

func floorPtr(value int32) *int32 {
	return &value
}
