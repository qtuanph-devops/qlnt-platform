package httpapi_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	identity "github.com/qtuanph-devops/qlnt-platform/services/identity/internal/domain"
	httpapi "github.com/qtuanph-devops/qlnt-platform/services/identity/internal/http"
	"github.com/qtuanph-devops/qlnt-platform/services/identity/internal/http/handler"
)

func TestLoginAcceptsNameOrUsername(t *testing.T) {
	auth := &fakeAuthService{
		loginFn: func(_ context.Context, username, password string) (string, error) {
			if username != "alice" || password != "Xk9!mQ2z" {
				t.Fatalf("credentials = %q/%q", username, password)
			}
			return "jwt-token", nil
		},
	}
	router := newTestRouter(t, httpapi.Services{Auth: auth})

	for _, body := range []string{
		`{"name":"alice","password":"Xk9!mQ2z"}`,
		`{"username":"alice","password":"Xk9!mQ2z"}`,
	} {
		recorder := doRequest(t, router, http.MethodPost, "/api/auth/login", requestOptions{body: body})
		if recorder.Code != http.StatusOK {
			t.Fatalf("status = %d, body=%s", recorder.Code, recorder.Body.String())
		}
		if recorder.Body.String() != "jwt-token" {
			t.Fatalf("body = %q", recorder.Body.String())
		}
		if !strings.HasPrefix(recorder.Header().Get("Content-Type"), "text/plain") {
			t.Fatalf("content type = %q", recorder.Header().Get("Content-Type"))
		}
	}
}

func TestLoginErrors(t *testing.T) {
	auth := &fakeAuthService{
		loginFn: func(context.Context, string, string) (string, error) {
			return "", identity.ErrInvalidCredentials
		},
	}
	router := newTestRouter(t, httpapi.Services{Auth: auth})

	missing := doRequest(t, router, http.MethodPost, "/api/auth/login", requestOptions{body: `{"password":"x"}`})
	if missing.Code != http.StatusBadRequest {
		t.Fatalf("missing name status = %d", missing.Code)
	}

	invalid := doRequest(t, router, http.MethodPost, "/api/auth/login", requestOptions{
		body: `{"name":"alice","password":"wrong"}`,
	})
	if invalid.Code != http.StatusUnauthorized || !strings.Contains(invalid.Body.String(), `"error"`) {
		t.Fatalf("invalid status = %d, body=%s", invalid.Code, invalid.Body.String())
	}

	auth.loginFn = func(context.Context, string, string) (string, error) {
		return "", identity.ErrInvalidCredentials
	}
	inactive := doRequest(t, router, http.MethodPost, "/api/auth/login", requestOptions{
		body: `{"name":"alice","password":"OldPass1!"}`,
	})
	if inactive.Code != http.StatusUnauthorized {
		t.Fatalf("inactive status = %d", inactive.Code)
	}
	if inactive.Body.String() != invalid.Body.String() {
		t.Fatalf("inactive body = %s, want %s", inactive.Body.String(), invalid.Body.String())
	}
}

func TestRegisterSetsRegistrationCookie(t *testing.T) {
	auth := &fakeAuthService{
		startFn: func(_ context.Context, input identity.RegistrationInput) (string, error) {
			if input.Name != "alice" || input.Email != "alice@example.com" {
				t.Fatalf("input = %+v", input)
			}
			return "reg-1", nil
		},
	}
	router := newTestRouter(t, httpapi.Services{Auth: auth})

	recorder := doRequest(t, router, http.MethodPost, "/api/auth/register", requestOptions{
		body: `{"name":"alice","password":"Xk9!mQ2z","fullName":"Alice","phone":"0901234567","email":"alice@example.com"}`,
	})
	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), "User saved to session successfully!") {
		t.Fatalf("status = %d, body=%s", recorder.Code, recorder.Body.String())
	}
	cookie := findCookie(t, recorder, "registration_id")
	for _, part := range []string{"registration_id=reg-1", "Path=/", "HttpOnly", "SameSite=Lax", "Max-Age=900"} {
		if !strings.Contains(cookie, part) {
			t.Fatalf("cookie %q missing %q", cookie, part)
		}
	}
	if strings.Contains(cookie, "Secure") {
		t.Fatalf("unexpected Secure flag: %q", cookie)
	}

	secureRouter := newTestRouter(t, httpapi.Services{Auth: auth}, routerOptions{secureCookies: true})
	secureRecorder := doRequest(t, secureRouter, http.MethodPost, "/api/auth/register", requestOptions{
		body: `{"name":"alice","password":"Xk9!mQ2z","fullName":"Alice","phone":"0901234567","email":"alice@example.com"}`,
	})
	if !strings.Contains(findCookie(t, secureRecorder, "registration_id"), "Secure") {
		t.Fatal("secure cookie flag missing")
	}
}

