package identity

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/qtuanph-devops/qlnt-platform/services/bff/internal/client/clienterr"
	"github.com/qtuanph-devops/qlnt-platform/services/bff/internal/model"
)

func TestListResidentsSendsFiltersAndToken(t *testing.T) {
	var gotToken, gotQuery string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotToken = r.Header.Get("X-Internal-Token")
		gotQuery = r.URL.RawQuery
		if r.URL.Path != "/internal/v1/residents" {
			t.Fatalf("path = %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"id":1,"fullName":"An","email":"an@example.com","apartmentNumbers":null,"role":"RESIDENT","status":"TAMTRU","username":"an","activation":true}]`))
	}))
	defer server.Close()

	client := New(server.URL, "secret", time.Second)
	residents, err := client.ListResidents(context.Background(), model.UserFilter{
		FullName:    "An",
		Username:    "an",
		Role:        "RESIDENT",
		Status:      "TAMTRU",
		FilterLogic: "OR",
	})
	if err != nil {
		t.Fatalf("list residents: %v", err)
	}
	if gotToken != "secret" {
		t.Fatalf("token = %q", gotToken)
	}
	for _, fragment := range []string{
		"fullName=An",
		"username=an",
		"role=RESIDENT",
		"status=TAMTRU",
		"filterLogic=OR",
	} {
		if !strings.Contains(gotQuery, fragment) {
			t.Fatalf("query %q missing %q", gotQuery, fragment)
		}
	}
	if len(residents) != 1 || residents[0].ApartmentNumbers == nil {
		t.Fatalf("residents = %+v", residents)
	}
}

