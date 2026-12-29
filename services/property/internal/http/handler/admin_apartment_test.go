package handler_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	domain "github.com/qtuanph-devops/qlnt-platform/services/property/internal/domain/apartment"
	httpapi "github.com/qtuanph-devops/qlnt-platform/services/property/internal/http"
	"github.com/qtuanph-devops/qlnt-platform/services/property/internal/http/handler"
)

type fakeAdminApartmentService struct {
	apartments []domain.Apartment
	listErr    error

	createResult *domain.Apartment
	createErr    error
	lastCreate   domain.CreateInput
	createCalls  int

	residents       []domain.ResidentView
	residentsErr    error
	lastResidentsID int64

	byID       *domain.Apartment
	getErr     error
	updateErr  error
	lastUpdate domain.UpdateInput

	deleteErr  error
	deletedIDs []int64
}

func (f *fakeAdminApartmentService) ListAll(context.Context) ([]domain.Apartment, error) {
	if f.listErr != nil {
		return nil, f.listErr
	}
	return f.apartments, nil
}

func (f *fakeAdminApartmentService) Create(_ context.Context, input domain.CreateInput) (*domain.Apartment, error) {
	f.createCalls++
	f.lastCreate = input
	if f.createErr != nil {
		return nil, f.createErr
	}
	return f.createResult, nil
}

func (f *fakeAdminApartmentService) Update(_ context.Context, input domain.UpdateInput) error {
	f.lastUpdate = input
	return f.updateErr
}

func (f *fakeAdminApartmentService) Delete(_ context.Context, id int64) error {
	f.deletedIDs = append(f.deletedIDs, id)
	return f.deleteErr
}

func (f *fakeAdminApartmentService) GetByID(_ context.Context, _ int64) (*domain.Apartment, error) {
	if f.getErr != nil {
		return nil, f.getErr
	}
	return f.byID, nil
}

func (f *fakeAdminApartmentService) ListResidents(_ context.Context, apartmentID int64) ([]domain.ResidentView, error) {
	f.lastResidentsID = apartmentID
	if f.residentsErr != nil {
		return nil, f.residentsErr
	}
	return f.residents, nil
}

func newAdminTestRouter(t *testing.T, service handler.AdminApartmentService) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	h := handler.NewAdminApartmentHandler(service, logger)

	router := gin.New()
	admin := router.Group("/api/admin")
	httpapi.RegisterAdminRoutes(admin, h)
	return router
}

