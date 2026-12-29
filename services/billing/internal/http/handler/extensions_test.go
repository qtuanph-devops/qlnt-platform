package handler_test

import (
	"bytes"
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
	"github.com/shopspring/decimal"
	"github.com/xuri/excelize/v2"

	"github.com/qtuanph-devops/qlnt-platform/services/billing/internal/config"
	domain "github.com/qtuanph-devops/qlnt-platform/services/billing/internal/domain"
	httpapi "github.com/qtuanph-devops/qlnt-platform/services/billing/internal/http"
	"github.com/qtuanph-devops/qlnt-platform/services/billing/internal/platform"
)

func TestFeeUnitsReadAndUpdate(t *testing.T) {
	repo := &stubRepository{}
	router := newRouter(t, repo, &fakeProperty{})
	admin := signToken(t, testRoleAdmin)
	user := signToken(t, testRoleUser)

	if recorder := request(t, router, http.MethodGet, "/api/fee-units", user, ""); recorder.Code != http.StatusForbidden {
		t.Fatalf("user GET status = %d", recorder.Code)
	}

	recorder := request(t, router, http.MethodGet, "/api/fee-units", admin, "")
	if recorder.Code != http.StatusOK {
		t.Fatalf("GET status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	var options []struct {
		ID                   int64  `json:"id"`
		Code                 string `json:"code"`
		Name                 string `json:"name"`
		Price                int64  `json:"price"`
		Unit                 string `json:"unit"`
		Active               bool   `json:"active"`
		WaterFeePerM3        int64  `json:"waterFeePerM3"`
		ElectricityFeePerKWh int64  `json:"electricityFeePerKWh"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &options); err != nil {
		t.Fatalf("decode GET body: %v body=%s", err, recorder.Body.String())
	}
	if len(options) != 2 {
		t.Fatalf("options = %+v", options)
	}
	if options[0].ID != 1 || options[0].Code != "WATER" || options[0].Name != "Nước" ||
		options[0].Price != 15000 || options[0].Unit != "m³" || !options[0].Active {
		t.Fatalf("water option = %+v", options[0])
	}
	if options[1].ID != 2 || options[1].Code != "ELECTRICITY" || options[1].Name != "Điện" ||
		options[1].Price != 3500 || options[1].Unit != "kWh" || !options[1].Active {
		t.Fatalf("electricity option = %+v", options[1])
	}
	if options[0].WaterFeePerM3 != 15000 || options[1].ElectricityFeePerKWh != 3500 {
		t.Fatalf("raw rates = %+v", options)
	}

	update := `{"apartmentPricePerM2":320000,"serviceFeePerM2":16000,"motorbikeParkingFeeByMonth":0,
"motorbikeParkingFeeByHour":0,"carParkingFeeByMonth":0,"carParkingFeeByHour":0,
"waterFeePerM3":18000,"electricityFeePerKWh":4000}`
	recorder = request(t, router, http.MethodPut, "/api/fee-units", admin, update)
	if recorder.Code != http.StatusOK {
		t.Fatalf("PUT status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	if repo.lastFeeUnit.ApartmentPricePerM2 != 320000 || repo.lastFeeUnit.WaterFeePerM3 != 18000 {
		t.Fatalf("updated fee unit = %+v", repo.lastFeeUnit)
	}
	if !strings.Contains(recorder.Body.String(), `"waterFeePerM3":18000`) {
		t.Fatalf("PUT body = %s", recorder.Body.String())
	}

	negative := strings.Replace(update, `"waterFeePerM3":18000`, `"waterFeePerM3":-1`, 1)
	recorder = request(t, router, http.MethodPut, "/api/fee-units", admin, negative)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("negative PUT status = %d body=%s", recorder.Code, recorder.Body.String())
	}

	zeroWater := strings.Replace(update, `"waterFeePerM3":18000`, `"waterFeePerM3":0`, 1)
	recorder = request(t, router, http.MethodPut, "/api/fee-units", admin, zeroWater)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("zero water rate status = %d body=%s", recorder.Code, recorder.Body.String())
	}

	missing := `{"apartmentPricePerM2":1,"serviceFeePerM2":1,"motorbikeParkingFeeByMonth":1,
"motorbikeParkingFeeByHour":1,"carParkingFeeByMonth":1,"carParkingFeeByHour":1,"waterFeePerM3":1}`
	recorder = request(t, router, http.MethodPut, "/api/fee-units", admin, missing)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("missing rate status = %d body=%s", recorder.Code, recorder.Body.String())
	}
}

func batchProperty() *fakeProperty {
	return &fakeProperty{apartments: []domain.ApartmentSnapshot{
		{ID: 1, ApartmentNumber: "A0001", Floor: int32Ptr(1), Area: decimalPtr("20"), Status: stringPtr("RENT")},
		{ID: 2, ApartmentNumber: "A0002", Floor: int32Ptr(2), Area: decimalPtr("25.5"), Status: stringPtr("RENT")},
	}}
}

func TestBatchCreateComputesAmounts(t *testing.T) {
	cases := []struct {
		name          string
		body          string
		amounts       []string
		status        int
		errorContains string
	}{
		{
			name:    "water",
			body:    `{"billType":"WATER","dueDate":"__DUE_DATE__","apartments":[{"apartmentId":1,"meterReading":10.5},{"apartmentId":2,"meterReading":2}]}`,
			amounts: []string{"157500", "30000"},
		},
		{
			name:    "electricity",
			body:    `{"billType":"ELECTRICITY","dueDate":"__DUE_DATE__","apartments":[{"apartmentId":1,"meterReading":3}]}`,
			amounts: []string{"10500"},
		},
		{
			name:          "fixed-cost-is-not-batchable",
			body:          `{"billType":"FIXED_COST","dueDate":"__DUE_DATE__","apartments":[{"apartmentId":1,"meterReading":0}]}`,
			status:        http.StatusBadRequest,
			errorContains: "must be WATER or ELECTRICITY",
		},
		{
			name:          "service-cost-is-not-batchable",
			body:          `{"billType":"SERVICE_COST","dueDate":"__DUE_DATE__","apartments":[{"apartmentId":1}]}`,
			status:        http.StatusBadRequest,
			errorContains: "must be WATER or ELECTRICITY",
		},
		{
			name:          "other-is-not-batchable",
			body:          `{"billType":"OTHER","dueDate":"__DUE_DATE__","apartments":[{"apartmentId":1,"amount":12345}]}`,
			status:        http.StatusBadRequest,
			errorContains: "must be WATER or ELECTRICITY",
		},
		{
			name:          "contribution-is-not-batchable",
			body:          `{"billType":"CONTRIBUTION","dueDate":"__DUE_DATE__","apartments":[{"apartmentId":1}]}`,
			status:        http.StatusBadRequest,
			errorContains: "must be WATER or ELECTRICITY",
		},
		{
			name:          "missing-meter-reading",
			body:          `{"billType":"WATER","dueDate":"__DUE_DATE__","apartments":[{"apartmentId":1}]}`,
			status:        http.StatusBadRequest,
			errorContains: "meterReading: must not be null",
		},
		{
			name:          "negative-meter-reading",
			body:          `{"billType":"WATER","dueDate":"__DUE_DATE__","apartments":[{"apartmentId":1,"meterReading":-1}]}`,
			status:        http.StatusBadRequest,
			errorContains: "must be greater than or equal to 0",
		},
		{
			name:          "zero-meter-reading",
			body:          `{"billType":"WATER","dueDate":"__DUE_DATE__","apartments":[{"apartmentId":1,"meterReading":0}]}`,
			status:        http.StatusBadRequest,
			errorContains: "amount: must be greater than or equal to 1",
		},
		{
			name:   "unknown-apartment",
			body:   `{"billType":"WATER","dueDate":"__DUE_DATE__","apartments":[{"apartmentId":99,"meterReading":1}]}`,
			status: http.StatusBadRequest,
		},
		{
			name:          "duplicate-apartment",
			body:          `{"billType":"WATER","dueDate":"__DUE_DATE__","apartments":[{"apartmentId":1,"meterReading":1},{"apartmentId":1,"meterReading":2}]}`,
			status:        http.StatusBadRequest,
			errorContains: "duplicate apartmentId",
		},
		{
			name:          "invalid-type",
			body:          `{"billType":"WATER_BILL","dueDate":"__DUE_DATE__","apartments":[{"apartmentId":1,"meterReading":1}]}`,
			status:        http.StatusBadRequest,
			errorContains: "must be WATER or ELECTRICITY",
		},
		{
			name:   "past-due-date",
			body:   `{"billType":"WATER","dueDate":"2020-01-01","apartments":[{"apartmentId":1,"meterReading":1}]}`,
			status: http.StatusBadRequest,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &stubRepository{}
			router := newRouter(t, repo, batchProperty())
			body := strings.ReplaceAll(tc.body, "__DUE_DATE__", futureDueDate())
			recorder := request(t, router, http.MethodPost, "/api/bills/batch", signToken(t, testRoleAdmin), body)
			wantStatus := tc.status
			if wantStatus == 0 {
				wantStatus = http.StatusOK
			}
			if recorder.Code != wantStatus {
				t.Fatalf("status = %d body=%s", recorder.Code, recorder.Body.String())
			}
			if tc.errorContains != "" && !strings.Contains(recorder.Body.String(), tc.errorContains) {
				t.Fatalf("body = %s, want message %q", recorder.Body.String(), tc.errorContains)
			}
			if wantStatus != http.StatusOK {
				return
			}
			if !strings.Contains(recorder.Body.String(), `"created":[`) {
				t.Fatalf("body = %s", recorder.Body.String())
			}
			if len(repo.lastBatchInputs) != len(tc.amounts) {
				t.Fatalf("plans = %d, want %d", len(repo.lastBatchInputs), len(tc.amounts))
			}
			for index, want := range tc.amounts {
				if repo.lastBatchInputs[index].Amount.String() != want {
					t.Fatalf("plan %d amount = %s, want %s", index, repo.lastBatchInputs[index].Amount, want)
				}
				if repo.lastBatchInputs[index].ApartmentID == nil {
					t.Fatalf("plan %d missing apartment id", index)
				}
			}
		})
	}
}

func TestFilterAcceptsCommaPipeAndSemicolonFloors(t *testing.T) {
	cases := []struct {
		name   string
		query  string
		wantOR bool
	}{
		{name: "comma-and", query: "/api/bills/filter?floors=1,2", wantOR: false},
		{name: "pipe-and", query: "/api/bills/filter?floors=1|2", wantOR: false},
		{name: "semicolon-and", query: "/api/bills/filter?floors=1%3B2", wantOR: false},
		{name: "comma-or", query: "/api/bills/filter?floors=1,2&filterLogic=OR", wantOR: true},
		{name: "pipe-or", query: "/api/bills/filter?floors=1|2&filterLogic=OR", wantOR: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			property := batchProperty()
			repo := &stubRepository{
				listFn: func(_ context.Context, filter domain.ResolvedFilter) ([]domain.Bill, error) {
					if !filter.FloorRequested || len(filter.FloorApartmentNumbers) != 2 {
						t.Fatalf("floor filter = %+v", filter)
					}
					if filter.FloorApartmentNumbers[0] != "A0001" || filter.FloorApartmentNumbers[1] != "A0002" {
						t.Fatalf("floor apartments = %v", filter.FloorApartmentNumbers)
					}
					if filter.IsOR() != tc.wantOR {
						t.Fatalf("OR = %v, want %v", filter.IsOR(), tc.wantOR)
					}
					return sampleBills(), nil
				},
			}
			router := newRouter(t, repo, property)
			recorder := request(t, router, http.MethodGet, tc.query, signToken(t, testRoleAdmin), "")
			if recorder.Code != http.StatusOK {
				t.Fatalf("status = %d body=%s", recorder.Code, recorder.Body.String())
			}
			if len(property.lastFloors) != 2 || property.lastFloors[0] != 1 || property.lastFloors[1] != 2 {
				t.Fatalf("floors sent to property = %v", property.lastFloors)
			}
		})
	}
}

func TestBatchCreateRequiresAdmin(t *testing.T) {
	router := newRouter(t, &stubRepository{}, batchProperty())
	body := strings.ReplaceAll(`{"billType":"WATER","dueDate":"__DUE_DATE__","apartments":[{"apartmentId":1,"meterReading":1}]}`, "__DUE_DATE__", futureDueDate())
	recorder := request(t, router, http.MethodPost, "/api/bills/batch", signToken(t, testRoleUser), body)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d body=%s", recorder.Code, recorder.Body.String())
	}
}

func TestBatchUpdateStatus(t *testing.T) {
	repo := &stubRepository{
		updateStatusFn: func(context.Context, []int64, domain.BillStatus) (int, error) { return 2, nil },
	}
	router := newRouter(t, repo, &fakeProperty{})
	admin := signToken(t, testRoleAdmin)

	recorder := request(t, router, http.MethodPost, "/api/bills/batch-update-status", admin, `{"ids":[1,2],"status":"PAID"}`)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), `"updated":2`) {
		t.Fatalf("body = %s", recorder.Body.String())
	}
	if repo.lastStatus != domain.StatusPaid || len(repo.lastStatusIDs) != 2 {
		t.Fatalf("repo status=%s ids=%v", repo.lastStatus, repo.lastStatusIDs)
	}
	if repo.lastStatusConfirmedBy != "tester" {
		t.Fatalf("confirmed by = %q, want JWT subject", repo.lastStatusConfirmedBy)
	}

	for _, body := range []string{
		`{"ids":[1],"status":"PENDING"}`,
		`{"ids":[],"status":"PAID"}`,
		`{"ids":[1],"status":""}`,
	} {
		recorder = request(t, router, http.MethodPost, "/api/bills/batch-update-status", admin, body)
		if recorder.Code != http.StatusBadRequest {
			t.Fatalf("body %s status = %d response=%s", body, recorder.Code, recorder.Body.String())
		}
	}

	repo.updateStatusFn = func(context.Context, []int64, domain.BillStatus) (int, error) {
		return 0, domain.ErrPaidBillImmutable
	}
	recorder = request(t, router, http.MethodPost, "/api/bills/batch-update-status", admin, `{"ids":[1],"status":"UNPAID"}`)
	if recorder.Code != http.StatusConflict {
		t.Fatalf("paid revert status = %d body=%s", recorder.Code, recorder.Body.String())
	}

	recorder = request(t, router, http.MethodPost, "/api/bills/batch-update-status", signToken(t, testRoleUser), `{"ids":[1],"status":"PAID"}`)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("user status = %d", recorder.Code)
	}
}

func TestUtilityOverview(t *testing.T) {
	repo := &stubRepository{}
	router := newRouter(t, repo, batchProperty())
	admin := signToken(t, testRoleAdmin)

	recorder := request(t, router, http.MethodGet, "/api/utility-bills", admin, "")
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	var response struct {
		Apartments           []map[string]any `json:"apartments"`
		WaterFeePerM3        int64            `json:"waterFeePerM3"`
		ElectricityFeePerKWh int64            `json:"electricityFeePerKWh"`
		DefaultDueDate       string           `json:"defaultDueDate"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(response.Apartments) != 2 || response.WaterFeePerM3 != 15000 || response.ElectricityFeePerKWh != 3500 {
		t.Fatalf("response = %+v", response)
	}
	expectedDueDate := platform.FormatDate(platform.DateOnly(time.Now().UTC()).AddDate(0, 0, 10))
	if response.DefaultDueDate != expectedDueDate {
		t.Fatalf("defaultDueDate = %s, want %s", response.DefaultDueDate, expectedDueDate)
	}

	recorder = request(t, router, http.MethodGet, "/api/utility-bills", signToken(t, testRoleUser), "")
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("user status = %d", recorder.Code)
	}
}

func TestUtilityGenerateParsesReadings(t *testing.T) {
	repo := &stubRepository{}
	router := newRouter(t, repo, batchProperty())
	admin := signToken(t, testRoleAdmin)

	body := strings.ReplaceAll(`{"formData":{"water_A0001":"10.5","electricity_A0001":2,"water_A0002":0,"electricity_A0002":""},"dueDate":"__DUE_DATE__"}`, "__DUE_DATE__", futureDueDate())
	recorder := request(t, router, http.MethodPost, "/api/utility-bills/generate", admin, body)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), `"created":2`) {
		t.Fatalf("body = %s", recorder.Body.String())
	}
	if len(repo.lastBatchInputs) != 2 {
		t.Fatalf("plans = %d", len(repo.lastBatchInputs))
	}
	// Keys are sorted: electricity_A0001 comes before water_A0001.
	if repo.lastBatchInputs[0].BillType != domain.TypeElectricity || repo.lastBatchInputs[0].Amount.String() != "7000" {
		t.Fatalf("first plan = %+v", repo.lastBatchInputs[0])
	}
	if repo.lastBatchInputs[1].BillType != domain.TypeWater || repo.lastBatchInputs[1].Amount.String() != "157500" {
		t.Fatalf("second plan = %+v", repo.lastBatchInputs[1])
	}
}

