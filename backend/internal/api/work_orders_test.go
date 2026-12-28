package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Git-paradox/LapseSense/backend/internal/storage"
)

type workOrderFakeStore struct {
	fakeStore
	created     storage.WorkOrder
	items       []storage.WorkOrder
	found       bool
	alertExists bool
	inserted    bool
	status      string
	priority    string
	gotOffset   int
	assignee    string
}

func (fake *workOrderFakeStore) CreateWorkOrder(_ context.Context, item storage.WorkOrder) (storage.WorkOrder, bool, bool, error) {
	fake.created = item
	return item, fake.inserted, fake.alertExists, nil
}

func (fake *workOrderFakeStore) ListWorkOrders(_ context.Context, machineID, status, priority string, limit, offset int) ([]storage.WorkOrder, int, error) {
	fake.gotID, fake.status, fake.priority, fake.gotLimit, fake.gotOffset = machineID, status, priority, limit, offset
	return fake.items, len(fake.items), nil
}

func (fake *workOrderFakeStore) UpdateWorkOrder(_ context.Context, id, status, assignedTo string) (storage.WorkOrder, bool, error) {
	fake.updateID, fake.status, fake.assignee = id, status, assignedTo
	return storage.WorkOrder{WorkOrderID: id, Status: status}, fake.found, nil
}

func TestCreateWorkOrderFromAlert(t *testing.T) {
	database := &workOrderFakeStore{inserted: true, alertExists: true}
	handler := NewHandler(database)
	body := `{"prediction_id":"018f3e2a-7b4c-7d91-8e6f-1234567890ab","title":"Inspect bearing assembly","description":"Check vibration trend and inspect bearing.","priority":"high","assigned_to":"maintenance-team"}`
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/api/v1/work-orders", strings.NewReader(body)))
	if response.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201; body=%s", response.Code, response.Body.String())
	}
	if database.created.Title != "Inspect bearing assembly" || database.created.Priority != "high" || database.created.AssignedTo == nil {
		t.Fatalf("created work order = %+v", database.created)
	}
}

func TestCreateWorkOrderRejectsInvalidInputAndMissingAlert(t *testing.T) {
	handler := NewHandler(&workOrderFakeStore{})
	for _, body := range []string{
		`{"prediction_id":"bad","title":"x"}`,
		`{"prediction_id":"018f3e2a-7b4c-7d91-8e6f-1234567890ab","title":"x","unknown":true}`,
		`{"prediction_id":"018f3e2a-7b4c-7d91-8e6f-1234567890ab","title":"Inspect","priority":"urgent"}`,
	} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/api/v1/work-orders", strings.NewReader(body)))
		if response.Code != http.StatusBadRequest {
			t.Fatalf("body=%s status=%d, want 400", body, response.Code)
		}
	}
	response := httptest.NewRecorder()
	body := `{"prediction_id":"018f3e2a-7b4c-7d91-8e6f-1234567890ab","title":"Inspect bearing"}`
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/api/v1/work-orders", strings.NewReader(body)))
	if response.Code != http.StatusNotFound {
		t.Fatalf("missing alert status=%d, want 404", response.Code)
	}
}

func TestListAndUpdateWorkOrders(t *testing.T) {
	database := &workOrderFakeStore{
		items: []storage.WorkOrder{{WorkOrderID: "018f3e2a-7b4c-7d91-8e6f-1234567890ab", Status: "open"}},
		found: true,
	}
	handler := NewHandler(database)
	response := httptest.NewRecorder()
	path := "/api/v1/work-orders?machine_id=MOTOR-001&status=open&priority=high&limit=20&page=2"
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
	if response.Code != http.StatusOK || database.gotID != "MOTOR-001" || database.status != "open" || database.priority != "high" || database.gotLimit != 20 || database.gotOffset != 20 {
		t.Fatalf("list status=%d filters=%+v", response.Code, database)
	}
	response = httptest.NewRecorder()
	id := "018f3e2a-7b4c-7d91-8e6f-1234567890ab"
	body := `{"status":"completed","assigned_to":"tech-1"}`
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodPatch, "/api/v1/work-orders/"+id, strings.NewReader(body)))
	if response.Code != http.StatusOK || database.status != "completed" || database.assignee != "tech-1" {
		t.Fatalf("update status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestWorkOrderRejectsInvalidStatusAndIdentifier(t *testing.T) {
	handler := NewHandler(&workOrderFakeStore{})
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/work-orders?status=waiting", nil))
	if response.Code != http.StatusBadRequest {
		t.Fatalf("invalid list status=%d, want 400", response.Code)
	}
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodPatch, "/api/v1/work-orders/not-a-uuid", strings.NewReader(`{"status":"open"}`)))
	if response.Code != http.StatusBadRequest {
		t.Fatalf("invalid ID status=%d, want 400", response.Code)
	}
}
