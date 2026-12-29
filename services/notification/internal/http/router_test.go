package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/qtuanph-devops/qlnt-platform/services/notification/internal/config"
	domain "github.com/qtuanph-devops/qlnt-platform/services/notification/internal/domain"
	"github.com/qtuanph-devops/qlnt-platform/services/notification/internal/jwtutil"
)

const (
	testInternalToken = "internal-secret"
	testAdminToken    = "admin-token"
)

func init() {
	gin.SetMode(gin.TestMode)
}

type stubService struct{}

func (s *stubService) SendManual(context.Context, domain.SendManualInput) (domain.SendManualResult, error) {
	return domain.SendManualResult{ResidentCount: 1}, nil
}

func (s *stubService) ListManual(context.Context) ([]domain.ManualNotification, error) {
	return []domain.ManualNotification{}, nil
}

func (s *stubService) PrepareBatch(context.Context, string, []int64) error { return nil }

func (s *stubService) SendBatch(context.Context, string, string) (domain.BatchResult, error) {
	return domain.BatchResult{SuccessCount: 1, FailedUsers: map[string]string{}}, nil
}

func (s *stubService) Check(context.Context, string) (domain.CheckResult, error) {
	return domain.CheckResult{Unread: []domain.Notification{}, Read: []domain.Notification{}}, nil
}

func (s *stubService) MarkAllRead(context.Context, string) error { return nil }

func (s *stubService) MarkRead(context.Context, string, int64) error { return nil }

func (s *stubService) Delete(context.Context, string, int64) error { return nil }

func (s *stubService) CreateInternal(
	context.Context,
	domain.CreateNotificationInput,
) (domain.Notification, bool, error) {
	return domain.Notification{ID: 1, ResidentID: 1, Message: "hello"}, true, nil
}

func testRouter(t *testing.T, readyErr error) (*gin.Engine, []byte) {
	t.Helper()
	key := []byte("0123456789abcdef0123456789abcdef")
	service := &stubService{}
	router := NewRouter(Dependencies{
		Config: &config.Config{
			CORSAllowedOrigins: []string{"http://localhost:3000"},
			InternalToken:      testInternalToken,
		},
		Logger:   slog.New(slog.NewTextHandler(io.Discard, nil)),
		JWTKey:   key,
		Admin:    service,
		User:     service,
		Internal: service,
		Ready: func(context.Context) error {
			return readyErr
		},
	})
	return router, key
}

func signedToken(t *testing.T, key []byte, subject, role string) string {
	t.Helper()
	token, err := jwtutil.Generate(subject, role, key, time.Hour)
	if err != nil {
		t.Fatalf("generate token: %v", err)
	}
	return token
}

func doRequest(router *gin.Engine, method, path, body, token, internalToken string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	if internalToken != "" {
		request.Header.Set("X-Internal-Token", internalToken)
	}
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	return recorder
}

func TestRoutesRegistered(t *testing.T) {
	router, _ := testRouter(t, nil)
	want := map[string]bool{
		"POST /api/admin/send-noti":                   false,
		"GET /api/admin/notifications/manual":         false,
		"POST /api/admin/notifications/prepare-batch": false,
		"POST /api/admin/notifications/batch/send":    false,
		"POST /api/admin/users/batch/notify":          false,
		"GET /api/notifications/check":                false,
		"POST /api/notifications/mark-as-read":        false,
		"PUT /api/notifications/mark-as-read/:id":     false,
		"DELETE /api/notifications/delete/:id":        false,
		"POST /internal/v1/notifications":             false,
		"GET /healthz":                                false,
		"GET /readyz":                                 false,
	}
	for _, route := range router.Routes() {
		key := route.Method + " " + route.Path
		if _, ok := want[key]; ok {
			want[key] = true
		}
	}
	for key, found := range want {
		if !found {
			t.Fatalf("route %s is not registered", key)
		}
	}
}

