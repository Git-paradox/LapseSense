package storage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/Git-paradox/LapseSense/backend/internal/telemetry"
	"github.com/jackc/pgx/v5"
)

// EvidenceWindow identifies the exact telemetry interval returned for an alert.
type EvidenceWindow struct {
	From time.Time `json:"from"`
	To   time.Time `json:"to"`
}

// EvidenceTelemetry deliberately excludes simulator fault labels: they are ground truth,
// not measurements available to an operator or a generated diagnosis.
type EvidenceTelemetry struct {
	EventID        string                   `json:"event_id"`
	SchemaVersion  int                      `json:"schema_version"`
	RunID          string                   `json:"run_id"`
	MachineID      string                   `json:"machine_id"`
	Timestamp      time.Time                `json:"timestamp"`
	IngestedAt     time.Time                `json:"ingested_at"`
	Sequence       int64                    `json:"sequence"`
	OperatingState string                   `json:"operating_state"`
	Sensors        telemetry.SensorReadings `json:"sensors"`
}

// AlertEvidence joins a stored model output to its source telemetry and any linked work order.
type AlertEvidence struct {
	Alert       AlertSummary        `json:"alert"`
	Window      *EvidenceWindow     `json:"window"`
	Telemetry   []EvidenceTelemetry `json:"telemetry"`
	Maintenance *WorkOrder          `json:"maintenance"`
}

func (store *Store) GetAlertEvidence(ctx context.Context, predictionID string) (AlertEvidence, bool, error) {
	var result AlertEvidence
	var features, metadata []byte
	err := store.pool.QueryRow(ctx, `
		SELECT prediction_id, machine_id, run_id, predicted_at, model_name,
		       model_version, anomaly_score, threshold, severity, top_feature,
		       top_feature_contribution, feature_contributions, model_metadata,
		       status, assigned_to, updated_at
		FROM anomaly_predictions
		WHERE prediction_id = $1 AND is_anomaly = TRUE
	`, predictionID).Scan(
		&result.Alert.PredictionID, &result.Alert.MachineID, &result.Alert.RunID,
		&result.Alert.PredictedAt, &result.Alert.ModelName, &result.Alert.ModelVersion,
		&result.Alert.AnomalyScore, &result.Alert.Threshold, &result.Alert.Severity,
		&result.Alert.TopFeature, &result.Alert.TopFeatureContribution,
		&features, &metadata, &result.Alert.Status, &result.Alert.AssignedTo,
		&result.Alert.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return AlertEvidence{}, false, nil
	}
	if err != nil {
		return AlertEvidence{}, false, fmt.Errorf("query alert evidence: %w", err)
	}
	if err := json.Unmarshal(features, &result.Alert.FeatureContributions); err != nil {
		return AlertEvidence{}, false, fmt.Errorf("decode evidence feature contributions: %w", err)
	}
	if err := json.Unmarshal(metadata, &result.Alert.ModelMetadata); err != nil {
		return AlertEvidence{}, false, fmt.Errorf("decode evidence model metadata: %w", err)
	}

	rows, err := store.pool.Query(ctx, `
		SELECT event_id, schema_version, run_id, machine_id, event_timestamp,
		       ingested_at, sequence, operating_state, temperature_c,
		       vibration_mm_s, rpm, load_percent
		FROM telemetry_events
		WHERE machine_id = $1 AND run_id = $2
		  AND sequence BETWEEN GREATEST((
		      SELECT COALESCE(MAX(sequence), 1) - 7
		      FROM telemetry_events
		      WHERE machine_id = $1 AND run_id = $2 AND event_timestamp <= $3
		  ), 1) AND (
		      SELECT COALESCE(MAX(sequence), 0)
		      FROM telemetry_events
		      WHERE machine_id = $1 AND run_id = $2 AND event_timestamp <= $3
		  )
		ORDER BY sequence ASC
	`, result.Alert.MachineID, result.Alert.RunID, result.Alert.PredictedAt)
	if err != nil {
		return AlertEvidence{}, false, fmt.Errorf("query alert telemetry evidence: %w", err)
	}
	defer rows.Close()
	result.Telemetry = make([]EvidenceTelemetry, 0, 8)
	for rows.Next() {
		var event EvidenceTelemetry
		if err := rows.Scan(&event.EventID, &event.SchemaVersion, &event.RunID,
			&event.MachineID, &event.Timestamp, &event.IngestedAt, &event.Sequence,
			&event.OperatingState, &event.Sensors.TemperatureC,
			&event.Sensors.VibrationMMS, &event.Sensors.RPM,
			&event.Sensors.LoadPercent); err != nil {
			return AlertEvidence{}, false, fmt.Errorf("scan alert telemetry evidence: %w", err)
		}
		result.Telemetry = append(result.Telemetry, event)
	}
	if err := rows.Err(); err != nil {
		return AlertEvidence{}, false, fmt.Errorf("iterate alert telemetry evidence: %w", err)
	}
	if len(result.Telemetry) > 0 {
		result.Window = &EvidenceWindow{
			From: result.Telemetry[0].Timestamp,
			To:   result.Telemetry[len(result.Telemetry)-1].Timestamp,
		}
	}

	workOrder, err := scanWorkOrder(store.pool.QueryRow(ctx,
		`SELECT `+workOrderColumns+` FROM maintenance_work_orders WHERE prediction_id = $1`,
		predictionID))
	if err == nil {
		result.Maintenance = &workOrder
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return AlertEvidence{}, false, fmt.Errorf("query linked maintenance history: %w", err)
	}
	return result, true, nil
}
