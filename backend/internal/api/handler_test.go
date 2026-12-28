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
	pingErr        error
	machines       []storage.MachineSummary
	events         []storage.TelemetryRecord
	alerts         []storage.AlertSummary
	prediction     storage.Prediction
	inserted       bool
	gotID          string
	gotFrom        time.Time
	gotTo          time.Time
	gotLimit       int
	gotOffset      int
	gotSearch      string
	gotStatus      string
	gotSeverity    string
	updatedAlert   storage.AlertSummary
	updateFound    bool
	updateID       string
	updateStatus   string
	updateAssignee string
}

func (fake *fakeStore) Ping(context.Context) error { return fake.pingErr }

func (fake *fakeStore) ListMachines(_ context.Context, search string, limit, offset int) ([]storage.MachineSummary, int, error) {
	fake.gotSearch, fake.gotLimit, fake.gotOffset = search, limit, offset
	return fake.machines, len(fake.machines), nil
}

func (fake *fakeStore) ListTelemetry(_ context.Context, machineID string, from, to time.Time, limit, offset int) ([]storage.TelemetryRecord, int, error) {
	fake.gotID = machineID
	fake.gotFrom = from
	fake.gotTo = to
	fake.gotLimit, fake.gotOffset = limit, offset
	return fake.events, len(fake.events), nil
}

func (fake *fakeStore) SavePrediction(_ context.Context, prediction storage.Prediction) (bool, error) {
	fake.prediction = prediction
	return fake.inserted, nil
}

func (fake *fakeStore) ListAlerts(_ context.Context, machineID, status, severity string, limit, offset int) ([]storage.AlertSummary, int, error) {
	fake.gotID, fake.gotStatus, fake.gotSeverity = machineID, status, severity
	fake.gotLimit, fake.gotOffset = limit, offset
	return fake.alerts, len(fake.alerts), nil
}

func (fake *fakeStore) UpdateAlert(_ context.Context, predictionID, status, assignedTo string) (storage.AlertSummary, bool, error) {
	fake.updateID, fake.updateStatus, fake.updateAssignee = predictionID, status, assignedTo
	return fake.updatedAlert, fake.updateFound, nil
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
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/machines?search=MOTOR&page=2&limit=10", nil))

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
	}
	if database.gotSearch != "MOTOR" || database.gotLimit != 10 || database.gotOffset != 10 {
		t.Fatalf("machine query params = search %q limit %d offset %d", database.gotSearch, database.gotLimit, database.gotOffset)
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
		{"invalid page", "/api/v1/machines/MACHINE-001/telemetry?page=0"},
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
	path := "/api/v1/machines/MACHINE-009/telemetry?from=2026-01-01T00:00:00Z&to=2026-01-02T00:00:00Z&limit=25&page=2"
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body=%s", response.Code, http.StatusOK, response.Body.String())
	}
	if database.gotID != "MACHINE-009" || database.gotLimit != 25 || database.gotOffset != 25 {
		t.Fatalf("store filters = machine %q limit %d", database.gotID, database.gotLimit)
	}
	if !database.gotFrom.Equal(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("from = %s", database.gotFrom)
	}
	if !database.gotTo.Equal(time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("to = %s", database.gotTo)
	}
}

func TestCreatePredictionAndValidatePayload(t *testing.T) {
	severity := "high"
	body := `{
		"prediction_id":"018f3e2a-7b4c-7d91-8e6f-1234567890ab",
		"machine_id":"MACHINE-001",
		"run_id":"018f3e2a-7b4c-7d91-8e6f-1234567890cd",
		"predicted_at":"2026-12-28T12:00:00Z",
		"model_name":"isolation_forest",
		"model_version":"1.0.0",
		"anomaly_score":0.42,
		"threshold":0.31,
		"is_anomaly":true,
		"severity":"high",
		"top_feature":"vibration_rms",
		"top_feature_contribution":0.12,
		"feature_contributions":{"vibration_rms":0.12},
		"model_metadata":{"training_samples":120}
	}`
	database := &fakeStore{inserted: true}
	handler := NewHandler(database)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/api/v1/predictions", strings.NewReader(body)))
	if response.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d; body=%s", response.Code, http.StatusCreated, response.Body.String())
	}
	if !database.prediction.IsAnomaly || database.prediction.Severity == nil || *database.prediction.Severity != severity {
		t.Fatalf("stored prediction = %+v", database.prediction)
	}
}

