package router_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/xuri/excelize/v2"

	"github.com/qtuanph-devops/qlnt-platform/services/reporting/internal/client"
	"github.com/qtuanph-devops/qlnt-platform/services/reporting/internal/config"
	"github.com/qtuanph-devops/qlnt-platform/services/reporting/internal/http/router"
	"github.com/qtuanph-devops/qlnt-platform/services/reporting/internal/jwtutil"
	"github.com/qtuanph-devops/qlnt-platform/services/reporting/internal/service"
)

var testJWTKey = []byte("0123456789abcdef0123456789abcdef")

type stubReporting struct {
	revenue    *service.RevenueReport
	apartments *service.ApartmentReport
	overview   *service.OverviewReport
	bills      []service.BillRecord
	aptRows    []service.ApartmentRecord
	userRows   []service.UserExportRow
	err        error
}

func (s *stubReporting) RevenueReport(context.Context, string, string, string) (*service.RevenueReport, error) {
	return s.revenue, s.err
}
func (s *stubReporting) ApartmentReport(context.Context) (*service.ApartmentReport, error) {
	return s.apartments, s.err
}
func (s *stubReporting) OverviewReport(context.Context) (*service.OverviewReport, error) {
	return s.overview, s.err
}
func (s *stubReporting) ListBillsForExport(context.Context) ([]service.BillRecord, error) {
	return s.bills, s.err
}
func (s *stubReporting) ListApartmentsForExport(context.Context) ([]service.ApartmentRecord, error) {
	return s.aptRows, s.err
}
func (s *stubReporting) ListUsersForExport(context.Context) ([]service.UserExportRow, error) {
	return s.userRows, s.err
}

func newTestRouter(svc *stubReporting) *gin.Engine {
	gin.SetMode(gin.TestMode)
	return router.New(router.Dependencies{
		Config:  &config.Config{CORSAllowedOrigins: []string{"http://localhost:3000"}},
		Service: svc,
		JWTKey:  testJWTKey,
		Logger:  slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
}

func TestHealthAndAuthMatrix(t *testing.T) {
	svc := &stubReporting{
		revenue:    &service.RevenueReport{GroupBy: "month", TotalAmount: "0.00", PaidAmount: "0.00", UnpaidAmount: "0.00", OverdueAmount: "0.00"},
		apartments: &service.ApartmentReport{ByStatus: map[string]int{}, ByType: map[string]int{}, ByFloor: []service.FloorSummary{}},
		overview:   &service.OverviewReport{},
	}
	engine := newTestRouter(svc)

	for _, probe := range []string{"/healthz", "/readyz"} {
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, probe, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status = %d, want 200", probe, rec.Code)
		}
	}

	userToken, _ := jwtutil.Generate("bob", jwtutil.RoleUser, testJWTKey, time.Hour)
	adminToken, _ := jwtutil.Generate("admin", jwtutil.RoleAdmin, testJWTKey, time.Hour)

	paths := []string{
		"/api/reports/revenue",
		"/api/reports/apartments",
		"/api/reports/overview",
		"/api/admin/export/bills",
		"/api/export/apartments",
		"/api/export/users",
	}
	for _, p := range paths {
		recNoAuth := httptest.NewRecorder()
		engine.ServeHTTP(recNoAuth, httptest.NewRequest(http.MethodGet, p, nil))
		if recNoAuth.Code != http.StatusUnauthorized {
			t.Fatalf("%s without token status = %d, want 401", p, recNoAuth.Code)
		}

		reqUser := httptest.NewRequest(http.MethodGet, p, nil)
		reqUser.Header.Set("Authorization", "Bearer "+userToken)
		recUser := httptest.NewRecorder()
		engine.ServeHTTP(recUser, reqUser)
		if recUser.Code != http.StatusForbidden {
			t.Fatalf("%s user status = %d, want 403", p, recUser.Code)
		}

		reqAdmin := httptest.NewRequest(http.MethodGet, p, nil)
		reqAdmin.Header.Set("Authorization", "Bearer "+adminToken)
		recAdmin := httptest.NewRecorder()
		engine.ServeHTTP(recAdmin, reqAdmin)
		if recAdmin.Code != http.StatusOK {
			t.Fatalf("%s admin status = %d, body = %s", p, recAdmin.Code, recAdmin.Body.String())
		}
	}
}

func TestExportsReturnValidXLSXAndErrorMapping(t *testing.T) {
	adminToken, _ := jwtutil.Generate("admin", jwtutil.RoleAdmin, testJWTKey, time.Hour)

	svc := &stubReporting{
		bills:    []service.BillRecord{{ID: 1, ApartmentNumber: "A0001", BillType: "WATER", Amount: json.Number("1000"), Status: "PAID", CreatedAt: "2026-12-01T00:00:00"}},
		aptRows:  []service.ApartmentRecord{{ID: 2, ApartmentNumber: "A0002", RoomNumber: "102"}},
		userRows: []service.UserExportRow{{ID: 3, Name: "alice", FullName: "Alice", Email: "a@b.c", Role: "USER", Activation: true}},
	}
	engine := newTestRouter(svc)

	for _, tc := range []struct {
		path      string
		sheetName string
	}{
		{path: "/api/admin/export/bills", sheetName: "Bills"},
		{path: "/api/export/apartments", sheetName: "Apartments"},
		{path: "/api/export/users", sheetName: "Users"},
	} {
		req := httptest.NewRequest(http.MethodGet, tc.path, nil)
		req.Header.Set("Authorization", "Bearer "+adminToken)
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status = %d", tc.path, rec.Code)
		}
		f, err := excelize.OpenReader(bytes.NewReader(rec.Body.Bytes()))
		if err != nil {
			t.Fatalf("%s OpenReader error = %v", tc.path, err)
		}
		if idx, err := f.GetSheetIndex(tc.sheetName); err != nil || idx < 0 {
			t.Fatalf("%s missing sheet %s (err=%v)", tc.path, tc.sheetName, err)
		}
		_ = f.Close()
	}

	svc.err = service.ErrInvalidInput
	reqBad := httptest.NewRequest(http.MethodGet, "/api/reports/revenue?groupBy=invalid", nil)
	reqBad.Header.Set("Authorization", "Bearer "+adminToken)
	recBad := httptest.NewRecorder()
	engine.ServeHTTP(recBad, reqBad)
	if recBad.Code != http.StatusBadRequest {
		t.Fatalf("invalid input status = %d, want 400", recBad.Code)
	}

	svc.err = errors.Join(client.ErrUpstream, errors.New("connection refused"))
	reqUp := httptest.NewRequest(http.MethodGet, "/api/reports/apartments", nil)
	reqUp.Header.Set("Authorization", "Bearer "+adminToken)
	recUp := httptest.NewRecorder()
	engine.ServeHTTP(recUp, reqUp)
	if recUp.Code != http.StatusBadGateway {
		t.Fatalf("upstream error status = %d, want 502", recUp.Code)
	}
}
