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
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"

	domain "github.com/qtuanph-devops/qlnt-platform/services/property/internal/domain/apartment"
	httpapi "github.com/qtuanph-devops/qlnt-platform/services/property/internal/http"
	"github.com/qtuanph-devops/qlnt-platform/services/property/internal/http/handler"
	"github.com/qtuanph-devops/qlnt-platform/services/property/internal/http/middleware"
)

const (
	testRoleAdmin = "ROLE_ADMIN"
	testRoleUser  = "ROLE_USER"
)

type fakeRepository struct {
	apartments     []domain.Apartment
	filterResult   []domain.Apartment
	floors         []int32
	residents      []domain.ResidentView
	occupantIDs    []int64
	updatedCount   int
	createResult   *domain.Apartment
	byID           *domain.Apartment
	byNumber       *domain.Apartment
	listErr        error
	filterErr      error
	floorsErr      error
	updateErr      error
	updateStateErr error
	deleteErr      error
	residentsErr   error

	filterCalls       int
	lastFilter        domain.Filter
	updateStatusCalls int
	lastUpdateIDs     []int64
	lastUpdateStatus  string
}

func (f *fakeRepository) List(context.Context) ([]domain.Apartment, error) {
	if f.listErr != nil {
		return nil, f.listErr
	}
	return f.apartments, nil
}

func (f *fakeRepository) ListAll(context.Context) ([]domain.Apartment, error) {
	if f.listErr != nil {
		return nil, f.listErr
	}
	return f.apartments, nil
}

func (f *fakeRepository) Filter(_ context.Context, filter domain.Filter) ([]domain.Apartment, error) {
	f.filterCalls++
	f.lastFilter = filter
	if f.filterErr != nil {
		return nil, f.filterErr
	}
	if f.filterResult != nil {
		return f.filterResult, nil
	}
	return f.apartments, nil
}

func (f *fakeRepository) Floors(context.Context) ([]int32, error) {
	if f.floorsErr != nil {
		return nil, f.floorsErr
	}
	return f.floors, nil
}

func (f *fakeRepository) GetByID(_ context.Context, id int64) (*domain.Apartment, error) {
	if f.byID != nil && f.byID.ID == id {
		return f.byID, nil
	}
	return nil, domain.ErrNotFound
}

func (f *fakeRepository) GetByNumber(_ context.Context, number string) (*domain.Apartment, error) {
	if f.byNumber != nil && f.byNumber.ApartmentNumber == number {
		return f.byNumber, nil
	}
	return nil, domain.ErrNotFound
}

func (f *fakeRepository) Create(_ context.Context, _ domain.CreateInput) (*domain.Apartment, error) {
	return f.createResult, nil
}

func (f *fakeRepository) Update(_ context.Context, _ domain.UpdateInput) error {
	return f.updateErr
}

func (f *fakeRepository) Delete(_ context.Context, _ int64) error {
	return f.deleteErr
}

func (f *fakeRepository) ListResidents(_ context.Context, _ int64) ([]domain.ResidentView, error) {
	if f.residentsErr != nil {
		return nil, f.residentsErr
	}
	return f.residents, nil
}

func (f *fakeRepository) SetStatus(_ context.Context, _ int64, _ string) error {
	return f.updateStateErr
}

func (f *fakeRepository) UpdateStatusByIDs(_ context.Context, ids []int64, status string) (int, error) {
	f.updateStatusCalls++
	f.lastUpdateIDs = ids
	f.lastUpdateStatus = status
	if f.updateStateErr != nil {
		return 0, f.updateStateErr
	}
	return f.updatedCount, nil
}

func (f *fakeRepository) ListOccupantIDs(_ context.Context, _ int64) ([]int64, error) {
	return f.occupantIDs, nil
}

func newTestRouter(t *testing.T, repository domain.Repository, role string) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	h := handler.NewApartmentHandler(domain.NewService(repository), logger)

	router := gin.New()
	api := router.Group("/api")
	api.Use(func(c *gin.Context) {
		if role != "" {
			c.Set(middleware.ContextKeyRole, role)
		}
		c.Next()
	})
	httpapi.RegisterApartmentRoutes(api, h)
	return router
}