func TestCreatePredictionRejectsInvalidAndUnknownFields(t *testing.T) {
	database := &fakeStore{}
	handler := NewHandler(database)
	for _, body := range []string{
		`{"prediction_id":"bad"}`,
		`{"unexpected":true}`,
		`{"prediction_id":"018f3e2a-7b4c-7d91-8e6f-1234567890ab","machine_id":"MACHINE-001","run_id":"018f3e2a-7b4c-7d91-8e6f-1234567890cd","predicted_at":"2026-12-28T12:00:00Z","model_name":"if","model_version":"1","anomaly_score":0.5,"threshold":0.3,"is_anomaly":true}`,
	} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/api/v1/predictions", strings.NewReader(body)))
		if response.Code != http.StatusBadRequest {
			t.Fatalf("body %s status = %d, want 400", body, response.Code)
		}
	}
}

func TestListAlertsPassesFilters(t *testing.T) {
	database := &fakeStore{alerts: []storage.AlertSummary{{MachineID: "MACHINE-001", Severity: "high"}}}
	handler := NewHandler(database)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/alerts?machine_id=MACHINE-001&status=open&severity=high&limit=25&page=3", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.Code)
	}
	if database.gotID != "MACHINE-001" || database.gotStatus != "open" || database.gotSeverity != "high" || database.gotLimit != 25 || database.gotOffset != 50 {
		t.Fatalf("filters = machine %q limit %d", database.gotID, database.gotLimit)
	}
}

func TestDashboardCORSAllowsPredictionPOST(t *testing.T) {
	handler := withDashboardCORS(NewHandler(&fakeStore{}))
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodOptions, "/api/v1/predictions", nil)
	request.Header.Set("Origin", "http://localhost:5173")
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusNoContent {
		t.Fatalf("preflight status = %d, want 204", response.Code)
	}
	if !strings.Contains(response.Header().Get("Access-Control-Allow-Methods"), "POST") || !strings.Contains(response.Header().Get("Access-Control-Allow-Methods"), "PATCH") {
		t.Fatalf("allowed methods = %q, want POST", response.Header().Get("Access-Control-Allow-Methods"))
	}
	if !strings.Contains(response.Header().Get("Access-Control-Allow-Headers"), "Authorization") {
		t.Fatalf("allowed headers = %q, want Authorization", response.Header().Get("Access-Control-Allow-Headers"))
	}
}

func TestUpdateAlertLifecycle(t *testing.T) {
	id := "018f3e2a-7b4c-7d91-8e6f-1234567890ab"
	database := &fakeStore{
		updateFound: true,
		updatedAlert: storage.AlertSummary{
			PredictionID: id, Status: "acknowledged",
		},
	}
	handler := NewHandler(database)
	body := `{"status":"acknowledged","assigned_to":"operator@example.test"}`
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodPatch, "/api/v1/alerts/"+id, strings.NewReader(body)))
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", response.Code, response.Body.String())
	}
	if database.updateID != id || database.updateStatus != "acknowledged" || database.updateAssignee != "operator@example.test" {
		t.Fatalf("update args = %q %q %q", database.updateID, database.updateStatus, database.updateAssignee)
	}
}

func TestUpdateAlertRejectsInvalidRequests(t *testing.T) {
	handler := NewHandler(&fakeStore{})
	id := "018f3e2a-7b4c-7d91-8e6f-1234567890ab"
	for _, body := range []string{
		`{"status":"closed"}`,
		`{"status":"open","unknown":true}`,
		`{"status":"acknowledged","assigned_to":"` + strings.Repeat("x", 121) + `"}`,
	} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodPatch, "/api/v1/alerts/"+id, strings.NewReader(body)))
		if response.Code != http.StatusBadRequest {
			t.Fatalf("body %s status = %d, want 400", body, response.Code)
		}
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodPatch, "/api/v1/alerts/not-a-uuid", strings.NewReader(`{"status":"open"}`)))
	if response.Code != http.StatusBadRequest {
		t.Fatalf("invalid ID status = %d, want 400", response.Code)
	}
}

func TestUpdateAlertReturnsNotFound(t *testing.T) {
	handler := NewHandler(&fakeStore{})
	id := "018f3e2a-7b4c-7d91-8e6f-1234567890ab"
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodPatch, "/api/v1/alerts/"+id, strings.NewReader(`{"status":"resolved"}`)))
	if response.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", response.Code)
	}
}

func TestDashboardCORSHeadersArePresentOnProtectedErrors(t *testing.T) {
	handler := withDashboardCORS(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusTooManyRequests, "rate_limit_exceeded")
	}))
	request := httptest.NewRequest(http.MethodGet, "/api/v1/machines", nil)
	request.Header.Set("Origin", "http://localhost:5173")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusTooManyRequests {
		t.Fatalf("status = %d, want 429", response.Code)
	}
	if response.Header().Get("Access-Control-Allow-Origin") != "http://localhost:5173" {
		t.Fatalf("CORS origin header missing on error response: %v", response.Header())
	}
}
