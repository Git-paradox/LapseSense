package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Git-paradox/LapseSense/backend/internal/storage"
)

type workOrderStore interface {
	CreateWorkOrder(ctx context.Context, item storage.WorkOrder) (storage.WorkOrder, bool, bool, error)
	ListWorkOrders(ctx context.Context, machineID, status, priority string, limit, offset int) ([]storage.WorkOrder, int, error)
	UpdateWorkOrder(ctx context.Context, id, status, assignedTo string) (storage.WorkOrder, bool, error)
}

var workOrderUUIDPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[1-8][0-9a-fA-F]{3}-[89abAB][0-9a-fA-F]{3}-[0-9a-fA-F]{12}$`)

type createWorkOrderRequest struct {
	PredictionID string     `json:"prediction_id"`
	Title        string     `json:"title"`
	Description  string     `json:"description"`
	Priority     string     `json:"priority"`
	AssignedTo   string     `json:"assigned_to"`
	DueAt        *time.Time `json:"due_at"`
}

type updateWorkOrderRequest struct {
	Status     string `json:"status"`
	AssignedTo string `json:"assigned_to"`
}

func newWorkOrderID() (string, error) {
	var value [16]byte
	if _, err := rand.Read(value[:]); err != nil {
		return "", err
	}
	value[6] = (value[6] & 0x0f) | 0x40
	value[8] = (value[8] & 0x3f) | 0x80
	encoded := hex.EncodeToString(value[:])
	return fmt.Sprintf("%s-%s-%s-%s-%s", encoded[:8], encoded[8:12], encoded[12:16], encoded[16:20], encoded[20:]), nil
}

func optionalString(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func (handler *Handler) createWorkOrder(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 8*1024)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	var input createWorkOrderRequest
	if err := decoder.Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_work_order_json")
		return
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		writeError(w, http.StatusBadRequest, "work_order_body_must_contain_one_json_object")
		return
	}
	input.PredictionID = strings.TrimSpace(input.PredictionID)
	input.Title = strings.TrimSpace(input.Title)
	input.Description = strings.TrimSpace(input.Description)
	input.Priority = strings.TrimSpace(input.Priority)
	input.AssignedTo = strings.TrimSpace(input.AssignedTo)
	if !workOrderUUIDPattern.MatchString(input.PredictionID) {
		writeError(w, http.StatusBadRequest, "prediction_id_must_be_a_valid_uuid")
		return
	}
	if len(input.Title) < 3 || len(input.Title) > 120 {
		writeError(w, http.StatusBadRequest, "title_must_be_3_to_120_characters")
		return
	}
	if len(input.Description) > 2000 {
		writeError(w, http.StatusBadRequest, "description_must_be_at_most_2000_characters")
		return
	}
	if input.Priority == "" {
		input.Priority = "normal"
	}
	switch input.Priority {
	case "low", "normal", "high":
	default:
		writeError(w, http.StatusBadRequest, "priority_must_be_low_normal_or_high")
		return
	}
	if len(input.AssignedTo) > 120 {
		writeError(w, http.StatusBadRequest, "assigned_to_must_be_at_most_120_characters")
		return
	}
	id, err := newWorkOrderID()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "work_order_id_generation_failed")
		return
	}
	item := storage.WorkOrder{
		WorkOrderID: id, PredictionID: input.PredictionID, Title: input.Title,
		Description: input.Description, Priority: input.Priority,
		AssignedTo: optionalString(input.AssignedTo), DueAt: input.DueAt,
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	orders, ok := handler.store.(workOrderStore)
	if !ok {
		writeError(w, http.StatusNotImplemented, "work_order_storage_unavailable")
		return
	}
	created, inserted, alertExists, err := orders.CreateWorkOrder(ctx, item)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "work_order_create_failed")
		return
	}
	if !alertExists {
		writeError(w, http.StatusNotFound, "anomaly_alert_not_found")
		return
	}
	status := http.StatusOK
	if inserted {
		status = http.StatusCreated
	}
	writeJSON(w, status, map[string]any{"data": created, "created": inserted})
}

func (handler *Handler) listWorkOrders(w http.ResponseWriter, r *http.Request) {
	machineID := strings.TrimSpace(r.URL.Query().Get("machine_id"))
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	priority := strings.TrimSpace(r.URL.Query().Get("priority"))
	switch status {
	case "", "open", "in_progress", "completed", "cancelled":
	default:
		writeError(w, http.StatusBadRequest, "invalid_work_order_status")
		return
	}
	switch priority {
	case "", "low", "normal", "high":
	default:
		writeError(w, http.StatusBadRequest, "invalid_work_order_priority")
		return
	}
	limit, offset, ok := parsePagination(w, r, 100, 200)
	if !ok { return }
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	orders, ok := handler.store.(workOrderStore)
	if !ok {
		writeError(w, http.StatusNotImplemented, "work_order_storage_unavailable")
		return
	}
	items, total, err := orders.ListWorkOrders(ctx, machineID, status, priority, limit, offset)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "work_order_query_failed")
		return
	}
	meta := paginationMeta(limit, offset, total)
	meta["count"] = len(items)
	writeJSON(w, http.StatusOK, map[string]any{"data": items, "meta": meta})
}

func (handler *Handler) updateWorkOrder(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("workOrderID")
	if !workOrderUUIDPattern.MatchString(id) {
		writeError(w, http.StatusBadRequest, "work_order_id_must_be_a_valid_uuid")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8*1024)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	var input updateWorkOrderRequest
	if err := decoder.Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_work_order_update_json")
		return
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		writeError(w, http.StatusBadRequest, "work_order_update_must_contain_one_json_object")
		return
	}
	input.Status = strings.TrimSpace(input.Status)
	input.AssignedTo = strings.TrimSpace(input.AssignedTo)
	switch input.Status {
	case "open", "in_progress", "completed", "cancelled":
	default:
		writeError(w, http.StatusBadRequest, "status_must_be_open_in_progress_completed_or_cancelled")
		return
	}
	if len(input.AssignedTo) > 120 {
		writeError(w, http.StatusBadRequest, "assigned_to_must_be_at_most_120_characters")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	orders, ok := handler.store.(workOrderStore)
	if !ok {
		writeError(w, http.StatusNotImplemented, "work_order_storage_unavailable")
		return
	}
	item, found, err := orders.UpdateWorkOrder(ctx, id, input.Status, input.AssignedTo)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "work_order_update_failed")
		return
	}
	if !found {
		writeError(w, http.StatusNotFound, "work_order_not_found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": item})
}