func TestUtilityGenerateRejectsInvalidReadings(t *testing.T) {
	router := newRouter(t, &stubRepository{}, batchProperty())
	admin := signToken(t, testRoleAdmin)

	cases := []string{
		`{"formData":{"water_A9999":1},"dueDate":"__DUE_DATE__"}`,
		`{"formData":{"water_A9999":0},"dueDate":"__DUE_DATE__"}`,
		`{"formData":{"gas_A0001":1},"dueDate":"__DUE_DATE__"}`,
		`{"formData":{"water_A0001":1,"water_ A0001":2},"dueDate":"__DUE_DATE__"}`,
		`{"formData":{"water_A0001":-1},"dueDate":"__DUE_DATE__"}`,
		`{"formData":{"water_A0001":"abc"},"dueDate":"__DUE_DATE__"}`,
		`{"formData":{"water_A0001":1},"dueDate":"2020-01-01"}`,
	}
	for _, rawBody := range cases {
		body := strings.ReplaceAll(rawBody, "__DUE_DATE__", futureDueDate())
		recorder := request(t, router, http.MethodPost, "/api/utility-bills/generate", admin, body)
		if recorder.Code != http.StatusBadRequest {
			t.Fatalf("body %s status = %d response=%s", body, recorder.Code, recorder.Body.String())
		}
	}
}

