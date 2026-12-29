package proxy

import (
	"net/url"
	"strings"
	"testing"
)

func TestTableResolve(t *testing.T) {
	upstreams := Upstreams{
		Identity:     mustURL(t, "http://identity:8082"),
		Property:     mustURL(t, "http://property:8080"),
		Billing:      mustURL(t, "http://billing:8081"),
		Notification: mustURL(t, "http://notification:8084"),
		BFF:          mustURL(t, "http://bff:8085"),
		Reporting:    mustURL(t, "http://reporting:8083"),
	}
	table, err := NewTable(upstreams, StandardRoutes())
	if err != nil {
		t.Fatalf("NewTable() error = %v", err)
	}

	tests := []struct {
		name   string
		method string
		path   string
		want   Service
		wantOK bool
	}{
		{name: "auth login", method: "POST", path: "/api/auth/login", want: Identity, wantOK: true},
		{name: "auth prefix base", method: "GET", path: "/api/auth", want: Identity, wantOK: true},
		{name: "user home", method: "GET", path: "/api/user/home", want: Identity, wantOK: true},
		{name: "user change password", method: "POST", path: "/api/user/change-password", want: Identity, wantOK: true},
		{name: "admin home", method: "GET", path: "/admin/home", want: Identity, wantOK: true},
		{name: "admin change password", method: "POST", path: "/admin/change-password", want: Identity, wantOK: true},
		{name: "admin prefix base", method: "GET", path: "/admin", want: Identity, wantOK: true},
		{name: "admin users list", method: "GET", path: "/api/admin/users", want: Identity, wantOK: true},
		{name: "admin users create exact", method: "POST", path: "/api/admin/users", want: BFF, wantOK: true},
		{name: "admin user add", method: "POST", path: "/api/admin/users/add", want: BFF, wantOK: true},
		{name: "admin user delete", method: "POST", path: "/api/admin/users/delete/9", want: BFF, wantOK: true},
		{name: "admin user edit read", method: "GET", path: "/api/admin/users/edit/9", want: Identity, wantOK: true},
		{name: "admin user edit write", method: "POST", path: "/api/admin/users/edit/9", want: BFF, wantOK: true},
		{name: "admin resident info", method: "GET", path: "/api/admin/users/resident-info/9", want: Identity, wantOK: true},
		{name: "admin resident info wrong method", method: "PUT", path: "/api/admin/users/resident-info/9", wantOK: false},
		{name: "admin users unknown child", method: "GET", path: "/api/admin/users/unknown", wantOK: false},
		{name: "admin users batch notify", method: "POST", path: "/api/admin/users/batch/notify", want: Notification, wantOK: true},
		{name: "apartments list", method: "GET", path: "/api/apartments/list", want: Property, wantOK: true},
		{name: "apartments prefix base", method: "GET", path: "/api/apartments", want: Property, wantOK: true},
		{name: "admin apartment list", method: "GET", path: "/api/admin/apartment-list", want: Property, wantOK: true},
		{name: "admin apartment child", method: "POST", path: "/api/admin/apartment-list/add-apartment", want: Property, wantOK: true},
		{name: "bills list", method: "GET", path: "/api/bills/list", want: Billing, wantOK: true},
		{name: "admin bills exact", method: "POST", path: "/api/admin/bills", want: Billing, wantOK: true},
		{name: "admin bills child", method: "POST", path: "/api/admin/bills/12/confirm-payment", want: Billing, wantOK: true},
		{name: "fee units read", method: "GET", path: "/api/fee-units", want: Billing, wantOK: true},
		{name: "fee units write", method: "PUT", path: "/api/fee-units", want: Billing, wantOK: true},
		{name: "fee units child", method: "PUT", path: "/api/fee-units/1", want: Billing, wantOK: true},
		{name: "utility bills exact", method: "GET", path: "/api/utility-bills", want: Billing, wantOK: true},
		{name: "utility bills generate", method: "POST", path: "/api/utility-bills/generate", want: Billing, wantOK: true},
		{name: "payments process", method: "POST", path: "/api/payments/process", want: Billing, wantOK: true},
		{name: "bills export", method: "GET", path: "/api/admin/export/bills", want: Reporting, wantOK: true},
		{name: "bills export is exact", method: "GET", path: "/api/admin/export/bills/extra", wantOK: false},
		{name: "apartments export", method: "GET", path: "/api/export/apartments", want: Reporting, wantOK: true},
		{name: "reports revenue", method: "GET", path: "/api/reports/revenue", want: Reporting, wantOK: true},
		{name: "reports apartments", method: "GET", path: "/api/reports/apartments", want: Reporting, wantOK: true},
		{name: "reports overview", method: "GET", path: "/api/reports/overview", want: Reporting, wantOK: true},
		{name: "send notification", method: "POST", path: "/api/admin/send-noti", want: Notification, wantOK: true},
		{name: "manual notifications", method: "GET", path: "/api/admin/notifications/manual", want: Notification, wantOK: true},
		{name: "notification check", method: "GET", path: "/api/notifications/check", want: Notification, wantOK: true},
		{name: "apartment detail", method: "GET", path: "/api/user/apartment-detail", want: BFF, wantOK: true},
		{name: "residents filter", method: "GET", path: "/api/residents/filter", want: BFF, wantOK: true},
		{name: "residents admin filter", method: "GET", path: "/api/residents/admin/filter", want: BFF, wantOK: true},
		{name: "users export", method: "GET", path: "/api/export/users", want: Reporting, wantOK: true},
		{name: "users export is exact", method: "GET", path: "/api/export/users/extra", wantOK: false},
		{name: "internal users", method: "GET", path: "/internal/v1/users", wantOK: false},
		{name: "internal base", method: "GET", path: "/internal", wantOK: false},
		{name: "gateway healthz", method: "GET", path: "/healthz", wantOK: false},
		{name: "gateway readyz", method: "GET", path: "/readyz", wantOK: false},
		{name: "unknown api", method: "GET", path: "/api/unknown", wantOK: false},
		{name: "admin lookalike", method: "GET", path: "/adminfoo", wantOK: false},
		{name: "apartments lookalike", method: "GET", path: "/api/apartmentsfoo", wantOK: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := table.Resolve(tt.method, tt.path)
			if ok != tt.wantOK {
				t.Fatalf("Resolve(%q, %q) ok = %v, want %v", tt.method, tt.path, ok, tt.wantOK)
			}
			if !ok {
				return
			}
			if got.Service != tt.want {
				t.Errorf("Resolve(%q, %q) service = %q, want %q", tt.method, tt.path, got.Service, tt.want)
			}
			if want := upstreams[tt.want]; got.BaseURL.String() != want.String() {
				t.Errorf("Resolve(%q, %q) target = %q, want %q", tt.method, tt.path, got.BaseURL, want)
			}
		})
	}
}

