package middleware_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/qtuanph-devops/qlnt-platform/services/notification/internal/http/middleware"
)

const (
	corsAllowedOrigin = "http://localhost:3000"
	corsAllowHeaders  = "Authorization, Content-Type, Accept, X-Request-ID, X-Internal-Token"
)

func TestCORSOriginAndCredentialSemantics(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(middleware.CORS([]string{corsAllowedOrigin}))
	router.GET("/resource", func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	tests := []struct {
		name            string
		origin          string
		wantOrigin      string
		wantCredentials string
	}{
		{name: "allowed origin", origin: corsAllowedOrigin, wantOrigin: corsAllowedOrigin, wantCredentials: "true"},
		{name: "disallowed origin", origin: "http://evil.example"},
		{name: "missing origin"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/resource", nil)
			if tt.origin != "" {
				request.Header.Set("Origin", tt.origin)
			}
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, request)

			if recorder.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200", recorder.Code)
			}
			assertHeaderValues(t, recorder.Header(), "Access-Control-Allow-Origin", tt.wantOrigin)
			assertHeaderValues(t, recorder.Header(), "Access-Control-Allow-Credentials", tt.wantCredentials)
			if tt.origin != "" {
				assertVaryContains(t, recorder.Header(), "Origin")
			}
			if got := recorder.Header().Get("Access-Control-Allow-Headers"); got != corsAllowHeaders {
				t.Errorf("allow headers = %q, want %q", got, corsAllowHeaders)
			}
			if got := recorder.Header().Get("Access-Control-Expose-Headers"); got != "Content-Disposition" {
				t.Errorf("expose headers = %q, want Content-Disposition", got)
			}
		})
	}
}

func TestCORSWildcardDoesNotSendCredentials(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(middleware.CORS([]string{"*"}))
	router.GET("/resource", func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	request := httptest.NewRequest(http.MethodGet, "/resource", nil)
	request.Header.Set("Origin", corsAllowedOrigin)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	assertHeaderValues(t, recorder.Header(), "Access-Control-Allow-Origin", "*")
	assertHeaderValues(t, recorder.Header(), "Access-Control-Allow-Credentials", "")
}

func TestCORSPreflight(t *testing.T) {
	gin.SetMode(gin.TestMode)
	handlerCalled := false
	router := gin.New()
	router.Use(middleware.CORS([]string{corsAllowedOrigin}))
	router.POST("/resource", func(c *gin.Context) {
		handlerCalled = true
		c.Status(http.StatusOK)
	})

	request := httptest.NewRequest(http.MethodOptions, "/resource", nil)
	request.Header.Set("Origin", corsAllowedOrigin)
	request.Header.Set("Access-Control-Request-Method", http.MethodPost)
	request.Header.Set("Access-Control-Request-Headers", "content-type, authorization")
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", recorder.Code)
	}
	if handlerCalled {
		t.Fatal("preflight reached the route handler")
	}
	assertHeaderValues(t, recorder.Header(), "Access-Control-Allow-Origin", corsAllowedOrigin)
	assertHeaderValues(t, recorder.Header(), "Access-Control-Allow-Credentials", "true")
	if got := recorder.Header().Get("Access-Control-Allow-Headers"); got != corsAllowHeaders {
		t.Errorf("allow headers = %q, want %q", got, corsAllowHeaders)
	}
	if got := recorder.Header().Get("Access-Control-Allow-Methods"); !strings.Contains(got, http.MethodPost) {
		t.Errorf("allow methods = %q, want POST", got)
	}
	assertVaryContains(t, recorder.Header(), "Origin")
	assertVaryContains(t, recorder.Header(), "Access-Control-Request-Headers")
}

func assertHeaderValues(t *testing.T, header http.Header, name, want string) {
	t.Helper()
	values := header.Values(name)
	if want == "" {
		if len(values) != 0 {
			t.Fatalf("%s values = %v, want none", name, values)
		}
		return
	}
	if len(values) != 1 || values[0] != want {
		t.Fatalf("%s values = %v, want exactly [%s]", name, values, want)
	}
}

func assertVaryContains(t *testing.T, header http.Header, want string) {
	t.Helper()
	vary := strings.Join(header.Values("Vary"), ", ")
	if !strings.Contains(vary, want) {
		t.Fatalf("Vary = %q, want it to contain %q", vary, want)
	}
}
