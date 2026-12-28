package api

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Git-paradox/LapseSense/backend/internal/storage"
)

type fakeStore struct {
	pingErr  error
	machines []storage.MachineSummary
	events   []storage.TelemetryRecord
	gotID    string
	gotFrom  time.Time
	gotTo    time.Time
	gotLimit int
}

func (fake *fakeStore) Ping(context.Context) error { return fake.pingErr }

func (fake *fakeStore) ListMachines(context.Context) ([]storage.MachineSummary, error) {
	return fake.machines, nil
}

func (fake *fakeStore) ListTelemetry(_ context.Context, machineID string, from, to time.Time, limit int) ([]storage.TelemetryRecord, error) {
	fake.gotID = machineID
	fake.gotFrom = from
	fake.gotTo = to
	fake.gotLimit = limit
	return fake.events, nil
}

func TestHealthAndReadiness(t *testing.T) {
	database := &fakeStore{}
	handler := NewHandler(database)

	health := httptest.NewRecorder()
	handler.ServeHTTP(health, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if health.Code != http.StatusOK {
		t.Fatalf("health status = %d, want %d", health.Code, http.StatusOK)
	}

	ready := httptest.NewRecorder()
	handler.ServeHTTP(ready, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if ready.Code != http.StatusOK {
		t.Fatalf("ready status = %d, want %d", ready.Code, http.StatusOK)
	}

	database.pingErr = errors.New("database unavailable")
	ready = httptest.NewRecorder()
	handler.ServeHTTP(ready, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if ready.Code != http.StatusServiceUnavailable {
		t.Fatalf("unready status = %d, want %d", ready.Code, http.StatusServiceUnavailable)
	}
}

func TestListMachines(t *testing.T) {
	database := &fakeStore{machines: []storage.MachineSummary{{MachineID: "MACHINE-001", EventCount: 12}}}
	handler := NewHandler(database)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/machines", nil))

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
	}
	if !strings.Contains(response.Body.String(), "MACHINE-001") {
		t.Fatalf("response does not contain machine: %s", response.Body.String())
	}
}

func TestListTelemetryValidatesQuery(t *testing.T) {
	database := &fakeStore{}
	handler := NewHandler(database)

	tests := []struct {
		name string
		path string
	}{
		{"invalid from", "/api/v1/machines/MACHINE-001/telemetry?from=not-a-time"},
		{"invalid to", "/api/v1/machines/MACHINE-001/telemetry?to=not-a-time"},
		{"invalid limit", "/api/v1/machines/MACHINE-001/telemetry?limit=0"},
		{"limit too high", "/api/v1/machines/MACHINE-001/telemetry?limit=501"},
		{"reversed range", "/api/v1/machines/MACHINE-001/telemetry?from=2026-01-02T00:00:00Z&to=2026-01-01T00:00:00Z"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, test.path, nil))
			if response.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want %d; body=%s", response.Code, http.StatusBadRequest, response.Body.String())
			}
		})
	}
}

func TestListTelemetryPassesFiltersToStore(t *testing.T) {
	database := &fakeStore{}
	handler := NewHandler(database)
	path := "/api/v1/machines/MACHINE-009/telemetry?from=2026-01-01T00:00:00Z&to=2026-01-02T00:00:00Z&limit=25"
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body=%s", response.Code, http.StatusOK, response.Body.String())
	}
	if database.gotID != "MACHINE-009" || database.gotLimit != 25 {
		t.Fatalf("store filters = machine %q limit %d", database.gotID, database.gotLimit)
	}
	if !database.gotFrom.Equal(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("from = %s", database.gotFrom)
	}
	if !database.gotTo.Equal(time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("to = %s", database.gotTo)
	}
}

func TestDashboardCORSAllowsOnlyLocalOrigins(t *testing.T) {
	handler := NewHandler(&fakeStore{})

	allowed := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodOptions, "/api/v1/machines", nil)
	request.Header.Set("Origin", "http://localhost:5173")
	handler.ServeHTTP(allowed, request)
	if allowed.Code != http.StatusNoContent {
		t.Fatalf("allowed preflight status = %d, want %d", allowed.Code, http.StatusNoContent)
	}
	if got := allowed.Header().Get("Access-Control-Allow-Origin"); got != "http://localhost:5173" {
		t.Fatalf("allow origin = %q", got)
	}

	blocked := httptest.NewRecorder()
	request = httptest.NewRequest(http.MethodOptions, "/api/v1/machines", nil)
	request.Header.Set("Origin", "https://untrusted.example")
	handler.ServeHTTP(blocked, request)
	if blocked.Code != http.StatusForbidden {
		t.Fatalf("untrusted preflight status = %d, want %d", blocked.Code, http.StatusForbidden)
	}
}
