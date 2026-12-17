package contract_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/qtuanph-devops/qlnt-platform/services/property/internal/config"
	apartmentdomain "github.com/qtuanph-devops/qlnt-platform/services/property/internal/domain/apartment"
	occupancydomain "github.com/qtuanph-devops/qlnt-platform/services/property/internal/domain/occupancy"
	httpapi "github.com/qtuanph-devops/qlnt-platform/services/property/internal/http"
	"github.com/qtuanph-devops/qlnt-platform/services/property/internal/http/handler"
	"github.com/qtuanph-devops/qlnt-platform/services/property/internal/http/middleware"
)

const (
	testRoleAdmin     = "ROLE_ADMIN"
	testRoleUser      = "ROLE_USER"
	testInternalToken = "contract-internal-token"
)

// fakeApartmentRepository is an in-memory apartment.Repository seeded with the
// contract fixtures (contract/seed.sql). Filter applies the same AND/OR
// semantics as the SQL repository for the covered queries.
type fakeApartmentRepository struct {
	apartments  []apartmentdomain.Apartment
	residents   map[int64][]apartmentdomain.ResidentView
	occupantIDs map[int64][]int64
}

func newFakeApartmentRepository() *fakeApartmentRepository {
	return &fakeApartmentRepository{
		apartments: []apartmentdomain.Apartment{
			{
				ID:              1,
				ApartmentNumber: "A0001",
				RoomNumber:      "101",
				Floor:           ptrTo(int32(1)),
				Area:            ptrTo(20.0),
				Status:          ptrTo("VACANT"),
				Type:            ptrTo("KIOT"),
				ResidentIDs:     []int64{},
			},
			{
				ID:              2,
				ApartmentNumber: "A0002",
				RoomNumber:      "102",
				Floor:           ptrTo(int32(1)),
				Area:            ptrTo(25.5),
				Status:          ptrTo("RENT"),
				Type:            ptrTo("KIOT"),
				ResidentName:    "Nguyễn Văn An",
				ResidentIDs:     []int64{101},
			},
			{
				ID:              3,
				ApartmentNumber: "A0003",
				RoomNumber:      "201",
				Floor:           ptrTo(int32(2)),
				Area:            ptrTo(45.0),
				Status:          ptrTo("OCCUPIED"),
				Type:            ptrTo("STANDARD"),
				ResidentName:    "Trần Thị Bình, Lê Văn Cường",
				ResidentIDs:     []int64{102, 103},
			},
			{
				ID:              4,
				ApartmentNumber: "A0004",
				RoomNumber:      "202",
				Floor:           ptrTo(int32(2)),
				Area:            ptrTo(68.75),
				Status:          ptrTo("VACANT"),
				Type:            ptrTo("STANDARD"),
				ResidentIDs:     []int64{},
			},
			{
				ID:              5,
				ApartmentNumber: "A0005",
				RoomNumber:      "1501",
				Floor:           ptrTo(int32(15)),
				Area:            ptrTo(120.0),
				Status:          ptrTo("VACANT"),
				Type:            ptrTo("PENHOUSE"),
				ResidentIDs:     []int64{},
			},
		},
		residents: map[int64][]apartmentdomain.ResidentView{
			3: {
				{
					ID:               102,
					FullName:         "Trần Thị Bình",
					Email:            ptrTo("binh.tran@example.com"),
					Phone:            ptrTo("0901000002"),
					Age:              ptrTo(int64(29)),
					Gender:           ptrTo("FEMALE"),
					ApartmentNumbers: []string{"A0003"},
					Role:             ptrTo("RESIDENT"),
					Status:           ptrTo("THUONGTRU"),
				},
				{
					ID:               103,
					FullName:         "Lê Văn Cường",
					Email:            ptrTo("cuong.le@example.com"),
					Phone:            ptrTo("0901000003"),
					Age:              ptrTo(int64(41)),
					Gender:           ptrTo("MALE"),
					ApartmentNumbers: []string{"A0003"},
					Role:             ptrTo("RESIDENT"),
					Status:           ptrTo("TAMTRU"),
				},
			},
		},
		occupantIDs: map[int64][]int64{
			2: {101},
			3: {102, 103},
		},
	}
}

