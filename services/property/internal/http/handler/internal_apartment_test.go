package handler_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	domain "github.com/qtuanph-devops/qlnt-platform/services/property/internal/domain/occupancy"
	httpapi "github.com/qtuanph-devops/qlnt-platform/services/property/internal/http"
	"github.com/qtuanph-devops/qlnt-platform/services/property/internal/http/handler"
	"github.com/qtuanph-devops/qlnt-platform/services/property/internal/http/middleware"
)

// fakeOccupancyRepository is an in-memory implementation of the occupancy
// repository that applies the same idempotency and status transition rules as
// the PostgreSQL implementation. It lets handler tests exercise real flows.
type fakeOccupancyRepository struct {
	apartments    map[int64]*domain.Apartment
	byNumber      map[string]int64
	residents     map[int64]*domain.Projection
	active        map[int64]map[int64]bool
	billingStatus map[int64]map[int64]string
	occupancyIDs  map[int64]map[int64]int64

	getApartmentErr           error
	listOccupantsErr          error
	assignErr                 error
	removeErr                 error
	listResidentApartmentsErr error
	syncErr                   error
	upsertProjectionErr       error
	deleteProjectionErr       error
	markBillingCompleteErr    error

	nextOccupancyID int64

	assignCalls                int
	removeCalls                int
	syncCalls                  int
	upsertProjectionCalls      int
	deleteProjectionCalls      int
	listResidentApartmentCalls int
	listOccupantCalls          int
	getApartmentCalls          int
	markBillingCompleteCalls   int

	lastAssignResidentID           int64
	lastAssignRequestID            string
	lastSyncNumbers                []string
	lastProjection                 *domain.Projection
	lastDeletedResident            int64
	lastMarkBillingResidentID      int64
	lastMarkBillingApartmentNumber string
}

func newFakeOccupancyRepository() *fakeOccupancyRepository {
	return &fakeOccupancyRepository{
		apartments:    make(map[int64]*domain.Apartment),
		byNumber:      make(map[string]int64),
		residents:     make(map[int64]*domain.Projection),
		active:        make(map[int64]map[int64]bool),
		billingStatus: make(map[int64]map[int64]string),
		occupancyIDs:  make(map[int64]map[int64]int64),
	}
}

func (f *fakeOccupancyRepository) addApartment(id int64, number string, status string) *domain.Apartment {
	statusValue := status
	apartment := &domain.Apartment{
		ID:              id,
		ApartmentNumber: number,
		RoomNumber:      "room-" + number,
		Status:          &statusValue,
	}
	f.apartments[id] = apartment
	f.byNumber[number] = id
	return apartment
}

func (f *fakeOccupancyRepository) addResident(id int64, fullName string) {
	f.residents[id] = &domain.Projection{ResidentID: id, FullName: fullName}
}

func (f *fakeOccupancyRepository) setActive(apartmentID, residentID int64) {
	f.setActiveWithBilling(apartmentID, residentID, domain.BillingStatusDone)
}

func (f *fakeOccupancyRepository) setActiveWithBilling(apartmentID, residentID int64, billingStatus string) {
	if f.active[apartmentID] == nil {
		f.active[apartmentID] = make(map[int64]bool)
	}
	if f.billingStatus[apartmentID] == nil {
		f.billingStatus[apartmentID] = make(map[int64]string)
	}
	if f.occupancyIDs[apartmentID] == nil {
		f.occupancyIDs[apartmentID] = make(map[int64]int64)
	}
	f.nextOccupancyID++
	f.active[apartmentID][residentID] = true
	f.billingStatus[apartmentID][residentID] = billingStatus
	f.occupancyIDs[apartmentID][residentID] = f.nextOccupancyID
}

func (f *fakeOccupancyRepository) GetApartment(_ context.Context, id int64) (*domain.Apartment, error) {
	f.getApartmentCalls++
	if f.getApartmentErr != nil {
		return nil, f.getApartmentErr
	}
	apartment, ok := f.apartments[id]
	if !ok {
		return nil, domain.ErrApartmentNotFound
	}
	return apartment, nil
}

func (f *fakeOccupancyRepository) ListApartments(_ context.Context) ([]domain.Apartment, error) {
	apartments := make([]domain.Apartment, 0, len(f.apartments))
	for _, apartment := range f.apartments {
		apartments = append(apartments, *apartment)
	}
	sort.Slice(apartments, func(i, j int) bool { return apartments[i].ID < apartments[j].ID })
	return apartments, nil
}

