package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNewAuthMiddlewareRequiresDistinctCredentials(t *testing.T) {
	for _, pair := range [][2]string{{"", "analytics"}, {"operator", ""}, {"same", "same"}} {
		if _, err := NewAuthMiddleware(pair[0], pair[1]); err == nil {
			t.Fatalf("NewAuthMiddleware(%q, %q) expected an error", pair[0], pair[1])
		}
	}
}

func TestAuthMiddlewareRolePermissions(t *testing.T) {
	middleware, err := NewAuthMiddleware("operator-secret", "analytics-secret")
	if err != nil {
		t.Fatal(err)
	}
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	handler := middleware(next)

	tests := []struct {
		name, method, path, token string
		want                      int
	}{
		{"missing key", http.MethodGet, "/api/v1/machines", "", http.StatusUnauthorized},
		{"malformed scheme", http.MethodGet, "/api/v1/machines", "Basic operator-secret", http.StatusUnauthorized},
		{"wrong key", http.MethodGet, "/api/v1/machines", "Bearer wrong", http.StatusUnauthorized},
		{"operator read", http.MethodGet, "/api/v1/machines", "Bearer operator-secret", http.StatusNoContent},
		{"operator workflow write", http.MethodPatch, "/api/v1/alerts/123", "Bearer operator-secret", http.StatusNoContent},
		{"operator cannot ingest predictions", http.MethodPost, "/api/v1/predictions", "Bearer operator-secret", http.StatusForbidden},
		{"analytics machine inventory read", http.MethodGet, "/api/v1/machines", "Bearer analytics-secret", http.StatusNoContent},
		{"analytics telemetry read", http.MethodGet, "/api/v1/machines/MOTOR-001/telemetry", "Bearer analytics-secret", http.StatusNoContent},
		{"analytics prediction ingest", http.MethodPost, "/api/v1/predictions", "Bearer analytics-secret", http.StatusNoContent},
		{"analytics cannot read alerts", http.MethodGet, "/api/v1/alerts", "Bearer analytics-secret", http.StatusForbidden},
		{"analytics cannot open telemetry stream", http.MethodGet, "/api/v1/machines/MOTOR-001/stream", "Bearer analytics-secret", http.StatusForbidden},
		{"analytics cannot write work orders", http.MethodPost, "/api/v1/work-orders", "Bearer analytics-secret", http.StatusForbidden},
		{"health remains public", http.MethodGet, "/healthz", "", http.StatusNoContent},
		{"readiness remains public", http.MethodGet, "/readyz", "", http.StatusNoContent},
		{"preflight remains public", http.MethodOptions, "/api/v1/machines", "", http.StatusNoContent},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(test.method, test.path, nil)
			if test.token != "" {
				request.Header.Set("Authorization", test.token)
			}
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != test.want {
				t.Fatalf("status = %d, want %d; body=%s", response.Code, test.want, response.Body.String())
			}
		})
	}
}