func (f *fakeApartmentRepository) List(context.Context) ([]apartmentdomain.Apartment, error) {
	return f.apartments, nil
}

func (f *fakeApartmentRepository) ListAll(context.Context) ([]apartmentdomain.Apartment, error) {
	return f.apartments, nil
}

func (f *fakeApartmentRepository) Filter(_ context.Context, filter apartmentdomain.Filter) ([]apartmentdomain.Apartment, error) {
	if filter.Logic == apartmentdomain.FilterLogicOr && !filter.HasConditions() {
		return make([]apartmentdomain.Apartment, 0), nil
	}

	results := make([]apartmentdomain.Apartment, 0, len(f.apartments))
	for _, item := range f.apartments {
		if apartmentMatches(item, filter) {
			results = append(results, item)
		}
	}
	return results, nil
}

func (f *fakeApartmentRepository) Floors(context.Context) ([]int32, error) {
	return []int32{1, 2, 15}, nil
}

func (f *fakeApartmentRepository) GetByID(_ context.Context, id int64) (*apartmentdomain.Apartment, error) {
	for i := range f.apartments {
		if f.apartments[i].ID == id {
			item := f.apartments[i]
			return &item, nil
		}
	}
	return nil, apartmentdomain.ErrNotFound
}

func (f *fakeApartmentRepository) GetByNumber(_ context.Context, number string) (*apartmentdomain.Apartment, error) {
	for i := range f.apartments {
		if f.apartments[i].ApartmentNumber == number {
			item := f.apartments[i]
			return &item, nil
		}
	}
	return nil, apartmentdomain.ErrNotFound
}

func (f *fakeApartmentRepository) Create(context.Context, apartmentdomain.CreateInput) (*apartmentdomain.Apartment, error) {
	return &apartmentdomain.Apartment{
		ID:          99,
		Status:      ptrTo("VACANT"),
		ResidentIDs: []int64{},
	}, nil
}

func (f *fakeApartmentRepository) Update(_ context.Context, input apartmentdomain.UpdateInput) error {
	for i := range f.apartments {
		if f.apartments[i].ApartmentNumber == input.ApartmentNumber {
			return nil
		}
	}
	return apartmentdomain.ErrNotFound
}

func (f *fakeApartmentRepository) Delete(_ context.Context, id int64) error {
	kept := make([]apartmentdomain.Apartment, 0, len(f.apartments))
	for _, item := range f.apartments {
		if item.ID != id {
			kept = append(kept, item)
		}
	}
	f.apartments = kept
	return nil
}

func (f *fakeApartmentRepository) ListResidents(_ context.Context, apartmentID int64) ([]apartmentdomain.ResidentView, error) {
	for i := range f.apartments {
		if f.apartments[i].ID == apartmentID {
			residents := f.residents[apartmentID]
			if residents == nil {
				return make([]apartmentdomain.ResidentView, 0), nil
			}
			return residents, nil
		}
	}
	return nil, apartmentdomain.ErrNotFound
}

func (f *fakeApartmentRepository) SetStatus(_ context.Context, id int64, status string) error {
	for i := range f.apartments {
		if f.apartments[i].ID == id {
			value := status
			f.apartments[i].Status = &value
			return nil
		}
	}
	return apartmentdomain.ErrNotFound
}

func (f *fakeApartmentRepository) UpdateStatusByIDs(_ context.Context, ids []int64, status string) (int, error) {
	wanted := make(map[int64]struct{}, len(ids))
	for _, id := range ids {
		wanted[id] = struct{}{}
	}

	updated := 0
	for i := range f.apartments {
		if _, ok := wanted[f.apartments[i].ID]; ok {
			value := status
			f.apartments[i].Status = &value
			updated++
		}
	}
	return updated, nil
}

func (f *fakeApartmentRepository) ListOccupantIDs(_ context.Context, apartmentID int64) ([]int64, error) {
	ids := f.occupantIDs[apartmentID]
	if ids == nil {
		return make([]int64, 0), nil
	}
	return ids, nil
}

