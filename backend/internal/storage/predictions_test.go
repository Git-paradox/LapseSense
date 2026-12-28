package storage

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/Git-paradox/LapseSense/backend/internal/telemetry"
)

func TestPredictionPersistenceAndAlertQuery(t *testing.T) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("TEST_DATABASE_URL is not set; skipping PostgreSQL integration test")
	}
	ctx := context.Background()
	store, err := New(ctx, databaseURL)
	if err != nil {
		t.Fatalf("connect to test PostgreSQL: %v", err)
	}
	defer store.Close()

	machineID := "prediction-test-" + testUUID(t)
	runID := testUUID(t)
	event := testTelemetryEvent(t, machineID, runID, 1)
	if _, err := store.Save(ctx, event); err != nil {
		t.Fatalf("seed telemetry run: %v", err)
	}
	defer func() {
		_, _ = store.pool.Exec(ctx, "DELETE FROM maintenance_work_orders WHERE machine_id = $1", machineID)
		_, _ = store.pool.Exec(ctx, "DELETE FROM anomaly_predictions WHERE machine_id = $1", machineID)
		_, _ = store.pool.Exec(ctx, "DELETE FROM telemetry_events WHERE machine_id = $1", machineID)
		_, _ = store.pool.Exec(ctx, "DELETE FROM simulation_runs WHERE machine_id = $1", machineID)
		_, _ = store.pool.Exec(ctx, "DELETE FROM machines WHERE machine_id = $1", machineID)
	}()

	severity := "high"
	feature := "vibration_rms"
	contribution := 0.18
	prediction := Prediction{
		PredictionID:           testUUID(t),
		MachineID:              machineID,
		RunID:                  runID,
		PredictedAt:            event.Timestamp,
		ModelName:              "isolation_forest",
		ModelVersion:           "1.0.0",
		AnomalyScore:           0.42,
		Threshold:              0.31,
		IsAnomaly:              true,
		Severity:               &severity,
		TopFeature:             &feature,
		TopFeatureContribution: &contribution,
		FeatureContributions:   map[string]float64{"vibration_rms": 0.18},
		ModelMetadata:          map[string]any{"training_samples": float64(120)},
	}
	inserted, err := store.SavePrediction(ctx, prediction)
	if err != nil || !inserted {
		t.Fatalf("first SavePrediction() = inserted %v, err %v", inserted, err)
	}
	inserted, err = store.SavePrediction(ctx, prediction)
	if err != nil || inserted {
		t.Fatalf("duplicate SavePrediction() = inserted %v, err %v; want false, nil", inserted, err)
	}

	alerts, alertTotal, err := store.ListAlerts(ctx, machineID, "", "", 10, 0)
	if err != nil {
		t.Fatalf("ListAlerts() error = %v", err)
	}
	if alertTotal != 1 {
		t.Fatalf("alert total = %d, want 1", alertTotal)
	}
	if len(alerts) != 1 {
		t.Fatalf("alerts = %d, want 1", len(alerts))
	}
	if alerts[0].PredictionID != prediction.PredictionID || alerts[0].Severity != "high" ||
		alerts[0].FeatureContributions["vibration_rms"] != contribution || alerts[0].Status != "open" {
		t.Fatalf("alert payload = %+v", alerts[0])
	}

	assigned := "operator@example.test"
	updated, found, err := store.UpdateAlert(ctx, prediction.PredictionID, "acknowledged", assigned)
	if err != nil || !found || updated.Status != "acknowledged" || updated.AssignedTo == nil || *updated.AssignedTo != assigned {
		t.Fatalf("UpdateAlert() = %+v, found %v, err %v", updated, found, err)
	}
	updated, found, err = store.UpdateAlert(ctx, prediction.PredictionID, "resolved", "")
	if err != nil || !found || updated.Status != "resolved" || updated.AssignedTo != nil {
		t.Fatalf("resolve UpdateAlert() = %+v, found %v, err %v", updated, found, err)
	}

	assignee := "maintenance-team"
	workOrder := WorkOrder{
		WorkOrderID: testUUID(t), PredictionID: prediction.PredictionID,
		Title: "Inspect bearing assembly", Description: "Inspect vibration evidence and bearing condition.",
		Priority: "high", AssignedTo: &assignee,
	}
	created, inserted, alertExists, err := store.CreateWorkOrder(ctx, workOrder)
	if err != nil || !inserted || !alertExists {
		t.Fatalf("CreateWorkOrder() = %+v inserted=%v alertExists=%v err=%v", created, inserted, alertExists, err)
	}
	repeated, inserted, alertExists, err := store.CreateWorkOrder(ctx, WorkOrder{
		WorkOrderID: testUUID(t), PredictionID: prediction.PredictionID, Title: "Duplicate should not replace",
	})
	if err != nil || inserted || !alertExists || repeated.WorkOrderID != workOrder.WorkOrderID || repeated.Priority != "high" {
		t.Fatalf("idempotent CreateWorkOrder() = %+v inserted=%v alertExists=%v err=%v", repeated, inserted, alertExists, err)
	}
	orders, orderTotal, err := store.ListWorkOrders(ctx, machineID, "open", "", 10, 0)
	if err != nil || orderTotal != 1 || len(orders) != 1 || orders[0].Title != workOrder.Title {
		t.Fatalf("ListWorkOrders() = %+v err=%v", orders, err)
	}
	updatedOrder, found, err := store.UpdateWorkOrder(ctx, workOrder.WorkOrderID, "completed", "")
	if err != nil || !found || updatedOrder.Status != "completed" || updatedOrder.CompletedAt == nil {
		t.Fatalf("UpdateWorkOrder() = %+v found=%v err=%v", updatedOrder, found, err)
	}
	updatedOrder, found, err = store.UpdateWorkOrder(ctx, workOrder.WorkOrderID, "in_progress", "tech-1")
	if err != nil || !found || updatedOrder.Status != "in_progress" || updatedOrder.CompletedAt != nil || updatedOrder.AssignedTo == nil {
		t.Fatalf("reopen UpdateWorkOrder() = %+v found=%v err=%v", updatedOrder, found, err)
	}

	normal := prediction
	normal.PredictionID = testUUID(t)
	normal.IsAnomaly = false
	normal.Severity = nil
	if inserted, err := store.SavePrediction(ctx, normal); err != nil || !inserted {
		t.Fatalf("save normal prediction = inserted %v, err %v", inserted, err)
	}
	alerts, alertTotal, err = store.ListAlerts(ctx, machineID, "", "", 10, 0)
	if err != nil || alertTotal != 1 || len(alerts) != 1 {
		t.Fatalf("normal prediction leaked into alerts: alerts=%d err=%v", len(alerts), err)
	}
}

func testTelemetryEvent(t *testing.T, machineID, runID string, sequence uint64) telemetry.Event {
	t.Helper()
	return telemetry.Event{
		SchemaVersion:  1,
		EventID:        testUUID(t),
		RunID:          runID,
		MachineID:      machineID,
		Timestamp:      time.Now().UTC(),
		Sequence:       sequence,
		OperatingState: "RUNNING",
		Sensors: telemetry.SensorReadings{
			TemperatureC: 60,
			VibrationMMS: 2,
			RPM:          1400,
			LoadPercent:  70,
		},
	}
}