func TestExportBillsXLSX(t *testing.T) {
	bills := sampleBills()
	repo := &stubRepository{
		listAllFn: func(context.Context) ([]domain.Bill, error) { return bills, nil },
	}
	router := newRouter(t, repo, &fakeProperty{})

	recorder := request(t, router, http.MethodGet, "/api/admin/export/bills", signToken(t, testRoleAdmin), "")
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	if got := recorder.Header().Get("Content-Type"); got != "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet" {
		t.Fatalf("content-type = %q", got)
	}
	if disposition := recorder.Header().Get("Content-Disposition"); !strings.Contains(disposition, "attachment") ||
		!strings.Contains(disposition, "bills.xlsx") {
		t.Fatalf("content-disposition = %q", disposition)
	}

	workbook, err := excelize.OpenReader(bytes.NewReader(recorder.Body.Bytes()))
	if err != nil {
		t.Fatalf("open workbook: %v", err)
	}
	defer func() {
		_ = workbook.Close()
	}()
	rows, err := workbook.GetRows("Bills")
	if err != nil {
		t.Fatalf("get rows: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("rows = %d", len(rows))
	}
	wantHeaders := []string{"id", "apartmentNumber", "billType", "amount", "dueDate", "status", "description", "createdAt"}
	if len(rows[0]) != len(wantHeaders) {
		t.Fatalf("headers = %v", rows[0])
	}
	for index, want := range wantHeaders {
		if rows[0][index] != want {
			t.Fatalf("header %d = %q, want %q", index, rows[0][index], want)
		}
	}
	if rows[1][0] != "1" || rows[1][1] != "A0001" || rows[1][2] != "FIXED_COST" {
		t.Fatalf("first row = %v", rows[1])
	}

	recorder = request(t, router, http.MethodGet, "/api/admin/export/bills", signToken(t, testRoleUser), "")
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("user status = %d", recorder.Code)
	}
}

