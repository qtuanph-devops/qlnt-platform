package handler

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

	domain "github.com/qtuanph-devops/qlnt-platform/services/notification/internal/domain"
	"github.com/qtuanph-devops/qlnt-platform/services/notification/internal/http/middleware"
)

func init() {
	gin.SetMode(gin.TestMode)
}

type fakeAdminService struct {
	sendResult      domain.SendManualResult
	sendErr         error
	lastSendInput   domain.SendManualInput
	manual          []domain.ManualNotification
	manualErr       error
	preparedAdmin   string
	preparedUserIDs []int64
	prepareErr      error
	batchResult     domain.BatchResult
	batchErr        error
	batchMessage    string
}

func (f *fakeAdminService) SendManual(_ context.Context, input domain.SendManualInput) (domain.SendManualResult, error) {
	f.lastSendInput = input
	return f.sendResult, f.sendErr
}

func (f *fakeAdminService) ListManual(context.Context) ([]domain.ManualNotification, error) {
	return f.manual, f.manualErr
}

func (f *fakeAdminService) PrepareBatch(_ context.Context, adminUsername string, userIDs []int64) error {
	f.preparedAdmin = adminUsername
	f.preparedUserIDs = append([]int64(nil), userIDs...)
	return f.prepareErr
}

func (f *fakeAdminService) SendBatch(_ context.Context, _ string, message string) (domain.BatchResult, error) {
	f.batchMessage = message
	return f.batchResult, f.batchErr
}

type fakeUserService struct {
	checkResult domain.CheckResult
	checkErr    error
	markAllErr  error
	markReadErr error
	deleteErr   error
}

func (f *fakeUserService) Check(context.Context, string) (domain.CheckResult, error) {
	return f.checkResult, f.checkErr
}

func (f *fakeUserService) MarkAllRead(context.Context, string) error {
	return f.markAllErr
}

func (f *fakeUserService) MarkRead(context.Context, string, int64) error {
	return f.markReadErr
}

func (f *fakeUserService) Delete(context.Context, string, int64) error {
	return f.deleteErr
}

type fakeInternalService struct {
	created bool
	err     error
}

func (f *fakeInternalService) CreateInternal(
	context.Context,
	domain.CreateNotificationInput,
) (domain.Notification, bool, error) {
	return domain.Notification{ID: 9, ResidentID: 1, Message: "hello"}, f.created, f.err
}

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func perform(t *testing.T, method, path, body string, register func(*gin.Engine)) *httptest.ResponseRecorder {
	t.Helper()
	router := gin.New()
	register(router)
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	return recorder
}

func decodeJSON[T any](t *testing.T, recorder *httptest.ResponseRecorder) T {
	t.Helper()
	var target T
	if err := json.Unmarshal(recorder.Body.Bytes(), &target); err != nil {
		t.Fatalf("decode response %q: %v", recorder.Body.String(), err)
	}
	return target
}

func TestAdminSendReturnsCoreCompatibleMessage(t *testing.T) {
	service := &fakeAdminService{sendResult: domain.SendManualResult{ResidentCount: 3}}
	handler := NewAdminHandler(service, testLogger())

	recorder := perform(t, http.MethodPost, "/api/admin/send-noti", `{"residentIds":[1,2,3],"message":"hello"}`,
		func(router *gin.Engine) {
			router.POST("/api/admin/send-noti", handler.Send)
		})

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	body := decodeJSON[struct {
		Success bool   `json:"success"`
		Message string `json:"message"`
	}](t, recorder)
	if !body.Success || body.Message != "Đã gửi thông báo đến 3 cư dân" {
		t.Fatalf("body = %+v", body)
	}
	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(recorder.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("decode envelope: %v", err)
	}
	if len(envelope) != 2 {
		t.Fatalf("success response keys = %v, want exactly success and message", envelope)
	}
	if !reflect.DeepEqual(service.lastSendInput.ResidentIDs, []int64{1, 2, 3}) {
		t.Fatalf("resident ids = %v", service.lastSendInput.ResidentIDs)
	}
}

