package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/Git-paradox/LapseSense/backend/internal/storage"
)

var predictionUUIDPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[1-8][0-9a-fA-F]{3}-[89abAB][0-9a-fA-F]{3}-[0-9a-fA-F]{12}$`)

func (handler *Handler) createPrediction(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 64*1024)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	var prediction storage.Prediction
	if err := decoder.Decode(&prediction); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_prediction_json")
		return
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		writeError(w, http.StatusBadRequest, "prediction_body_must_contain_one_json_object")
		return
	}
	if err := validatePrediction(prediction); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	inserted, err := handler.store.SavePrediction(ctx, prediction)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "prediction_persist_failed")
		return
	}
	status := http.StatusOK
	if inserted {
		status = http.StatusCreated
	}
	writeJSON(w, status, map[string]any{
		"data": map[string]any{
			"prediction_id": prediction.PredictionID,
			"inserted":      inserted,
			"is_anomaly":    prediction.IsAnomaly,
		},
	})
}

func (handler *Handler) listAlerts(w http.ResponseWriter, r *http.Request) {
	machineID := strings.TrimSpace(r.URL.Query().Get("machine_id"))
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	severity := strings.TrimSpace(r.URL.Query().Get("severity"))
	switch status {
	case "", "active", "open", "acknowledged", "resolved":
	default:
		writeError(w, http.StatusBadRequest, "invalid_alert_status")
		return
	}
	switch severity {
	case "", "low", "medium", "high":
	default:
		writeError(w, http.StatusBadRequest, "invalid_alert_severity")
		return
	}
	limit, offset, ok := parsePagination(w, r, 100, 200)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	alerts, total, err := handler.store.ListAlerts(ctx, machineID, status, severity, limit, offset)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "alert_query_failed")
		return
	}
	meta := paginationMeta(limit, offset, total)
	meta["count"] = len(alerts)
	writeJSON(w, http.StatusOK, map[string]any{"data": alerts, "meta": meta})
}

func validatePrediction(prediction storage.Prediction) error {
	if !predictionUUIDPattern.MatchString(prediction.PredictionID) {
		return errors.New("prediction_id_must_be_a_valid_uuid")
	}
	if !predictionUUIDPattern.MatchString(prediction.RunID) {
		return errors.New("run_id_must_be_a_valid_uuid")
	}
	if strings.TrimSpace(prediction.MachineID) == "" || strings.ContainsAny(prediction.MachineID, "/+#") {
		return errors.New("machine_id_invalid")
	}
	if prediction.PredictedAt.IsZero() {
		return errors.New("predicted_at_required")
	}
	if strings.TrimSpace(prediction.ModelName) == "" || strings.TrimSpace(prediction.ModelVersion) == "" {
		return errors.New("model_name_and_version_required")
	}
	if math.IsNaN(prediction.AnomalyScore) || math.IsInf(prediction.AnomalyScore, 0) ||
		math.IsNaN(prediction.Threshold) || math.IsInf(prediction.Threshold, 0) {
		return errors.New("anomaly_score_and_threshold_must_be_finite")
	}
	for name, value := range prediction.FeatureContributions {
		if strings.TrimSpace(name) == "" || math.IsNaN(value) || math.IsInf(value, 0) {
			return errors.New("feature_contributions_must_have_nonempty_names_and_finite_values")
		}
	}
	if prediction.IsAnomaly {
		if prediction.Severity == nil {
			return errors.New("severity_required_for_anomaly")
		}
		switch *prediction.Severity {
		case "low", "medium", "high":
		default:
			return errors.New("severity_must_be_low_medium_or_high")
		}
	} else if prediction.Severity != nil {
		return errors.New("severity_must_be_null_for_non_anomaly")
	}
	if prediction.TopFeatureContribution != nil &&
		(math.IsNaN(*prediction.TopFeatureContribution) || math.IsInf(*prediction.TopFeatureContribution, 0)) {
		return errors.New("top_feature_contribution_must_be_finite")
	}
	return nil
}