func TestNewTableRejectsUnknownUpstream(t *testing.T) {
	_, err := NewTable(
		Upstreams{Identity: mustURL(t, "http://identity:8082")},
		[]Route{anyPrefix("/api/bills", Billing)},
	)
	if err == nil {
		t.Fatal("NewTable() error = nil, want unknown upstream error")
	}
}

func TestNewTableRejectsDuplicateAndShadowedRoutes(t *testing.T) {
	upstreams := Upstreams{
		Identity: mustURL(t, "http://identity:8082"),
		Property: mustURL(t, "http://property:8080"),
		Billing:  mustURL(t, "http://billing:8081"),
	}

	tests := []struct {
		name    string
		routes  []Route
		wantErr string
	}{
		{
			name: "duplicate exact route",
			routes: []Route{
				anyExact("/api/bills", Billing),
				anyExact("/api/bills", Billing),
			},
			wantErr: "duplicates",
		},
		{
			name: "prefix shadows exact child",
			routes: []Route{
				anyPrefix("/api/bills", Billing),
				anyExact("/api/bills/list", Billing),
			},
			wantErr: "shadowed",
		},
		{
			name: "any method shadows specific method",
			routes: []Route{
				anyPrefix("/api/apartments", Property),
				getPrefix("/api/apartments/list", Property),
			},
			wantErr: "shadowed",
		},
		{
			name: "prefix base shadows same prefix",
			routes: []Route{
				anyPrefix("/api/admin", Identity),
				anyPrefix("/api/admin/users", Identity),
			},
			wantErr: "shadowed",
		},
		{
			name: "exact route shadows identical exact route with another service",
			routes: []Route{
				anyExact("/api/bills", Billing),
				anyExact("/api/bills", Identity),
			},
			wantErr: "shadowed",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewTable(upstreams, tt.routes)
			if err == nil {
				t.Fatal("NewTable() error = nil, want route validation error")
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("NewTable() error = %q, want substring %q", err, tt.wantErr)
			}
		})
	}
}

func TestNewTableAllowsNonShadowedOverlaps(t *testing.T) {
	upstreams := Upstreams{
		Identity: mustURL(t, "http://identity:8082"),
		Property: mustURL(t, "http://property:8080"),
	}

	tests := []struct {
		name   string
		routes []Route
	}{
		{
			name: "different methods on the same path",
			routes: []Route{
				getExact("/api/admin/users", Identity),
				postPrefix("/api/admin/users", Property),
			},
		},
		{
			name: "exact route followed by a wider prefix",
			routes: []Route{
				anyExact("/api/bills", Identity),
				anyPrefix("/api/bills", Property),
			},
		},
		{
			name: "specific child before broader parent",
			routes: []Route{
				anyPrefix("/api/admin/users/edit", Identity),
				anyPrefix("/api/admin", Property),
			},
		},
		{
			name: "specific method before any method",
			routes: []Route{
				getExact("/api/bills", Identity),
				anyExact("/api/bills", Property),
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := NewTable(upstreams, tt.routes); err != nil {
				t.Fatalf("NewTable() error = %v, want nil", err)
			}
		})
	}
}

func mustURL(t *testing.T, raw string) *url.URL {
	t.Helper()
	parsed, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("url.Parse(%q) error = %v", raw, err)
	}
	return parsed
}