func apartmentMatches(item apartmentdomain.Apartment, filter apartmentdomain.Filter) bool {
	checks := make([]bool, 0, 7)

	if filter.ApartmentNumber != "" {
		checks = append(checks, containsFold(item.ApartmentNumber, filter.ApartmentNumber))
	}
	if filter.RoomNumber != "" {
		checks = append(checks, containsFold(item.RoomNumber, filter.RoomNumber))
	}
	if len(filter.Floors) > 0 {
		checks = append(checks, containsInt32(filter.Floors, item.Floor))
	}
	if filter.MinArea != nil {
		checks = append(checks, item.Area != nil && *item.Area >= *filter.MinArea)
	}
	if filter.MaxArea != nil {
		checks = append(checks, item.Area != nil && *item.Area <= *filter.MaxArea)
	}
	if len(filter.Statuses) > 0 {
		checks = append(checks, item.Status != nil && containsString(filter.Statuses, *item.Status))
	}
	if len(filter.Types) > 0 {
		checks = append(checks, item.Type != nil && containsString(filter.Types, *item.Type))
	}

	if filter.Logic == apartmentdomain.FilterLogicOr {
		for _, matched := range checks {
			if matched {
				return true
			}
		}
		return len(checks) == 0
	}

	for _, matched := range checks {
		if !matched {
			return false
		}
	}
	return true
}

func containsFold(value, substring string) bool {
	return strings.Contains(strings.ToLower(value), strings.ToLower(substring))
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func containsInt32(values []int32, target *int32) bool {
	if target == nil {
		return false
	}
	for _, value := range values {
		if value == *target {
			return true
		}
	}
	return false
}

func statusOf(item apartmentdomain.Apartment) string {
	if item.Status == nil {
		return ""
	}
	return *item.Status
}

// fakeOccupancyRepository is an in-memory occupancy.Repository seeded with
// apartment A0003 and residents 102/103.
type fakeOccupancyRepository struct {
	apartments     map[int64]*occupancydomain.Apartment
	byNumber       map[string]int64
	residents      map[int64]bool
	occupants      map[int64][]occupancydomain.Occupant
	residentAparts map[int64][]occupancydomain.ResidentApartment
}

func newFakeOccupancyRepository() *fakeOccupancyRepository {
	return &fakeOccupancyRepository{
		apartments: map[int64]*occupancydomain.Apartment{
			3: {
				ID:              3,
				ApartmentNumber: "A0003",
				RoomNumber:      "201",
				Floor:           ptrTo(int32(2)),
				Area:            ptrTo(45.0),
				Status:          ptrTo("OCCUPIED"),
				Type:            ptrTo("STANDARD"),
			},
		},
		byNumber: map[string]int64{
			"A0003": 3,
		},
		residents: map[int64]bool{
			101: true,
			102: true,
			103: true,
		},
		occupants: map[int64][]occupancydomain.Occupant{
			3: {
				{
					ResidentID: 102,
					FullName:   "Trần Thị Bình",
					Email:      ptrTo("binh.tran@example.com"),
					Phone:      ptrTo("0901000002"),
					Age:        ptrTo(int64(29)),
					Gender:     ptrTo("FEMALE"),
					Status:     ptrTo("THUONGTRU"),
					Role:       ptrTo("RESIDENT"),
				},
				{
					ResidentID: 103,
					FullName:   "Lê Văn Cường",
					Email:      ptrTo("cuong.le@example.com"),
					Phone:      ptrTo("0901000003"),
					Age:        ptrTo(int64(41)),
					Gender:     ptrTo("MALE"),
					Status:     ptrTo("TAMTRU"),
					Role:       ptrTo("RESIDENT"),
				},
			},
		},
		residentAparts: map[int64][]occupancydomain.ResidentApartment{
			102: {
				{ApartmentID: 3, ApartmentNumber: "A0003", Status: ptrTo("OCCUPIED")},
			},
			103: {
				{ApartmentID: 3, ApartmentNumber: "A0003", Status: ptrTo("OCCUPIED")},
			},
		},
	}
}

func (f *fakeOccupancyRepository) GetApartment(_ context.Context, id int64) (*occupancydomain.Apartment, error) {
	item, ok := f.apartments[id]
	if !ok {
		return nil, occupancydomain.ErrApartmentNotFound
	}
	return item, nil
}

func (f *fakeOccupancyRepository) GetApartmentByNumber(_ context.Context, number string) (*occupancydomain.Apartment, error) {
	id, ok := f.byNumber[number]
	if !ok {
		return nil, occupancydomain.ErrApartmentNotFound
	}
	return f.apartments[id], nil
}

func (f *fakeOccupancyRepository) ListApartments(_ context.Context) ([]occupancydomain.Apartment, error) {
	apartments := make([]occupancydomain.Apartment, 0, len(f.apartments))
	for _, apartment := range f.apartments {
		apartments = append(apartments, *apartment)
	}
	sort.Slice(apartments, func(i, j int) bool { return apartments[i].ID < apartments[j].ID })
	return apartments, nil
}

func (f *fakeOccupancyRepository) ListApartmentsByFloors(_ context.Context, floors []int32) ([]occupancydomain.Apartment, error) {
	wanted := make(map[int32]bool, len(floors))
	for _, floor := range floors {
		wanted[floor] = true
	}
	items := make([]occupancydomain.Apartment, 0)
	for _, apartment := range f.apartments {
		if apartment.Floor != nil && wanted[*apartment.Floor] {
			items = append(items, *apartment)
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].ID < items[j].ID })
	return items, nil
}