func (f *fakeOccupancyRepository) GetApartmentByNumber(_ context.Context, number string) (*domain.Apartment, error) {
	if f.getApartmentErr != nil {
		return nil, f.getApartmentErr
	}
	id, ok := f.byNumber[number]
	if !ok {
		return nil, domain.ErrApartmentNotFound
	}
	return f.apartments[id], nil
}

func (f *fakeOccupancyRepository) ListApartmentsByFloors(_ context.Context, floors []int32) ([]domain.Apartment, error) {
	wanted := make(map[int32]bool, len(floors))
	for _, floor := range floors {
		wanted[floor] = true
	}
	items := make([]domain.Apartment, 0)
	for id := int64(1); id <= int64(len(f.apartments))+8; id++ {
		apartment, ok := f.apartments[id]
		if !ok || apartment.Floor == nil {
			continue
		}
		if wanted[*apartment.Floor] {
			items = append(items, *apartment)
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].ID < items[j].ID })
	return items, nil
}

func (f *fakeOccupancyRepository) ListOccupants(_ context.Context, apartmentID int64) ([]domain.Occupant, error) {
	f.listOccupantCalls++
	if f.listOccupantsErr != nil {
		return nil, f.listOccupantsErr
	}
	if _, ok := f.apartments[apartmentID]; !ok {
		return nil, domain.ErrApartmentNotFound
	}

	residentIDs := make([]int64, 0, len(f.active[apartmentID]))
	for residentID := range f.active[apartmentID] {
		residentIDs = append(residentIDs, residentID)
	}
	sort.Slice(residentIDs, func(i, j int) bool { return residentIDs[i] < residentIDs[j] })

	occupants := make([]domain.Occupant, 0, len(residentIDs))
	for _, residentID := range residentIDs {
		resident, ok := f.residents[residentID]
		if !ok {
			continue
		}
		occupants = append(occupants, domain.Occupant{
			ResidentID: residentID,
			FullName:   resident.FullName,
			Email:      resident.Email,
			Phone:      resident.Phone,
			Age:        resident.Age,
			Gender:     resident.Gender,
			Status:     resident.Status,
			Role:       resident.Role,
		})
	}
	return occupants, nil
}

func (f *fakeOccupancyRepository) Assign(_ context.Context, apartmentID, residentID int64, requestID string) (domain.AssignResult, error) {
	f.assignCalls++
	f.lastAssignResidentID = residentID
	f.lastAssignRequestID = requestID
	if f.assignErr != nil {
		return domain.AssignResult{}, f.assignErr
	}

	apartment, ok := f.apartments[apartmentID]
	if !ok {
		return domain.AssignResult{}, domain.ErrApartmentNotFound
	}
	if _, ok := f.residents[residentID]; !ok {
		return domain.AssignResult{}, domain.ErrResidentNotFound
	}

	if f.active[apartmentID] == nil {
		f.active[apartmentID] = make(map[int64]bool)
	}
	if f.active[apartmentID][residentID] {
		return domain.AssignResult{FirstOccupancy: false, ApartmentStatus: apartment.Status}, nil
	}

	firstOccupancy := len(f.active[apartmentID]) == 0
	billingStatus := domain.BillingStatusDone
	if firstOccupancy {
		billingStatus = domain.BillingStatusPending
	}
	f.setActiveWithBilling(apartmentID, residentID, billingStatus)
	if firstOccupancy && apartment.Status != nil && *apartment.Status == domain.StatusVacant {
		rent := domain.StatusRent
		apartment.Status = &rent
	}
	return domain.AssignResult{
		FirstOccupancy:  firstOccupancy,
		ApartmentStatus: apartment.Status,
	}, nil
}