func performAdminRequest(router http.Handler, method, target, body string) *httptest.ResponseRecorder {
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

func adminStringPtr(value string) *string    { return &value }
func adminInt32Ptr(value int32) *int32       { return &value }
func adminInt64Ptr(value int64) *int64       { return &value }
func adminFloat64Ptr(value float64) *float64 { return &value }

func decodeAdminObjects(t *testing.T, recorder *httptest.ResponseRecorder) []map[string]json.RawMessage {
	t.Helper()
	var items []map[string]json.RawMessage
	if err := json.Unmarshal(recorder.Body.Bytes(), &items); err != nil {
		t.Fatalf("decode response: %v; body=%s", err, recorder.Body.String())
	}
	return items
}

func assertAdminKeys(t *testing.T, item map[string]json.RawMessage, expected []string) {
	t.Helper()
	if len(item) != len(expected) {
		t.Fatalf("keys = %v, want exactly %v", item, expected)
	}
	for _, key := range expected {
		if _, ok := item[key]; !ok {
			t.Fatalf("missing key %q in %v", key, item)
		}
	}
}

func TestAdminListReturnsRawApartmentShape(t *testing.T) {
	service := &fakeAdminApartmentService{
		apartments: []domain.Apartment{
			{
				ID:              1,
				ApartmentNumber: "A0001",
				RoomNumber:      "101",
				Floor:           adminInt32Ptr(1),
				Area:            adminFloat64Ptr(20),
				Status:          adminStringPtr("VACANT"),
				Type:            adminStringPtr("KIOT"),
			},
			{
				ID:              3,
				ApartmentNumber: "A0003",
				RoomNumber:      "201",
				Floor:           adminInt32Ptr(2),
				Area:            adminFloat64Ptr(45),
				Status:          adminStringPtr("OCCUPIED"),
				Type:            adminStringPtr("STANDARD"),
				ResidentIDs:     []int64{103, 102},
			},
			{
				ID:              6,
				ApartmentNumber: "A0006",
				RoomNumber:      "103",
				Status:          nil,
				Type:            nil,
			},
		},
	}
	router := newAdminTestRouter(t, service)

	recorder := performAdminRequest(router, http.MethodGet, "/api/admin/apartment-list", "")
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", recorder.Code, recorder.Body.String())
	}
	if contentType := recorder.Header().Get("Content-Type"); !strings.HasPrefix(contentType, "application/json") {
		t.Fatalf("content type = %q, want application/json", contentType)
	}

	items := decodeAdminObjects(t, recorder)
	if len(items) != 3 {
		t.Fatalf("len = %d, want 3", len(items))
	}

	expectedKeys := []string{
		"id", "apartmentNumber", "roomNumber", "floor", "area",
		"status", "isActive", "billIds", "residentIds", "type",
	}
	for _, item := range items {
		assertAdminKeys(t, item, expectedKeys)
	}

	if got := string(items[0]["area"]); got != "20.0" {
		t.Fatalf("area = %s, want 20.0", got)
	}
	if got := string(items[0]["isActive"]); got != "false" {
		t.Fatalf("VACANT isActive = %s, want false", got)
	}
	if got := string(items[1]["isActive"]); got != "true" {
		t.Fatalf("OCCUPIED isActive = %s, want true", got)
	}
	if got := string(items[2]["isActive"]); got != "false" {
		t.Fatalf("nil-status isActive = %s, want false", got)
	}
	if got := string(items[0]["billIds"]); got != "[]" {
		t.Fatalf("billIds = %s, want []", got)
	}
	if got := string(items[0]["residentIds"]); got != "[]" {
		t.Fatalf("residentIds = %s, want []", got)
	}

	var residentIDs []int64
	if err := json.Unmarshal(items[1]["residentIds"], &residentIDs); err != nil {
		t.Fatalf("decode residentIds: %v", err)
	}
	if !reflect.DeepEqual(residentIDs, []int64{102, 103}) {
		t.Fatalf("residentIds = %v, want [102 103]", residentIDs)
	}
	if got := string(items[1]["area"]); got != "45.0" {
		t.Fatalf("area = %s, want 45.0", got)
	}

	// Admin list returns the raw entity, so null status/type stay null
	// instead of failing like the public list DTO.
	if got := string(items[2]["status"]); got != "null" {
		t.Fatalf("status = %s, want null", got)
	}
	if got := string(items[2]["type"]); got != "null" {
		t.Fatalf("type = %s, want null", got)
	}
	if got := string(items[2]["billIds"]); got != "[]" {
		t.Fatalf("billIds = %s, want []", got)
	}
}

func TestAdminListServiceErrorReturnsRuntimeText(t *testing.T) {
	service := &fakeAdminApartmentService{listErr: errors.New("database is down")}
	router := newAdminTestRouter(t, service)

	recorder := performAdminRequest(router, http.MethodGet, "/api/admin/apartment-list", "")
	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", recorder.Code)
	}
	if contentType := recorder.Header().Get("Content-Type"); !strings.HasPrefix(contentType, "text/plain") {
		t.Fatalf("content type = %q, want text/plain", contentType)
	}
	if body := recorder.Body.String(); body != "Runtime Exception occurred: internal server error" {
		t.Fatalf("body = %q", body)
	}
}

