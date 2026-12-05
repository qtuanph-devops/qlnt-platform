package property

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	domain "github.com/qtuanph-devops/qlnt-platform/services/notification/internal/domain"
)

func TestResidentIDsForApartment(t *testing.T) {
	var paths []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		if r.Header.Get("X-Internal-Token") != "secret" {
			t.Fatalf("missing internal token")
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/internal/v1/apartments/by-number/A0001":
			_, _ = w.Write([]byte(`{"id":3,"apartmentNumber":"A0001"}`))
		case "/internal/v1/apartments/3/occupants":
			_, _ = w.Write([]byte(`[
				{"residentId":10,"fullName":"a"},
				{"residentId":11,"fullName":"b"},
				{"residentId":10,"fullName":"a"},
				{"residentId":0,"fullName":"invalid"}
			]`))
		default:
			t.Fatalf("unexpected path %q", r.URL.Path)
		}
	}))
	defer server.Close()

	client := New(server.URL, "secret")
	ids, err := client.ResidentIDsForApartment(context.Background(), "A0001")
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if len(ids) != 2 || ids[0] != 10 || ids[1] != 11 {
		t.Fatalf("ids = %v", ids)
	}
	if len(paths) != 2 {
		t.Fatalf("paths = %v", paths)
	}
}

func TestResidentIDsForApartmentNotFound(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()

	client := New(server.URL, "secret")
	_, err := client.ResidentIDsForApartment(context.Background(), "Z999")
	if !errors.Is(err, domain.ErrApartmentNotFound) {
		t.Fatalf("err = %v, want ErrApartmentNotFound", err)
	}
}

func TestResidentIDsForApartmentUnavailable(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	client := New(server.URL, "secret")
	_, err := client.ResidentIDsForApartment(context.Background(), "A0001")
	if !errors.Is(err, domain.ErrPropertyUnavailable) {
		t.Fatalf("err = %v, want ErrPropertyUnavailable", err)
	}
}

func TestResidentIDsForApartmentUnauthorized(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer server.Close()

	client := New(server.URL, "secret")
	_, err := client.ResidentIDsForApartment(context.Background(), "A0001")
	if !errors.Is(err, domain.ErrPropertyUnauthorized) {
		t.Fatalf("err = %v, want ErrPropertyUnauthorized", err)
	}
}
