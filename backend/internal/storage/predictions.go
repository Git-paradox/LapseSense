package storage

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
	"errors"

	"github.com/jackc/pgx/v5"
)

type Prediction struct {
	PredictionID           string             `json:"prediction_id"`
	MachineID              string             `json:"machine_id"`
	RunID                  string             `json:"run_id"`
	PredictedAt            time.Time          `json:"predicted_at"`
	ModelName              string             `json:"model_name"`
	ModelVersion           string             `json:"model_version"`
	AnomalyScore           float64            `json:"anomaly_score"`
	Threshold              float64            `json:"threshold"`
	IsAnomaly              bool               `json:"is_anomaly"`
	Severity               *string            `json:"severity"`
	TopFeature             *string            `json:"top_feature"`
	TopFeatureContribution *float64           `json:"top_feature_contribution"`
	FeatureContributions   map[string]float64 `json:"feature_contributions"`
	ModelMetadata          map[string]any     `json:"model_metadata"`
	CreatedAt              time.Time          `json:"created_at"`
}

type AlertSummary struct {
	PredictionID           string             `json:"prediction_id"`
	MachineID              string             `json:"machine_id"`
	RunID                  string             `json:"run_id"`
	PredictedAt            time.Time          `json:"predicted_at"`
	ModelName              string             `json:"model_name"`
	ModelVersion           string             `json:"model_version"`
	AnomalyScore           float64            `json:"anomaly_score"`
	Threshold              float64            `json:"threshold"`
	Severity               string             `json:"severity"`
	TopFeature             *string            `json:"top_feature"`
	TopFeatureContribution *float64           `json:"top_feature_contribution"`
	FeatureContributions   map[string]float64 `json:"feature_contributions"`
	ModelMetadata          map[string]any     `json:"model_metadata"`
	Status                 string             `json:"status"`
	AssignedTo             *string            `json:"assigned_to"`
	UpdatedAt              time.Time          `json:"updated_at"`
}

func (store *Store) SavePrediction(ctx context.Context, prediction Prediction) (bool, error) {
	features, err := json.Marshal(prediction.FeatureContributions)
	if err != nil {
		return false, fmt.Errorf("encode feature contributions: %w", err)
	}
	metadata, err := json.Marshal(prediction.ModelMetadata)
	if err != nil {
		return false, fmt.Errorf("encode model metadata: %w", err)
	}
	tag, err := store.pool.Exec(ctx, `
		INSERT INTO anomaly_predictions (
			prediction_id, machine_id, run_id, predicted_at, model_name,
			model_version, anomaly_score, threshold, is_anomaly, severity,
			top_feature, top_feature_contribution, feature_contributions, model_metadata
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
		ON CONFLICT (prediction_id) DO NOTHING
	`, prediction.PredictionID, prediction.MachineID, prediction.RunID,
		prediction.PredictedAt, prediction.ModelName, prediction.ModelVersion,
		prediction.AnomalyScore, prediction.Threshold, prediction.IsAnomaly,
		prediction.Severity, prediction.TopFeature, prediction.TopFeatureContribution,
		features, metadata)
	if err != nil {
		return false, fmt.Errorf("insert anomaly prediction: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

func (store *Store) ListAlerts(ctx context.Context, machineID string, limit int) ([]AlertSummary, error) {
	rows, err := store.pool.Query(ctx, `
		SELECT prediction_id, machine_id, run_id, predicted_at, model_name,
		       model_version, anomaly_score, threshold, severity, top_feature,
		       top_feature_contribution, feature_contributions, model_metadata,
		       status, assigned_to, updated_at
		FROM anomaly_predictions
		WHERE is_anomaly = TRUE AND ($1 = '' OR machine_id = $1)
		ORDER BY predicted_at DESC, prediction_id DESC
		LIMIT $2
	`, machineID, limit)
	if err != nil {
		return nil, fmt.Errorf("query anomaly alerts: %w", err)
	}
	defer rows.Close()

	alerts := make([]AlertSummary, 0)
	for rows.Next() {
		var alert AlertSummary
		var features, metadata []byte
		if err := rows.Scan(
			&alert.PredictionID, &alert.MachineID, &alert.RunID, &alert.PredictedAt,
			&alert.ModelName, &alert.ModelVersion, &alert.AnomalyScore, &alert.Threshold,
			&alert.Severity, &alert.TopFeature, &alert.TopFeatureContribution,
			&features, &metadata, &alert.Status, &alert.AssignedTo, &alert.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan anomaly alert: %w", err)
		}
		if err := json.Unmarshal(features, &alert.FeatureContributions); err != nil {
			return nil, fmt.Errorf("decode feature contributions: %w", err)
		}
		if err := json.Unmarshal(metadata, &alert.ModelMetadata); err != nil {
			return nil, fmt.Errorf("decode model metadata: %w", err)
		}
		alerts = append(alerts, alert)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate anomaly alerts: %w", err)
	}
	return alerts, nil
}

func (store *Store) UpdateAlert(ctx context.Context, predictionID, status, assignedTo string) (AlertSummary, bool, error) {
	var alert AlertSummary
	var features, metadata []byte
	err := store.pool.QueryRow(ctx, `
		UPDATE anomaly_predictions
		SET status = $2,
		    assigned_to = NULLIF($3, ''),
		    updated_at = now()
		WHERE prediction_id = $1 AND is_anomaly = TRUE
		RETURNING prediction_id, machine_id, run_id, predicted_at, model_name,
		          model_version, anomaly_score, threshold, severity, top_feature,
		          top_feature_contribution, feature_contributions, model_metadata,
		          status, assigned_to, updated_at
	`, predictionID, status, assignedTo).Scan(
		&alert.PredictionID, &alert.MachineID, &alert.RunID, &alert.PredictedAt,
		&alert.ModelName, &alert.ModelVersion, &alert.AnomalyScore, &alert.Threshold,
		&alert.Severity, &alert.TopFeature, &alert.TopFeatureContribution,
		&features, &metadata, &alert.Status, &alert.AssignedTo, &alert.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return AlertSummary{}, false, nil
		}
		return AlertSummary{}, false, fmt.Errorf("update anomaly alert: %w", err)
	}
	if err := json.Unmarshal(features, &alert.FeatureContributions); err != nil {
		return AlertSummary{}, false, fmt.Errorf("decode feature contributions: %w", err)
	}
	if err := json.Unmarshal(metadata, &alert.ModelMetadata); err != nil {
		return AlertSummary{}, false, fmt.Errorf("decode model metadata: %w", err)
	}
	return alert, true, nil
}