func performRequest(router http.Handler, method, target, body, bearer string) *httptest.ResponseRecorder {
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	request := httptest.NewRequest(method, target, reader)
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	if bearer != "" {
		request.Header.Set("Authorization", "Bearer "+bearer)
	}
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	return recorder
}

func int32Ptr(value int32) *int32       { return &value }
func float64Ptr(value float64) *float64 { return &value }
func stringPtr(value string) *string    { return &value }

func TestApartmentListAndFilterRequireAdmin(t *testing.T) {
	repository := &fakeRepository{apartments: []domain.Apartment{}, floors: []int32{1}}
	router := newTestRouter(t, repository, testRoleUser)

	for _, path := range []string{"/api/apartments/list", "/api/apartments/filter"} {
		recorder := performRequest(router, http.MethodGet, path, "", "")
		if recorder.Code != http.StatusForbidden {
			t.Fatalf("%s status = %d, want 403; body=%s", path, recorder.Code, recorder.Body.String())
		}
	}

	recorder := performRequest(router, http.MethodGet, "/api/apartments/floors", "", "")
	if recorder.Code != http.StatusOK {
		t.Fatalf("floors status = %d, want 200", recorder.Code)
	}
}

func TestApartmentListReturnsInternalErrorWithoutSQLDetails(t *testing.T) {
	repository := &fakeRepository{listErr: errors.New("duplicate key value violates unique constraint")}
	router := newTestRouter(t, repository, testRoleAdmin)

	recorder := performRequest(router, http.MethodGet, "/api/apartments/list", "", "")
	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", recorder.Code)
	}
	if body := recorder.Body.String(); body != "Runtime Exception occurred: internal server error" {
		t.Fatalf("body = %q", body)
	}
}

func TestListShapeAndResidentName(t *testing.T) {
	repository := &fakeRepository{
		apartments: []domain.Apartment{
			{
				ID:              1,
				ApartmentNumber: "A0001",
				RoomNumber:      "101",
				Floor:           int32Ptr(1),
				Area:            float64Ptr(20),
				Status:          stringPtr("VACANT"),
				Type:            stringPtr("KIOT"),
				ResidentName:    "",
			},
			{
				ID:              3,
				ApartmentNumber: "A0003",
				RoomNumber:      "201",
				Floor:           int32Ptr(2),
				Area:            float64Ptr(45),
				Status:          stringPtr("OCCUPIED"),
				Type:            stringPtr("STANDARD"),
				ResidentName:    "Trần Thị Bình, Lê Văn Cường",
			},
		},
	}
	router := newTestRouter(t, repository, testRoleAdmin)

	recorder := performRequest(router, http.MethodGet, "/api/apartments/list", "", "")
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", recorder.Code, recorder.Body.String())
	}
	if contentType := recorder.Header().Get("Content-Type"); !strings.HasPrefix(contentType, "application/json") {
		t.Fatalf("content type = %q, want application/json", contentType)
	}

	var items []map[string]json.RawMessage
	if err := json.Unmarshal(recorder.Body.Bytes(), &items); err != nil {
		t.Fatalf("decode response: %v; body=%s", err, recorder.Body.String())
	}
	if len(items) != 2 {
		t.Fatalf("len = %d, want 2", len(items))
	}

	expectedKeys := []string{
		"id", "apartmentNumber", "roomNumber", "floor", "area",
		"status", "type", "residentName",
	}
	for _, key := range expectedKeys {
		if _, ok := items[0][key]; !ok {
			t.Fatalf("missing key %q in %v", key, items[0])
		}
	}
	if len(items[0]) != len(expectedKeys) {
		t.Fatalf("keys = %v, want exactly %v", items[0], expectedKeys)
	}

	if got := string(items[0]["area"]); got != "20.0" {
		t.Fatalf("area = %s, want 20.0", got)
	}
	if got := string(items[1]["area"]); got != "45.0" {
		t.Fatalf("area = %s, want 45.0", got)
	}
	if got := string(items[0]["floor"]); got != "1" {
		t.Fatalf("floor = %s, want 1", got)
	}
	if got := string(items[0]["residentName"]); got != `""` {
		t.Fatalf("residentName = %s, want empty string", got)
	}
	if got := string(items[1]["residentName"]); got != `"Trần Thị Bình, Lê Văn Cường"` {
		t.Fatalf("residentName = %s", got)
	}
	if got := string(items[1]["status"]); got != `"OCCUPIED"` {
		t.Fatalf("status = %s, want OCCUPIED", got)
	}
	if got := string(items[1]["type"]); got != `"STANDARD"` {
		t.Fatalf("type = %s, want STANDARD", got)
	}
}

