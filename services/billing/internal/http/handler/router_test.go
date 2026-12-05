package handler_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/shopspring/decimal"

	"github.com/qtuanph-devops/qlnt-platform/services/billing/internal/config"
	domain "github.com/qtuanph-devops/qlnt-platform/services/billing/internal/domain"
	httpapi "github.com/qtuanph-devops/qlnt-platform/services/billing/internal/http"
)

const (
	testRoleAdmin = "ROLE_ADMIN"
	testRoleUser  = "ROLE_USER"
	testSecret    = "0123456789abcdef0123456789abcdef"
)

type stubRepository struct {
	listFn                func(context.Context, domain.ResolvedFilter) ([]domain.Bill, error)
	listAllFn             func(context.Context) ([]domain.Bill, error)
	getFn                 func(context.Context, int64) (*domain.Bill, error)
	createFn              func(context.Context, domain.CreateBillInput) (*domain.Bill, error)
	updateFn              func(context.Context, int64, domain.UpdateBillInput) (*domain.Bill, error)
	deleteFn              func(context.Context, int64) error
	markPaidFn            func(context.Context, int64) (*domain.Bill, error)
	confirmFn             func(context.Context, domain.ManualPaymentInput) (*domain.Bill, error)
	feeUnitFn             func(context.Context) (*domain.FeeUnit, error)
	updateFeeUnitFn       func(context.Context, domain.FeeUnit) (*domain.FeeUnit, error)
	createBatchFn         func(context.Context, []domain.CreateBillInput) ([]domain.Bill, error)
	updateStatusFn        func(context.Context, []int64, domain.BillStatus) (int, error)
	remindDueSoonFn       func(context.Context, time.Time) (int, error)
	pendingOutboxFn       func(context.Context, int) ([]domain.OutboxEvent, error)
	ackOutboxFn           func(context.Context, int64) error
	firstOccupancyFn      func(context.Context, domain.FirstOccupancyInput) (domain.FirstOccupancyResult, error)
	listByApartmentFn     func(context.Context, string, []string) ([]domain.Bill, error)
	listByReferenceFn     func(context.Context, string) ([]domain.Bill, error)
	lastFilter            domain.ResolvedFilter
	lastCreateInput       domain.CreateBillInput
	lastConfirmInput      domain.ManualPaymentInput
	lastFirstOccupancy    domain.FirstOccupancyInput
	lastFeeUnit           domain.FeeUnit
	lastBatchInputs       []domain.CreateBillInput
	lastStatusIDs         []int64
	lastStatus            domain.BillStatus
	lastStatusConfirmedBy string
	lastReminderToday     time.Time
	lastOutboxLimit       int
	lastAckID             int64
}