func (f *fakeOccupancyRepository) ListOccupants(_ context.Context, apartmentID int64) ([]occupancydomain.Occupant, error) {
	if _, ok := f.apartments[apartmentID]; !ok {
		return nil, occupancydomain.ErrApartmentNotFound
	}
	occupants := f.occupants[apartmentID]
	if occupants == nil {
		return make([]occupancydomain.Occupant, 0), nil
	}
	return occupants, nil
}

func (f *fakeOccupancyRepository) Assign(_ context.Context, apartmentID, residentID int64, _ string) (occupancydomain.AssignResult, error) {
	item, ok := f.apartments[apartmentID]
	if !ok {
		return occupancydomain.AssignResult{}, occupancydomain.ErrApartmentNotFound
	}
	if !f.residents[residentID] {
		return occupancydomain.AssignResult{}, occupancydomain.ErrResidentNotFound
	}
	return occupancydomain.AssignResult{ApartmentStatus: item.Status}, nil
}

func (f *fakeOccupancyRepository) Remove(_ context.Context, apartmentID, residentID int64) (occupancydomain.RemoveResult, error) {
	item, ok := f.apartments[apartmentID]
	if !ok {
		return occupancydomain.RemoveResult{}, occupancydomain.ErrApartmentNotFound
	}
	if !f.residents[residentID] {
		return occupancydomain.RemoveResult{}, occupancydomain.ErrResidentNotFound
	}
	return occupancydomain.RemoveResult{ApartmentStatus: item.Status}, nil
}

func (f *fakeOccupancyRepository) ListResidentApartments(_ context.Context, residentID int64) ([]occupancydomain.ResidentApartment, error) {
	if !f.residents[residentID] {
		return nil, occupancydomain.ErrResidentNotFound
	}
	apartments := f.residentAparts[residentID]
	if apartments == nil {
		return make([]occupancydomain.ResidentApartment, 0), nil
	}
	return apartments, nil
}

func (f *fakeOccupancyRepository) SyncResidentApartments(_ context.Context, residentID int64, apartmentNumbers []string) (occupancydomain.SyncResult, error) {
	if !f.residents[residentID] {
		return occupancydomain.SyncResult{}, occupancydomain.ErrResidentNotFound
	}

	added := make([]string, 0, len(apartmentNumbers))
	for _, number := range apartmentNumbers {
		if _, ok := f.byNumber[number]; !ok {
			return occupancydomain.SyncResult{}, &occupancydomain.ApartmentNumberNotFoundError{Number: number}
		}
		added = append(added, number)
	}
	return occupancydomain.SyncResult{Added: added}, nil
}