func (f *fakeOccupancyRepository) Remove(_ context.Context, apartmentID, residentID int64) (domain.RemoveResult, error) {
	f.removeCalls++
	if f.removeErr != nil {
		return domain.RemoveResult{}, f.removeErr
	}

	apartment, ok := f.apartments[apartmentID]
	if !ok {
		return domain.RemoveResult{}, domain.ErrApartmentNotFound
	}
	if !f.active[apartmentID][residentID] {
		return domain.RemoveResult{BecameVacant: false, ApartmentStatus: apartment.Status}, nil
	}

	delete(f.active[apartmentID], residentID)
	delete(f.billingStatus[apartmentID], residentID)
	delete(f.occupancyIDs[apartmentID], residentID)
	becameVacant := false
	if len(f.active[apartmentID]) == 0 && apartment.Status != nil && *apartment.Status == domain.StatusRent {
		vacant := domain.StatusVacant
		apartment.Status = &vacant
		becameVacant = true
	}
	return domain.RemoveResult{
		BecameVacant:    becameVacant,
		ApartmentStatus: apartment.Status,
	}, nil
}

func (f *fakeOccupancyRepository) ListResidentApartments(_ context.Context, residentID int64) ([]domain.ResidentApartment, error) {
	f.listResidentApartmentCalls++
	if f.listResidentApartmentsErr != nil {
		return nil, f.listResidentApartmentsErr
	}
	if _, ok := f.residents[residentID]; !ok {
		return nil, domain.ErrResidentNotFound
	}

	apartmentIDs := make([]int64, 0, len(f.apartments))
	for apartmentID := range f.apartments {
		apartmentIDs = append(apartmentIDs, apartmentID)
	}
	sort.Slice(apartmentIDs, func(i, j int) bool { return apartmentIDs[i] < apartmentIDs[j] })

	result := make([]domain.ResidentApartment, 0)
	for _, apartmentID := range apartmentIDs {
		if !f.active[apartmentID][residentID] {
			continue
		}
		apartment := f.apartments[apartmentID]
		result = append(result, domain.ResidentApartment{
			ApartmentID:     apartment.ID,
			ApartmentNumber: apartment.ApartmentNumber,
			Status:          apartment.Status,
		})
	}
	return result, nil
}

func (f *fakeOccupancyRepository) SyncResidentApartments(_ context.Context, residentID int64, apartmentNumbers []string) (domain.SyncResult, error) {
	f.syncCalls++
	f.lastSyncNumbers = append([]string(nil), apartmentNumbers...)
	if f.syncErr != nil {
		return domain.SyncResult{}, f.syncErr
	}
	if _, ok := f.residents[residentID]; !ok {
		return domain.SyncResult{}, domain.ErrResidentNotFound
	}

	target := make(map[string]bool, len(apartmentNumbers))
	for _, number := range apartmentNumbers {
		target[number] = true
		if _, ok := f.byNumber[number]; !ok {
			return domain.SyncResult{}, &domain.ApartmentNumberNotFoundError{Number: number}
		}
	}

	current := make(map[string]bool)
	for apartmentID, apartment := range f.apartments {
		if f.active[apartmentID][residentID] {
			current[apartment.ApartmentNumber] = true
		}
	}

	added := make([]string, 0)
	for number := range target {
		if !current[number] {
			added = append(added, number)
		}
	}
	removed := make([]string, 0)
	for number := range current {
		if !target[number] {
			removed = append(removed, number)
		}
	}
	sort.Strings(added)
	sort.Strings(removed)

	for _, number := range removed {
		apartmentID := f.byNumber[number]
		delete(f.active[apartmentID], residentID)
		delete(f.billingStatus[apartmentID], residentID)
		delete(f.occupancyIDs[apartmentID], residentID)
		apartment := f.apartments[apartmentID]
		if len(f.active[apartmentID]) == 0 && apartment.Status != nil && *apartment.Status == domain.StatusRent {
			vacant := domain.StatusVacant
			apartment.Status = &vacant
		}
	}

	firstOccupancy := make([]string, 0)
	for _, number := range added {
		apartmentID := f.byNumber[number]
		if f.active[apartmentID] == nil {
			f.active[apartmentID] = make(map[int64]bool)
		}
		wasEmpty := len(f.active[apartmentID]) == 0
		billingStatus := domain.BillingStatusDone
		if wasEmpty {
			billingStatus = domain.BillingStatusPending
			firstOccupancy = append(firstOccupancy, number)
		}
		f.setActiveWithBilling(apartmentID, residentID, billingStatus)
		apartment := f.apartments[apartmentID]
		if wasEmpty && apartment.Status != nil && *apartment.Status == domain.StatusVacant {
			rent := domain.StatusRent
			apartment.Status = &rent
		}
	}

	apartmentIDs := make([]int64, 0, len(f.apartments))
	for apartmentID := range f.apartments {
		apartmentIDs = append(apartmentIDs, apartmentID)
	}
	sort.Slice(apartmentIDs, func(i, j int) bool { return apartmentIDs[i] < apartmentIDs[j] })

	pending := make([]domain.FirstOccupancy, 0)
	for _, apartmentID := range apartmentIDs {
		if !f.active[apartmentID][residentID] {
			continue
		}
		if f.billingStatus[apartmentID][residentID] != domain.BillingStatusPending {
			continue
		}
		pending = append(pending, domain.FirstOccupancy{
			ApartmentNumber: f.apartments[apartmentID].ApartmentNumber,
			OccupancyID:     f.occupancyIDs[apartmentID][residentID],
		})
	}

	return domain.SyncResult{
		Added:                          added,
		Removed:                        removed,
		FirstOccupancyApartmentNumbers: firstOccupancy,
		FirstOccupancy:                 pending,
	}, nil
}