func TestBatchGetResidentsAcceptsWrappedList(t *testing.T) {
	var body struct {
		IDs []int64 `json:"ids"`
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"residents":[{"id":5,"fullName":"Alice","email":"a@example.com","apartmentNumbers":["A1"],"role":"RESIDENT"}]}`))
	}))
	defer server.Close()

	client := New(server.URL, "secret", time.Second)
	residents, err := client.BatchGetResidents(context.Background(), []int64{5})
	if err != nil {
		t.Fatalf("batch get: %v", err)
	}
	if len(body.IDs) != 1 || body.IDs[0] != 5 {
		t.Fatalf("ids = %v", body.IDs)
	}
	if len(residents) != 1 || residents[0].FullName != "Alice" {
		t.Fatalf("residents = %+v", residents)
	}
}

func TestBatchGetResidentsEmptySkipsCall(t *testing.T) {
	client := New("http://127.0.0.1:1", "secret", time.Second)
	residents, err := client.BatchGetResidents(context.Background(), nil)
	if err != nil {
		t.Fatalf("batch get empty: %v", err)
	}
	if residents == nil || len(residents) != 0 {
		t.Fatalf("residents = %+v", residents)
	}
}

func TestCreateUserReadsNestedUserAndResident(t *testing.T) {
	var gotActor string
	var gotActivation bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/internal/v1/users" {
			t.Fatalf("%s %s", r.Method, r.URL.Path)
		}
		gotActor = r.Header.Get(HeaderActorSubject)
		var body struct {
			Activation *bool `json:"activation"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode create body: %v", err)
		}
		gotActivation = body.Activation != nil && *body.Activation
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"user":{"id":10,"name":"bob","role":"USER","activation":true,"residentId":11},"resident":{"id":11,"fullName":"Bob","email":"bob@example.com","role":"RESIDENT"}}`))
	}))
	defer server.Close()

	inactive := false
	client := New(server.URL, "secret", time.Second)
	user, err := client.CreateUser(context.Background(), "manager", model.CreateUserInput{
		Name:       "bob",
		Password:   "secret123",
		Activation: &inactive,
	})
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	if gotActor != "manager" {
		t.Fatalf("actor header = %q, want manager", gotActor)
	}
	if gotActivation {
		t.Fatal("activation must be sent as false for the deferred activation flow")
	}
	if user.ID != 10 || user.ResidentID == nil || *user.ResidentID != 11 || user.Resident == nil || user.Resident.FullName != "Bob" {
		t.Fatalf("user = %+v", user)
	}
}

func TestMutationsSendActorSubjectHeader(t *testing.T) {
	tests := []struct {
		name     string
		method   string
		path     string
		response string
		call     func(context.Context, *Client) error
	}{
		{
			name:     "create",
			method:   http.MethodPost,
			path:     "/internal/v1/users",
			response: `{"id":1,"residentId":2}`,
			call: func(ctx context.Context, client *Client) error {
				_, err := client.CreateUser(ctx, "manager", model.CreateUserInput{Name: "bob"})
				return err
			},
		},
		{
			name:   "update",
			method: http.MethodPut,
			path:   "/internal/v1/users/7",
			call: func(ctx context.Context, client *Client) error {
				return client.UpdateUser(ctx, "manager", 7, model.UpdateUserInput{})
			},
		},
		{
			name:   "delete",
			method: http.MethodDelete,
			path:   "/internal/v1/users/7",
			call: func(ctx context.Context, client *Client) error {
				return client.DeleteUser(ctx, "manager", 7)
			},
		},
		{
			name:   "activate",
			method: http.MethodPost,
			path:   "/internal/v1/users/7/activate",
			call: func(ctx context.Context, client *Client) error {
				return client.ActivateUser(ctx, "manager", 7)
			},
		},
		{
			name:   "deactivate",
			method: http.MethodPost,
			path:   "/internal/v1/users/7/deactivate",
			call: func(ctx context.Context, client *Client) error {
				return client.DeactivateUser(ctx, "manager", 7)
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != test.method || r.URL.Path != test.path {
					t.Fatalf("%s %s, want %s %s", r.Method, r.URL.Path, test.method, test.path)
				}
				if got := r.Header.Get(HeaderActorSubject); got != "manager" {
					t.Fatalf("actor header = %q, want manager", got)
				}
				if test.response != "" {
					w.Header().Set("Content-Type", "application/json")
					_, _ = w.Write([]byte(test.response))
					return
				}
				w.WriteHeader(http.StatusNoContent)
			}))
			defer server.Close()

			client := New(server.URL, "secret", time.Second)
			if err := test.call(context.Background(), client); err != nil {
				t.Fatalf("mutation failed: %v", err)
			}
		})
	}
}

func TestMutationRejectsEmptyActor(t *testing.T) {
	client := New("http://127.0.0.1:1", "secret", time.Second)
	_, err := client.CreateUser(context.Background(), "   ", model.CreateUserInput{Name: "bob"})
	if err == nil || !strings.Contains(err.Error(), "actor subject") {
		t.Fatalf("err = %v, want actor subject error", err)
	}
}

func TestForbiddenMapsToErrForbidden(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"error":"forbidden"}`))
	}))
	defer server.Close()

	client := New(server.URL, "secret", time.Second)
	err := client.ActivateUser(context.Background(), "manager", 7)
	if !errors.Is(err, clienterr.ErrForbidden) {
		t.Fatalf("err = %v, want ErrForbidden", err)
	}
	if errors.Is(err, clienterr.ErrUnauthorized) {
		t.Fatalf("403 must not map to ErrUnauthorized: %v", err)
	}
}

func TestGetUserNotFound(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":"not found"}`))
	}))
	defer server.Close()

	client := New(server.URL, "secret", time.Second)
	_, err := client.GetUser(context.Background(), 99)
	if !errors.Is(err, clienterr.ErrNotFound) {
		t.Fatalf("err = %v", err)
	}
}

func TestTransportTimeoutPreservesCause(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(100 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client := New(server.URL, "secret", 20*time.Millisecond)
	_, err := client.GetUser(context.Background(), 1)
	if !clienterr.IsUnavailable(err) {
		t.Fatalf("err = %v, want ErrUnavailable", err)
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, does not preserve context.DeadlineExceeded", err)
	}
}