func (f *fakeOccupancyRepository) UpsertProjection(_ context.Context, projection occupancydomain.Projection) error {
	if !f.residents[projection.ResidentID] {
		return occupancydomain.ErrResidentNotFound
	}
	return nil
}

func (f *fakeOccupancyRepository) MarkBillingComplete(_ context.Context, residentID int64, apartmentNumber string) error {
	if !f.residents[residentID] {
		return occupancydomain.ErrResidentNotFound
	}
	for _, apartment := range f.residentAparts[residentID] {
		if apartment.ApartmentNumber == apartmentNumber {
			return nil
		}
	}
	return occupancydomain.ErrOccupancyNotFound
}

func (f *fakeOccupancyRepository) DeleteProjection(_ context.Context, _ int64) error {
	return nil
}

func ptrTo[T any](value T) *T {
	return &value
}

func newContractRouter(
	t *testing.T,
	role string,
	apartmentRepo apartmentdomain.Repository,
	occupancyRepo occupancydomain.Repository,
) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	router := gin.New()

	apartmentService := apartmentdomain.NewService(apartmentRepo)

	api := router.Group("/api")
	api.Use(stubAuth(role))
	httpapi.RegisterApartmentRoutes(api, handler.NewApartmentHandler(apartmentService, logger))

	admin := router.Group("/api/admin")
	admin.Use(stubAuth(role), middleware.RequireRole(testRoleAdmin))
	httpapi.RegisterAdminRoutes(admin, handler.NewAdminApartmentHandler(apartmentService, logger))

	occupancyService := occupancydomain.NewService(occupancyRepo)

	internal := router.Group("/internal/v1")
	internal.Use(middleware.InternalToken(testInternalToken))
	httpapi.RegisterInternalRoutes(
		internal,
		handler.NewInternalApartmentHandler(occupancyService, logger),
		handler.NewInternalResidentHandler(occupancyService, logger),
	)

	return router
}

// stubAuth stands in for middleware.Auth: it authenticates every request with
// the given role so route-level authorization can be exercised without a JWT.
func stubAuth(role string) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Set(middleware.ContextKeySubject, "contract-test")
		c.Set(middleware.ContextKeyRole, role)
		c.Next()
	}
}

func performRequest(
	t *testing.T,
	router http.Handler,
	method, target, body string,
	headers map[string]string,
) *httptest.ResponseRecorder {
	t.Helper()

	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}

	request := httptest.NewRequest(method, target, reader)
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	for name, value := range headers {
		request.Header.Set(name, value)
	}

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	return recorder
}

func internalHeaders() map[string]string {
	return map[string]string{middleware.HeaderInternalToken: testInternalToken}
}

func requireStatus(t *testing.T, recorder *httptest.ResponseRecorder, want int) {
	t.Helper()
	if recorder.Code != want {
		t.Fatalf("status = %d, want %d; body = %s", recorder.Code, want, recorder.Body.String())
	}
}

func readGolden(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("golden", name))
	if err != nil {
		t.Fatalf("read golden %s: %v", name, err)
	}
	return data
}

// assertJSONEqual compares JSON values with json.Number so numeric lexical
// differences such as 20 vs 20.0 are detected.
func assertJSONEqual(t *testing.T, want, got []byte) {
	t.Helper()

	wantValue, err := decodeJSON(want)
	if err != nil {
		t.Fatalf("decode want JSON: %v", err)
	}
	gotValue, err := decodeJSON(got)
	if err != nil {
		t.Fatalf("decode got JSON: %v", err)
	}

	if !reflect.DeepEqual(wantValue, gotValue) {
		t.Fatalf("JSON mismatch\nwant: %s\ngot:  %s", want, got)
	}
}

func decodeJSON(data []byte) (any, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()

	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil, err
	}
	return value, nil
}

