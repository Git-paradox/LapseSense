package api

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWithRequestIDGeneratesAndReturnsServerID(t *testing.T) {
	handler := WithRequestID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if RequestID(r) == "" {
			t.Fatal("request ID missing from context")
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	request := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	request.Header.Set(requestIDHeader, "client-controlled")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	id := response.Header().Get(requestIDHeader)
	if response.Code != http.StatusNoContent || len(id) != 32 || id == "client-controlled" {
		t.Fatalf("unexpected response: status=%d request_id=%q", response.Code, id)
	}
}

func TestRequestMetricsRecordRouteAndStatus(t *testing.T) {
	defaultRequestMetrics = newRequestMetrics()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /test/{id}", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusAccepted)
	})
	handler := WithRequestMetrics(mux)
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/test/secret-id", nil))
	response := httptest.NewRecorder()
	metricsHandler(response, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	body := response.Body.String()
	if !strings.Contains(body, "route=\"GET /test/{id}\"") || !strings.Contains(body, "status=\"202\"") || strings.Contains(body, "secret-id") {
		t.Fatalf("metrics missing bounded route labels: %s", body)
	}
}

func TestRequestLoggingUsesStructuredFieldsWithoutQueryString(t *testing.T) {
	var output bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&output, nil))
	handler := WithRequestID(WithRequestLogging(logger, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})))
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/healthz?token=do-not-log", nil))
	if strings.Contains(output.String(), "do-not-log") || !strings.Contains(output.String(), "request_id") || !strings.Contains(output.String(), "http_request_complete") {
		t.Fatalf("unsafe or incomplete log output: %s", output.String())
	}
}
