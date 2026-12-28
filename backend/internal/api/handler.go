package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Git-paradox/LapseSense/backend/internal/storage"
)

type store interface {
	Ping(ctx context.Context) error
	ListMachines(ctx context.Context, search string, limit, offset int) ([]storage.MachineSummary, int, error)
	ListTelemetry(ctx context.Context, machineID string, from, to time.Time, limit, offset int) ([]storage.TelemetryRecord, int, error)
	SavePrediction(ctx context.Context, prediction storage.Prediction) (bool, error)
	ListAlerts(ctx context.Context, machineID, status, severity string, limit, offset int) ([]storage.AlertSummary, int, error)
	UpdateAlert(ctx context.Context, predictionID, status, assignedTo string) (storage.AlertSummary, bool, error)
}

type Handler struct {
	store  store
	stream *StreamHub
	now    func() time.Time
}

func NewHandler(database store, hubs ...*StreamHub) http.Handler {
	stream := NewStreamHub()
	if len(hubs) > 0 && hubs[0] != nil {
		stream = hubs[0]
	}
	handler := &Handler{store: database, stream: stream, now: time.Now}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", handler.health)\n\tmux.HandleFunc("GET /metrics", metricsHandler)
	mux.HandleFunc("GET /readyz", handler.ready)
	mux.HandleFunc("GET /api/v1/machines", handler.listMachines)
	mux.HandleFunc("GET /api/v1/machines/{machineID}/telemetry", handler.listTelemetry)
	mux.HandleFunc("GET /api/v1/machines/{machineID}/stream", handler.streamTelemetry)
	mux.HandleFunc("POST /api/v1/predictions", handler.createPrediction)
	mux.HandleFunc("GET /api/v1/alerts", handler.listAlerts)
	mux.HandleFunc("GET /api/v1/alerts/{predictionID}/evidence", handler.getAlertEvidence)
	mux.HandleFunc("GET /api/v1/alerts/{predictionID}/diagnosis-context", handler.getDiagnosisContext)
	mux.HandleFunc("PATCH /api/v1/alerts/{predictionID}", handler.updateAlert)
	mux.HandleFunc("POST /api/v1/work-orders", handler.createWorkOrder)
	mux.HandleFunc("GET /api/v1/work-orders", handler.listWorkOrders)
	mux.HandleFunc("PATCH /api/v1/work-orders/{workOrderID}", handler.updateWorkOrder)
	return mux
}

func WithDashboardCORS(next http.Handler) http.Handler {
	return withDashboardCORS(next)
}

func withDashboardCORS(next http.Handler) http.Handler {
	allowedOrigins := map[string]bool{
		"http://127.0.0.1:5173": true,
		"http://localhost:5173": true,
		"http://127.0.0.1:4173": true,
		"http://localhost:4173": true,
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if allowedOrigins[origin] {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Add("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PATCH, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		}
		if r.Method == http.MethodOptions {
			if !allowedOrigins[origin] {
				http.Error(w, "origin not allowed", http.StatusForbidden)
				return
			}
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (handler *Handler) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (handler *Handler) ready(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := handler.store.Ping(ctx); err != nil {
		writeError(w, http.StatusServiceUnavailable, "database_unavailable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
}

func (handler *Handler) listMachines(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	search := strings.TrimSpace(r.URL.Query().Get("search"))
	limit, offset, ok := parsePagination(w, r, 50, 200)
	if !ok {
		return
	}
	machines, total, err := handler.store.ListMachines(ctx, search, limit, offset)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "query_failed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": machines, "meta": paginationMeta(limit, offset, total)})
}

func (handler *Handler) listTelemetry(w http.ResponseWriter, r *http.Request) {
	machineID := r.PathValue("machineID")
	if machineID == "" {
		writeError(w, http.StatusBadRequest, "machine_id_required")
		return
	}

	now := handler.now().UTC()
	from := now.Add(-24 * time.Hour)
	to := now
	if value := r.URL.Query().Get("from"); value != "" {
		parsed, err := time.Parse(time.RFC3339, value)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_from")
			return
		}
		from = parsed
	}
	if value := r.URL.Query().Get("to"); value != "" {
		parsed, err := time.Parse(time.RFC3339, value)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_to")
			return
		}
		to = parsed
	}
	if !from.Before(to) {
		writeError(w, http.StatusBadRequest, "from_must_precede_to")
		return
	}

	limit, offset, ok := parsePagination(w, r, 100, 500)
	if !ok {
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	events, total, err := handler.store.ListTelemetry(ctx, machineID, from, to, limit, offset)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "query_failed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"data": events,
		"meta": map[string]any{
			"from":        from,
			"to":          to,
			"limit":       limit,
			"offset":      offset,
			"page":        offset/limit + 1,
			"total":       total,
			"total_pages": totalPages(total, limit),
			"count":       len(events),
			"order":       "event_timestamp_desc",
		},
	})
}

func parsePagination(w http.ResponseWriter, r *http.Request, defaultLimit, maxLimit int) (int, int, bool) {
	limit := defaultLimit
	if value := r.URL.Query().Get("limit"); value != "" {
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed < 1 || parsed > maxLimit {
			writeError(w, http.StatusBadRequest, "limit_must_be_between_1_and_"+strconv.Itoa(maxLimit))
			return 0, 0, false
		}
		limit = parsed
	}
	page := 1
	if value := r.URL.Query().Get("page"); value != "" {
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed < 1 || parsed > 1000000 {
			writeError(w, http.StatusBadRequest, "page_must_be_between_1_and_1000000")
			return 0, 0, false
		}
		page = parsed
	}
	return limit, (page - 1) * limit, true
}

func totalPages(total, limit int) int {
	if total == 0 {
		return 0
	}
	return (total + limit - 1) / limit
}

func paginationMeta(limit, offset, total int) map[string]any {
	return map[string]any{"count": min(limit, max(0, total-offset)), "limit": limit, "offset": offset, "page": offset/limit + 1, "total": total, "total_pages": totalPages(total, limit)}
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, code string) {
	writeJSON(w, status, map[string]string{"error": code})
}

func (handler *Handler) streamTelemetry(w http.ResponseWriter, r *http.Request) {
	machineID := r.PathValue("machineID")
	if machineID == "" {
		writeError(w, http.StatusBadRequest, "machine_id_required")
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "streaming_unsupported")
		return
	}
	updates, unsubscribe := handler.stream.Subscribe(machineID)
	defer unsubscribe()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	_, _ = w.Write([]byte(": connected\n\n"))
	flusher.Flush()
	heartbeat := time.NewTicker(20 * time.Second)
	defer heartbeat.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case payload, open := <-updates:
			if !open {
				return
			}
			if _, err := w.Write(append(append([]byte("data: "), payload...), []byte("\n\n")...)); err != nil {
				return
			}
			flusher.Flush()
		case <-heartbeat.C:
			if _, err := w.Write([]byte(": keep-alive\n\n")); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}
