package router_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/xuri/excelize/v2"

	"github.com/qtuanph-devops/qlnt-platform/services/bff/internal/client/clienterr"
	"github.com/qtuanph-devops/qlnt-platform/services/bff/internal/config"
	"github.com/qtuanph-devops/qlnt-platform/services/bff/internal/http/router"
	"github.com/qtuanph-devops/qlnt-platform/services/bff/internal/jwtutil"
	"github.com/qtuanph-devops/qlnt-platform/services/bff/internal/model"
	"github.com/qtuanph-devops/qlnt-platform/services/bff/internal/service"
)

var testJWTKey = []byte("0123456789abcdef0123456789abcdef")

type fakeService struct {
	detail     *service.ApartmentDetail
	detailErr  error
	filter     []service.ResidentView
	admin      []service.AdminResidentView
	exportRows []service.ExportRow

	lastFilter    service.ResidentFilterQuery
	lastUserID    int64
	lastUsername  string
	lastActor     string
	lastEditInput service.ResidentUpdateInput
	lastAddInput  service.ManualUserInput
	activateErr   error
	addCalls      int
	activateCalls int
}

func (f *fakeService) ApartmentDetail(_ context.Context, username, _ string) (*service.ApartmentDetail, error) {
	f.lastUsername = username
	return f.detail, f.detailErr
}

func (f *fakeService) FilterResidents(_ context.Context, query service.ResidentFilterQuery) ([]service.ResidentView, error) {
	f.lastFilter = query
	return f.filter, nil
}

func (f *fakeService) AdminFilterResidents(_ context.Context, query service.ResidentFilterQuery) ([]service.AdminResidentView, error) {
	f.lastFilter = query
	return f.admin, nil
}

func (f *fakeService) AddUser(_ context.Context, actor string, input service.ManualUserInput) error {
	f.lastActor = actor
	f.lastAddInput = input
	f.addCalls++
	return nil
}

func (f *fakeService) EditUser(_ context.Context, actor string, userID int64, input service.ResidentUpdateInput) error {
	f.lastActor = actor
	f.lastUserID = userID
	f.lastEditInput = input
	return nil
}

func (f *fakeService) ActivateUser(_ context.Context, actor string, userID int64) error {
	f.lastActor = actor
	f.lastUserID = userID
	f.activateCalls++
	return f.activateErr
}

func (f *fakeService) DeactivateUser(_ context.Context, actor string, userID int64) error {
	f.lastActor = actor
	f.lastUserID = userID
	return nil
}

func (f *fakeService) DeleteUser(_ context.Context, actor string, userID int64) error {
	f.lastActor = actor
	f.lastUserID = userID
	return nil
}

func (f *fakeService) BatchActivate(_ context.Context, actor string, ids []int64) (*service.BatchActivateResult, error) {
	f.lastActor = actor
	return &service.BatchActivateResult{Success: true, ActivatedCount: len(ids), FailedIDs: []int64{}}, nil
}

func (f *fakeService) BatchDelete(_ context.Context, actor string, ids []int64) (*service.BatchDeleteResult, error) {
	f.lastActor = actor
	return &service.BatchDeleteResult{Success: true, DeletedCount: len(ids), FailedIDs: []int64{}}, nil
}

func (f *fakeService) ExportUsers(context.Context) ([]service.ExportRow, error) {
	return f.exportRows, nil
}

func newEngine(t *testing.T, svc *fakeService) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	return router.New(router.Dependencies{
		Config: &config.Config{
			Port:               "8085",
			CORSAllowedOrigins: []string{"http://localhost:3000"},
		},
		Service: svc,
		JWTKey:  testJWTKey,
	})
}

func perform(engine *gin.Engine, method, path, role, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	if role != "" {
		request.Header.Set("Authorization", "Bearer "+tokenFor(role))
	}
	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, request)
	return recorder
}

func tokenFor(role string) string {
	return tokenForSubject("admin", role)
}

func tokenForSubject(subject, role string) string {
	value, _ := jwtutil.Generate(subject, role, testJWTKey, time.Hour)
	return value
}

