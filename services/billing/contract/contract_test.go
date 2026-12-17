package contract_test

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"sort"
	"strings"
	"testing"
	"time"
)

// This test compares the live Java core with the live Go billing service. Set:
//
//	CORE_BASE_URL     default http://127.0.0.1:19090
//	BILLING_BASE_URL  default http://127.0.0.1:18080
//	CONTRACT_ADMIN_TOKEN
//	CONTRACT_USER_TOKEN
//
// The test is read-only and skips when the tokens are absent. Writes are
// covered by the REA parity scenario documented in docs/verification.md.

type result struct {
	status int
	body   string
}

func baseURL(name, fallback string) string {
	if value := strings.TrimRight(strings.TrimSpace(os.Getenv(name)), "/"); value != "" {
		return value
	}
	return fallback
}

func call(t *testing.T, base, path, method, token string) result {
	t.Helper()
	request, err := http.NewRequest(method, base+path, nil)
	if err != nil {
		t.Fatalf("create request: %v", err)
	}
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	client := &http.Client{Timeout: 10 * time.Second}
	response, err := client.Do(request)
	if err != nil {
		t.Fatalf("call %s: %v", path, err)
	}
	defer func() {
		_ = response.Body.Close()
	}()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return result{status: response.StatusCode, body: string(body)}
}

func canonicalBody(t *testing.T, raw string) string {
	t.Helper()
	if strings.TrimSpace(raw) == "" {
		return ""
	}
	var value any
	if err := json.Unmarshal([]byte(raw), &value); err != nil {
		// Text/plain responses (admin create/edit/confirm errors) are compared
		// verbatim.
		return "text:" + raw
	}
	return canonical(t, normalize(value))
}

func normalize(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		out := make(map[string]any, len(typed))
		for key, item := range typed {
			switch key {
			case "createdAt", "lastCheckTime", "timestamp":
				out[key] = "<timestamp>"
			case "paymentReferenceCode":
				if text, ok := item.(string); ok {
					out[key] = normalizeReference(text)
					continue
				}
				out[key] = normalize(item)
			default:
				out[key] = normalize(item)
			}
		}
		return out
	case []any:
		out := make([]any, 0, len(typed))
		for _, item := range typed {
			out = append(out, normalize(item))
		}
		sort.SliceStable(out, func(i, j int) bool {
			left, _ := out[i].(map[string]any)["id"].(float64)
			right, _ := out[j].(map[string]any)["id"].(float64)
			return left < right
		})
		return out
	default:
		return typed
	}
}

func normalizeReference(value string) string {
	if len(value) > 15 && strings.HasPrefix(value, "RF") {
		return value[:len(value)-14] + "<ts>"
	}
	return value
}

func canonical(t *testing.T, value any) string {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal canonical: %v", err)
	}
	return string(raw)
}

func TestCoreBillingParityReadOnly(t *testing.T) {
	admin := strings.TrimSpace(os.Getenv("CONTRACT_ADMIN_TOKEN"))
	user := strings.TrimSpace(os.Getenv("CONTRACT_USER_TOKEN"))
	if admin == "" || user == "" {
		t.Skip("CONTRACT_ADMIN_TOKEN/CONTRACT_USER_TOKEN are not set")
	}

	core := baseURL("CORE_BASE_URL", "http://127.0.0.1:19090")
	billing := baseURL("BILLING_BASE_URL", "http://127.0.0.1:18080")

	cases := []struct {
		name    string
		method  string
		path    string
		token   string
		compare bool
	}{
		{name: "list", path: "/api/bills/list", token: admin, compare: true},
		{name: "filter-and", path: "/api/bills/filter?status=UNPAID%7CPAID&floors=1%7C2&filterLogic=AND", token: admin, compare: true},
		{name: "filter-or", path: "/api/bills/filter?apartmentNumber=A0001&status=PAID&filterLogic=OR", token: admin, compare: true},
		{name: "filter-floors", path: "/api/bills/filter?floors=1,2", token: admin, compare: true},
		{name: "filter-invalid-status", path: "/api/bills/filter?status=INVALID", token: admin, compare: true},
		{name: "filter-or-empty", path: "/api/bills/filter?filterLogic=OR", token: admin, compare: true},
		{name: "detail-1", path: "/api/bills/1", token: admin, compare: true},
		{name: "detail-999", path: "/api/bills/999", token: admin, compare: false},
		{name: "admin-list", path: "/api/admin/bills", token: admin, compare: true},
		{name: "admin-detail-1", path: "/api/admin/bills/1", token: admin, compare: true},
		{name: "admin-detail-999", path: "/api/admin/bills/999", token: admin, compare: false},
		{name: "admin-delete-missing", method: http.MethodDelete, path: "/api/admin/bills/999", token: admin, compare: false},
		{name: "admin-confirm-missing", method: http.MethodPost, path: "/api/admin/bills/999/confirm-payment", token: admin, compare: true},
		{name: "public-delete-missing", method: http.MethodDelete, path: "/api/bills/999", token: admin, compare: true},
		{name: "user-admin", path: "/api/admin/bills", token: user, compare: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			method := tc.method
			if method == "" {
				method = http.MethodGet
			}
			coreResult := call(t, core, tc.path, method, tc.token)
			billingResult := call(t, billing, tc.path, method, tc.token)
			if coreResult.status != billingResult.status {
				t.Fatalf("status core=%d billing=%d coreBody=%q billingBody=%q",
					coreResult.status, billingResult.status, coreResult.body, billingResult.body)
			}
			if !tc.compare {
				return
			}
			coreJSON := canonicalBody(t, coreResult.body)
			billingJSON := canonicalBody(t, billingResult.body)
			if coreJSON != billingJSON {
				t.Fatalf("body mismatch\ncore=%s\nbilling=%s", coreJSON, billingJSON)
			}
		})
	}

	t.Run("no-token deviation", func(t *testing.T) {
		coreResult := call(t, core, "/api/bills/list", http.MethodGet, "")
		billingResult := call(t, billing, "/api/bills/list", http.MethodGet, "")
		if coreResult.status != http.StatusForbidden {
			t.Fatalf("core status = %d, want 403", coreResult.status)
		}
		if billingResult.status != http.StatusUnauthorized {
			t.Fatalf("billing status = %d, want 401", billingResult.status)
		}
	})
}