func TestContractApartmentReadsMatchGolden(t *testing.T) {
	router := newContractRouter(t, testRoleAdmin, newFakeApartmentRepository(), newFakeOccupancyRepository())

	filterQuery := url.Values{}
	filterQuery.Set("status", "VACANT|RENT")
	filterQuery.Set("floors", "1|2")
	filterQuery.Set("filterLogic", "AND")

	orQuery := url.Values{}
	orQuery.Set("apartmentNumber", "A0001")
	orQuery.Set("status", "OCCUPIED")
	orQuery.Set("filterLogic", "OR")

	tests := []struct {
		name   string
		target string
		golden string
	}{
		{name: "list", target: "/api/apartments/list", golden: "apartments-list.json"},
		{name: "filter AND", target: "/api/apartments/filter?" + filterQuery.Encode(), golden: "apartments-filter-and.json"},
		{name: "filter OR", target: "/api/apartments/filter?" + orQuery.Encode(), golden: "apartments-filter-or.json"},
		{name: "floors", target: "/api/apartments/floors", golden: "apartments-floors.json"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			recorder := performRequest(t, router, http.MethodGet, test.target, "", nil)
			requireStatus(t, recorder, http.StatusOK)
			assertJSONEqual(t, readGolden(t, test.golden), recorder.Body.Bytes())
		})
	}
}

func TestContractApartmentListKeepsDecimalArea(t *testing.T) {
	router := newContractRouter(t, testRoleAdmin, newFakeApartmentRepository(), newFakeOccupancyRepository())

	recorder := performRequest(t, router, http.MethodGet, "/api/apartments/list", "", nil)
	requireStatus(t, recorder, http.StatusOK)

	if !strings.Contains(recorder.Body.String(), `"area":20.0`) {
		t.Fatalf("area must serialize as 20.0, body = %s", recorder.Body.String())
	}
}

func TestContractApartmentReadAuthorization(t *testing.T) {
	router := newContractRouter(t, testRoleUser, newFakeApartmentRepository(), newFakeOccupancyRepository())

	for _, path := range []string{
		"/api/apartments/list",
		"/api/apartments/filter",
	} {
		recorder := performRequest(t, router, http.MethodGet, path, "", nil)
		requireStatus(t, recorder, http.StatusForbidden)
	}

	// Floors carries no resident PII and stays available to authenticated users.
	recorder := performRequest(t, router, http.MethodGet, "/api/apartments/floors", "", nil)
	requireStatus(t, recorder, http.StatusOK)
}

func TestContractAdminApartmentGolden(t *testing.T) {
	router := newContractRouter(t, testRoleAdmin, newFakeApartmentRepository(), newFakeOccupancyRepository())

	t.Run("list", func(t *testing.T) {
		recorder := performRequest(t, router, http.MethodGet, "/api/admin/apartment-list", "", nil)
		requireStatus(t, recorder, http.StatusOK)
		assertJSONEqual(t, readGolden(t, "admin-apartment-list.json"), recorder.Body.Bytes())

		var items []map[string]json.RawMessage
		if err := json.Unmarshal(recorder.Body.Bytes(), &items); err != nil {
			t.Fatalf("decode admin list: %v", err)
		}
		if len(items) != 5 {
			t.Fatalf("admin list length = %d, want 5", len(items))
		}
		for i, item := range items {
			if got := string(item["billIds"]); got != "[]" {
				t.Errorf("item %d billIds = %s, want []", i, got)
			}
			if got := string(item["residentIds"]); got == "null" {
				t.Errorf("item %d residentIds is null, want array", i)
			}
		}
	})

	t.Run("residents", func(t *testing.T) {
		recorder := performRequest(t, router, http.MethodGet, "/api/admin/apartment-list/residents/3", "", nil)
		requireStatus(t, recorder, http.StatusOK)
		assertJSONEqual(t, readGolden(t, "admin-apartment-residents-3.json"), recorder.Body.Bytes())
	})

	t.Run("edit", func(t *testing.T) {
		recorder := performRequest(t, router, http.MethodGet, "/api/admin/apartment-list/edit-apartment/3", "", nil)
		requireStatus(t, recorder, http.StatusOK)
		assertJSONEqual(t, readGolden(t, "admin-apartment-edit-3.json"), recorder.Body.Bytes())
	})
}

