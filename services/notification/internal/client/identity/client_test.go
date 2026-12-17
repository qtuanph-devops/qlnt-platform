package identity

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	domain "github.com/qtuanph-devops/qlnt-platform/services/notification/internal/domain"
)

func TestFindUserByUsername(t *testing.T) {
	var gotPath, gotToken string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotToken = r.Header.Get("X-Internal-Token")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":2,"name":"alice","residentId":7}`))
	}))
	defer server.Close()

	client := New(server.URL, "secret")
	user, err := client.FindUserByUsername(context.Background(), "alice")
	if err != nil {
		t.Fatalf("find user: %v", err)
	}
	if gotPath != "/internal/v1/users/by-username/alice" {
		t.Fatalf("path = %q", gotPath)
	}
	if gotToken != "secret" {
		t.Fatalf("token = %q", gotToken)
	}
	if user.ID != 2 || user.ResidentID == nil || *user.ResidentID != 7 {
		t.Fatalf("user = %+v", user)
	}
}

func TestFindUserByIDWithoutResident(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/internal/v1/users/3" {
			t.Fatalf("path = %q", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":3,"name":"bob","residentId":null}`))
	}))
	defer server.Close()

	client := New(server.URL, "secret")
	user, err := client.FindUserByID(context.Background(), 3)
	if err != nil {
		t.Fatalf("find user: %v", err)
	}
	if user.ResidentID != nil {
		t.Fatalf("resident id = %v", user.ResidentID)
	}
}

func TestResidentsByIDs(t *testing.T) {
	var gotMethod, gotPath string
	var gotIDs []int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		var request struct {
			IDs []int64 `json:"ids"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		gotIDs = request.IDs
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"id":4},{"id":6}]`))
	}))
	defer server.Close()

	client := New(server.URL, "secret")
	ids, err := client.ResidentsByIDs(context.Background(), []int64{4, 5, 6})
	if err != nil {
		t.Fatalf("residents by ids: %v", err)
	}
	if gotMethod != http.MethodPost || gotPath != "/internal/v1/residents/batch-get" {
		t.Fatalf("method=%q path=%q", gotMethod, gotPath)
	}
	if len(gotIDs) != 3 || gotIDs[1] != 5 {
		t.Fatalf("request ids = %v", gotIDs)
	}
	if len(ids) != 2 || ids[0] != 4 || ids[1] != 6 {
		t.Fatalf("found ids = %v", ids)
	}
}

func TestResidentsByIDsEmptySkipsRequest(t *testing.T) {
	client := New("http://127.0.0.1:1", "secret")
	ids, err := client.ResidentsByIDs(context.Background(), nil)
	if err != nil {
		t.Fatalf("empty batch: %v", err)
	}
	if ids == nil || len(ids) != 0 {
		t.Fatalf("ids = %#v", ids)
	}
}

func TestClientPreservesContextCancellationCause(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	client := New("http://127.0.0.1:1", "secret")
	_, err := client.FindUserByUsername(ctx, "alice")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if !errors.Is(err, domain.ErrIdentityUnavailable) {
		t.Fatalf("err = %v, want ErrIdentityUnavailable", err)
	}
}

func TestIdentityErrorStatuses(t *testing.T) {
	tests := []struct {
		status int
		want   error
	}{
		{status: http.StatusNotFound, want: domain.ErrUserNotFound},
		{status: http.StatusUnauthorized, want: domain.ErrIdentityUnauthorized},
		{status: http.StatusForbidden, want: domain.ErrIdentityUnauthorized},
		{status: http.StatusInternalServerError, want: domain.ErrIdentityUnavailable},
	}
	for _, testCase := range tests {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(testCase.status)
		}))
		client := New(server.URL, "secret")
		_, err := client.FindUserByUsername(context.Background(), "alice")
		server.Close()
		if !errors.Is(err, testCase.want) {
			t.Fatalf("status %d err = %v, want %v", testCase.status, err, testCase.want)
		}
	}
}
