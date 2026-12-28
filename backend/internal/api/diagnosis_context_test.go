package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Git-paradox/LapseSense/backend/internal/storage"
	"github.com/Git-paradox/LapseSense/backend/internal/telemetry"
)

func TestGetDiagnosisContextSeparatesFactsFromInterpretation(t *testing.T) {
	id := "018f3e2a-7b4c-7d91-8e6f-1234567890ab"
	start := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	topFeature := "vibration_rms"
	database := &evidenceFakeStore{
		found: true,
		evidence: storage.AlertEvidence{
			Alert: storage.AlertSummary{
				PredictionID:         id,
				MachineID:            "MOTOR-001",
				RunID:                "run-001",
				PredictedAt:          start.Add(7 * time.Second),
				ModelName:            "isolation_forest",
				ModelVersion:         "1.0.0",
				AnomalyScore:         0.82,
				Threshold:             0.61,
				Severity:              "high",
				TopFeature:            &topFeature,
				FeatureContributions: map[string]float64{"vibration_rms": 0.82},
			},
			Window: &storage.EvidenceWindow{From: start, To: start.Add(7 * time.Second)},
			Telemetry: []storage.EvidenceTelemetry{{
				EventID:   "018f3e2a-7b4c-7d91-8e6f-1234567890cd",
				MachineID: "MOTOR-001",
				RunID:     "run-001",
				Timestamp: start,
				Sensors: telemetry.SensorReadings{
					TemperatureC: 61,
					VibrationMMS: 3.2,
					RPM:          1400,
					LoadPercent:  72,
				},
			}},
		},
	}
	handler := NewHandler(database)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/alerts/"+id+"/diagnosis-context", nil))

	if response.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
	body := response.Body.String()
	for _, required := range []string{
		"\"schema_version\":\"1.0\"",
		"\"facts\"",
		"\"source\":\"simulator_persisted_telemetry\"",
		"\"is_physical_measurement\":false",
		"\"telemetry\"",
		"\"model_interpretation\"",
		"\"source\":\"stored_anomaly_model_output\"",
		"\"anomaly_score\":0.82",
		"\"threshold\":0.61",
		"physical root cause",
	} {
		if !strings.Contains(body, required) {
			t.Errorf("diagnosis context missing %q: %s", required, body)
		}
	}
	if strings.Contains(body, "\"fault\"") {
		t.Fatalf("simulator ground truth leaked into diagnosis context: %s", body)
	}
	if database.gotPredictionID != id {
		t.Fatalf("queried prediction ID %q, want %q", database.gotPredictionID, id)
	}
}

func TestGetDiagnosisContextRejectsInvalidAndMissingAlerts(t *testing.T) {
	handler := NewHandler(&evidenceFakeStore{})
	for path, want := range map[string]int{
		"/api/v1/alerts/not-a-uuid/diagnosis-context":                            http.StatusBadRequest,
		"/api/v1/alerts/018f3e2a-7b4c-7d91-8e6f-1234567890ab/diagnosis-context": http.StatusNotFound,
	} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		if response.Code != want {
			t.Errorf("path=%s status=%d want=%d", path, response.Code, want)
		}
	}
}