func TestAdminAddApartmentIgnoresStatusAndReturnsExactText(t *testing.T) {
	service := &fakeAdminApartmentService{
		createResult: &domain.Apartment{ID: 6, ApartmentNumber: "A0006"},
	}
	router := newAdminTestRouter(t, service)

	body := `{"id":0,"apartmentNumber":"A0006","roomNumber":"103","floor":1,` +
		`"area":30.5,"status":"RENT","type":"KIOT","billIds":[],"residentIds":[]}`
	recorder := performAdminRequest(router, http.MethodPost, "/api/admin/apartment-list/add-apartment", body)

	if recorder.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201; body=%s", recorder.Code, recorder.Body.String())
	}
	if contentType := recorder.Header().Get("Content-Type"); !strings.HasPrefix(contentType, "text/plain") {
		t.Fatalf("content type = %q, want text/plain", contentType)
	}
	if got := recorder.Body.String(); got != "Apartment created successfully" {
		t.Fatalf("body = %q", got)
	}
	if service.createCalls != 1 {
		t.Fatalf("create calls = %d, want 1", service.createCalls)
	}

	// domain.CreateInput has no status field, which is how the status in the
	// request body is ignored (D5). Verify the fields that must be applied.
	if service.lastCreate.ApartmentNumber == nil || *service.lastCreate.ApartmentNumber != "A0006" {
		t.Fatalf("apartmentNumber = %v, want A0006", service.lastCreate.ApartmentNumber)
	}
	if service.lastCreate.RoomNumber == nil || *service.lastCreate.RoomNumber != "103" {
		t.Fatalf("roomNumber = %v, want 103", service.lastCreate.RoomNumber)
	}
	if service.lastCreate.Floor == nil || *service.lastCreate.Floor != 1 {
		t.Fatalf("floor = %v, want 1", service.lastCreate.Floor)
	}
	if service.lastCreate.Area == nil || *service.lastCreate.Area != 30.5 {
		t.Fatalf("area = %v, want 30.5", service.lastCreate.Area)
	}
	if service.lastCreate.Type == nil || *service.lastCreate.Type != "KIOT" {
		t.Fatalf("type = %v, want KIOT", service.lastCreate.Type)
	}
}

func TestAdminAddApartmentDatabaseErrorReturnsRuntimeText(t *testing.T) {
	service := &fakeAdminApartmentService{
		createErr: errors.New("duplicate key value violates unique constraint"),
	}
	router := newAdminTestRouter(t, service)

	body := `{"apartmentNumber":"A0006","roomNumber":"103"}`
	recorder := performAdminRequest(router, http.MethodPost, "/api/admin/apartment-list/add-apartment", body)

	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", recorder.Code)
	}
	if got := recorder.Body.String(); got != "Runtime Exception occurred: internal server error" {
		t.Fatalf("body = %q", got)
	}
}

func TestAdminResidentsUnknownApartmentReturns404EmptyArray(t *testing.T) {
	service := &fakeAdminApartmentService{residentsErr: domain.ErrNotFound}
	router := newAdminTestRouter(t, service)

	recorder := performAdminRequest(router, http.MethodGet, "/api/admin/apartment-list/residents/999", "")
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404; body=%s", recorder.Code, recorder.Body.String())
	}
	if contentType := recorder.Header().Get("Content-Type"); !strings.HasPrefix(contentType, "application/json") {
		t.Fatalf("content type = %q, want application/json", contentType)
	}
	if got := recorder.Body.String(); got != "[]" {
		t.Fatalf("body = %q, want []", got)
	}
}

