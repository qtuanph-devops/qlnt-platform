package handler_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	domain "github.com/qtuanph-devops/qlnt-platform/services/billing/internal/domain"
)

func TestDeleteBillWithPaymentsReturnsConflict(t *testing.T) {
	repo := &stubRepository{
		deleteFn: func(context.Context, int64) error { return domain.ErrHasPayments },
	}
	router := newRouter(t, repo, &fakeProperty{})
	admin := signToken(t, testRoleAdmin)

	for _, path := range []string{"/api/bills/1", "/api/admin/bills/1"} {
		recorder := request(t, router, http.MethodDelete, path, admin, "")
		if recorder.Code != http.StatusConflict {
			t.Fatalf("%s status = %d body=%s", path, recorder.Code, recorder.Body.String())
		}
		if !strings.Contains(recorder.Body.String(), "thanh toán") {
			t.Fatalf("%s body = %s", path, recorder.Body.String())
		}
	}
}

func TestDeletePaidBillWithoutLedgerReturnsConflict(t *testing.T) {
	repo := &stubRepository{
		deleteFn: func(context.Context, int64) error { return domain.ErrPaidBillCannotDelete },
	}
	router := newRouter(t, repo, &fakeProperty{})
	admin := signToken(t, testRoleAdmin)

	for _, path := range []string{"/api/bills/1", "/api/admin/bills/1"} {
		recorder := request(t, router, http.MethodDelete, path, admin, "")
		if recorder.Code != http.StatusConflict {
			t.Fatalf("%s status = %d body=%s", path, recorder.Code, recorder.Body.String())
		}
		if !strings.Contains(strings.ToLower(recorder.Body.String()), "delete") &&
			!strings.Contains(recorder.Body.String(), "xóa") {
			t.Fatalf("%s body = %s", path, recorder.Body.String())
		}
	}
}

func TestEditPaidBillReturnsConflict(t *testing.T) {
	repo := &stubRepository{
		updateFn: func(context.Context, int64, domain.UpdateBillInput) (*domain.Bill, error) {
			return nil, domain.ErrPaidBillImmutable
		},
	}
	router := newRouter(t, repo, batchProperty())
	body := strings.ReplaceAll(
		`{"apartmentNumber":"A0001","billType":"OTHER","description":"x","amount":5000,"dueDate":"__DUE_DATE__"}`,
		"__DUE_DATE__",
		futureDueDate(),
	)
	recorder := request(t, router, http.MethodPut, "/api/admin/bills/edit/1", signToken(t, testRoleAdmin), body)
	if recorder.Code != http.StatusConflict {
		t.Fatalf("status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), "Không thể thay đổi hóa đơn đã thanh toán") {
		t.Fatalf("body = %s", recorder.Body.String())
	}
}

func TestRequestIDLengthValidation(t *testing.T) {
	router := newRouterWithInternalToken(t, &stubRepository{})
	longRequestID := strings.Repeat("a", 129)

	firstOccupancy := `{"apartmentNumber":"A0001","requestId":"` + longRequestID + `"}`
	recorder := internalRequest(t, router, http.MethodPost, "/internal/v1/bills/first-occupancy", firstOccupancy)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("first-occupancy status = %d body=%s", recorder.Code, recorder.Body.String())
	}

	manualPayment := `{"requestId":"` + longRequestID + `"}`
	recorder = internalRequest(t, router, http.MethodPost, "/internal/v1/bills/1/payments/manual", manualPayment)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("manual-payment status = %d body=%s", recorder.Code, recorder.Body.String())
	}

	request := httptest.NewRequest(http.MethodPost, "/api/admin/bills/1/confirm-payment", nil)
	request.Header.Set("Authorization", "Bearer "+signToken(t, testRoleAdmin))
	request.Header.Set("Idempotency-Key", longRequestID)
	recorder = httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("confirm-payment status = %d body=%s", recorder.Code, recorder.Body.String())
	}
}