func TestContractAdminApartmentEdgeCases(t *testing.T) {
	router := newContractRouter(t, testRoleAdmin, newFakeApartmentRepository(), newFakeOccupancyRepository())

	t.Run("residents of missing apartment returns 404 empty array", func(t *testing.T) {
		recorder := performRequest(t, router, http.MethodGet, "/api/admin/apartment-list/residents/999", "", nil)
		requireStatus(t, recorder, http.StatusNotFound)
		if strings.TrimSpace(recorder.Body.String()) != "[]" {
			t.Fatalf("body = %q, want []", recorder.Body.String())
		}
	})

	t.Run("edit missing apartment returns 404 empty body", func(t *testing.T) {
		recorder := performRequest(t, router, http.MethodGet, "/api/admin/apartment-list/edit-apartment/999", "", nil)
		requireStatus(t, recorder, http.StatusNotFound)
		if recorder.Body.Len() != 0 {
			t.Fatalf("body = %q, want empty", recorder.Body.String())
		}
	})

	t.Run("delete missing apartment returns 204", func(t *testing.T) {
		recorder := performRequest(t, router, http.MethodDelete, "/api/admin/apartment-list/delete/999", "", nil)
		requireStatus(t, recorder, http.StatusNoContent)
		if recorder.Body.Len() != 0 {
			t.Fatalf("body = %q, want empty", recorder.Body.String())
		}
	})
}

func TestContractBatchUpdateStatusRequiresAdmin(t *testing.T) {
	repo := newFakeApartmentRepository()
	router := newContractRouter(t, testRoleUser, repo, newFakeOccupancyRepository())

	before := make(map[int64]string)
	for i := range repo.apartments {
		if repo.apartments[i].ID == 1 || repo.apartments[i].ID == 2 {
			before[repo.apartments[i].ID] = statusOf(repo.apartments[i])
		}
	}

	recorder := performRequest(t, router, http.MethodPost, "/api/apartments/batch-update-status",
		`{"ids":[1,2],"status":"RENT"}`, nil)
	requireStatus(t, recorder, http.StatusForbidden)

	for i := range repo.apartments {
		id := repo.apartments[i].ID
		if _, ok := before[id]; !ok {
			continue
		}
		if got := statusOf(repo.apartments[i]); got != before[id] {
			t.Fatalf("apartment %d status changed from %q to %q despite 403", id, before[id], got)
		}
	}
}