func (s *stubRepository) List(ctx context.Context, filter domain.ResolvedFilter) ([]domain.Bill, error) {
	s.lastFilter = filter
	return s.listFn(ctx, filter)
}
func (s *stubRepository) ListAll(ctx context.Context) ([]domain.Bill, error) {
	return s.listAllFn(ctx)
}
func (s *stubRepository) GetByID(ctx context.Context, id int64) (*domain.Bill, error) {
	return s.getFn(ctx, id)
}
func (s *stubRepository) Create(ctx context.Context, input domain.CreateBillInput) (*domain.Bill, error) {
	s.lastCreateInput = input
	return s.createFn(ctx, input)
}
func (s *stubRepository) Update(ctx context.Context, id int64, input domain.UpdateBillInput) (*domain.Bill, error) {
	return s.updateFn(ctx, id, input)
}
func (s *stubRepository) Delete(ctx context.Context, id int64) error {
	return s.deleteFn(ctx, id)
}
func (s *stubRepository) MarkPaid(ctx context.Context, id int64) (*domain.Bill, error) {
	return s.markPaidFn(ctx, id)
}
func (s *stubRepository) ConfirmPayment(ctx context.Context, input domain.ManualPaymentInput) (*domain.Bill, error) {
	s.lastConfirmInput = input
	return s.confirmFn(ctx, input)
}
func (s *stubRepository) GetFeeUnit(ctx context.Context) (*domain.FeeUnit, error) {
	if s.feeUnitFn == nil {
		unit := domain.DefaultFeeUnit()
		return &unit, nil
	}
	return s.feeUnitFn(ctx)
}
func (s *stubRepository) UpdateFeeUnit(ctx context.Context, unit domain.FeeUnit) (*domain.FeeUnit, error) {
	s.lastFeeUnit = unit
	if s.updateFeeUnitFn == nil {
		return &unit, nil
	}
	return s.updateFeeUnitFn(ctx, unit)
}
func (s *stubRepository) CreateBatch(ctx context.Context, inputs []domain.CreateBillInput) ([]domain.Bill, error) {
	s.lastBatchInputs = inputs
	if s.createBatchFn == nil {
		bills := make([]domain.Bill, 0, len(inputs))
		for range inputs {
			bills = append(bills, sampleBill())
		}
		return bills, nil
	}
	return s.createBatchFn(ctx, inputs)
}
func (s *stubRepository) UpdateStatusBatch(ctx context.Context, ids []int64, status domain.BillStatus, confirmedBy string) (int, error) {
	s.lastStatusIDs = ids
	s.lastStatus = status
	s.lastStatusConfirmedBy = confirmedBy
	if s.updateStatusFn == nil {
		return len(ids), nil
	}
	return s.updateStatusFn(ctx, ids, status)
}
func (s *stubRepository) RemindDueSoonBills(ctx context.Context, today time.Time) (int, error) {
	s.lastReminderToday = today
	if s.remindDueSoonFn == nil {
		return 0, nil
	}
	return s.remindDueSoonFn(ctx, today)
}
func (s *stubRepository) PendingOutbox(ctx context.Context, limit int) ([]domain.OutboxEvent, error) {
	s.lastOutboxLimit = limit
	if s.pendingOutboxFn == nil {
		return []domain.OutboxEvent{}, nil
	}
	return s.pendingOutboxFn(ctx, limit)
}
func (s *stubRepository) AckOutbox(ctx context.Context, id int64) error {
	s.lastAckID = id
	if s.ackOutboxFn == nil {
		return nil
	}
	return s.ackOutboxFn(ctx, id)
}
func (s *stubRepository) FirstOccupancy(ctx context.Context, input domain.FirstOccupancyInput) (domain.FirstOccupancyResult, error) {
	s.lastFirstOccupancy = input
	return s.firstOccupancyFn(ctx, input)
}
func (s *stubRepository) ListByApartment(ctx context.Context, number string, statuses []string) ([]domain.Bill, error) {
	return s.listByApartmentFn(ctx, number, statuses)
}
func (s *stubRepository) ListByReference(ctx context.Context, code string) ([]domain.Bill, error) {
	return s.listByReferenceFn(ctx, code)
}

type fakeProperty struct {
	apartments []domain.ApartmentSnapshot
	lastFloors []int32
}

func (f *fakeProperty) GetApartmentByNumber(_ context.Context, number string) (*domain.ApartmentSnapshot, error) {
	for index := range f.apartments {
		if f.apartments[index].ApartmentNumber == number {
			return &f.apartments[index], nil
		}
	}
	return nil, domain.ErrApartmentNotFound
}
func (f *fakeProperty) GetApartmentByID(_ context.Context, id int64) (*domain.ApartmentSnapshot, error) {
	for index := range f.apartments {
		if f.apartments[index].ID == id {
			return &f.apartments[index], nil
		}
	}
	return nil, domain.ErrApartmentNotFound
}
func (f *fakeProperty) ListApartments(context.Context) ([]domain.ApartmentSnapshot, error) {
	items := make([]domain.ApartmentSnapshot, len(f.apartments))
	copy(items, f.apartments)
	return items, nil
}
func (f *fakeProperty) ListApartmentsByFloors(_ context.Context, floors []int32) ([]domain.ApartmentSnapshot, error) {
	f.lastFloors = floors
	items := make([]domain.ApartmentSnapshot, 0, len(f.apartments))
	for _, apartment := range f.apartments {
		if apartment.Floor != nil {
			for _, floor := range floors {
				if *apartment.Floor == floor {
					items = append(items, apartment)
					break
				}
			}
		}
	}
	return items, nil
}

func sampleBill() domain.Bill {
	dueDate := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	description := "phí thuê căn hộ A0001"
	reference := "RF120261201080000"
	return domain.Bill{
		ID:                   1,
		ApartmentNumber:      "A0001",
		BillType:             domain.TypeFixedCost,
		Amount:               decimal.NewFromInt(1500000),
		DueDate:              &dueDate,
		Description:          &description,
		Status:               domain.StatusUnpaid,
		CreatedAt:            time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC),
		PaymentReferenceCode: &reference,
	}
}

