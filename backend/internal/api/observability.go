package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const requestIDHeader = "X-Request-ID"

type requestIDContextKey struct{}

// RequestID returns the request correlation ID from the request context.
func RequestID(r *http.Request) string {
	value, _ := r.Context().Value(requestIDContextKey{}).(string)
	return value
}

// WithRequestID assigns a server-generated correlation ID and returns it in
// the response. Client-supplied IDs are deliberately not trusted.
func WithRequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var raw [16]byte
		if _, err := rand.Read(raw[:]); err != nil {
			http.Error(w, "request_id_unavailable", http.StatusInternalServerError)
			return
		}
		id := hex.EncodeToString(raw[:])
		w.Header().Set(requestIDHeader, id)
		next.ServeHTTP(w, r.WithContext(contextWithRequestID(r, id)))
	})
}

func contextWithRequestID(r *http.Request, id string) context.Context {
	return context.WithValue(r.Context(), requestIDContextKey{}, id)
}

type statusWriter struct {
	http.ResponseWriter
	status int
	bytes  int
}

func (w *statusWriter) WriteHeader(status int) {
	if w.status != 0 {
		return
	}
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

func (w *statusWriter) Write(data []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}
	n, err := w.ResponseWriter.Write(data)
	w.bytes += n
	return n, err
}

func (w *statusWriter) Flush() {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}
	if flusher, ok := w.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}

type requestMetricKey struct {
	method string
	route  string
	status string
}

type requestMetrics struct {
	mu       sync.Mutex
	requests map[requestMetricKey]uint64
	duration map[requestMetricKey]float64
}

func routePatternForRequest(method, path string) string {
	switch {
	case path == "/healthz", path == "/readyz":
		return method + " " + path
	case path == "/api/v1/machines":
		return method + " /api/v1/machines"
	case strings.HasPrefix(path, "/api/v1/machines/"):
		parts := strings.Split(strings.Trim(path, "/"), "/")
		if len(parts) == 5 && parts[0] == "api" && parts[1] == "v1" && parts[2] == "machines" {
			switch parts[4] {
			case "telemetry":
				return method + " /api/v1/machines/{machineID}/telemetry"
			case "stream":
				return method + " /api/v1/machines/{machineID}/stream"
			}
		}
	case path == "/api/v1/predictions":
		return method + " /api/v1/predictions"
	case path == "/api/v1/alerts":
		return method + " /api/v1/alerts"
	case strings.HasPrefix(path, "/api/v1/alerts/"):
		parts := strings.Split(strings.Trim(path, "/"), "/")
		if len(parts) == 4 {
			return method + " /api/v1/alerts/{predictionID}"
		}
		if len(parts) == 5 {
			switch parts[4] {
			case "evidence":
				return method + " /api/v1/alerts/{predictionID}/evidence"
			case "diagnosis-context":
				return method + " /api/v1/alerts/{predictionID}/diagnosis-context"
			}
		}
	case path == "/api/v1/work-orders":
		return method + " /api/v1/work-orders"
	case strings.HasPrefix(path, "/api/v1/work-orders/"):
		return method + " /api/v1/work-orders/{workOrderID}"
	}
	return "unmatched"
}

func newRequestMetrics() *requestMetrics {
	return &requestMetrics{requests: make(map[requestMetricKey]uint64), duration: make(map[requestMetricKey]float64)}
}

var defaultRequestMetrics = newRequestMetrics()

// WithRequestMetrics records bounded-cardinality HTTP request metrics.
func WithRequestMetrics(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/metrics" {
			next.ServeHTTP(w, r)
			return
		}
		started := time.Now()
		recorder := &statusWriter{ResponseWriter: w}
		next.ServeHTTP(recorder, r)
		status := recorder.status
		if status == 0 {
			status = http.StatusOK
		}
		route := r.Pattern
		if router, ok := next.(interface {
			Handler(*http.Request) (http.Handler, string)
		}); ok {
			_, route = router.Handler(r)
		}
		if route == "" {
			route = routePatternForRequest(r.Method, r.URL.Path)
		}
		key := requestMetricKey{method: r.Method, route: route, status: strconv.Itoa(status)}
		defaultRequestMetrics.mu.Lock()
		defaultRequestMetrics.requests[key]++
		defaultRequestMetrics.duration[key] += time.Since(started).Seconds()
		defaultRequestMetrics.mu.Unlock()
	})
}

func metricsHandler(w http.ResponseWriter, _ *http.Request) {
	defaultRequestMetrics.mu.Lock()
	keys := make([]requestMetricKey, 0, len(defaultRequestMetrics.requests))
	for key := range defaultRequestMetrics.requests {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := keys[i], keys[j]
		return strings.Join([]string{a.method, a.route, a.status}, "|") < strings.Join([]string{b.method, b.route, b.status}, "|")
	})
	var output strings.Builder
	output.WriteString("# HELP lapsesense_http_requests_total Total HTTP requests handled.\n")
	output.WriteString("# TYPE lapsesense_http_requests_total counter\n")
	output.WriteString("# HELP lapsesense_http_request_duration_seconds_sum Total HTTP request duration in seconds.\n")
	output.WriteString("# TYPE lapsesense_http_request_duration_seconds_sum counter\n")
	for _, key := range keys {
		labels := fmt.Sprintf("method=%q,route=%q,status=%q", key.method, key.route, key.status)
		fmt.Fprintf(&output, "lapsesense_http_requests_total{%s} %d\n", labels, defaultRequestMetrics.requests[key])
		fmt.Fprintf(&output, "lapsesense_http_request_duration_seconds_sum{%s} %g\n", labels, defaultRequestMetrics.duration[key])
	}
	defaultRequestMetrics.mu.Unlock()
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(output.String()))
}
