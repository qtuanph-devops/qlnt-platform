package httpapi_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"

	"github.com/qtuanph-devops/qlnt-platform/services/identity/internal/config"
	identity "github.com/qtuanph-devops/qlnt-platform/services/identity/internal/domain"
	httpapi "github.com/qtuanph-devops/qlnt-platform/services/identity/internal/http"
	"github.com/qtuanph-devops/qlnt-platform/services/identity/internal/http/handler"
)

const (
	testSecret        = "0123456789abcdef0123456789abcdef"
	testInternalToken = "internal-token"
	testRoleAdmin     = "ROLE_ADMIN"
	testRoleUser      = "ROLE_USER"
)

type fakeAuthService struct {
	handler.AuthService
	loginFn   func(context.Context, string, string) (string, error)
	startFn   func(context.Context, identity.RegistrationInput) (string, error)
	sendFn    func(context.Context, string) error
	verifyFn  func(context.Context, string, string) error
	resendFn  func(context.Context, string) error
	forgotFn  func(context.Context, string) error
	resetFn   func(context.Context, identity.ResetPasswordInput) error
	lastLogin string
	lastRegID string
}

func (f *fakeAuthService) Login(ctx context.Context, username, password string) (string, error) {
	f.lastLogin = username
	if f.loginFn != nil {
		return f.loginFn(ctx, username, password)
	}
	return "", identity.ErrInvalidCredentials
}

func (f *fakeAuthService) StartRegistration(ctx context.Context, input identity.RegistrationInput) (string, error) {
	if f.startFn != nil {
		return f.startFn(ctx, input)
	}
	return "", errors.New("not implemented")
}

func (f *fakeAuthService) SendRegistrationOTP(ctx context.Context, id string) error {
	f.lastRegID = id
	if f.sendFn != nil {
		return f.sendFn(ctx, id)
	}
	return errors.New("not implemented")
}

func (f *fakeAuthService) VerifyRegistrationOTP(ctx context.Context, id, otp string) error {
	f.lastRegID = id
	if f.verifyFn != nil {
		return f.verifyFn(ctx, id, otp)
	}
	return errors.New("not implemented")
}

func (f *fakeAuthService) ResendRegistrationOTP(ctx context.Context, id string) error {
	f.lastRegID = id
	if f.resendFn != nil {
		return f.resendFn(ctx, id)
	}
	return errors.New("not implemented")
}

func (f *fakeAuthService) ForgotPassword(ctx context.Context, username string) error {
	if f.forgotFn != nil {
		return f.forgotFn(ctx, username)
	}
	return nil
}

func (f *fakeAuthService) ResetPassword(ctx context.Context, input identity.ResetPasswordInput) error {
	if f.resetFn != nil {
		return f.resetFn(ctx, input)
	}
	return errors.New("not implemented")
}

type fakeUserService struct {
	handler.UserService
	getFn      func(context.Context, string) (*identity.Account, error)
	changeFn   func(context.Context, string, identity.ChangePasswordInput) error
	lastChange identity.ChangePasswordInput
}

func (f *fakeUserService) GetAccountByUsername(ctx context.Context, name string) (*identity.Account, error) {
	if f.getFn != nil {
		return f.getFn(ctx, name)
	}
	return nil, identity.ErrNotFound
}

func (f *fakeUserService) ChangePassword(ctx context.Context, subject string, input identity.ChangePasswordInput) error {
	f.lastChange = input
	if f.changeFn != nil {
		return f.changeFn(ctx, subject, input)
	}
	return nil
}

type fakeAdminService struct {
	handler.AdminService
	listFn     func(context.Context, string) ([]identity.UserSummary, error)
	getIDFn    func(context.Context, int64) (*identity.Account, error)
	getNameFn  func(context.Context, string) (*identity.Account, error)
	createFn   func(context.Context, string, identity.CreateUserInput) (*identity.Account, error)
	updateFn   func(context.Context, string, int64, identity.UpdateResidentInput) (*identity.Account, error)
	deleteFn   func(context.Context, string, int64) error
	activateFn func(context.Context, string, int64, bool) error
	batchDelFn func(context.Context, string, []int64) (identity.BatchDeleteResult, error)
	batchActFn func(context.Context, string, []int64) (identity.BatchActivateResult, error)
	changeFn   func(context.Context, string, identity.ChangePasswordInput) error
	residentFn func(context.Context, int64) (*identity.Resident, error)
	lastActor  string
}

func (f *fakeAdminService) ListUserSummaries(ctx context.Context, current string) ([]identity.UserSummary, error) {
	if f.listFn != nil {
		return f.listFn(ctx, current)
	}
	return make([]identity.UserSummary, 0), nil
}