func sampleBills() []domain.Bill {
	return []domain.Bill{sampleBill()}
}

func signToken(t *testing.T, role string) string {
	t.Helper()
	claims := jwt.MapClaims{
		"sub":  "tester",
		"role": role,
		"exp":  time.Now().Add(time.Hour).Unix(),
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString([]byte(testSecret))
	if err != nil {
		t.Fatalf("sign token: %v", err)
	}
	return signed
}

func newRouter(t *testing.T, repository *stubRepository, property *fakeProperty) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	return httpapi.NewRouter(httpapi.Dependencies{
		Config: &config.Config{
			QRBaseURL:          "https://qr.randompay.vn/",
			CORSAllowedOrigins: []string{"*"},
		},
		Logger:     slog.New(slog.NewTextHandler(io.Discard, nil)),
		JWTKey:     []byte(testSecret),
		Property:   property,
		Repository: repository,
	})
}

func request(t *testing.T, router http.Handler, method, path, token string, body string) *httptest.ResponseRecorder {
	t.Helper()
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, reader)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)
	return recorder
}

func TestBillsListReturnsAmountAsJSONNumber(t *testing.T) {
	repo := &stubRepository{
		listAllFn: func(context.Context) ([]domain.Bill, error) { return sampleBills(), nil },
	}
	router := newRouter(t, repo, &fakeProperty{})
	recorder := request(t, router, http.MethodGet, "/api/bills/list", signToken(t, testRoleAdmin), "")
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", recorder.Code, recorder.Body.String())
	}
	body := recorder.Body.String()
	if !strings.Contains(body, `"amount":1500000`) {
		t.Fatalf("amount is not a JSON number: %s", body)
	}
	if strings.Contains(body, `"amount":"`) {
		t.Fatalf("amount is quoted: %s", body)
	}
	if !strings.Contains(body, `"description":"phí thuê căn hộ A0001"`) {
		t.Fatalf("description = %s", body)
	}
}

func TestFilterFloorsResolvesThroughProperty(t *testing.T) {
	repo := &stubRepository{
		listFn: func(_ context.Context, filter domain.ResolvedFilter) ([]domain.Bill, error) {
			if !filter.FloorRequested || len(filter.FloorApartmentNumbers) != 2 {
				t.Fatalf("floor filter = %+v", filter)
			}
			return sampleBills(), nil
		},
	}
	property := &fakeProperty{apartments: []domain.ApartmentSnapshot{
		{ID: 1, ApartmentNumber: "A0001", Floor: int32Ptr(1), Area: decimalPtr("20"), Status: stringPtr("VACANT")},
		{ID: 2, ApartmentNumber: "A0002", Floor: int32Ptr(1), Area: decimalPtr("25.5"), Status: stringPtr("RENT")},
	}}
	router := newRouter(t, repo, property)
	recorder := request(t, router, http.MethodGet, "/api/bills/filter?floors=1", signToken(t, testRoleAdmin), "")
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", recorder.Code, recorder.Body.String())
	}
	if len(property.lastFloors) != 1 || property.lastFloors[0] != 1 {
		t.Fatalf("floors sent to property = %v", property.lastFloors)
	}
}

func TestDetailNotFoundIsEmpty404(t *testing.T) {
	repo := &stubRepository{
		getFn: func(context.Context, int64) (*domain.Bill, error) { return nil, domain.ErrNotFound },
	}
	router := newRouter(t, repo, &fakeProperty{})
	recorder := request(t, router, http.MethodGet, "/api/bills/999", signToken(t, testRoleAdmin), "")
	if recorder.Code != http.StatusNotFound || recorder.Body.Len() != 0 {
		t.Fatalf("status=%d body=%q, want 404 empty", recorder.Code, recorder.Body.String())
	}
}

