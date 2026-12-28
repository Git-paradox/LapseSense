package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Git-paradox/LapseSense/backend/internal/storage"
)

type evidenceFakeStore struct {
	fakeStore
	evidence storage.AlertEvidence
	found bool
	err error
	gotPredictionID string
}

func (fake *evidenceFakeStore) GetAlertEvidence(_ context.Context, predictionID string) (storage.AlertEvidence, bool, error) {
	fake.gotPredictionID = predictionID
	return fake.evidence, fake.found, fake.err
}

func TestGetAlertEvidenceReturnsGroundedContext(t *testing.T) {
	id := "018f3e2a-7b4c-7d91-8e6f-1234567890ab"
	start := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	database := &evidenceFakeStore{
		found: true,
		evidence: storage.AlertEvidence{
			Alert: storage.AlertSummary{PredictionID: id, MachineID: "MOTOR-001", Severity: "high"},
			Window: &storage.EvidenceWindow{From: start, To: start.Add(7 * time.Second)},
			Telemetry: []storage.EvidenceTelemetry{{
				EventID: "018f3e2a-7b4c-7d91-8e6f-1234567890cd",
				MachineID: "MOTOR-001", Timestamp: start,
				Sensors: struct {
					TemperatureC float64 `json:"temperature_c"`
					VibrationMMS float64 `json:"vibration_mm_s"`
					RPM float64 `json:"rpm"`
					LoadPercent float64 `json:"load_percent"`
				}{TemperatureC: 61, VibrationMMS: 3.2, RPM: 1400, LoadPercent: 72},
			}},
		},
	}
	handler := NewHandler(database)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/alerts/"+id+"/evidence", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
	if database.gotPredictionID != id || !strings.Contains(response.Body.String(), "vibration_mm_s") ||
		!strings.Contains(response.Body.String(), "2026-12-28T12:00:00Z") {
		t.Fatalf("evidence response missing grounded fields: %s", response.Body.String())
	}
	if strings.Contains(response.Body.String(), "\"fault\"") {
		t.Fatalf("simulator ground truth leaked into diagnosis evidence: %s", response.Body.String())
	}
}

func TestGetAlertEvidenceValidatesAndFindsAlert(t *testing.T) {
	handler := NewHandler(&evidenceFakeStore{})
	for path, want := range map[string]int{
		"/api/v1/alerts/not-a-uuid/evidence": http.StatusBadRequest,
		"/api/v1/alerts/018f3e2a-7b4c-7d91-8e6f-1234567890ab/evidence": http.StatusNotFound,
	} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		if response.Code != want {
			t.Fatalf("path=%s status=%d want=%d", path, response.Code, want)
		}
	}
}