func TestExportBillsKeepsExactDecimalAmount(t *testing.T) {
	bill := sampleBill()
	bill.Amount = decimal.RequireFromString("123456789012.34")
	repo := &stubRepository{
		listAllFn: func(context.Context) ([]domain.Bill, error) { return []domain.Bill{bill}, nil },
	}
	router := newRouter(t, repo, &fakeProperty{})

	recorder := request(t, router, http.MethodGet, "/api/admin/export/bills", signToken(t, testRoleAdmin), "")
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	workbook, err := excelize.OpenReader(bytes.NewReader(recorder.Body.Bytes()))
	if err != nil {
		t.Fatalf("open workbook: %v", err)
	}
	defer func() {
		_ = workbook.Close()
	}()

	amount, err := workbook.GetCellValue("Bills", "D2")
	if err != nil {
		t.Fatalf("get amount cell: %v", err)
	}
	if amount != "123456789012.34" {
		t.Fatalf("amount = %q, want exact decimal", amount)
	}
	styleID, err := workbook.GetCellStyle("Bills", "D2")
	if err != nil {
		t.Fatalf("get amount style: %v", err)
	}
	style, err := workbook.GetStyle(styleID)
	if err != nil {
		t.Fatalf("load amount style: %v", err)
	}
	if style.NumFmt != 2 {
		t.Fatalf("amount NumFmt = %d, want 2 (0.00)", style.NumFmt)
	}
}