func TestCreateValidationAndSuccess(t *testing.T) {
	repo := &stubRepository{
		createFn: func(_ context.Context, input domain.CreateBillInput) (*domain.Bill, error) {
			bill := sampleBill()
			bill.ID = 7
			bill.ApartmentNumber = input.ApartmentNumber
			bill.Amount = input.Amount
			return &bill, nil
		},
	}
	router := newRouter(t, repo, &fakeProperty{apartments: []domain.ApartmentSnapshot{
		{ID: 1, ApartmentNumber: "A0001", Floor: int32Ptr(1), Area: decimalPtr("20"), Status: stringPtr("RENT")},
	}})
	admin := signToken(t, testRoleAdmin)
	dueDate := futureDueDate()

	invalid := request(t, router, http.MethodPost, "/api/admin/bills", admin,
		strings.ReplaceAll(`{"apartmentNumber":"A9999","billType":"OTHER","description":"x","amount":1000,"dueDate":"__DUE_DATE__"}`, "__DUE_DATE__", dueDate))
	if invalid.Code != http.StatusBadRequest {
		t.Fatalf("invalid status = %d, body=%s", invalid.Code, invalid.Body.String())
	}
	var springErr map[string]any
	if err := json.Unmarshal(invalid.Body.Bytes(), &springErr); err != nil {
		t.Fatalf("decode spring error: %v", err)
	}
	if springErr["status"] != float64(400) || springErr["path"] != "/api/admin/bills" {
		t.Fatalf("spring error = %v", springErr)
	}

	success := request(t, router, http.MethodPost, "/api/admin/bills", admin,
		strings.ReplaceAll(`{"apartmentNumber":"A0001","billType":"OTHER","description":"x","amount":5000,"dueDate":"__DUE_DATE__"}`, "__DUE_DATE__", dueDate))
	if success.Code != http.StatusOK || success.Body.String() != "Bill added successfully" {
		t.Fatalf("success=%d body=%q", success.Code, success.Body.String())
	}
	if success.Header().Get("Content-Type") != "text/plain;charset=UTF-8" {
		t.Fatalf("content-type = %q", success.Header().Get("Content-Type"))
	}
	if repo.lastCreateInput.ApartmentNumber != "A0001" || !repo.lastCreateInput.Amount.Equal(decimal.NewFromInt(5000)) {
		t.Fatalf("create input = %+v", repo.lastCreateInput)
	}
}

func TestConfirmPaymentAndAlreadyPaid(t *testing.T) {
	paid := sampleBill()
	paid.Status = domain.StatusPaid
	lastCheck := time.Date(2026, 12, 5, 8, 20, 13, 232063800, time.UTC)
	paid.LastCheckTime = &lastCheck
	repo := &stubRepository{
		confirmFn: func(_ context.Context, input domain.ManualPaymentInput) (*domain.Bill, error) {
			if input.BillID == 1 {
				return &paid, nil
			}
			return nil, domain.ErrAlreadyPaid
		},
	}
	router := newRouter(t, repo, &fakeProperty{})
	admin := signToken(t, testRoleAdmin)

	success := request(t, router, http.MethodPost, "/api/admin/bills/1/confirm-payment", admin, "")
	if success.Code != http.StatusOK || !strings.Contains(success.Body.String(), `"paid":true`) {
		t.Fatalf("success=%d body=%s", success.Code, success.Body.String())
	}
	if !strings.Contains(success.Body.String(), `"amount":1500000`) {
		t.Fatalf("amount is not a number: %s", success.Body.String())
	}

	already := request(t, router, http.MethodPost, "/api/admin/bills/2/confirm-payment", admin, "")
	if already.Code != http.StatusBadRequest || already.Body.String() != "Hóa đơn đã được thanh toán" {
		t.Fatalf("already=%d body=%q", already.Code, already.Body.String())
	}
}

func TestMarkPaidRequiresAdminAndMissingReturns404(t *testing.T) {
	repo := &stubRepository{
		markPaidFn: func(context.Context, int64) (*domain.Bill, error) { return nil, domain.ErrNotFound },
	}
	router := newRouter(t, repo, &fakeProperty{})

	user := request(t, router, http.MethodPost, "/api/bills/999/mark-paid", signToken(t, testRoleUser), "")
	if user.Code != http.StatusForbidden {
		t.Fatalf("user status = %d, body=%s", user.Code, user.Body.String())
	}

	admin := request(t, router, http.MethodPost, "/api/bills/999/mark-paid", signToken(t, testRoleAdmin), "")
	if admin.Code != http.StatusNotFound || !strings.Contains(admin.Body.String(), `"error":"not found"`) {
		t.Fatalf("admin status=%d body=%s", admin.Code, admin.Body.String())
	}
}

func TestNoTokenIs401JSON(t *testing.T) {
	router := newRouter(t, &stubRepository{}, &fakeProperty{})
	recorder := request(t, router, http.MethodGet, "/api/bills/list", "", "")
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), `"error":"unauthorized"`) {
		t.Fatalf("body = %s", recorder.Body.String())
	}
}