func (f *fakeAdminService) GetAccountByID(ctx context.Context, id int64) (*identity.Account, error) {
	if f.getIDFn != nil {
		return f.getIDFn(ctx, id)
	}
	return nil, identity.ErrNotFound
}

func (f *fakeAdminService) GetAccountByUsername(ctx context.Context, name string) (*identity.Account, error) {
	if f.getNameFn != nil {
		return f.getNameFn(ctx, name)
	}
	return nil, identity.ErrNotFound
}

func (f *fakeAdminService) CreateUserAs(ctx context.Context, actor string, input identity.CreateUserInput) (*identity.Account, error) {
	f.lastActor = actor
	if f.createFn != nil {
		return f.createFn(ctx, actor, input)
	}
	return nil, errors.New("not implemented")
}

func (f *fakeAdminService) UpdateResidentAs(ctx context.Context, actor string, id int64, input identity.UpdateResidentInput) (*identity.Account, error) {
	f.lastActor = actor
	if f.updateFn != nil {
		return f.updateFn(ctx, actor, id, input)
	}
	return nil, identity.ErrNotFound
}

func (f *fakeAdminService) DeleteOwnedUserAs(ctx context.Context, actor string, id int64) error {
	f.lastActor = actor
	if f.deleteFn != nil {
		return f.deleteFn(ctx, actor, id)
	}
	return identity.ErrNotFound
}

func (f *fakeAdminService) SetActivationAs(ctx context.Context, actor string, id int64, active bool) error {
	f.lastActor = actor
	if f.activateFn != nil {
		return f.activateFn(ctx, actor, id, active)
	}
	return identity.ErrNotFound
}

func (f *fakeAdminService) BatchDeleteUsers(ctx context.Context, actor string, ids []int64) (identity.BatchDeleteResult, error) {
	f.lastActor = actor
	if f.batchDelFn != nil {
		return f.batchDelFn(ctx, actor, ids)
	}
	return identity.BatchDeleteResult{}, nil
}

func (f *fakeAdminService) BatchActivateUsers(ctx context.Context, actor string, ids []int64) (identity.BatchActivateResult, error) {
	f.lastActor = actor
	if f.batchActFn != nil {
		return f.batchActFn(ctx, actor, ids)
	}
	return identity.BatchActivateResult{}, nil
}

func (f *fakeAdminService) ChangePassword(ctx context.Context, subject string, input identity.ChangePasswordInput) error {
	if f.changeFn != nil {
		return f.changeFn(ctx, subject, input)
	}
	return nil
}

func (f *fakeAdminService) ResidentForUser(ctx context.Context, userID int64) (*identity.Resident, error) {
	if f.residentFn != nil {
		return f.residentFn(ctx, userID)
	}
	return nil, identity.ErrNotFound
}

type fakeInternalService struct {
	handler.InternalService
	getIDFn    func(context.Context, int64) (*identity.Account, error)
	getNameFn  func(context.Context, string) (*identity.Account, error)
	listFn     func(context.Context) ([]identity.Account, error)
	createFn   func(context.Context, string, identity.CreateUserInput) (*identity.Account, error)
	updateFn   func(context.Context, string, int64, identity.UpdateUserInput) (*identity.Account, error)
	deleteFn   func(context.Context, string, int64) error
	activateFn func(context.Context, string, int64, bool) error
	residentFn func(context.Context, int64) (*identity.Resident, error)
	userResFn  func(context.Context, int64) (*identity.Resident, error)
	listResFn  func(context.Context, identity.ResidentFilter) ([]identity.ResidentWithUser, error)
	batchResFn func(context.Context, []int64) ([]identity.Resident, error)
	lastFilter identity.ResidentFilter
	lastUpdate identity.UpdateUserInput
	lastBatch  []int64
	lastActor  string
}

func (f *fakeInternalService) GetAccountByID(ctx context.Context, id int64) (*identity.Account, error) {
	if f.getIDFn != nil {
		return f.getIDFn(ctx, id)
	}
	return nil, identity.ErrNotFound
}

func (f *fakeInternalService) GetAccountByUsername(ctx context.Context, name string) (*identity.Account, error) {
	if f.getNameFn != nil {
		return f.getNameFn(ctx, name)
	}
	return nil, identity.ErrNotFound
}

func (f *fakeInternalService) ListAccounts(ctx context.Context) ([]identity.Account, error) {
	if f.listFn != nil {
		return f.listFn(ctx)
	}
	return make([]identity.Account, 0), nil
}

func (f *fakeInternalService) CreateUserAs(ctx context.Context, actor string, input identity.CreateUserInput) (*identity.Account, error) {
	f.lastActor = actor
	if f.createFn != nil {
		return f.createFn(ctx, actor, input)
	}
	return nil, errors.New("not implemented")
}