func TestListNullStatusReturnsCoreStyle500(t *testing.T) {
	repository := &fakeRepository{
		apartments: []domain.Apartment{
			{
				ID:              1,
				ApartmentNumber: "A0001",
				RoomNumber:      "101",
				Status:          nil,
				Type:            stringPtr("KIOT"),
			},
		},
	}
	router := newTestRouter(t, repository, testRoleAdmin)

	recorder := performRequest(router, http.MethodGet, "/api/apartments/list", "", "")
	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", recorder.Code)
	}
	if body := strings.TrimSpace(recorder.Body.String()); body != "Runtime Exception occurred: null" {
		t.Fatalf("body = %q", body)
	}
}

func TestFilterAndWithoutConditionsReturnsAll(t *testing.T) {
	repository := &fakeRepository{
		apartments: []domain.Apartment{
			{
				ID: 1, ApartmentNumber: "A0001", RoomNumber: "101",
				Status: stringPtr("VACANT"), Type: stringPtr("KIOT"),
			},
		},
	}
	router := newTestRouter(t, repository, testRoleAdmin)

	recorder := performRequest(router, http.MethodGet, "/api/apartments/filter", "", "")
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", recorder.Code, recorder.Body.String())
	}
	if repository.filterCalls != 1 {
		t.Fatalf("filter calls = %d, want 1", repository.filterCalls)
	}
	if repository.lastFilter.Logic != domain.FilterLogicAnd {
		t.Fatalf("logic = %q, want AND", repository.lastFilter.Logic)
	}
	if repository.lastFilter.HasConditions() {
		t.Fatalf("expected no conditions, got %+v", repository.lastFilter)
	}

	var items []map[string]json.RawMessage
	if err := json.Unmarshal(recorder.Body.Bytes(), &items); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("len = %d, want 1", len(items))
	}
}

func TestFilterOrWithoutConditionsReturnsEmptyArray(t *testing.T) {
	repository := &fakeRepository{
		apartments: []domain.Apartment{
			{
				ID: 1, ApartmentNumber: "A0001", RoomNumber: "101",
				Status: stringPtr("VACANT"), Type: stringPtr("KIOT"),
			},
		},
	}
	router := newTestRouter(t, repository, testRoleAdmin)

	recorder := performRequest(router, http.MethodGet, "/api/apartments/filter?filterLogic=OR", "", "")
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", recorder.Code, recorder.Body.String())
	}
	if body := strings.TrimSpace(recorder.Body.String()); body != "[]" {
		t.Fatalf("body = %q, want []", body)
	}
	if repository.filterCalls != 0 {
		t.Fatalf("filter calls = %d, want 0", repository.filterCalls)
	}
}

func TestFilterInvalidEnumValuesAreIgnored(t *testing.T) {
	repository := &fakeRepository{
		apartments: []domain.Apartment{
			{
				ID: 1, ApartmentNumber: "A0001", RoomNumber: "101",
				Status: stringPtr("VACANT"), Type: stringPtr("KIOT"),
			},
			{
				ID: 2, ApartmentNumber: "A0002", RoomNumber: "102",
				Status: stringPtr("RENT"), Type: stringPtr("KIOT"),
			},
		},
	}
	router := newTestRouter(t, repository, testRoleAdmin)

	recorder := performRequest(router, http.MethodGet,
		"/api/apartments/filter?status=vacant&type=PENTHOUSE&floors=abc&filterLogic=foo", "", "")
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", recorder.Code, recorder.Body.String())
	}
	if len(repository.lastFilter.Statuses) != 0 {
		t.Fatalf("statuses = %v, want empty", repository.lastFilter.Statuses)
	}
	if len(repository.lastFilter.Types) != 0 {
		t.Fatalf("types = %v, want empty", repository.lastFilter.Types)
	}
	if len(repository.lastFilter.Floors) != 0 {
		t.Fatalf("floors = %v, want empty", repository.lastFilter.Floors)
	}
	if repository.lastFilter.Logic != domain.FilterLogicAnd {
		t.Fatalf("logic = %q, want AND", repository.lastFilter.Logic)
	}

	var items []map[string]json.RawMessage
	if err := json.Unmarshal(recorder.Body.Bytes(), &items); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("len = %d, want 2 (no filters applied)", len(items))
	}
}