func TestAdminResidentsReturnsResidentViewArray(t *testing.T) {
	service := &fakeAdminApartmentService{
		residents: []domain.ResidentView{
			{
				ID:               102,
				FullName:         "Trần Thị Bình",
				Email:            adminStringPtr("binh.tran@example.com"),
				Phone:            adminStringPtr("0901000002"),
				Age:              adminInt64Ptr(29),
				Gender:           adminStringPtr("FEMALE"),
				ApartmentNumbers: nil,
				Role:             adminStringPtr("RESIDENT"),
				Status:           adminStringPtr("THUONGTRU"),
			},
			{
				ID:               103,
				FullName:         "Lê Văn Cường",
				Email:            adminStringPtr("cuong.le@example.com"),
				ApartmentNumbers: []string{"A0003"},
				Role:             adminStringPtr("RESIDENT"),
				Status:           nil,
			},
		},
	}
	router := newAdminTestRouter(t, service)

	recorder := performAdminRequest(router, http.MethodGet, "/api/admin/apartment-list/residents/3", "")
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", recorder.Code, recorder.Body.String())
	}
	if service.lastResidentsID != 3 {
		t.Fatalf("residents apartment id = %d, want 3", service.lastResidentsID)
	}

	items := decodeAdminObjects(t, recorder)
	if len(items) != 2 {
		t.Fatalf("len = %d, want 2", len(items))
	}

	expectedKeys := []string{
		"id", "fullName", "email", "phone", "age", "gender",
		"apartmentNumbers", "role", "status",
	}
	for _, item := range items {
		assertAdminKeys(t, item, expectedKeys)
	}

	if got := string(items[0]["apartmentNumbers"]); got != "[]" {
		t.Fatalf("apartmentNumbers = %s, want []", got)
	}

	var apartmentNumbers []string
	if err := json.Unmarshal(items[1]["apartmentNumbers"], &apartmentNumbers); err != nil {
		t.Fatalf("decode apartmentNumbers: %v", err)
	}
	if !reflect.DeepEqual(apartmentNumbers, []string{"A0003"}) {
		t.Fatalf("apartmentNumbers = %v, want [A0003]", apartmentNumbers)
	}
	if got := string(items[1]["status"]); got != "null" {
		t.Fatalf("status = %s, want null", got)
	}
	if got := string(items[0]["fullName"]); got != `"Trần Thị Bình"` {
		t.Fatalf("fullName = %s", got)
	}
}

func TestAdminEditGetReturnsApartment(t *testing.T) {
	service := &fakeAdminApartmentService{
		byID: &domain.Apartment{
			ID:              3,
			ApartmentNumber: "A0003",
			RoomNumber:      "201",
			Floor:           adminInt32Ptr(2),
			Area:            adminFloat64Ptr(45),
			Status:          adminStringPtr("OCCUPIED"),
			Type:            adminStringPtr("STANDARD"),
			ResidentIDs:     []int64{102, 103},
		},
	}
	router := newAdminTestRouter(t, service)

	recorder := performAdminRequest(router, http.MethodGet, "/api/admin/apartment-list/edit-apartment/3", "")
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", recorder.Code, recorder.Body.String())
	}

	var item map[string]json.RawMessage
	if err := json.Unmarshal(recorder.Body.Bytes(), &item); err != nil {
		t.Fatalf("decode response: %v; body=%s", err, recorder.Body.String())
	}
	if got := string(item["area"]); got != "45.0" {
		t.Fatalf("area = %s, want 45.0", got)
	}
	if got := string(item["billIds"]); got != "[]" {
		t.Fatalf("billIds = %s, want []", got)
	}

	var residentIDs []int64
	if err := json.Unmarshal(item["residentIds"], &residentIDs); err != nil {
		t.Fatalf("decode residentIds: %v", err)
	}
	if !reflect.DeepEqual(residentIDs, []int64{102, 103}) {
		t.Fatalf("residentIds = %v, want [102 103]", residentIDs)
	}
}

func TestAdminEditGetUnknownApartmentReturns404EmptyBody(t *testing.T) {
	service := &fakeAdminApartmentService{getErr: domain.ErrNotFound}
	router := newAdminTestRouter(t, service)

	recorder := performAdminRequest(router, http.MethodGet, "/api/admin/apartment-list/edit-apartment/999", "")
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404; body=%s", recorder.Code, recorder.Body.String())
	}
	if recorder.Body.Len() != 0 {
		t.Fatalf("body = %q, want empty", recorder.Body.String())
	}
}