func (f *fakeOccupancyRepository) UpsertProjection(_ context.Context, projection domain.Projection) error {
	f.upsertProjectionCalls++
	if f.upsertProjectionErr != nil {
		return f.upsertProjectionErr
	}
	value := projection
	f.residents[projection.ResidentID] = &value
	f.lastProjection = &value
	return nil
}

func (f *fakeOccupancyRepository) DeleteProjection(_ context.Context, residentID int64) error {
	f.deleteProjectionCalls++
	f.lastDeletedResident = residentID
	if f.deleteProjectionErr != nil {
		return f.deleteProjectionErr
	}
	delete(f.residents, residentID)
	return nil
}

func (f *fakeOccupancyRepository) MarkBillingComplete(_ context.Context, residentID int64, apartmentNumber string) error {
	f.markBillingCompleteCalls++
	f.lastMarkBillingResidentID = residentID
	f.lastMarkBillingApartmentNumber = apartmentNumber
	if f.markBillingCompleteErr != nil {
		return f.markBillingCompleteErr
	}

	apartmentID, ok := f.byNumber[apartmentNumber]
	if !ok || !f.active[apartmentID][residentID] {
		return domain.ErrOccupancyNotFound
	}
	f.billingStatus[apartmentID][residentID] = domain.BillingStatusDone
	return nil
}

func (f *fakeOccupancyRepository) billingStatusOf(apartmentID, residentID int64) string {
	return f.billingStatus[apartmentID][residentID]
}

func (f *fakeOccupancyRepository) occupancyIDOf(apartmentID, residentID int64) int64 {
	return f.occupancyIDs[apartmentID][residentID]
}

func newInternalTestRouter(t *testing.T, repository *fakeOccupancyRepository) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	apartmentHandler := handler.NewInternalApartmentHandler(domain.NewService(repository), logger)
	residentHandler := handler.NewInternalResidentHandler(domain.NewService(repository), logger)

	router := gin.New()
	internal := router.Group("/internal/v1")
	httpapi.RegisterInternalRoutes(internal, apartmentHandler, residentHandler)
	return router
}

func newInternalTokenTestRouter(t *testing.T, repository *fakeOccupancyRepository, token string) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	router := gin.New()
	internal := router.Group("/internal/v1")
	internal.Use(middleware.InternalToken(token))
	httpapi.RegisterInternalRoutes(internal,
		handler.NewInternalApartmentHandler(domain.NewService(repository), logger),
		handler.NewInternalResidentHandler(domain.NewService(repository), logger),
	)
	return router
}

func performInternalRequest(t *testing.T, router http.Handler, method, target, body string) *httptest.ResponseRecorder {
	t.Helper()
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	request := httptest.NewRequest(method, target, reader)
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	return recorder
}

func decodeInternalError(t *testing.T, recorder *httptest.ResponseRecorder) string {
	t.Helper()
	var body map[string]string
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode error body: %v; body=%s", err, recorder.Body.String())
	}
	return body["error"]
}