func TestFilterParsesValidValuesAndOrAreaBranches(t *testing.T) {
	repository := &fakeRepository{
		filterResult: []domain.Apartment{
			{
				ID: 3, ApartmentNumber: "A0003", RoomNumber: "201",
				Status: stringPtr("OCCUPIED"), Type: stringPtr("STANDARD"),
			},
		},
	}
	router := newTestRouter(t, repository, testRoleAdmin)

	recorder := performRequest(router, http.MethodGet,
		"/api/apartments/filter?status=VACANT|BAD&type=KIOT&floors=1|abc|2&minArea=30&maxArea=50&filterLogic=or", "", "")
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", recorder.Code, recorder.Body.String())
	}

	filter := repository.lastFilter
	if filter.Logic != domain.FilterLogicOr {
		t.Fatalf("logic = %q, want OR", filter.Logic)
	}
	if !reflect.DeepEqual(filter.Statuses, []string{"VACANT"}) {
		t.Fatalf("statuses = %v", filter.Statuses)
	}
	if !reflect.DeepEqual(filter.Types, []string{"KIOT"}) {
		t.Fatalf("types = %v", filter.Types)
	}
	if !reflect.DeepEqual(filter.Floors, []int32{1, 2}) {
		t.Fatalf("floors = %v", filter.Floors)
	}
	if filter.MinArea == nil || *filter.MinArea != 30 {
		t.Fatalf("minArea = %v, want 30", filter.MinArea)
	}
	if filter.MaxArea == nil || *filter.MaxArea != 50 {
		t.Fatalf("maxArea = %v, want 50", filter.MaxArea)
	}

	var items []map[string]json.RawMessage
	if err := json.Unmarshal(recorder.Body.Bytes(), &items); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("len = %d, want 1", len(items))
	}
}

func TestFloorsReturnsSortedArray(t *testing.T) {
	repository := &fakeRepository{floors: []int32{1, 2, 15}}
	router := newTestRouter(t, repository, testRoleAdmin)

	recorder := performRequest(router, http.MethodGet, "/api/apartments/floors", "", "")
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", recorder.Code, recorder.Body.String())
	}
	if body := strings.TrimSpace(recorder.Body.String()); body != "[1,2,15]" {
		t.Fatalf("body = %q, want [1,2,15]", body)
	}
}

func TestFloorsNilBecomesEmptyArray(t *testing.T) {
	repository := &fakeRepository{floors: nil}
	router := newTestRouter(t, repository, testRoleAdmin)

	recorder := performRequest(router, http.MethodGet, "/api/apartments/floors", "", "")
	if body := strings.TrimSpace(recorder.Body.String()); body != "[]" {
		t.Fatalf("body = %q, want []", body)
	}
}

func TestBatchUpdateStatusValidationMessages(t *testing.T) {
	tests := []struct {
		name string
		body string
		want string
	}{
		{
			name: "empty ids",
			body: `{"ids":[],"status":"VACANT"}`,
			want: "Danh sách ID căn hộ không được trống",
		},
		{
			name: "missing ids",
			body: `{"status":"VACANT"}`,
			want: "Danh sách ID căn hộ không được trống",
		},
		{
			name: "empty status",
			body: `{"ids":[1,2],"status":""}`,
			want: "Trạng thái không được trống",
		},
		{
			name: "missing status",
			body: `{"ids":[1,2]}`,
			want: "Trạng thái không được trống",
		},
		{
			name: "invalid status case",
			body: `{"ids":[1,2],"status":"vacant"}`,
			want: "Trạng thái không hợp lệ",
		},
		{
			name: "invalid status value",
			body: `{"ids":[1,2],"status":"UNKNOWN"}`,
			want: "Trạng thái không hợp lệ",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			repository := &fakeRepository{}
			router := newTestRouter(t, repository, testRoleAdmin)

			recorder := performRequest(router, http.MethodPost,
				"/api/apartments/batch-update-status", test.body, "")
			if recorder.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400; body=%s", recorder.Code, recorder.Body.String())
			}
			if body := strings.TrimSpace(recorder.Body.String()); body != test.want {
				t.Fatalf("body = %q, want %q", body, test.want)
			}
			if repository.updateStatusCalls != 0 {
				t.Fatalf("repository calls = %d, want 0", repository.updateStatusCalls)
			}
		})
	}
}

