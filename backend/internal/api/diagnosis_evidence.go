package api

import (
	"context"
	"net/http"
	"time"

	"github.com/Git-paradox/LapseSense/backend/internal/storage"
)

type alertEvidenceStore interface {
	GetAlertEvidence(ctx context.Context, predictionID string) (storage.AlertEvidence, bool, error)
}

func (handler *Handler) getAlertEvidence(w http.ResponseWriter, r *http.Request) {
	predictionID := r.PathValue("predictionID")
	if !alertUUIDPattern.MatchString(predictionID) {
		writeError(w, http.StatusBadRequest, "prediction_id_must_be_a_valid_uuid")
		return
	}
	evidenceStore, ok := handler.store.(alertEvidenceStore)
	if !ok {
		writeError(w, http.StatusNotImplemented, "alert_evidence_storage_unavailable")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	evidence, found, err := evidenceStore.GetAlertEvidence(ctx, predictionID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "alert_evidence_query_failed")
		return
	}
	if !found {
		writeError(w, http.StatusNotFound, "anomaly_alert_not_found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": evidence})
}
