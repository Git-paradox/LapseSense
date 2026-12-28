package storage

import (
	"context"
	"os"
	"testing"
	"time"
)

func TestGetAlertEvidenceReturnsBoundedTelemetryAndWorkOrder(t *testing.T) {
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

	machineID, runID, predictionID := "evidence-test-"+testUUID(t), testUUID(t), testUUID(t)
	start := time.Now().UTC().Truncate(time.Second)
	defer func() {
		_, _ = store.pool.Exec(ctx, "DELETE FROM maintenance_work_orders WHERE machine_id=$1", machineID)
		_, _ = store.pool.Exec(ctx, "DELETE FROM anomaly_predictions WHERE machine_id=$1", machineID)
		_, _ = store.pool.Exec(ctx, "DELETE FROM telemetry_events WHERE machine_id=$1", machineID)
		_, _ = store.pool.Exec(ctx, "DELETE FROM simulation_runs WHERE machine_id=$1", machineID)
		_, _ = store.pool.Exec(ctx, "DELETE FROM machines WHERE machine_id=$1", machineID)
	}()

	for sequence := uint64(1); sequence <= 10; sequence++ {
		event := testTelemetryEvent(t, machineID, runID, sequence)
		event.Timestamp = start.Add(time.Duration(sequence-1) * time.Second)
		if inserted, err := store.Save(ctx, event); err != nil || !inserted {
			t.Fatalf("save telemetry sequence %d: inserted=%v err=%v", sequence, inserted, err)
		}
	}
	severity := "high"
	prediction := Prediction{
		PredictionID: predictionID, MachineID: machineID, RunID: runID,
		PredictedAt: start.Add(9 * time.Second), ModelName: "isolation_forest",
		ModelVersion: "1.0.0", AnomalyScore: 0.8, Threshold: 0.4,
		IsAnomaly: true, Severity: &severity,
		FeatureContributions: map[string]float64{"vibration_rms": 0.4},
		ModelMetadata:        map[string]any{"training_samples": 100},
	}
	if inserted, err := store.SavePrediction(ctx, prediction); err != nil || !inserted {
		t.Fatalf("save prediction: inserted=%v err=%v", inserted, err)
	}
	order := WorkOrder{
		WorkOrderID: testUUID(t), PredictionID: predictionID,
		Title: "Inspect bearing assembly", Priority: "high",
	}
	if _, inserted, exists, err := store.CreateWorkOrder(ctx, order); err != nil || !inserted || !exists {
		t.Fatalf("create linked work order: inserted=%v exists=%v err=%v", inserted, exists, err)
	}

	evidence, found, err := store.GetAlertEvidence(ctx, predictionID)
	if err != nil || !found {
		t.Fatalf("GetAlertEvidence() found=%v err=%v", found, err)
	}
	if evidence.Alert.PredictionID != predictionID || evidence.Alert.ModelName != "isolation_forest" {
		t.Fatalf("alert evidence = %+v", evidence.Alert)
	}
	if len(evidence.Telemetry) != 8 || evidence.Telemetry[0].Sequence != 3 || evidence.Telemetry[7].Sequence != 10 {
		t.Fatalf("telemetry window sequences = %+v; want 3 through 10", evidence.Telemetry)
	}
	if evidence.Window == nil || !evidence.Window.From.Equal(start.Add(2*time.Second)) ||
		!evidence.Window.To.Equal(start.Add(9*time.Second)) {
		t.Fatalf("evidence window = %+v", evidence.Window)
	}
	if evidence.Maintenance == nil || evidence.Maintenance.Title != order.Title {
		t.Fatalf("linked maintenance history = %+v", evidence.Maintenance)
	}
}