func TestAdminSendAcceptsUserIDs(t *testing.T) {
	service := &fakeAdminService{sendResult: domain.SendManualResult{ResidentCount: 2}}
	handler := NewAdminHandler(service, testLogger())

	recorder := perform(t, http.MethodPost, "/api/admin/send-noti", `{"userIds":[7,8],"message":"hello"}`,
		func(router *gin.Engine) {
			router.POST("/api/admin/send-noti", handler.Send)
		})

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	if !reflect.DeepEqual(service.lastSendInput.UserIDs, []int64{7, 8}) {
		t.Fatalf("user ids = %v", service.lastSendInput.UserIDs)
	}
	body := decodeJSON[struct {
		Success bool   `json:"success"`
		Message string `json:"message"`
	}](t, recorder)
	if !body.Success || body.Message != "Đã gửi thông báo đến 2 cư dân" {
		t.Fatalf("body = %+v", body)
	}
}

func TestAdminSendReportsSkippedUsers(t *testing.T) {
	service := &fakeAdminService{sendResult: domain.SendManualResult{
		ResidentCount: 1,
		FailedUsers:   map[string]string{"2": "bob", "3": "User ID: 3"},
	}}
	handler := NewAdminHandler(service, testLogger())

	recorder := perform(t, http.MethodPost, "/api/admin/send-noti", `{"userIds":[1,2,3],"message":"hello"}`,
		func(router *gin.Engine) {
			router.POST("/api/admin/send-noti", handler.Send)
		})

	body := decodeJSON[struct {
		Success     bool              `json:"success"`
		Message     string            `json:"message"`
		FailedUsers map[string]string `json:"failedUsers"`
		FailedCount int               `json:"failedCount"`
	}](t, recorder)
	if !body.Success || body.Message != "Đã gửi thông báo đến 1 cư dân" {
		t.Fatalf("body = %+v", body)
	}
	if body.FailedCount != 2 || body.FailedUsers["2"] != "bob" || body.FailedUsers["3"] != "User ID: 3" {
		t.Fatalf("failed = %+v", body)
	}
}

func TestAdminSendReportsFailedResidents(t *testing.T) {
	service := &fakeAdminService{sendResult: domain.SendManualResult{
		ResidentCount:   1,
		FailedResidents: map[string]string{"2": "resident not found"},
	}}
	handler := NewAdminHandler(service, testLogger())

	recorder := perform(t, http.MethodPost, "/api/admin/send-noti", `{"residentIds":[1,2],"message":"hello"}`,
		func(router *gin.Engine) {
			router.POST("/api/admin/send-noti", handler.Send)
		})

	body := decodeJSON[struct {
		Success         bool              `json:"success"`
		Message         string            `json:"message"`
		FailedResidents map[string]string `json:"failedResidents"`
		FailedCount     int               `json:"failedCount"`
	}](t, recorder)
	if !body.Success || body.Message != "Đã gửi thông báo đến 1 cư dân" {
		t.Fatalf("body = %+v", body)
	}
	if body.FailedCount != 1 || body.FailedResidents["2"] != "resident not found" {
		t.Fatalf("failed = %+v", body)
	}
}

func TestAdminBatchErrorsMapExpiredAndChanged(t *testing.T) {
	for _, testCase := range []struct {
		name       string
		err        error
		wantStatus int
		wantBody   string
	}{
		{name: "expired", err: domain.ErrBatchExpired, wantStatus: http.StatusBadRequest, wantBody: "Batch đã hết hạn, vui lòng chọn lại người dùng"},
		{name: "changed", err: domain.ErrBatchChanged, wantStatus: http.StatusConflict, wantBody: "Batch đã thay đổi, vui lòng chọn lại người dùng"},
		{name: "missing", err: domain.ErrBatchNotFound, wantStatus: http.StatusBadRequest, wantBody: "Không có người dùng nào được chọn"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			service := &fakeAdminService{batchErr: testCase.err}
			handler := NewAdminHandler(service, testLogger())
			recorder := perform(t, http.MethodPost, "/api/admin/notifications/batch/send", `{"message":"hello"}`,
				func(router *gin.Engine) {
					router.POST("/api/admin/notifications/batch/send", handler.SendBatch)
				})
			if recorder.Code != testCase.wantStatus {
				t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
			}
			if !strings.Contains(recorder.Body.String(), testCase.wantBody) {
				t.Fatalf("body = %s, want %q", recorder.Body.String(), testCase.wantBody)
			}
		})
	}
}