func TestInternalGetApartmentAndByNumber(t *testing.T) {
	repository := newFakeOccupancyRepository()
	apartment := repository.addApartment(3, "A0003", "RENT")
	apartment.Area = occupancyFloatPtr(45)
	apartment.Floor = occupancyInt32Ptr(2)
	router := newInternalTestRouter(t, repository)

	recorder := performInternalRequest(t, router, http.MethodGet, "/internal/v1/apartments/3", "")
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", recorder.Code, recorder.Body.String())
	}
	var item map[string]json.RawMessage
	if err := json.Unmarshal(recorder.Body.Bytes(), &item); err != nil {
		t.Fatalf("decode apartment: %v", err)
	}
	if string(item["area"]) != "45.0" {
		t.Fatalf("area = %s, want 45.0", item["area"])
	}
	if string(item["apartmentNumber"]) != `"A0003"` {
		t.Fatalf("apartmentNumber = %s", item["apartmentNumber"])
	}

	byNumber := performInternalRequest(t, router, http.MethodGet, "/internal/v1/apartments/by-number/A0003", "")
	if byNumber.Code != http.StatusOK {
		t.Fatalf("by-number status = %d, want 200; body=%s", byNumber.Code, byNumber.Body.String())
	}
	if byNumber.Body.String() != recorder.Body.String() {
		t.Fatalf("by-number body = %s, want %s", byNumber.Body.String(), recorder.Body.String())
	}

	caseMismatch := performInternalRequest(t, router, http.MethodGet, "/internal/v1/apartments/by-number/a0003", "")
	if caseMismatch.Code != http.StatusNotFound {
		t.Fatalf("case-mismatch status = %d, want 404", caseMismatch.Code)
	}
	if message := decodeInternalError(t, caseMismatch); message != "not found" {
		t.Fatalf("error = %q, want not found", message)
	}

	missing := performInternalRequest(t, router, http.MethodGet, "/internal/v1/apartments/99", "")
	if missing.Code != http.StatusNotFound {
		t.Fatalf("missing status = %d, want 404", missing.Code)
	}
}

func TestInternalListApartments(t *testing.T) {
	repository := newFakeOccupancyRepository()
	third := repository.addApartment(3, "A0003", "OCCUPIED")
	third.Area = occupancyFloatPtr(45)
	third.Floor = occupancyInt32Ptr(2)
	repository.addApartment(1, "A0001", "VACANT")
	repository.addApartment(2, "A0002", "RENT")

	router := newInternalTestRouter(t, repository)
	recorder := performInternalRequest(t, router, http.MethodGet, "/internal/v1/apartments", "")
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", recorder.Code, recorder.Body.String())
	}

	var items []handler.InternalApartment
	if err := json.Unmarshal(recorder.Body.Bytes(), &items); err != nil {
		t.Fatalf("decode list-all response: %v", err)
	}
	if len(items) != 3 {
		t.Fatalf("len = %d, want 3", len(items))
	}
	for index, want := range []int64{1, 2, 3} {
		if items[index].ID != want {
			t.Fatalf("items[%d].id = %d, want %d", index, items[index].ID, want)
		}
	}
	if items[2].Area == nil || float64(*items[2].Area) != 45 {
		t.Fatalf("A0003 area = %v, want 45", items[2].Area)
	}

	emptyRouter := newInternalTestRouter(t, newFakeOccupancyRepository())
	empty := performInternalRequest(t, emptyRouter, http.MethodGet, "/internal/v1/apartments", "")
	if empty.Code != http.StatusOK || strings.TrimSpace(empty.Body.String()) != "[]" {
		t.Fatalf("empty = %d %s, want 200 []", empty.Code, empty.Body.String())
	}

	tokenRouter := newInternalTokenTestRouter(t, repository, "secret")
	unauthorized := performInternalRequest(t, tokenRouter, http.MethodGet, "/internal/v1/apartments", "")
	if unauthorized.Code != http.StatusUnauthorized {
		t.Fatalf("missing token status = %d, want 401", unauthorized.Code)
	}

	request := httptest.NewRequest(http.MethodGet, "/internal/v1/apartments", nil)
	request.Header.Set(middleware.HeaderInternalToken, "secret")
	authorized := httptest.NewRecorder()
	tokenRouter.ServeHTTP(authorized, request)
	if authorized.Code != http.StatusOK {
		t.Fatalf("authorized status = %d, want 200; body=%s", authorized.Code, authorized.Body.String())
	}
}