func TestRoutesRequireAuthenticationAndAdminRole(t *testing.T) {
	engine := newEngine(t, &fakeService{})

	if got := perform(engine, http.MethodGet, "/api/user/apartment-detail?apartmentNumber=A1", "", "").Code; got != http.StatusUnauthorized {
		t.Fatalf("anonymous status = %d", got)
	}
	if got := perform(engine, http.MethodGet, "/api/user/apartment-detail?apartmentNumber=A1", jwtutil.RoleUser, "").Code; got != http.StatusOK {
		t.Fatalf("user status = %d", got)
	}
	if got := perform(engine, http.MethodGet, "/api/residents/filter", jwtutil.RoleUser, "").Code; got != http.StatusForbidden {
		t.Fatalf("user on resident filter status = %d", got)
	}
	if got := perform(engine, http.MethodGet, "/api/residents/filter", jwtutil.RoleAdmin, "").Code; got != http.StatusOK {
		t.Fatalf("admin on resident filter status = %d", got)
	}

	adminRoutes := []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/api/residents/admin/filter"},
		{http.MethodGet, "/api/export/users"},
		{http.MethodPost, "/api/admin/users/add"},
		{http.MethodPost, "/api/admin/users/edit/1"},
		{http.MethodPost, "/api/admin/users/activate/1"},
		{http.MethodPost, "/api/admin/users/deactivate/1"},
		{http.MethodPost, "/api/admin/users/delete/1"},
		{http.MethodPost, "/api/admin/users/batch/activate"},
		{http.MethodPost, "/api/admin/users/batch/delete"},
	}
	for _, route := range adminRoutes {
		if got := perform(engine, route.method, route.path, "", "").Code; got != http.StatusUnauthorized {
			t.Fatalf("%s %s anonymous = %d", route.method, route.path, got)
		}
		if got := perform(engine, route.method, route.path, jwtutil.RoleUser, "").Code; got != http.StatusForbidden {
			t.Fatalf("%s %s user = %d", route.method, route.path, got)
		}
	}
}