func (f *fakeInternalService) UpdateUserAs(ctx context.Context, actor string, id int64, input identity.UpdateUserInput) (*identity.Account, error) {
	f.lastActor = actor
	f.lastUpdate = input
	if f.updateFn != nil {
		return f.updateFn(ctx, actor, id, input)
	}
	return nil, identity.ErrNotFound
}

func (f *fakeInternalService) DeleteOwnedUserAs(ctx context.Context, actor string, id int64) error {
	f.lastActor = actor
	if f.deleteFn != nil {
		return f.deleteFn(ctx, actor, id)
	}
	return identity.ErrNotFound
}

func (f *fakeInternalService) SetActivationAs(ctx context.Context, actor string, id int64, active bool) error {
	f.lastActor = actor
	if f.activateFn != nil {
		return f.activateFn(ctx, actor, id, active)
	}
	return identity.ErrNotFound
}

func (f *fakeInternalService) ResidentByID(ctx context.Context, id int64) (*identity.Resident, error) {
	if f.residentFn != nil {
		return f.residentFn(ctx, id)
	}
	return nil, identity.ErrNotFound
}

func (f *fakeInternalService) ResidentForUser(ctx context.Context, userID int64) (*identity.Resident, error) {
	if f.userResFn != nil {
		return f.userResFn(ctx, userID)
	}
	return nil, identity.ErrNotFound
}

func (f *fakeInternalService) ListResidents(ctx context.Context, filter identity.ResidentFilter) ([]identity.ResidentWithUser, error) {
	f.lastFilter = filter
	if f.listResFn != nil {
		return f.listResFn(ctx, filter)
	}
	return make([]identity.ResidentWithUser, 0), nil
}

func (f *fakeInternalService) ResidentsByIDs(ctx context.Context, ids []int64) ([]identity.Resident, error) {
	f.lastBatch = ids
	if f.batchResFn != nil {
		return f.batchResFn(ctx, ids)
	}
	return make([]identity.Resident, 0), nil
}

type routerOptions struct {
	secureCookies bool
	ready         httpapi.ReadyCheck
}

func newTestRouter(t *testing.T, services httpapi.Services, options ...routerOptions) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	opts := routerOptions{}
	if len(options) > 0 {
		opts = options[0]
	}
	return httpapi.NewRouter(httpapi.Dependencies{
		Config: &config.Config{
			InternalToken:            testInternalToken,
			CORSAllowedOrigins:       []string{"http://localhost:3000"},
			RegistrationCookieSecure: opts.secureCookies,
		},
		Logger:   slog.New(slog.NewTextHandler(io.Discard, nil)),
		JWTKey:   []byte(testSecret),
		Ready:    opts.ready,
		Services: services,
	})
}

type requestOptions struct {
	token   string
	body    string
	headers map[string]string
	cookies []*http.Cookie
}

func doRequest(t *testing.T, router http.Handler, method, path string, options requestOptions) *httptest.ResponseRecorder {
	t.Helper()
	var body io.Reader
	if options.body != "" {
		body = strings.NewReader(options.body)
	}
	request := httptest.NewRequest(method, path, body)
	if options.body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	if options.token != "" {
		request.Header.Set("Authorization", "Bearer "+options.token)
	}
	for name, value := range options.headers {
		request.Header.Set(name, value)
	}
	for _, cookie := range options.cookies {
		request.AddCookie(cookie)
	}
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	return recorder
}

func signToken(t *testing.T, subject, role string) string {
	t.Helper()
	claims := jwt.MapClaims{
		"sub":  subject,
		"role": role,
		"exp":  time.Now().Add(time.Hour).Unix(),
		"iat":  time.Now().Unix(),
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString([]byte(testSecret))
	if err != nil {
		t.Fatalf("sign token: %v", err)
	}
	return signed
}

func sampleAccount() identity.Account {
	residentID := int64(7)
	return identity.Account{
		User: identity.User{
			ID:           7,
			Name:         "alice",
			PasswordHash: "hash",
			Role:         identity.RoleUser,
			Activation:   true,
			ResidentID:   &residentID,
		},
		Resident: &identity.Resident{
			ID:               7,
			FullName:         "Alice Nguyen",
			Email:            "alice@example.com",
			Phone:            strPtr("0901234567"),
			Age:              int64Ptr(30),
			ApartmentNumbers: []string{"A101"},
			Role:             identity.ResidentRole,
			Status:           strPtr(identity.StatusThuongTru),
		},
	}
}

func strPtr(value string) *string { return &value }

func int64Ptr(value int64) *int64 { return &value }