func TestInternalListApartmentsByFloors(t *testing.T) {
	repository := newFakeOccupancyRepository()
	first := repository.addApartment(1, "A0001", "VACANT")
	first.Floor = occupancyInt32Ptr(1)
	second := repository.addApartment(2, "A0002", "RENT")
	second.Floor = occupancyInt32Ptr(1)
	third := repository.addApartment(3, "A0003", "OCCUPIED")
	third.Floor = occupancyInt32Ptr(2)
	router := newInternalTestRouter(t, repository)

	recorder := performInternalRequest(t, router, http.MethodGet, "/internal/v1/apartments/by-floor?floors=1", "")
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", recorder.Code, recorder.Body.String())
	}
	var items []handler.InternalApartment
	if err := json.Unmarshal(recorder.Body.Bytes(), &items); err != nil {
		t.Fatalf("decode by-floor response: %v", err)
	}
	if len(items) != 2 || items[0].ApartmentNumber != "A0001" || items[1].ApartmentNumber != "A0002" {
		t.Fatalf("items = %+v, want A0001,A0002", items)
	}

	empty := performInternalRequest(t, router, http.MethodGet, "/internal/v1/apartments/by-floor?floors=9", "")
	if empty.Code != http.StatusOK || strings.TrimSpace(empty.Body.String()) != "[]" {
		t.Fatalf("empty = %d %s, want 200 []", empty.Code, empty.Body.String())
	}

	missing := performInternalRequest(t, router, http.MethodGet, "/internal/v1/apartments/by-floor", "")
	if missing.Code != http.StatusBadRequest {
		t.Fatalf("missing floors status = %d, want 400", missing.Code)
	}
	invalid := performInternalRequest(t, router, http.MethodGet, "/internal/v1/apartments/by-floor?floors=1,x", "")
	if invalid.Code != http.StatusBadRequest {
		t.Fatalf("invalid floors status = %d, want 400", invalid.Code)
	}
}

func TestInternalAssignOccupantIdempotent(t *testing.T) {
	repository := newFakeOccupancyRepository()
	repository.addApartment(3, "A0003", "VACANT")
	repository.addResident(101, "Nguyễn Văn An")
	router := newInternalTestRouter(t, repository)

	body := `{"residentId":101,"requestId":"assign-2026-12-04-001"}`

	first := performInternalRequest(t, router, http.MethodPost, "/internal/v1/apartments/3/occupants", body)
	if first.Code != http.StatusOK {
		t.Fatalf("first status = %d, want 200; body=%s", first.Code, first.Body.String())
	}
	var firstResponse handler.AssignOccupantResponse
	if err := json.Unmarshal(first.Body.Bytes(), &firstResponse); err != nil {
		t.Fatalf("decode first response: %v", err)
	}
	if !firstResponse.FirstOccupancy {
		t.Fatalf("firstOccupancy = false, want true")
	}
	if firstResponse.ApartmentStatus == nil || *firstResponse.ApartmentStatus != "RENT" {
		t.Fatalf("apartmentStatus = %v, want RENT", firstResponse.ApartmentStatus)
	}

	second := performInternalRequest(t, router, http.MethodPost, "/internal/v1/apartments/3/occupants", body)
	if second.Code != http.StatusOK {
		t.Fatalf("second status = %d, want 200; body=%s", second.Code, second.Body.String())
	}
	var secondResponse handler.AssignOccupantResponse
	if err := json.Unmarshal(second.Body.Bytes(), &secondResponse); err != nil {
		t.Fatalf("decode second response: %v", err)
	}
	if secondResponse.FirstOccupancy {
		t.Fatalf("second firstOccupancy = true, want false")
	}
	if secondResponse.ApartmentStatus == nil || *secondResponse.ApartmentStatus != "RENT" {
		t.Fatalf("second apartmentStatus = %v, want RENT", secondResponse.ApartmentStatus)
	}

	if repository.assignCalls != 2 {
		t.Fatalf("assign calls = %d, want 2", repository.assignCalls)
	}
	if repository.lastAssignRequestID != "assign-2026-12-04-001" {
		t.Fatalf("requestId = %q", repository.lastAssignRequestID)
	}
	if len(repository.active[3]) != 1 {
		t.Fatalf("active occupancies = %d, want 1", len(repository.active[3]))
	}
}

