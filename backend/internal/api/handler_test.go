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
	updatedAlert   storage.AlertSummary
	updateFound    bool
	updateID       string
	updateStatus   string
	updateAssignee string
	workOrders []storage.WorkOrder
	createdWorkOrder storage.WorkOrder
	workOrderCreated bool
	workOrderAlertExists bool
	workOrderStatus string
}

func (fake *fakeStore) CreateWorkOrder(_ context.Context, item storage.WorkOrder) (storage.WorkOrder, bool, bool, error) {
    fake.createdWorkOrder = item
    return fake.createdWorkOrder, fake.workOrderCreated, fake.workOrderAlertExists, nil
}
func (fake *fakeStore) ListWorkOrders(_ context.Context, machineID, status string, limit int) ([]storage.WorkOrder, error) {
    fake.gotID, fake.workOrderStatus, fake.gotLimit = machineID, status, limit
    return fake.workOrders, nil
}
func (fake *fakeStore) UpdateWorkOrder(_ context.Context, id, status, assignedTo string) (storage.WorkOrder, bool, error) {
    fake.updateID, fake.workOrderStatus, fake.updateAssignee = id, status, assignedTo
    return storage.WorkOrder{WorkOrderID:id,Status:status}, fake.updateFound, nil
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

func (fake *fakeStore) SavePrediction(_ context.Context, prediction storage.Prediction) (bool, error) {
	fake.prediction = prediction
	return fake.inserted, nil
}

func (fake *fakeStore) ListAlerts(_ context.Context, machineID string, limit int) ([]storage.AlertSummary, error) {
	fake.gotID = machineID
	fake.gotLimit = limit
	return fake.alerts, nil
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
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/alerts?machine_id=MACHINE-001&limit=25", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.Code)
	}
	if database.gotID != "MACHINE-001" || database.gotLimit != 25 {
		t.Fatalf("filters = machine %q limit %d", database.gotID, database.gotLimit)
	}
}

func TestDashboardCORSAllowsPredictionPOST(t *testing.T) {
	handler := NewHandler(&fakeStore{})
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


func TestCreateWorkOrderFromAlert(t *testing.T) {
    database := &fakeStore{workOrderCreated:true,workOrderAlertExists:true}
    handler := NewHandler(database)
    body := `{"prediction_id":"018f3e2a-7b4c-7d91-8e6f-1234567890ab","title":"Inspect bearing assembly","description":"Check vibration trend and inspect bearing.","priority":"high","assigned_to":"maintenance-team"}`
    response:=httptest.NewRecorder()
    handler.ServeHTTP(response,httptest.NewRequest(http.MethodPost,"/api/v1/work-orders",strings.NewReader(body)))
    if response.Code!=http.StatusCreated { t.Fatalf("status=%d want 201 body=%s",response.Code,response.Body.String()) }
    if database.createdWorkOrder.Title!="Inspect bearing assembly" || database.createdWorkOrder.Priority!="high" || database.createdWorkOrder.AssignedTo==nil {
        t.Fatalf("created work order = %+v",database.createdWorkOrder)
    }
}
func TestCreateWorkOrderRejectsInvalidInputAndMissingAlert(t *testing.T) {
    handler:=NewHandler(&fakeStore{})
    for _,body:=range []string{`{"prediction_id":"bad","title":"x"}`,`{"prediction_id":"018f3e2a-7b4c-7d91-8e6f-1234567890ab","title":"x","unknown":true}`,`{"prediction_id":"018f3e2a-7b4c-7d91-8e6f-1234567890ab","title":"Inspect","priority":"urgent"}`} {
        response:=httptest.NewRecorder()
        handler.ServeHTTP(response,httptest.NewRequest(http.MethodPost,"/api/v1/work-orders",strings.NewReader(body)))
        if response.Code!=http.StatusBadRequest { t.Fatalf("body=%s status=%d want 400",body,response.Code) }
    }
    response:=httptest.NewRecorder()
    handler.ServeHTTP(response,httptest.NewRequest(http.MethodPost,"/api/v1/work-orders",strings.NewReader(`{"prediction_id":"018f3e2a-7b4c-7d91-8e6f-1234567890ab","title":"Inspect bearing"}`)))
    if response.Code!=http.StatusNotFound { t.Fatalf("missing alert status=%d want 404",response.Code) }
}
func TestListAndUpdateWorkOrders(t *testing.T) {
    database:=&fakeStore{workOrders:[]storage.WorkOrder{{WorkOrderID:"018f3e2a-7b4c-7d91-8e6f-1234567890ab",Status:"open"}},updateFound:true}
    handler:=NewHandler(database)
    response:=httptest.NewRecorder()
    handler.ServeHTTP(response,httptest.NewRequest(http.MethodGet,"/api/v1/work-orders?machine_id=MOTOR-001&status=open&limit=20",nil))
    if response.Code!=http.StatusOK || database.gotID!="MOTOR-001" || database.workOrderStatus!="open" || database.gotLimit!=20 { t.Fatalf("list status=%d filters=%+v",response.Code,database) }
    response=httptest.NewRecorder()
    handler.ServeHTTP(response,httptest.NewRequest(http.MethodPatch,"/api/v1/work-orders/018f3e2a-7b4c-7d91-8e6f-1234567890ab",strings.NewReader(`{"status":"completed","assigned_to":"tech-1"}`)))
    if response.Code!=http.StatusOK || database.workOrderStatus!="completed" || database.updateAssignee!="tech-1" { t.Fatalf("update status=%d body=%s",response.Code,response.Body.String()) }
}