func TestAdminUpdateLooksUpByNumberAndIgnoresType(t *testing.T) {
	service := &fakeAdminApartmentService{}
	router := newAdminTestRouter(t, service)

	body := `{"id":999,"apartmentNumber":"A0003","roomNumber":"202","floor":3,` +
		`"area":50.5,"status":"RENT","type":"KIOT"}`
	recorder := performAdminRequest(router, http.MethodPost, "/api/admin/apartment-list/edit-apartment", body)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", recorder.Code, recorder.Body.String())
	}
	if contentType := recorder.Header().Get("Content-Type"); !strings.HasPrefix(contentType, "text/plain") {
		t.Fatalf("content type = %q, want text/plain", contentType)
	}
	if got := recorder.Body.String(); got != "Apartment updated successfully" {
		t.Fatalf("body = %q", got)
	}

	if service.lastUpdate.ApartmentNumber != "A0003" {
		t.Fatalf("lookup apartmentNumber = %q, want A0003 (id must be ignored)", service.lastUpdate.ApartmentNumber)
	}
	if service.lastUpdate.RoomNumber == nil || *service.lastUpdate.RoomNumber != "202" {
		t.Fatalf("roomNumber = %v, want 202", service.lastUpdate.RoomNumber)
	}
	if service.lastUpdate.Floor == nil || *service.lastUpdate.Floor != 3 {
		t.Fatalf("floor = %v, want 3", service.lastUpdate.Floor)
	}
	if service.lastUpdate.Area == nil || *service.lastUpdate.Area != 50.5 {
		t.Fatalf("area = %v, want 50.5", service.lastUpdate.Area)
	}
	if service.lastUpdate.Status == nil || *service.lastUpdate.Status != "RENT" {
		t.Fatalf("status = %v, want RENT", service.lastUpdate.Status)
	}

	// domain.UpdateInput has no type field, which is how the type in the
	// request body is ignored (D5).
}

func TestAdminUpdateUnknownApartmentReturns500Text(t *testing.T) {
	service := &fakeAdminApartmentService{updateErr: domain.ErrNotFound}
	router := newAdminTestRouter(t, service)

	body := `{"id":999,"apartmentNumber":"A9999","roomNumber":"202"}`
	recorder := performAdminRequest(router, http.MethodPost, "/api/admin/apartment-list/edit-apartment", body)

	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500; body=%s", recorder.Code, recorder.Body.String())
	}
	if contentType := recorder.Header().Get("Content-Type"); !strings.HasPrefix(contentType, "text/plain") {
		t.Fatalf("content type = %q, want text/plain", contentType)
	}
	if got := recorder.Body.String(); got != "Runtime Exception occurred: internal server error" {
		t.Fatalf("body = %q", got)
	}
}

func TestAdminDeleteIsIdempotentAndReturns204(t *testing.T) {
	service := &fakeAdminApartmentService{}
	router := newAdminTestRouter(t, service)

	for attempt := 1; attempt <= 2; attempt++ {
		recorder := performAdminRequest(router, http.MethodDelete, "/api/admin/apartment-list/delete/42", "")
		if recorder.Code != http.StatusNoContent {
			t.Fatalf("attempt %d status = %d, want 204; body=%s", attempt, recorder.Code, recorder.Body.String())
		}
		if recorder.Body.Len() != 0 {
			t.Fatalf("attempt %d body = %q, want empty", attempt, recorder.Body.String())
		}
	}

	if !reflect.DeepEqual(service.deletedIDs, []int64{42, 42}) {
		t.Fatalf("deleted ids = %v, want [42 42]", service.deletedIDs)
	}
}

func TestAdminDeleteDatabaseErrorReturns500Text(t *testing.T) {
	service := &fakeAdminApartmentService{deleteErr: errors.New("foreign key violation")}
	router := newAdminTestRouter(t, service)

	recorder := performAdminRequest(router, http.MethodDelete, "/api/admin/apartment-list/delete/3", "")
	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", recorder.Code)
	}
	if got := recorder.Body.String(); got != "Runtime Exception occurred: internal server error" {
		t.Fatalf("body = %q", got)
	}
}