func TestBatchUpdateStatusSuccess(t *testing.T) {
	repository := &fakeRepository{updatedCount: 2}
	router := newTestRouter(t, repository, testRoleAdmin)

	recorder := performRequest(router, http.MethodPost,
		"/api/apartments/batch-update-status", `{"ids":[1,2],"status":"VACANT"}`, "")
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", recorder.Code, recorder.Body.String())
	}

	var response handler.BatchUpdateStatusResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if !response.Success {
		t.Fatalf("success = false")
	}
	if response.Message != "Đã cập nhật trạng thái cho 2 căn hộ" {
		t.Fatalf("message = %q", response.Message)
	}
	if response.UpdatedCount != 2 {
		t.Fatalf("updatedCount = %d, want 2", response.UpdatedCount)
	}
	if !reflect.DeepEqual(repository.lastUpdateIDs, []int64{1, 2}) {
		t.Fatalf("ids = %v", repository.lastUpdateIDs)
	}
	if repository.lastUpdateStatus != "VACANT" {
		t.Fatalf("status = %q", repository.lastUpdateStatus)
	}
}

func TestBatchUpdateStatusRepositoryErrorIsPlain400(t *testing.T) {
	repository := &fakeRepository{updateStateErr: errors.New("boom")}
	router := newTestRouter(t, repository, testRoleAdmin)

	recorder := performRequest(router, http.MethodPost,
		"/api/apartments/batch-update-status", `{"ids":[1],"status":"VACANT"}`, "")
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", recorder.Code)
	}
	if body := strings.TrimSpace(recorder.Body.String()); body != "Lỗi khi cập nhật trạng thái: boom" {
		t.Fatalf("body = %q", body)
	}
	if contentType := recorder.Header().Get("Content-Type"); !strings.HasPrefix(contentType, "text/plain") {
		t.Fatalf("content type = %q, want text/plain", contentType)
	}
}

func TestBatchUpdateStatusRequiresAdminRole(t *testing.T) {
	gin.SetMode(gin.TestMode)
	secret := []byte("0123456789abcdef0123456789abcdef")
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	repository := &fakeRepository{updatedCount: 1}

	h := handler.NewApartmentHandler(domain.NewService(repository), logger)
	router := gin.New()
	api := router.Group("/api")
	api.Use(middleware.Auth(secret))
	httpapi.RegisterApartmentRoutes(api, h)

	body := `{"ids":[1],"status":"VACANT"}`

	userRecorder := performRequest(router, http.MethodPost,
		"/api/apartments/batch-update-status", body, signToken(t, secret, testRoleUser))
	if userRecorder.Code != http.StatusForbidden {
		t.Fatalf("ROLE_USER status = %d, want 403; body=%s", userRecorder.Code, userRecorder.Body.String())
	}
	if repository.updateStatusCalls != 0 {
		t.Fatalf("repository calls = %d, want 0 for ROLE_USER", repository.updateStatusCalls)
	}

	adminRecorder := performRequest(router, http.MethodPost,
		"/api/apartments/batch-update-status", body, signToken(t, secret, testRoleAdmin))
	if adminRecorder.Code != http.StatusOK {
		t.Fatalf("ROLE_ADMIN status = %d, want 200; body=%s", adminRecorder.Code, adminRecorder.Body.String())
	}
	if repository.updateStatusCalls != 1 {
		t.Fatalf("repository calls = %d, want 1 for ROLE_ADMIN", repository.updateStatusCalls)
	}
}

func signToken(t *testing.T, secret []byte, role string) string {
	t.Helper()
	claims := middleware.Claims{
		Role: role,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   "tester",
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		},
	}
	signed, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(secret)
	if err != nil {
		t.Fatalf("sign token: %v", err)
	}
	return signed
}
