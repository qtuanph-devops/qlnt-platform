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

	"github.com/qtuanph-devops/qlnt-platform/services/billing/internal/config"
	domain "github.com/qtuanph-devops/qlnt-platform/services/billing/internal/domain"
	httpapi "github.com/qtuanph-devops/qlnt-platform/services/billing/internal/http"
)

func TestProcessPayment(t *testing.T) {
	userToken := signToken(t, testRoleUser)
	adminToken := signToken(t, testRoleAdmin)

	t.Run("user payment marks bill paid", func(t *testing.T) {
		paidBill := sampleBill()
		paidBill.ID = 7
		paidBill.Status = domain.StatusPaid
		repo := &stubRepository{
			markPaidFn: func(_ context.Context, id int64) (*domain.Bill, error) {
				if id != 7 {
					t.Fatalf("id = %d, want 7", id)
				}
				return &paidBill, nil
			},
		}
		router := httpapi.NewRouter(httpapi.Dependencies{
			Config: &config.Config{
				QRBaseURL:          "https://qr.randompay.vn/",
				CORSAllowedOrigins: []string{"*"},
				InternalToken:      "internal",
			},
			Logger:     slog.New(slog.NewTextHandler(io.Discard, nil)),
			JWTKey:     []byte(testSecret),
			Property:   &fakeProperty{},
			Repository: repo,
		})
		rec := request(t, router, http.MethodPost, "/api/payments/process", userToken, `{"billId":7,"paymentMethod":"QR"}`)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
		}
		var body struct {
			Success bool `json:"success"`
			Bill    struct {
				ID     int64  `json:"id"`
				Status string `json:"status"`
				Paid   bool   `json:"paid"`
			} `json:"bill"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if !body.Success || body.Bill.ID != 7 || !body.Bill.Paid {
			t.Fatalf("unexpected body: %+v", body)
		}
	})

	t.Run("admin payment confirms via ledger", func(t *testing.T) {
		paidBill := sampleBill()
		paidBill.ID = 9
		paidBill.Status = domain.StatusPaid
		repo := &stubRepository{
			confirmFn: func(_ context.Context, input domain.ManualPaymentInput) (*domain.Bill, error) {
				return &paidBill, nil
			},
		}
		router := httpapi.NewRouter(httpapi.Dependencies{
			Config: &config.Config{
				QRBaseURL:          "https://qr.randompay.vn/",
				CORSAllowedOrigins: []string{"*"},
				InternalToken:      "internal",
			},
			Logger:     slog.New(slog.NewTextHandler(io.Discard, nil)),
			JWTKey:     []byte(testSecret),
			Property:   &fakeProperty{},
			Repository: repo,
		})
		rec := request(t, router, http.MethodPost, "/api/payments/process", adminToken, `{"id":9,"reference":"pay-ref-9"}`)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
		}
		if repo.lastConfirmInput.BillID != 9 || repo.lastConfirmInput.RequestID != "pay-ref-9" {
			t.Fatalf("confirm input = %+v", repo.lastConfirmInput)
		}
	})

	t.Run("invalid billId returns 400", func(t *testing.T) {
		router := newRouter(t, &stubRepository{}, &fakeProperty{})
		rec := request(t, router, http.MethodPost, "/api/payments/process", userToken, `{"billId":0}`)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400", rec.Code)
		}
	})

	t.Run("not found returns 404", func(t *testing.T) {
		repo := &stubRepository{
			markPaidFn: func(context.Context, int64) (*domain.Bill, error) {
				return nil, domain.ErrNotFound
			},
		}
		router := httpapi.NewRouter(httpapi.Dependencies{
			Config: &config.Config{
				QRBaseURL:          "https://qr.randompay.vn/",
				CORSAllowedOrigins: []string{"*"},
				InternalToken:      "internal",
			},
			Logger:     slog.New(slog.NewTextHandler(io.Discard, nil)),
			JWTKey:     []byte(testSecret),
			Property:   &fakeProperty{},
			Repository: repo,
		})
		rec := request(t, router, http.MethodPost, "/api/payments/process", userToken, `{"billId":999}`)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want 404", rec.Code)
		}
	})

	t.Run("already paid returns 409", func(t *testing.T) {
		repo := &stubRepository{
			confirmFn: func(context.Context, domain.ManualPaymentInput) (*domain.Bill, error) {
				return nil, domain.ErrAlreadyPaid
			},
		}
		router := httpapi.NewRouter(httpapi.Dependencies{
			Config: &config.Config{
				QRBaseURL:          "https://qr.randompay.vn/",
				CORSAllowedOrigins: []string{"*"},
				InternalToken:      "internal",
			},
			Logger:     slog.New(slog.NewTextHandler(io.Discard, nil)),
			JWTKey:     []byte(testSecret),
			Property:   &fakeProperty{},
			Repository: repo,
		})
		rec := request(t, router, http.MethodPost, "/api/payments/process", adminToken, `{"billId":7}`)
		if rec.Code != http.StatusConflict {
			t.Fatalf("status = %d, want 409", rec.Code)
		}
	})

	t.Run("unauthenticated returns 401", func(t *testing.T) {
		router := newRouter(t, &stubRepository{}, &fakeProperty{})
		rec := request(t, router, http.MethodPost, "/api/payments/process", "", `{"billId":7}`)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want 401", rec.Code)
		}
	})
}

func TestInternalListAllBills(t *testing.T) {
	repo := &stubRepository{
		listAllFn: func(context.Context) ([]domain.Bill, error) {
			return sampleBills(), nil
		},
	}
	router := httpapi.NewRouter(httpapi.Dependencies{
		Config: &config.Config{
			QRBaseURL:          "https://qr.randompay.vn/",
			CORSAllowedOrigins: []string{"*"},
			InternalToken:      "internal",
		},
		Logger:     slog.New(slog.NewTextHandler(io.Discard, nil)),
		JWTKey:     []byte(testSecret),
		Property:   &fakeProperty{},
		Repository: repo,
	})

	reqMissing := httptest.NewRequest(http.MethodGet, "/internal/v1/bills/all", nil)
	recMissing := httptest.NewRecorder()
	router.ServeHTTP(recMissing, reqMissing)
	if recMissing.Code != http.StatusUnauthorized {
		t.Fatalf("missing token status = %d, want 401", recMissing.Code)
	}

	req := httptest.NewRequest(http.MethodGet, "/internal/v1/bills/all", nil)
	req.Header.Set("X-Internal-Token", "internal")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"apartmentNumber":"A0001"`) {
		t.Fatalf("body = %s", rec.Body.String())
	}
}