func TestInternalAssignOccupantValidationAndNotFound(t *testing.T) {
	repository := newFakeOccupancyRepository()
	repository.addApartment(3, "A0003", "VACANT")
	router := newInternalTestRouter(t, repository)

	invalid := performInternalRequest(t, router, http.MethodPost,
		"/internal/v1/apartments/3/occupants", `{"residentId":0}`)
	if invalid.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body=%s", invalid.Code, invalid.Body.String())
	}
	if message := decodeInternalError(t, invalid); message != "invalid residentId" {
		t.Fatalf("error = %q", message)
	}
	if repository.assignCalls != 0 {
		t.Fatalf("assign calls = %d, want 0", repository.assignCalls)
	}

	malformed := performInternalRequest(t, router, http.MethodPost,
		"/internal/v1/apartments/3/occupants", `{"residentId":`)
	if malformed.Code != http.StatusBadRequest {
		t.Fatalf("malformed status = %d, want 400", malformed.Code)
	}

	missingResident := performInternalRequest(t, router, http.MethodPost,
		"/internal/v1/apartments/3/occupants", `{"residentId":999}`)
	if missingResident.Code != http.StatusNotFound {
		t.Fatalf("missing resident status = %d, want 404; body=%s", missingResident.Code, missingResident.Body.String())
	}

	missingApartment := performInternalRequest(t, router, http.MethodPost,
		"/internal/v1/apartments/99/occupants", `{"residentId":999}`)
	if missingApartment.Code != http.StatusNotFound {
		t.Fatalf("missing apartment status = %d, want 404", missingApartment.Code)
	}
}

func TestInternalListOccupantsSortedAndSkipsMissingProjection(t *testing.T) {
	repository := newFakeOccupancyRepository()
	repository.addApartment(3, "A0003", "RENT")
	repository.addResident(101, "Nguyễn Văn An")
	repository.addResident(103, "Trần Thị Bình")
	repository.setActive(3, 103)
	repository.setActive(3, 101)
	repository.setActive(3, 102) // no projection: must be skipped
	router := newInternalTestRouter(t, repository)

	recorder := performInternalRequest(t, router, http.MethodGet, "/internal/v1/apartments/3/occupants", "")
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", recorder.Code, recorder.Body.String())
	}

	var items []map[string]json.RawMessage
	if err := json.Unmarshal(recorder.Body.Bytes(), &items); err != nil {
		t.Fatalf("decode occupants: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("len = %d, want 2", len(items))
	}
	if string(items[0]["residentId"]) != "101" || string(items[1]["residentId"]) != "103" {
		t.Fatalf("occupants not sorted by residentId: %v", items)
	}
	if string(items[0]["email"]) != "null" {
		t.Fatalf("email = %s, want null", items[0]["email"])
	}

	missing := performInternalRequest(t, router, http.MethodGet, "/internal/v1/apartments/99/occupants", "")
	if missing.Code != http.StatusNotFound {
		t.Fatalf("missing apartment status = %d, want 404", missing.Code)
	}
}