func TestIdentityFailuresMapToBadGateway(t *testing.T) {
	adminService := &fakeAdminService{sendErr: domain.ErrIdentityUnavailable, batchErr: domain.ErrIdentityUnavailable}
	adminHandler := NewAdminHandler(adminService, testLogger())
	userHandler := NewUserHandler(&fakeUserService{checkErr: domain.ErrIdentityUnavailable}, testLogger())

	for _, testCase := range []struct {
		name     string
		method   string
		path     string
		body     string
		register func(*gin.Engine)
	}{
		{
			name: "send-noti", method: http.MethodPost, path: "/api/admin/send-noti", body: `{"residentIds":[1],"message":"hello"}`,
			register: func(router *gin.Engine) { router.POST("/api/admin/send-noti", adminHandler.Send) },
		},
		{
			name: "batch-send", method: http.MethodPost, path: "/api/admin/notifications/batch/send", body: `{"message":"hello"}`,
			register: func(router *gin.Engine) { router.POST("/api/admin/notifications/batch/send", adminHandler.SendBatch) },
		},
		{
			name: "check", method: http.MethodGet, path: "/api/notifications/check",
			register: func(router *gin.Engine) { router.GET("/api/notifications/check", userHandler.Check) },
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			recorder := perform(t, testCase.method, testCase.path, testCase.body, testCase.register)
			if recorder.Code != http.StatusBadGateway {
				t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
			}
			if !strings.Contains(recorder.Body.String(), "Dịch vụ người dùng không khả dụng") {
				t.Fatalf("body = %s", recorder.Body.String())
			}
		})
	}
}

func TestAdminSendMapsValidationError(t *testing.T) {
	service := &fakeAdminService{sendErr: domain.NewValidationError("Vui lòng chọn ít nhất một cư dân")}
	handler := NewAdminHandler(service, testLogger())

	recorder := perform(t, http.MethodPost, "/api/admin/send-noti", `{"residentIds":[],"message":"hello"}`,
		func(router *gin.Engine) {
			router.POST("/api/admin/send-noti", handler.Send)
		})

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d", recorder.Code)
	}
	body := decodeJSON[map[string]string](t, recorder)
	if body["error"] != "Vui lòng chọn ít nhất một cư dân" {
		t.Fatalf("error = %q", body["error"])
	}
}

func TestAdminListManual(t *testing.T) {
	createdAt := time.Date(2026, 12, 5, 8, 30, 0, 0, time.UTC)
	service := &fakeAdminService{manual: []domain.ManualNotification{{
		ID:          2,
		Message:     "hello",
		ResidentIDs: []int64{4, 5},
		CreatedAt:   createdAt,
	}}}
	handler := NewAdminHandler(service, testLogger())

	recorder := perform(t, http.MethodGet, "/api/admin/notifications/manual", "",
		func(router *gin.Engine) {
			router.GET("/api/admin/notifications/manual", handler.ListManual)
		})

	items := decodeJSON[[]map[string]any](t, recorder)
	if len(items) != 1 {
		t.Fatalf("items = %+v", items)
	}
	if items[0]["createdAt"] != "2026-12-05T08:30:00" {
		t.Fatalf("createdAt = %v", items[0]["createdAt"])
	}
	ids, ok := items[0]["residentIds"].([]any)
	if !ok || len(ids) != 2 {
		t.Fatalf("residentIds = %#v", items[0]["residentIds"])
	}
}

func TestAdminPrepareBatch(t *testing.T) {
	service := &fakeAdminService{}
	handler := NewAdminHandler(service, testLogger())

	recorder := perform(t, http.MethodPost, "/api/admin/notifications/prepare-batch", `[4,5]`,
		func(router *gin.Engine) {
			router.POST("/api/admin/notifications/prepare-batch", func(c *gin.Context) {
				c.Set(middleware.ContextKeySubject, "admin")
				handler.PrepareBatch(c)
			})
		})

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d", recorder.Code)
	}
	if got := recorder.Body.String(); got != "success" {
		t.Fatalf("body = %q", got)
	}
	if service.preparedAdmin != "admin" {
		t.Fatalf("admin = %q", service.preparedAdmin)
	}
	if len(service.preparedUserIDs) != 2 || service.preparedUserIDs[0] != 4 {
		t.Fatalf("user ids = %v", service.preparedUserIDs)
	}
}

