package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

func TestWithTracingExtractsW3CTraceContext(t *testing.T) {
	otel.SetTextMapPropagator(propagation.TraceContext{})
	want := "0123456789abcdef0123456789abcdef"
	handler := WithTracing(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got := trace.SpanFromContext(r.Context()).SpanContext()
		if !got.IsValid() {
			t.Fatal("expected extracted remote span context")
		}
		if got.TraceID().String() != want {
			t.Fatalf("trace ID = %q, want %q", got.TraceID(), want)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	req := httptest.NewRequest(http.MethodGet, "/api/v1/machines", nil)
	req.Header.Set("traceparent", "00-"+want+"-0123456789abcdef-01")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNoContent)
	}
}

func TestWithTracingSkipsHealthAndMetrics(t *testing.T) {
	handler := WithTracing(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if trace.SpanFromContext(r.Context()).SpanContext().IsValid() {
			t.Error("health and metrics endpoints should not create tracing spans")
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	for _, path := range []string{"/healthz", "/readyz", "/metrics"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusNoContent {
			t.Fatalf("%s status = %d, want %d", path, rec.Code, http.StatusNoContent)
		}
	}
}