func TestAdminRoutesRequireAdminRole(t *testing.T) {
	router, key := testRouter(t, nil)
	adminToken := signedToken(t, key, "admin", jwtutil.RoleAdmin)
	userToken := signedToken(t, key, "alice", jwtutil.RoleUser)

	if recorder := doRequest(router, http.MethodPost, "/api/admin/send-noti",
		`{"residentIds":[1],"message":"hello"}`, "", ""); recorder.Code != http.StatusUnauthorized {
		t.Fatalf("no token status = %d", recorder.Code)
	}
	if recorder := doRequest(router, http.MethodPost, "/api/admin/send-noti",
		`{"residentIds":[1],"message":"hello"}`, userToken, ""); recorder.Code != http.StatusForbidden {
		t.Fatalf("user token status = %d", recorder.Code)
	}
	if recorder := doRequest(router, http.MethodPost, "/api/admin/send-noti",
		`{"residentIds":[1],"message":"hello"}`, adminToken, ""); recorder.Code != http.StatusOK {
		t.Fatalf("admin token status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
}

func TestAllAdminRoutesEnforceRoleMatrix(t *testing.T) {
	router, key := testRouter(t, nil)
	adminToken := signedToken(t, key, "admin", jwtutil.RoleAdmin)
	userToken := signedToken(t, key, "alice", jwtutil.RoleUser)

	cases := []struct {
		name   string
		method string
		path   string
		body   string
	}{
		{name: "send-noti", method: http.MethodPost, path: "/api/admin/send-noti", body: `{"residentIds":[1],"message":"hello"}`},
		{name: "manual-list", method: http.MethodGet, path: "/api/admin/notifications/manual"},
		{name: "prepare-batch", method: http.MethodPost, path: "/api/admin/notifications/prepare-batch", body: `[1]`},
		{name: "batch-send", method: http.MethodPost, path: "/api/admin/notifications/batch/send", body: `{"message":"hello"}`},
		{name: "users-batch-notify", method: http.MethodPost, path: "/api/admin/users/batch/notify", body: `{"ids":[1,2],"message":"hello"}`},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if recorder := doRequest(router, testCase.method, testCase.path, testCase.body, "", ""); recorder.Code != http.StatusUnauthorized {
				t.Fatalf("no token status = %d, body = %s", recorder.Code, recorder.Body.String())
			}
			if recorder := doRequest(router, testCase.method, testCase.path, testCase.body, userToken, ""); recorder.Code != http.StatusForbidden {
				t.Fatalf("user status = %d, body = %s", recorder.Code, recorder.Body.String())
			}
			if recorder := doRequest(router, testCase.method, testCase.path, testCase.body, adminToken, ""); recorder.Code != http.StatusOK {
				t.Fatalf("admin status = %d, body = %s", recorder.Code, recorder.Body.String())
			}
		})
	}
}

func TestUserNotificationRoutesRequireAuthentication(t *testing.T) {
	router, _ := testRouter(t, nil)
	cases := []struct {
		method string
		path   string
	}{
		{method: http.MethodGet, path: "/api/notifications/check"},
		{method: http.MethodPost, path: "/api/notifications/mark-as-read"},
		{method: http.MethodPut, path: "/api/notifications/mark-as-read/1"},
		{method: http.MethodDelete, path: "/api/notifications/delete/1"},
	}
	for _, testCase := range cases {
		recorder := doRequest(router, testCase.method, testCase.path, "", "", "")
		if recorder.Code != http.StatusUnauthorized {
			t.Fatalf("%s %s status = %d", testCase.method, testCase.path, recorder.Code)
		}
	}
}

func TestUserCheckRequiresAuthentication(t *testing.T) {
	router, key := testRouter(t, nil)
	userToken := signedToken(t, key, "alice", jwtutil.RoleUser)

	if recorder := doRequest(router, http.MethodGet, "/api/notifications/check", "", "", ""); recorder.Code != http.StatusUnauthorized {
		t.Fatalf("no token status = %d", recorder.Code)
	}
	recorder := doRequest(router, http.MethodGet, "/api/notifications/check", "", userToken, "")
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d", recorder.Code)
	}
	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(recorder.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(envelope) != 3 {
		t.Fatalf("envelope keys = %v", envelope)
	}
}

func TestInternalCreateRequiresInternalToken(t *testing.T) {
	router, _ := testRouter(t, nil)
	body := `{"residentId":1,"message":"hello","sourceEventId":"10:1"}`

	if recorder := doRequest(router, http.MethodPost, "/internal/v1/notifications", body, "", ""); recorder.Code != http.StatusUnauthorized {
		t.Fatalf("missing token status = %d", recorder.Code)
	}
	if recorder := doRequest(router, http.MethodPost, "/internal/v1/notifications", body, "", "wrong"); recorder.Code != http.StatusUnauthorized {
		t.Fatalf("wrong token status = %d", recorder.Code)
	}
	if recorder := doRequest(router, http.MethodPost, "/internal/v1/notifications", body, "", testInternalToken); recorder.Code != http.StatusCreated {
		t.Fatalf("valid token status = %d", recorder.Code)
	}
}

func TestReadiness(t *testing.T) {
	router, _ := testRouter(t, nil)
	if recorder := doRequest(router, http.MethodGet, "/readyz", "", "", ""); recorder.Code != http.StatusOK {
		t.Fatalf("ready status = %d", recorder.Code)
	}

	router, _ = testRouter(t, errors.New("database down"))
	if recorder := doRequest(router, http.MethodGet, "/readyz", "", "", ""); recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("not ready status = %d", recorder.Code)
	}
}