func TestOutboxListAndAck(t *testing.T) {
	payload := []byte(`{"billId":1,"amount":1500000}`)
	repo := &stubRepository{
		pendingOutboxFn: func(_ context.Context, limit int) ([]domain.OutboxEvent, error) {
			return []domain.OutboxEvent{{
				ID:            7,
				AggregateType: "bill",
				AggregateID:   1,
				Type:          "bill.created",
				Payload:       payload,
				CreatedAt:     time.Date(2026, 12, 5, 8, 0, 0, 0, time.UTC),
			}}, nil
		},
	}
	router := newRouterWithInternalToken(t, repo)
	recorder := request(t, router, http.MethodGet, "/internal/v1/outbox", "", "")
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("missing internal token status = %d", recorder.Code)
	}

	recorder = internalRequest(t, router, http.MethodGet, "/internal/v1/outbox?limit=2", "")
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	body := recorder.Body.String()
	for _, want := range []string{`"id":7`, `"aggregateType":"bill"`, `"type":"bill.created"`, `"payload":{"billId":1`, `"createdAt":"2026-12-05T08:00:00"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("body missing %s: %s", want, body)
		}
	}
	if repo.lastOutboxLimit != 2 {
		t.Fatalf("limit = %d", repo.lastOutboxLimit)
	}

	recorder = internalRequest(t, router, http.MethodPost, "/internal/v1/outbox/7/ack", "")
	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), `"acknowledged":true`) {
		t.Fatalf("ack status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if repo.lastAckID != 7 {
		t.Fatalf("ack id = %d", repo.lastAckID)
	}

	recorder = internalRequest(t, router, http.MethodPost, "/internal/v1/outbox/7/ack", "")
	if recorder.Code != http.StatusOK {
		t.Fatalf("repeat ack status = %d", recorder.Code)
	}

	recorder = internalRequest(t, router, http.MethodGet, "/internal/v1/outbox?limit=0", "")
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("limit=0 status = %d", recorder.Code)
	}
}

func newRouterWithInternalToken(t *testing.T, repository *stubRepository) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	return httpapi.NewRouter(httpapi.Dependencies{
		Config: &config.Config{
			QRBaseURL:          "https://qr.randompay.vn/",
			CORSAllowedOrigins: []string{"*"},
			InternalToken:      "internal",
		},
		Logger:     slog.New(slog.NewTextHandler(io.Discard, nil)),
		JWTKey:     []byte(testSecret),
		Property:   &fakeProperty{},
		Repository: repository,
	})
}

func internalRequest(t *testing.T, router http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	request := httptest.NewRequest(method, path, reader)
	request.Header.Set("X-Internal-Token", "internal")
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	return recorder
}
