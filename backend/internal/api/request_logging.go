package api

import (
	"log/slog"
	"net/http"
	"time"

	"go.opentelemetry.io/otel/trace"
)

// WithRequestLogging emits one structured completion event per HTTP request.
// It intentionally excludes headers, query strings, and request bodies.
func WithRequestLogging(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		recorder := &statusWriter{ResponseWriter: w}
		next.ServeHTTP(recorder, r)
		status := recorder.status
		if status == 0 {
			status = http.StatusOK
		}
		route := r.Pattern
		if route == "" {
			route = "unmatched"
		}
		spanContext := trace.SpanFromContext(r.Context()).SpanContext()
		attrs := []any{
			"request_id", RequestID(r),
			"method", r.Method,
			"route", route,
			"status", status,
			"duration_ms", time.Since(started).Milliseconds(),
			"bytes_written", recorder.bytes,
		}
		if spanContext.IsValid() {
			attrs = append(attrs, "trace_id", spanContext.TraceID().String(), "span_id", spanContext.SpanID().String())
		}
		logger.Info("http_request_complete", attrs...)
	})
}
*/

/*
		logger.Info("http_request_complete",
			"request_id", RequestID(r),
			"method", r.Method,
			"route", route,
			"status", status,
			"duration_ms", time.Since(started).Milliseconds(),
			"bytes_written", recorder.bytes,
		)
	})
}