func TestInternalFirstOccupancyForwardsRequestID(t *testing.T) {
	repo := &stubRepository{
		feeUnitFn: func(context.Context) (*domain.FeeUnit, error) {
			unit := domain.DefaultFeeUnit()
			return &unit, nil
		},
		firstOccupancyFn: func(_ context.Context, input domain.FirstOccupancyInput) (domain.FirstOccupancyResult, error) {
			return domain.FirstOccupancyResult{RequestID: input.RequestID, Created: true, Bills: sampleBills()}, nil
		},
	}
	router := newRouter(t, repo, &fakeProperty{apartments: []domain.ApartmentSnapshot{
		{ID: 1, ApartmentNumber: "A0001", Floor: int32Ptr(1), Area: decimalPtr("20"), Status: stringPtr("RENT")},
	}})
	recorder := request(t, router, http.MethodPost, "/internal/v1/bills/first-occupancy", "",
		`{"apartmentNumber":"A0001","requestId":"req-1"}`)
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("missing internal token status = %d", recorder.Code)
	}

	router = httpapi.NewRouter(httpapi.Dependencies{
		Config: &config.Config{
			QRBaseURL:          "https://qr.randompay.vn/",
			CORSAllowedOrigins: []string{"*"},
			InternalToken:      "internal",
		},
		Logger:     slog.New(slog.NewTextHandler(io.Discard, nil)),
		JWTKey:     []byte(testSecret),
		Property:   &fakeProperty{apartments: []domain.ApartmentSnapshot{{ID: 1, ApartmentNumber: "A0001", Floor: int32Ptr(1), Area: decimalPtr("20"), Status: stringPtr("RENT")}}},
		Repository: repo,
	})
	recorder = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/internal/v1/bills/first-occupancy", strings.NewReader(`{"apartmentNumber":"A0001","requestId":"req-1"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Internal-Token", "internal")
	router.ServeHTTP(recorder, req)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", recorder.Code, recorder.Body.String())
	}
	if repo.lastFirstOccupancy.RequestID != "req-1" {
		t.Fatalf("request id = %q", repo.lastFirstOccupancy.RequestID)
	}
	if !strings.Contains(recorder.Body.String(), `"created":true`) {
		t.Fatalf("body = %s", recorder.Body.String())
	}
}

func TestBillReadAndDeleteRoutesRequireAdmin(t *testing.T) {
	repo := &stubRepository{
		listAllFn: func(context.Context) ([]domain.Bill, error) { return sampleBills(), nil },
		listFn:    func(context.Context, domain.ResolvedFilter) ([]domain.Bill, error) { return sampleBills(), nil },
		getFn: func(_ context.Context, id int64) (*domain.Bill, error) {
			bill := sampleBill()
			bill.ID = id
			return &bill, nil
		},
		deleteFn: func(context.Context, int64) error { return nil },
	}
	router := newRouter(t, repo, &fakeProperty{})
	user := signToken(t, testRoleUser)
	admin := signToken(t, testRoleAdmin)

	cases := []struct {
		name   string
		method string
		path   string
	}{
		{name: "list", method: http.MethodGet, path: "/api/bills/list"},
		{name: "filter", method: http.MethodGet, path: "/api/bills/filter"},
		{name: "detail", method: http.MethodGet, path: "/api/bills/1"},
		{name: "delete", method: http.MethodDelete, path: "/api/bills/1"},
	}

	for _, tc := range cases {
		t.Run(tc.name+" user forbidden", func(t *testing.T) {
			recorder := request(t, router, tc.method, tc.path, user, "")
			if recorder.Code != http.StatusForbidden {
				t.Fatalf("status = %d, body=%s", recorder.Code, recorder.Body.String())
			}
			if !strings.Contains(recorder.Body.String(), `"error":"Forbidden"`) {
				t.Fatalf("body = %s", recorder.Body.String())
			}
		})
		t.Run(tc.name+" admin allowed", func(t *testing.T) {
			recorder := request(t, router, tc.method, tc.path, admin, "")
			if recorder.Code != http.StatusOK {
				t.Fatalf("status = %d, body=%s", recorder.Code, recorder.Body.String())
			}
		})
	}
}

func futureDueDate() string {
	return time.Now().UTC().AddDate(0, 0, 30).Format("2006-01-02")
}

func int32Ptr(value int32) *int32    { return &value }
func stringPtr(value string) *string { return &value }
func decimalPtr(value string) *decimal.Decimal {
	parsed := decimal.RequireFromString(value)
	return &parsed
}