func TestAdminSendBatchResponse(t *testing.T) {
	service := &fakeAdminService{batchResult: domain.BatchResult{
		SuccessCount: 2,
		FailedUsers:  map[string]string{"9": "bob"},
	}}
	handler := NewAdminHandler(service, testLogger())

	recorder := perform(t, http.MethodPost, "/api/admin/notifications/batch/send", `{"message":"hello"}`,
		func(router *gin.Engine) {
			router.POST("/api/admin/notifications/batch/send", func(c *gin.Context) {
				c.Set(middleware.ContextKeySubject, "admin")
				handler.SendBatch(c)
			})
		})

	body := decodeJSON[BatchSendResponse](t, recorder)
	if !body.Success || body.SuccessCount != 2 || body.FailedCount != 1 || body.FailedUsers["9"] != "bob" {
		t.Fatalf("body = %+v", body)
	}
	if service.batchMessage != "hello" {
		t.Fatalf("message = %q", service.batchMessage)
	}
}

func TestUserCheckReturnsExactEnvelope(t *testing.T) {
	createdAt := time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)
	linkHeader := "Bill: water"
	linkAPI := "/bills/5/payment"
	service := &fakeUserService{checkResult: domain.CheckResult{
		Unread: []domain.Notification{{
			ID:         1,
			ResidentID: 7,
			Message:    "new",
			LinkHeader: &linkHeader,
			LinkAPI:    &linkAPI,
			CreatedAt:  createdAt,
		}},
		Read:  []domain.Notification{},
		Count: 1,
	}}
	handler := NewUserHandler(service, testLogger())

	recorder := perform(t, http.MethodGet, "/api/notifications/check", "",
		func(router *gin.Engine) {
			router.GET("/api/notifications/check", handler.Check)
		})

	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(recorder.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("decode envelope: %v", err)
	}
	if len(envelope) != 3 {
		t.Fatalf("envelope keys = %v, want exactly 3", envelope)
	}
	for _, key := range []string{"unreadNotifications", "readNotifications", "unreadCount"} {
		if _, ok := envelope[key]; !ok {
			t.Fatalf("missing envelope key %q", key)
		}
	}

	var unread []map[string]json.RawMessage
	if err := json.Unmarshal(envelope["unreadNotifications"], &unread); err != nil {
		t.Fatalf("decode unread: %v", err)
	}
	if len(unread) != 1 {
		t.Fatalf("unread = %+v", unread)
	}
	for _, key := range []string{"id", "residentId", "message", "linkHeader", "linkApi", "read", "createdAt"} {
		if _, ok := unread[0][key]; !ok {
			t.Fatalf("notification missing %q: %v", key, unread[0])
		}
	}
	if _, ok := unread[0]["linkAPI"]; !ok {
		t.Fatalf("notification missing frontend linkAPI alias: %v", unread[0])
	}
	if string(unread[0]["createdAt"]) != `"2026-12-05T09:00:00"` {
		t.Fatalf("createdAt = %s", unread[0]["createdAt"])
	}
}

func TestUserCheckUsesEmptyArraysNotNull(t *testing.T) {
	service := &fakeUserService{checkResult: domain.CheckResult{
		Unread: []domain.Notification{},
		Read:   []domain.Notification{},
	}}
	handler := NewUserHandler(service, testLogger())

	recorder := perform(t, http.MethodGet, "/api/notifications/check", "",
		func(router *gin.Engine) {
			router.GET("/api/notifications/check", handler.Check)
		})

	body := recorder.Body.String()
	if strings.Contains(body, "null") {
		t.Fatalf("body contains null: %s", body)
	}
	if !strings.Contains(body, `"unreadNotifications":[]`) || !strings.Contains(body, `"readNotifications":[]`) {
		t.Fatalf("body = %s", body)
	}
}

func TestUserMarkAndDeleteErrors(t *testing.T) {
	service := &fakeUserService{markReadErr: domain.ErrNotFound, deleteErr: domain.ErrNotFound}
	handler := NewUserHandler(service, testLogger())

	router := gin.New()
	router.PUT("/api/notifications/mark-as-read/:id", handler.MarkRead)
	router.DELETE("/api/notifications/delete/:id", handler.Delete)

	for _, testCase := range []struct{ method, path string }{
		{http.MethodPut, "/api/notifications/mark-as-read/4"},
		{http.MethodDelete, "/api/notifications/delete/4"},
	} {
		request := httptest.NewRequest(testCase.method, testCase.path, nil)
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, request)
		if recorder.Code != http.StatusNotFound {
			t.Fatalf("%s %s status = %d", testCase.method, testCase.path, recorder.Code)
		}
	}
}