func TestApartmentDetailResponseShape(t *testing.T) {
	floor := int32(2)
	area := 45.5
	phone := "0901000001"
	svc := &fakeService{
		detail: &service.ApartmentDetail{
			Apartment: service.ApartmentDetailApartment{
				Apartment: model.Apartment{
					ID:              3,
					ApartmentNumber: "A0003",
					RoomNumber:      "201",
					Floor:           &floor,
					Area:            &area,
					Status:          ptr("RENT"),
				},
				BillIDs:     []int64{10, 11},
				ResidentIDs: []int64{7},
			},
			Bills: []model.Bill{{
				ID:              10,
				ApartmentNumber: "A0003",
				BillType:        "WATER",
				Amount:          json.Number("100000"),
				Status:          "UNPAID",
				Paid:            false,
			}},
			Residents: []service.ResidentView{{
				ID:               7,
				FullName:         "Alice",
				Email:            "alice@example.com",
				Phone:            &phone,
				ApartmentNumbers: []string{"A0003"},
				Role:             "RESIDENT",
			}},
		},
	}
	engine := newEngine(t, svc)

	recorder := perform(engine, http.MethodGet, "/api/user/apartment-detail?apartmentNumber=A0003", jwtutil.RoleUser, "")
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d body = %s", recorder.Code, recorder.Body.String())
	}

	var body struct {
		Apartment struct {
			ID              int64   `json:"id"`
			ApartmentNumber string  `json:"apartmentNumber"`
			Floor           *int32  `json:"floor"`
			Area            float64 `json:"area"`
			Status          string  `json:"status"`
			BillIDs         []int64 `json:"billIds"`
			ResidentIDs     []int64 `json:"residentIds"`
		} `json:"apartment"`
		Bills []struct {
			ID     int64       `json:"id"`
			Amount json.Number `json:"amount"`
		} `json:"bills"`
		Residents []struct {
			ID       int64  `json:"id"`
			FullName string `json:"fullName"`
		} `json:"residents"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Apartment.ID != 3 || body.Apartment.ApartmentNumber != "A0003" || body.Apartment.Area != 45.5 || body.Apartment.Status != "RENT" {
		t.Fatalf("apartment = %+v", body.Apartment)
	}
	if len(body.Apartment.BillIDs) != 2 || len(body.Apartment.ResidentIDs) != 1 {
		t.Fatalf("derived ids = %+v", body.Apartment)
	}
	if len(body.Bills) != 1 || body.Bills[0].Amount.String() != "100000" {
		t.Fatalf("bills = %+v", body.Bills)
	}
	if len(body.Residents) != 1 || body.Residents[0].FullName != "Alice" {
		t.Fatalf("residents = %+v", body.Residents)
	}
	if svc.lastUsername != "admin" {
		t.Fatalf("jwt subject passed to service = %q", svc.lastUsername)
	}
}

func TestFilterResidentsQueryParsing(t *testing.T) {
	svc := &fakeService{
		filter: []service.ResidentView{{ID: 1, FullName: "Alice", ApartmentNumbers: []string{"A1"}}},
	}
	engine := newEngine(t, svc)

	path := "/api/residents/filter?apartment=A1&apartment=B2&floor=2&floors=1,3&status=true&residentStatus=TAMTRU|THUONGTRU&role=USER&fullname=Ali&username=alice&filterLogic=OR"
	recorder := perform(engine, http.MethodGet, path, jwtutil.RoleAdmin, "")
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d body = %s", recorder.Code, recorder.Body.String())
	}

	got := svc.lastFilter
	if len(got.ApartmentNumbers) != 2 || got.ApartmentNumbers[0] != "A1" || got.ApartmentNumbers[1] != "B2" {
		t.Fatalf("apartments = %v", got.ApartmentNumbers)
	}
	if got.Floor == nil || *got.Floor != 2 {
		t.Fatalf("floor = %v", got.Floor)
	}
	if len(got.Floors) != 2 || got.Floors[0] != 1 || got.Floors[1] != 3 {
		t.Fatalf("floors = %v", got.Floors)
	}
	if got.Activation == nil || !*got.Activation {
		t.Fatalf("activation = %v", got.Activation)
	}
	if len(got.ResidentStatuses) != 2 {
		t.Fatalf("resident statuses = %v", got.ResidentStatuses)
	}
	if got.FilterLogic != "OR" {
		t.Fatalf("filter logic = %q", got.FilterLogic)
	}
	if got.FullName != "Ali" {
		t.Fatalf("fullName = %q, want Ali from frontend fullname key", got.FullName)
	}

	var residents []map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &residents); err != nil {
		t.Fatalf("decode residents: %v", err)
	}
	if len(residents) != 1 {
		t.Fatalf("residents = %+v", residents)
	}
	if _, ok := residents[0]["username"]; ok {
		t.Fatal("public filter must not expose username")
	}
	if _, ok := residents[0]["activation"]; ok {
		t.Fatal("public filter must not expose activation")
	}
}

func TestFilterResidentsRejectsInvalidQueryValues(t *testing.T) {
	engine := newEngine(t, &fakeService{})
	cases := []string{
		"/api/residents/filter?status=maybe",
		"/api/residents/filter?floor=abc",
		"/api/residents/filter?floors=1,abc",
	}
	for _, path := range cases {
		if got := perform(engine, http.MethodGet, path, jwtutil.RoleAdmin, "").Code; got != http.StatusBadRequest {
			t.Fatalf("%s status = %d", path, got)
		}
	}
}

func TestAdminUserCommandEndpoints(t *testing.T) {
	svc := &fakeService{}
	engine := newEngine(t, svc)

	addBody := `{"name":"bob","password":"secret123","fullName":"Bob Tran","age":35,"email":"bob@example.com","apartmentNumbers":["A1"]}`
	recorder := perform(engine, http.MethodPost, "/api/admin/users/add", jwtutil.RoleAdmin, addBody)
	if recorder.Code != http.StatusOK || recorder.Body.String() != "User added successfully" {
		t.Fatalf("add = %d %q", recorder.Code, recorder.Body.String())
	}
	if svc.lastAddInput.Name != "bob" || len(svc.lastAddInput.ApartmentNumbers) != 1 {
		t.Fatalf("add input = %+v", svc.lastAddInput)
	}
	if svc.lastAddInput.Age == nil || *svc.lastAddInput.Age != 35 {
		t.Fatalf("add age = %v, want 35", svc.lastAddInput.Age)
	}
	if svc.lastActor != "admin" {
		t.Fatalf("add actor = %q, want admin", svc.lastActor)
	}

	editBody := `{"fullName":"Bob Updated","age":"35","apartmentNumbers":["A1","A2"]}`
	recorder = perform(engine, http.MethodPost, "/api/admin/users/edit/9", jwtutil.RoleAdmin, editBody)
	if recorder.Code != http.StatusOK || recorder.Body.String() != "updated" {
		t.Fatalf("edit = %d %q", recorder.Code, recorder.Body.String())
	}
	if svc.lastUserID != 9 || svc.lastEditInput.FullName != "Bob Updated" {
		t.Fatalf("edit captured = %d %+v", svc.lastUserID, svc.lastEditInput)
	}
	if svc.lastEditInput.Age == nil || *svc.lastEditInput.Age != 35 {
		t.Fatalf("edit age = %v, want 35", svc.lastEditInput.Age)
	}
	if svc.lastActor != "admin" {
		t.Fatalf("edit actor = %q, want admin", svc.lastActor)
	}

	for _, path := range []string{
		"/api/admin/users/activate/9",
		"/api/admin/users/deactivate/9",
		"/api/admin/users/delete/9",
	} {
		recorder = perform(engine, http.MethodPost, path, jwtutil.RoleAdmin, "")
		if recorder.Code != http.StatusOK || recorder.Body.String() != "success" {
			t.Fatalf("%s = %d %q", path, recorder.Code, recorder.Body.String())
		}
		if svc.lastActor != "admin" {
			t.Fatalf("%s actor = %q, want admin", path, svc.lastActor)
		}
	}

	recorder = perform(engine, http.MethodPost, "/api/admin/users/batch/activate", jwtutil.RoleAdmin, `{"ids":[1,2]}`)
	if recorder.Code != http.StatusOK {
		t.Fatalf("batch activate = %d", recorder.Code)
	}
	var activateResult service.BatchActivateResult
	if err := json.Unmarshal(recorder.Body.Bytes(), &activateResult); err != nil {
		t.Fatalf("decode batch activate: %v", err)
	}
	if !activateResult.Success || activateResult.ActivatedCount != 2 {
		t.Fatalf("batch activate = %+v", activateResult)
	}
	if svc.lastActor != "admin" {
		t.Fatalf("batch activate actor = %q, want admin", svc.lastActor)
	}

	recorder = perform(engine, http.MethodPost, "/api/admin/users/batch/delete", jwtutil.RoleAdmin, `{"ids":[1,2]}`)
	if recorder.Code != http.StatusOK {
		t.Fatalf("batch delete = %d", recorder.Code)
	}
	var deleteResult service.BatchDeleteResult
	if err := json.Unmarshal(recorder.Body.Bytes(), &deleteResult); err != nil {
		t.Fatalf("decode batch delete: %v", err)
	}
	if !deleteResult.Success || deleteResult.DeletedCount != 2 {
		t.Fatalf("batch delete = %+v", deleteResult)
	}
	if svc.lastActor != "admin" {
		t.Fatalf("batch delete actor = %q, want admin", svc.lastActor)
	}
}

func TestAdminUserAgeRejectsNonNumericString(t *testing.T) {
	engine := newEngine(t, &fakeService{})
	cases := []struct {
		path string
		body string
	}{
		{
			path: "/api/admin/users/add",
			body: `{"name":"bob","password":"secret123","fullName":"Bob","age":"abc","email":"bob@example.com"}`,
		},
		{
			path: "/api/admin/users/edit/9",
			body: `{"fullName":"Bob","age":"abc"}`,
		},
	}
	for _, test := range cases {
		recorder := perform(engine, http.MethodPost, test.path, jwtutil.RoleAdmin, test.body)
		if recorder.Code != http.StatusBadRequest {
			t.Fatalf("%s status = %d, want 400; body=%s", test.path, recorder.Code, recorder.Body.String())
		}
	}
}

func TestBatchEndpointsRejectEmptyIDs(t *testing.T) {
	engine := newEngine(t, &fakeService{})
	for _, path := range []string{
		"/api/admin/users/batch/activate",
		"/api/admin/users/batch/delete",
	} {
		recorder := perform(engine, http.MethodPost, path, jwtutil.RoleAdmin, `{"ids":[]}`)
		if recorder.Code != http.StatusBadRequest {
			t.Fatalf("%s status = %d", path, recorder.Code)
		}
		var body map[string]any
		if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if body["success"] != false || body["message"] != "No users selected" {
			t.Fatalf("%s body = %+v", path, body)
		}
	}
}

func TestAdminFilterEndpointReturnsUserFields(t *testing.T) {
	userID := int64(9)
	svc := &fakeService{
		admin: []service.AdminResidentView{{
			ID:               9,
			ResidentID:       1,
			FullName:         "Alice",
			Email:            "alice@example.com",
			ApartmentNumbers: "A1, A2",
			UserID:           &userID,
			Activation:       ptrBool(true),
		}},
	}
	engine := newEngine(t, svc)

	recorder := perform(engine, http.MethodGet, "/api/residents/admin/filter?apartment=A1", jwtutil.RoleAdmin, "")
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d body = %s", recorder.Code, recorder.Body.String())
	}
	var rows []map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &rows); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(rows) != 1 || rows[0]["id"] != float64(9) || rows[0]["residentId"] != float64(1) || rows[0]["userId"] != float64(9) || rows[0]["apartmentNumbers"] != "A1, A2" {
		t.Fatalf("rows = %+v", rows)
	}
}

func TestExportUsersHeadersAndContent(t *testing.T) {
	svc := &fakeService{
		exportRows: []service.ExportRow{
			{
				ID:               1,
				Name:             "alice",
				FullName:         "Alice Nguyen",
				Email:            "alice@example.com",
				Phone:            "0901000001",
				Role:             "USER",
				Activation:       true,
				ApartmentNumbers: []string{"A1", "A2"},
				Status:           ptr("THUONGTRU"),
			},
		},
	}
	engine := newEngine(t, svc)

	recorder := perform(engine, http.MethodGet, "/api/export/users", jwtutil.RoleAdmin, "")
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d body = %s", recorder.Code, recorder.Body.String())
	}
	if got := recorder.Header().Get("Content-Type"); !strings.Contains(got, "spreadsheetml") {
		t.Fatalf("content type = %q", got)
	}
	if got := recorder.Header().Get("Content-Disposition"); !strings.Contains(got, "attachment") || !strings.Contains(got, "users_") {
		t.Fatalf("content disposition = %q", got)
	}

	file, err := excelize.OpenReader(bytes.NewReader(recorder.Body.Bytes()))
	if err != nil {
		t.Fatalf("open xlsx: %v", err)
	}
	defer func() {
		_ = file.Close()
	}()
	rows, err := file.GetRows("Users")
	if err != nil {
		t.Fatalf("get rows: %v", err)
	}
	wantHeaders := []string{"id", "name", "fullName", "email", "phone", "age", "role", "activation", "apartmentNumbers", "status"}
	if len(rows) < 2 {
		t.Fatalf("rows = %+v", rows)
	}
	for index, want := range wantHeaders {
		if rows[0][index] != want {
			t.Fatalf("header %d = %q, want %q", index, rows[0][index], want)
		}
	}
	if rows[1][1] != "alice" || rows[1][8] != "A1, A2" || rows[1][9] != "THUONGTRU" {
		t.Fatalf("data row = %+v", rows[1])
	}
}

func TestAdminCommandPropagatesNonSuperActor(t *testing.T) {
	svc := &fakeService{}
	engine := newEngine(t, svc)

	request := httptest.NewRequest(http.MethodPost, "/api/admin/users/activate/5", nil)
	request.Header.Set("Authorization", "Bearer "+tokenForSubject("manager", jwtutil.RoleAdmin))
	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", recorder.Code, recorder.Body.String())
	}
	if svc.lastActor != "manager" {
		t.Fatalf("actor = %q, want manager", svc.lastActor)
	}
}

func TestIdentityForbiddenMapsTo403(t *testing.T) {
	svc := &fakeService{
		activateErr: &clienterr.Error{
			Service:    "identity",
			Operation:  "activate user",
			StatusCode: http.StatusForbidden,
			Err:        clienterr.ErrForbidden,
		},
	}
	engine := newEngine(t, svc)
	recorder := perform(engine, http.MethodPost, "/api/admin/users/activate/9", jwtutil.RoleAdmin, "")
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403; body=%s", recorder.Code, recorder.Body.String())
	}
	var body map[string]string
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body["error"] != "forbidden" {
		t.Fatalf("body = %+v", body)
	}
}

func TestDependencyErrorStatusMapping(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want int
	}{
		{"invalid", &clienterr.Error{Service: "identity", Operation: "update", StatusCode: 400, Message: "bad", Err: clienterr.ErrInvalid}, 400},
		{"forbidden", &clienterr.Error{Service: "identity", Operation: "update", StatusCode: 403, Message: "forbidden", Err: clienterr.ErrForbidden}, 403},
		{"conflict", &clienterr.Error{Service: "identity", Operation: "update", StatusCode: 409, Message: "conflict", Err: clienterr.ErrConflict}, 409},
		{"not-found", &clienterr.Error{Service: "identity", Operation: "update", StatusCode: 404, Message: "missing", Err: clienterr.ErrNotFound}, 404},
		{"unavailable", &clienterr.Error{Service: "identity", Operation: "update", StatusCode: 503, Message: "down", Err: clienterr.ErrUnavailable}, 502},
		{"billing-invalid", &service.BillingError{ApartmentNumber: "A1", RequestID: "req", Err: &clienterr.Error{Service: "billing", Operation: "first-occupancy", StatusCode: 400, Message: "apartment has no area", Err: clienterr.ErrInvalid}}, 400},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			engine := newEngine(t, &fakeService{activateErr: test.err})
			recorder := perform(engine, http.MethodPost, "/api/admin/users/activate/9", jwtutil.RoleAdmin, "")
			if recorder.Code != test.want {
				t.Fatalf("status = %d, want %d; body=%s", recorder.Code, test.want, recorder.Body.String())
			}
		})
	}
}

func TestActivateBillingFailureReturnsBadGateway(t *testing.T) {
	svc := &fakeService{
		activateErr: &service.BillingError{
			ApartmentNumber: "A1",
			RequestID:       "first-occupancy:A1:1:55",
			Err:             errors.New("billing down"),
		},
	}
	engine := newEngine(t, svc)
	recorder := perform(engine, http.MethodPost, "/api/admin/users/activate/9", jwtutil.RoleAdmin, "")
	if recorder.Code != http.StatusBadGateway {
		t.Fatalf("status = %d", recorder.Code)
	}
	body := recorder.Body.String()
	if !strings.Contains(body, "A1") || !strings.Contains(body, "retry is safe") {
		t.Fatalf("body = %q", body)
	}
	if strings.Contains(body, "success") {
		t.Fatalf("must not report success: %q", body)
	}
}

func TestApartmentDetailForbiddenResponse(t *testing.T) {
	svc := &fakeService{detailErr: service.ErrForbidden}
	engine := newEngine(t, svc)
	recorder := perform(engine, http.MethodGet, "/api/user/apartment-detail?apartmentNumber=B2", jwtutil.RoleUser, "")
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d", recorder.Code)
	}
	var body map[string]string
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body["error"] != "forbidden" {
		t.Fatalf("body = %+v", body)
	}
}

func TestApartmentDetailPropagatesNotFound(t *testing.T) {
	svc := &fakeService{detailErr: errors.Join(service.ErrNotFound, errors.New("apartment A9"))}
	engine := newEngine(t, svc)
	recorder := perform(engine, http.MethodGet, "/api/user/apartment-detail?apartmentNumber=A9", jwtutil.RoleUser, "")
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d", recorder.Code)
	}
}

func ptr(value string) *string {
	return &value
}

func ptrBool(value bool) *bool {
	return &value
}