func TestContractBatchUpdateStatusAsAdmin(t *testing.T) {
	repo := newFakeApartmentRepository()
	router := newContractRouter(t, testRoleAdmin, repo, newFakeOccupancyRepository())

	recorder := performRequest(t, router, http.MethodPost, "/api/apartments/batch-update-status",
		`{"ids":[1,2],"status":"RENT"}`, nil)
	requireStatus(t, recorder, http.StatusOK)

	var response struct {
		Success      bool   `json:"success"`
		Message      string `json:"message"`
		UpdatedCount int64  `json:"updatedCount"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode batch response: %v", err)
	}
	if !response.Success || response.UpdatedCount != 2 {
		t.Fatalf("response = %+v, want success=true updatedCount=2", response)
	}
	if response.Message != "Đã cập nhật trạng thái cho 2 căn hộ" {
		t.Fatalf("message = %q", response.Message)
	}

	for i := range repo.apartments {
		if repo.apartments[i].ID != 1 && repo.apartments[i].ID != 2 {
			continue
		}
		if got := statusOf(repo.apartments[i]); got != "RENT" {
			t.Fatalf("apartment %d status = %q, want RENT", repo.apartments[i].ID, got)
		}
	}
}

func TestContractInternalApartmentShape(t *testing.T) {
	router := newContractRouter(t, testRoleUser, newFakeApartmentRepository(), newFakeOccupancyRepository())

	t.Run("list apartments", func(t *testing.T) {
		recorder := performRequest(t, router, http.MethodGet, "/internal/v1/apartments", "", internalHeaders())
		requireStatus(t, recorder, http.StatusOK)

		var items []handler.InternalApartment
		if err := json.Unmarshal(recorder.Body.Bytes(), &items); err != nil {
			t.Fatalf("decode list apartments: %v", err)
		}
		if len(items) != 1 || items[0].ID != 3 || items[0].ApartmentNumber != "A0003" {
			t.Fatalf("items = %+v, want apartment 3", items)
		}
	})

	t.Run("get apartment", func(t *testing.T) {
		recorder := performRequest(t, router, http.MethodGet, "/internal/v1/apartments/3", "", internalHeaders())
		requireStatus(t, recorder, http.StatusOK)
		assertJSONEqual(t, []byte(`{
			"id": 3,
			"apartmentNumber": "A0003",
			"roomNumber": "201",
			"floor": 2,
			"area": 45.0,
			"status": "OCCUPIED",
			"type": "STANDARD"
		}`), recorder.Body.Bytes())
	})

	t.Run("sync resident apartments", func(t *testing.T) {
		recorder := performRequest(t, router, http.MethodPut, "/internal/v1/residents/102/apartments",
			`{"apartmentNumbers":["A0003"]}`, internalHeaders())
		requireStatus(t, recorder, http.StatusOK)
		assertJSONEqual(t, []byte(`{
			"added": ["A0003"],
			"removed": [],
			"firstOccupancy": [],
			"firstOccupancyApartmentNumbers": []
		}`), recorder.Body.Bytes())
	})

	t.Run("requires internal token", func(t *testing.T) {
		recorder := performRequest(t, router, http.MethodGet, "/internal/v1/apartments/3", "", nil)
		requireStatus(t, recorder, http.StatusUnauthorized)
	})
}

func TestRouterRegistersPropertyRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router := httpapi.NewRouter(httpapi.Dependencies{
		Config: &config.Config{
			CORSAllowedOrigins: []string{"http://localhost:3000"},
			InternalToken:      "x",
		},
		DB:     nil,
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		JWTKey: []byte("01234567890123456789012345678901"),
	})

	expected := []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/api/apartments/list"},
		{http.MethodGet, "/api/apartments/filter"},
		{http.MethodGet, "/api/apartments/floors"},
		{http.MethodPost, "/api/apartments/batch-update-status"},
		{http.MethodGet, "/api/admin/apartment-list"},
		{http.MethodPost, "/api/admin/apartment-list/add-apartment"},
		{http.MethodGet, "/api/admin/apartment-list/residents/:apartmentId"},
		{http.MethodGet, "/api/admin/apartment-list/edit-apartment/:id"},
		{http.MethodPost, "/api/admin/apartment-list/edit-apartment"},
		{http.MethodDelete, "/api/admin/apartment-list/delete/:id"},
		{http.MethodGet, "/internal/v1/apartments"},
		{http.MethodGet, "/internal/v1/apartments/:id"},
		{http.MethodGet, "/internal/v1/apartments/by-number/:number"},
		{http.MethodGet, "/internal/v1/apartments/:id/occupants"},
		{http.MethodPost, "/internal/v1/apartments/:id/occupants"},
		{http.MethodDelete, "/internal/v1/apartments/:id/occupants/:residentId"},
		{http.MethodGet, "/internal/v1/residents/:id/apartments"},
		{http.MethodPut, "/internal/v1/residents/:id/apartments"},
		{http.MethodPost, "/internal/v1/residents/:id/apartments/:apartmentNumber/billing-complete"},
		{http.MethodPut, "/internal/v1/residents/:id/projection"},
		{http.MethodDelete, "/internal/v1/residents/:id/projection"},
	}

	registered := make(map[string]struct{})
	for _, route := range router.Routes() {
		registered[route.Method+" "+route.Path] = struct{}{}
	}

	for _, want := range expected {
		key := want.method + " " + want.path
		if _, ok := registered[key]; !ok {
			t.Errorf("route %s is not registered", key)
		}
	}
}
