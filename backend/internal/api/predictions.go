package api

import (
	"encoding/json"
	"io"
	"math"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/Git-paradox/LapseSense/backend/internal/storage"
)

var predictionUUIDPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[1-8][0-9a-fA-F]{3}-[89abAB][0-9a-fA-F]{3}-[0-9a-fA-F]{12}$`)

type predictionStore interface {
	SavePrediction(ctx context.Context, prediction storage.Prediction) (bool, error)
	ListAlerts(ctx context.Context, machineID string, limit int) ([]storage.AlertSummary, error)
}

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
	limit := 100
	if value := r.URL.Query().Get("limit"); value != "" {
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed < 1 || parsed > 200 {
			writeError(w, http.StatusBadRequest, "limit_must_be_between_1_and_200")
			return
		}
		limit = parsed
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	alerts, err := handler.store.ListAlerts(ctx, machineID, limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "alert_query_failed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"data": alerts,
		"meta": map[string]any{"count": len(alerts), "limit": limit, "order": "predicted_at_desc"},
	})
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
	if prediction.FeatureContributions == nil {
		prediction.FeatureContributions = map[string]float64{}
	}
	for name, value := range prediction.FeatureContributions {
		if strings.TrimSpace(name) == "" || math.IsNaN(value) || math.IsInf(value, 0) {
			return errors.New("feature_contributions_must_have_nonempty_names_and_finite_values")
		}
	}
	if prediction.ModelMetadata == nil {
		prediction.ModelMetadata = map[string]any{}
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