func TestInternalRemoveOccupantStatusTransitions(t *testing.T) {
	t.Run("last resident in RENT becomes vacant", func(t *testing.T) {
		repository := newFakeOccupancyRepository()
		repository.addApartment(3, "A0003", "RENT")
		repository.addResident(101, "Nguyễn Văn An")
		repository.setActive(3, 101)
		router := newInternalTestRouter(t, repository)

		recorder := performInternalRequest(t, router, http.MethodDelete,
			"/internal/v1/apartments/3/occupants/101", "")
		if recorder.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200; body=%s", recorder.Code, recorder.Body.String())
		}
		var response handler.RemoveOccupantResponse
		if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		if !response.BecameVacant {
			t.Fatalf("becameVacant = false, want true")
		}
		if response.ApartmentStatus == nil || *response.ApartmentStatus != "VACANT" {
			t.Fatalf("apartmentStatus = %v, want VACANT", response.ApartmentStatus)
		}

		second := performInternalRequest(t, router, http.MethodDelete,
			"/internal/v1/apartments/3/occupants/101", "")
		if second.Code != http.StatusOK {
			t.Fatalf("second status = %d, want 200", second.Code)
		}
		var secondResponse handler.RemoveOccupantResponse
		if err := json.Unmarshal(second.Body.Bytes(), &secondResponse); err != nil {
			t.Fatalf("decode second response: %v", err)
		}
		if secondResponse.BecameVacant {
			t.Fatalf("second becameVacant = true, want false")
		}
		if secondResponse.ApartmentStatus == nil || *secondResponse.ApartmentStatus != "VACANT" {
			t.Fatalf("second apartmentStatus = %v, want VACANT", secondResponse.ApartmentStatus)
		}
	})

	t.Run("OCCUPIED keeps status", func(t *testing.T) {
		repository := newFakeOccupancyRepository()
		repository.addApartment(3, "A0003", "OCCUPIED")
		repository.addResident(101, "Nguyễn Văn An")
		repository.setActive(3, 101)
		router := newInternalTestRouter(t, repository)

		recorder := performInternalRequest(t, router, http.MethodDelete,
			"/internal/v1/apartments/3/occupants/101", "")
		if recorder.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200; body=%s", recorder.Code, recorder.Body.String())
		}
		var response handler.RemoveOccupantResponse
		if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		if response.BecameVacant {
			t.Fatalf("becameVacant = true, want false")
		}
		if response.ApartmentStatus == nil || *response.ApartmentStatus != "OCCUPIED" {
			t.Fatalf("apartmentStatus = %v, want OCCUPIED", response.ApartmentStatus)
		}
	})

	t.Run("resident not active is idempotent", func(t *testing.T) {
		repository := newFakeOccupancyRepository()
		repository.addApartment(3, "A0003", "RENT")
		repository.addResident(101, "Nguyễn Văn An")
		router := newInternalTestRouter(t, repository)

		recorder := performInternalRequest(t, router, http.MethodDelete,
			"/internal/v1/apartments/3/occupants/101", "")
		if recorder.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200; body=%s", recorder.Code, recorder.Body.String())
		}
		var response handler.RemoveOccupantResponse
		if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		if response.BecameVacant {
			t.Fatalf("becameVacant = true, want false")
		}
		if response.ApartmentStatus == nil || *response.ApartmentStatus != "RENT" {
			t.Fatalf("apartmentStatus = %v, want RENT", response.ApartmentStatus)
		}
	})

	t.Run("missing apartment is 404", func(t *testing.T) {
		repository := newFakeOccupancyRepository()
		router := newInternalTestRouter(t, repository)

		recorder := performInternalRequest(t, router, http.MethodDelete,
			"/internal/v1/apartments/99/occupants/101", "")
		if recorder.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want 404", recorder.Code)
		}
	})
}

func TestInternalRoutesRequireToken(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repository := newFakeOccupancyRepository()
	repository.addApartment(3, "A0003", "VACANT")

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	router := gin.New()
	internal := router.Group("/internal/v1")
	internal.Use(middleware.InternalToken("secret"))
	httpapi.RegisterInternalRoutes(internal,
		handler.NewInternalApartmentHandler(domain.NewService(repository), logger),
		handler.NewInternalResidentHandler(domain.NewService(repository), logger),
	)

	unauthorized := performInternalRequest(t, router, http.MethodGet, "/internal/v1/apartments/3", "")
	if unauthorized.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401; body=%s", unauthorized.Code, unauthorized.Body.String())
	}
	if message := decodeInternalError(t, unauthorized); message != "unauthorized" {
		t.Fatalf("error = %q, want unauthorized", message)
	}

	request := httptest.NewRequest(http.MethodGet, "/internal/v1/apartments/3", nil)
	request.Header.Set(middleware.HeaderInternalToken, "secret")
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("authorized status = %d, want 200; body=%s", recorder.Code, recorder.Body.String())
	}
}

func TestInternalRepositoryErrorIs500(t *testing.T) {
	repository := newFakeOccupancyRepository()
	repository.getApartmentErr = errors.New("boom")
	router := newInternalTestRouter(t, repository)

	recorder := performInternalRequest(t, router, http.MethodGet, "/internal/v1/apartments/3", "")
	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500; body=%s", recorder.Code, recorder.Body.String())
	}
	if message := decodeInternalError(t, recorder); message != "internal server error" {
		t.Fatalf("error = %q", message)
	}
}

func occupancyFloatPtr(value float64) *float64 { return &value }

func occupancyInt32Ptr(value int32) *int32 { return &value }
