package mqtt

import (
	"context"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
)

var telemetryTracer = otel.Tracer("github.com/Git-paradox/LapseSense/backend/internal/mqtt")

func startTelemetrySpan(ctx context.Context, topic, machineID, runID string) (context.Context, func(error)) {
	ctx, span := telemetryTracer.Start(ctx, "mqtt.telemetry.persist")
	span.SetAttributes(
		attribute.String("messaging.system", "mqtt"),
		attribute.String("messaging.destination.name", topic),
		attribute.String("lapsesense.machine.id", machineID),
		attribute.String("lapsesense.simulation.run_id", runID),
	)
	return ctx, func(err error) {
		if err != nil {
			span.RecordError(err)
			span.SetStatus(codes.Error, "telemetry persistence failed")
		}
		span.End()
	}
}
