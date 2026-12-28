package api

import (
	"context"
	"net/http"
	"regexp"
	"strings"
	"time"
)

var alertUUIDPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[1-8][0-9a-fA-F]{3}-[89abAB][0-9a-fA-F]{3}-[0-9a-fA-F]{12}$`)

type alertUpdateRequest struct {
	Status     string `json:"status"`
	AssignedTo string `json:"assigned_to"`
}

func (handler *Handler) updateAlert(w http.ResponseWriter, r *http.Request) {
	predictionID := r.PathValue("predictionID")
	if !alertUUIDPattern.MatchString(predictionID) {
		writeError(w, http.StatusBadRequest, "prediction_id_must_be_a_valid_uuid")
		return
	}
	var update alertUpdateRequest
	if !decodeJSONBody(w, r, 8*1024, &update, "invalid_alert_update_json", "alert_update_must_contain_one_json_object") {
		return
	}
	update.Status = strings.TrimSpace(update.Status)
	update.AssignedTo = strings.TrimSpace(update.AssignedTo)
	switch update.Status {
	case "open", "acknowledged", "resolved":
	default:
		writeError(w, http.StatusBadRequest, "status_must_be_open_acknowledged_or_resolved")
		return
	}
	if len(update.AssignedTo) > 120 {
		writeError(w, http.StatusBadRequest, "assigned_to_must_be_at_most_120_characters")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	alert, found, err := handler.store.UpdateAlert(ctx, predictionID, update.Status, update.AssignedTo)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "alert_update_failed")
		return
	}
	if !found {
		writeError(w, http.StatusNotFound, "alert_not_found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": alert})
}