func TestRegisterValidationAndFailure(t *testing.T) {
	auth := &fakeAuthService{
		startFn: func(context.Context, identity.RegistrationInput) (string, error) {
			return "", identity.ValidationErrors{"name": "Name is required"}
		},
	}
	router := newTestRouter(t, httpapi.Services{Auth: auth})

	recorder := doRequest(t, router, http.MethodPost, "/api/auth/register", requestOptions{body: `{}`})
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d", recorder.Code)
	}
	var body struct {
		Errors map[string]string `json:"errors"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Errors["name"] != "Name is required" {
		t.Fatalf("errors = %v", body.Errors)
	}

	auth.startFn = func(context.Context, identity.RegistrationInput) (string, error) {
		return "", errors.New("boom")
	}
	recorder = doRequest(t, router, http.MethodPost, "/api/auth/register", requestOptions{
		body: `{"name":"alice","password":"Xk9!mQ2z"}`,
	})
	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d", recorder.Code)
	}
}

func TestOTPHandlersReadRegistrationCookie(t *testing.T) {
	auth := &fakeAuthService{
		sendFn: func(context.Context, string) error { return nil },
	}
	router := newTestRouter(t, httpapi.Services{Auth: auth})
	cookie := &http.Cookie{Name: "registration_id", Value: "reg-1"}

	missing := doRequest(t, router, http.MethodGet, "/api/auth/send-otp", requestOptions{})
	if missing.Code != http.StatusBadRequest || !strings.Contains(missing.Body.String(), "Phiên đăng ký") {
		t.Fatalf("missing cookie status = %d, body=%s", missing.Code, missing.Body.String())
	}

	sent := doRequest(t, router, http.MethodGet, "/api/auth/send-otp", requestOptions{cookies: []*http.Cookie{cookie}})
	if sent.Code != http.StatusOK || auth.lastRegID != "reg-1" {
		t.Fatalf("send status = %d, reg=%q", sent.Code, auth.lastRegID)
	}

	auth.sendFn = func(context.Context, string) error { return identity.ErrOTPTooManyRequests }
	limited := doRequest(t, router, http.MethodGet, "/api/auth/send-otp", requestOptions{cookies: []*http.Cookie{cookie}})
	if limited.Code != http.StatusTooManyRequests || !strings.Contains(limited.Body.String(), "quá nhiều lần") {
		t.Fatalf("limited status = %d, body=%s", limited.Code, limited.Body.String())
	}

	auth.resendFn = func(context.Context, string) error { return nil }
	resent := doRequest(t, router, http.MethodPost, "/api/auth/resend-otp", requestOptions{cookies: []*http.Cookie{cookie}})
	if resent.Code != http.StatusOK || !strings.Contains(resent.Body.String(), "OTP đã được gửi lại!") {
		t.Fatalf("resend status = %d, body=%s", resent.Code, resent.Body.String())
	}

	noEmail := doRequest(t, router, http.MethodPost, "/api/auth/resend-otp", requestOptions{})
	if noEmail.Code != http.StatusBadRequest || !strings.Contains(noEmail.Body.String(), "Không tìm thấy email") {
		t.Fatalf("resend missing status = %d, body=%s", noEmail.Code, noEmail.Body.String())
	}

	auth.verifyFn = func(context.Context, string, string) error { return identity.ErrOTPInvalid }
	wrong := doRequest(t, router, http.MethodPost, "/api/auth/verify-otp", requestOptions{
		cookies: []*http.Cookie{cookie},
		body:    `{"otp":"000000"}`,
	})
	if wrong.Code != http.StatusBadRequest || !strings.Contains(wrong.Body.String(), "OTP không đúng") {
		t.Fatalf("wrong otp status = %d, body=%s", wrong.Code, wrong.Body.String())
	}

	auth.verifyFn = func(context.Context, string, string) error { return identity.ErrOTPTooManyRequests }
	limitedVerify := doRequest(t, router, http.MethodPost, "/api/auth/verify-otp", requestOptions{
		cookies: []*http.Cookie{cookie},
		body:    `{"otp":"123456"}`,
	})
	if limitedVerify.Code != http.StatusTooManyRequests || !strings.Contains(limitedVerify.Body.String(), "nhập sai quá nhiều lần") {
		t.Fatalf("limited verify status = %d, body=%s", limitedVerify.Code, limitedVerify.Body.String())
	}

	auth.verifyFn = func(context.Context, string, string) error { return nil }
	verified := doRequest(t, router, http.MethodPost, "/api/auth/verify-otp", requestOptions{
		cookies: []*http.Cookie{cookie},
		body:    `{"otp":"123456"}`,
	})
	if verified.Code != http.StatusOK || !strings.Contains(verified.Body.String(), "Xác thực thành công!") {
		t.Fatalf("verify status = %d, body=%s", verified.Code, verified.Body.String())
	}
	cleared := findCookie(t, verified, "registration_id")
	if !strings.Contains(cleared, "registration_id=") || !strings.Contains(cleared, "Max-Age=0") {
		t.Fatalf("cookie was not cleared: %q", cleared)
	}
}

func TestRegistrationOTPErrors(t *testing.T) {
	cookie := &http.Cookie{Name: "registration_id", Value: "reg-1"}
	cases := []struct {
		name    string
		fn      func(context.Context, string) error
		status  int
		message string
	}{
		{"expired", func(context.Context, string) error { return identity.ErrSessionExpired }, http.StatusBadRequest, "Phiên đăng ký"},
		{"mail", func(context.Context, string) error { return identity.ErrMailDelivery }, http.StatusBadGateway, "Không thể gửi OTP"},
		{"internal", func(context.Context, string) error { return errors.New("boom") }, http.StatusInternalServerError, "internal server error"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			auth := &fakeAuthService{sendFn: testCase.fn}
			router := newTestRouter(t, httpapi.Services{Auth: auth})
			recorder := doRequest(t, router, http.MethodGet, "/api/auth/send-otp", requestOptions{cookies: []*http.Cookie{cookie}})
			if recorder.Code != testCase.status || !strings.Contains(recorder.Body.String(), testCase.message) {
				t.Fatalf("status = %d, body=%s", recorder.Code, recorder.Body.String())
			}
		})
	}
}

func TestForgotAndResetPassword(t *testing.T) {
	auth := &fakeAuthService{
		forgotFn: func(_ context.Context, username string) error {
			switch username {
			case "unknown":
				return identity.ErrNotFound
			case "limited":
				return identity.ErrOTPTooManyRequests
			case "mailfail":
				return identity.ErrMailDelivery
			default:
				return nil
			}
		},
		resetFn: func(_ context.Context, input identity.ResetPasswordInput) error {
			if input.Username == "weak" {
				return &identity.PasswordPolicyError{Problems: []string{"password must contain at least one digit"}}
			}
			if input.OTP != "123456" {
				return identity.ErrOTPInvalid
			}
			return nil
		},
	}
	router := newTestRouter(t, httpapi.Services{Auth: auth})

	var forgotBody string
	for _, username := range []string{"alice", "unknown", "limited", "mailfail"} {
		recorder := doRequest(t, router, http.MethodPost, "/api/auth/forgot-password", requestOptions{
			body: `{"username":"` + username + `"}`,
		})
		if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), `"success":true`) {
			t.Fatalf("%s status = %d, body=%s", username, recorder.Code, recorder.Body.String())
		}
		if forgotBody == "" {
			forgotBody = recorder.Body.String()
		} else if recorder.Body.String() != forgotBody {
			t.Fatalf("%s body = %s, want %s", username, recorder.Body.String(), forgotBody)
		}
	}

	success := doRequest(t, router, http.MethodPost, "/api/auth/reset-password", requestOptions{
		body: `{"username":"alice","email":"alice@example.com","otp":"123456","newPassword":"Np8#rT4w"}`,
	})
	if success.Code != http.StatusOK || !strings.Contains(success.Body.String(), `"success":true`) {
		t.Fatalf("reset status = %d, body=%s", success.Code, success.Body.String())
	}

	invalid := doRequest(t, router, http.MethodPost, "/api/auth/reset-password", requestOptions{
		body: `{"username":"alice","email":"alice@example.com","otp":"000000","newPassword":"Np8#rT4w"}`,
	})
	if invalid.Code != http.StatusBadRequest || !strings.Contains(invalid.Body.String(), "Invalid OTP!") {
		t.Fatalf("invalid status = %d, body=%s", invalid.Code, invalid.Body.String())
	}

	weak := doRequest(t, router, http.MethodPost, "/api/auth/reset-password", requestOptions{
		body: `{"username":"weak","email":"alice@example.com","otp":"123456","newPassword":"weak"}`,
	})
	if weak.Code != http.StatusBadRequest || !strings.Contains(weak.Body.String(), "at least one digit") {
		t.Fatalf("weak status = %d, body=%s", weak.Code, weak.Body.String())
	}

	auth.resetFn = func(context.Context, identity.ResetPasswordInput) error {
		return identity.ErrOTPTooManyRequests
	}
	limitedReset := doRequest(t, router, http.MethodPost, "/api/auth/reset-password", requestOptions{
		body: `{"username":"alice","email":"alice@example.com","otp":"123456","newPassword":"Np8#rT4w"}`,
	})
	if limitedReset.Code != http.StatusTooManyRequests || !strings.Contains(limitedReset.Body.String(), "nhập sai quá nhiều lần") {
		t.Fatalf("limited reset status = %d, body=%s", limitedReset.Code, limitedReset.Body.String())
	}
}

func findCookie(t *testing.T, recorder interface {
	Header() http.Header
}, name string) string {
	t.Helper()
	for _, value := range recorder.Header().Values("Set-Cookie") {
		if strings.HasPrefix(value, name+"=") {
			return value
		}
	}
	t.Fatalf("cookie %q not found", name)
	return ""
}

var _ handler.AuthService = (*fakeAuthService)(nil)