func TestUserMarkAllReadAndDeleteSucceed(t *testing.T) {
	handler := NewUserHandler(&fakeUserService{}, testLogger())
	router := gin.New()
	router.POST("/api/notifications/mark-as-read", handler.MarkAllRead)
	router.PUT("/api/notifications/mark-as-read/:id", handler.MarkRead)
	router.DELETE("/api/notifications/delete/:id", handler.Delete)

	for _, testCase := range []struct{ method, path string }{
		{http.MethodPost, "/api/notifications/mark-as-read"},
		{http.MethodPut, "/api/notifications/mark-as-read/4"},
		{http.MethodDelete, "/api/notifications/delete/4"},
	} {
		request := httptest.NewRequest(testCase.method, testCase.path, nil)
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, request)
		if recorder.Code != http.StatusOK {
			t.Fatalf("%s %s status = %d, body = %s", testCase.method, testCase.path, recorder.Code, recorder.Body.String())
		}
	}
}

func TestInternalCreateReturns201And200(t *testing.T) {
	for _, testCase := range []struct {
		name       string
		created    bool
		wantStatus int
	}{
		{name: "created", created: true, wantStatus: http.StatusCreated},
		{name: "replay", created: false, wantStatus: http.StatusOK},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			service := &fakeInternalService{created: testCase.created}
			handler := NewInternalHandler(service, testLogger())
			recorder := perform(t, http.MethodPost, "/internal/v1/notifications",
				`{"residentId":1,"message":"hello","linkHeader":"h","linkAPI":"/x","sourceEventId":"10:1"}`,
				func(router *gin.Engine) {
					router.POST("/internal/v1/notifications", handler.Create)
				})
			if recorder.Code != testCase.wantStatus {
				t.Fatalf("status = %d, want %d", recorder.Code, testCase.wantStatus)
			}
		})
	}
}

func TestInternalCreateRejectsInvalidBody(t *testing.T) {
	handler := NewInternalHandler(&fakeInternalService{}, testLogger())
	recorder := perform(t, http.MethodPost, "/internal/v1/notifications", `{`,
		func(router *gin.Engine) {
			router.POST("/internal/v1/notifications", handler.Create)
		})
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d", recorder.Code)
	}
}

func TestInternalCreateMapsStoreErrorTo500(t *testing.T) {
	handler := NewInternalHandler(&fakeInternalService{err: errors.New("boom")}, testLogger())
	recorder := perform(t, http.MethodPost, "/internal/v1/notifications",
		`{"residentId":1,"message":"hello","sourceEventId":"10:1"}`,
		func(router *gin.Engine) {
			router.POST("/internal/v1/notifications", handler.Create)
		})
	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d", recorder.Code)
	}
}

func TestAdminBatchNotifyUsers(t *testing.T) {
	service := &fakeAdminService{
		sendResult: domain.SendManualResult{
			ResidentCount: 2,
			FailedUsers:   map[string]string{"99": "user not found"},
		},
	}
	handler := NewAdminHandler(service, testLogger())

	recorder := perform(t, http.MethodPost, "/api/admin/users/batch/notify", `{"ids":[7,8,99],"message":"Maintenance"}`,
		func(router *gin.Engine) {
			router.POST("/api/admin/users/batch/notify", handler.BatchNotifyUsers)
		})

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	if !reflect.DeepEqual(service.lastSendInput.UserIDs, []int64{7, 8, 99}) {
		t.Fatalf("userIDs = %v, want [7 8 99]", service.lastSendInput.UserIDs)
	}
	if service.lastSendInput.Message != "Maintenance" {
		t.Fatalf("message = %q, want Maintenance", service.lastSendInput.Message)
	}
	body := decodeJSON[struct {
		Success       bool              `json:"success"`
		NotifiedCount int               `json:"notifiedCount"`
		FailedCount   int               `json:"failedCount"`
		FailedUsers   map[string]string `json:"failedUsers"`
	}](t, recorder)
	if !body.Success || body.NotifiedCount != 2 || body.FailedCount != 1 || body.FailedUsers["99"] != "user not found" {
		t.Fatalf("unexpected body: %+v", body)
	}

	invalidRec := perform(t, http.MethodPost, "/api/admin/users/batch/notify", `{`,
		func(router *gin.Engine) {
			router.POST("/api/admin/users/batch/notify", handler.BatchNotifyUsers)
		})
	if invalidRec.Code != http.StatusBadRequest {
		t.Fatalf("invalid json status = %d, want 400", invalidRec.Code)
	}
}
