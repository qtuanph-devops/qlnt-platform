package property

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	domain "github.com/qtuanph-devops/qlnt-platform/services/billing/internal/domain"
)

func TestGetApartmentByNumber(t *testing.T) {
	var gotToken string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotToken = r.Header.Get("X-Internal-Token")
		if r.URL.Path != "/internal/v1/apartments/by-number/A0001" {
			t.Fatalf("path = %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":1,"apartmentNumber":"A0001","roomNumber":"101","floor":1,"area":20.0,"status":"RENT","type":"KIOT"}`))
	}))
	defer server.Close()

	client := New(server.URL, "secret")
	apartment, err := client.GetApartmentByNumber(context.Background(), "A0001")
	if err != nil {
		t.Fatalf("get apartment: %v", err)
	}
	if gotToken != "secret" {
		t.Fatalf("token = %q", gotToken)
	}
	if apartment.ID != 1 || apartment.ApartmentNumber != "A0001" || apartment.Area == nil || apartment.Area.String() != "20" {
		t.Fatalf("apartment = %+v", apartment)
	}
	if apartment.Status == nil || *apartment.Status != "RENT" {
		t.Fatalf("status = %v", apartment.Status)
	}
}

func TestGetApartmentNotFound(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()

	client := New(server.URL, "secret")
	_, err := client.GetApartmentByNumber(context.Background(), "A9999")
	if !errors.Is(err, domain.ErrApartmentNotFound) {
		t.Fatalf("err = %v, want ErrApartmentNotFound", err)
	}
}

func TestGetApartmentServerError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	client := New(server.URL, "secret")
	_, err := client.GetApartmentByNumber(context.Background(), "A0001")
	if !errors.Is(err, domain.ErrPropertyUnavailable) {
		t.Fatalf("err = %v, want ErrPropertyUnavailable", err)
	}
}

func TestGetApartmentDoesNotForwardTokenOnRedirect(t *testing.T) {
	var redirected, tokenLeaked bool
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		redirected = true
		tokenLeaked = r.Header.Get("X-Internal-Token") != ""
		w.WriteHeader(http.StatusOK)
	}))
	defer target.Close()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL+"/internal/v1/apartments/by-number/A0001", http.StatusTemporaryRedirect)
	}))
	defer server.Close()

	client := New(server.URL, "secret")
	_, err := client.GetApartmentByNumber(context.Background(), "A0001")
	if !errors.Is(err, domain.ErrPropertyUnavailable) {
		t.Fatalf("err = %v, want ErrPropertyUnavailable", err)
	}
	if redirected {
		t.Fatal("Property client followed a redirect")
	}
	if tokenLeaked {
		t.Fatal("internal token leaked to redirect target")
	}
}

func TestGetApartmentByID(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/internal/v1/apartments/42" {
			t.Fatalf("path = %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":42,"apartmentNumber":"A0042","floor":4,"area":31.25,"status":"RENT","type":"KIOT"}`))
	}))
	defer server.Close()

	client := New(server.URL, "secret")
	apartment, err := client.GetApartmentByID(context.Background(), 42)
	if err != nil {
		t.Fatalf("get apartment: %v", err)
	}
	if apartment.ID != 42 || apartment.ApartmentNumber != "A0042" || apartment.Area == nil || apartment.Area.String() != "31.25" {
		t.Fatalf("apartment = %+v", apartment)
	}
}

func TestListApartments(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/internal/v1/apartments" {
			t.Fatalf("path = %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"id":1,"apartmentNumber":"A0001","area":20},{"id":2,"apartmentNumber":"A0002","area":25.5}]`))
	}))
	defer server.Close()

	client := New(server.URL, "secret")
	items, err := client.ListApartments(context.Background())
	if err != nil {
		t.Fatalf("list apartments: %v", err)
	}
	if len(items) != 2 || items[0].ApartmentNumber != "A0001" || items[1].Area == nil {
		t.Fatalf("items = %+v", items)
	}
}

func TestGetApartmentByIDNotFound(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()

	client := New(server.URL, "secret")
	_, err := client.GetApartmentByID(context.Background(), 999)
	if !errors.Is(err, domain.ErrApartmentNotFound) {
		t.Fatalf("err = %v, want ErrApartmentNotFound", err)
	}
}

func TestListApartmentsByFloors(t *testing.T) {
	var gotFloors string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotFloors = r.URL.Query().Get("floors")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"id":1,"apartmentNumber":"A0001","floor":1,"area":20.0,"status":"VACANT"},{"id":2,"apartmentNumber":"A0002","floor":2,"area":25.5,"status":"RENT"}]`))
	}))
	defer server.Close()

	client := New(server.URL, "secret")
	items, err := client.ListApartmentsByFloors(context.Background(), []int32{1, 2})
	if err != nil {
		t.Fatalf("list apartments: %v", err)
	}
	if gotFloors != "1,2" {
		t.Fatalf("floors = %q", gotFloors)
	}
	if len(items) != 2 || items[1].ApartmentNumber != "A0002" {
		t.Fatalf("items = %+v", items)
	}
}
