package tracing

import (
	"context"
	"testing"
)

func TestInitWithoutEndpointDisablesExporter(t *testing.T) {
	shutdown, err := Init(context.Background(), "lapsesense-test", "")
	if err != nil {
		t.Fatalf("Init returned error: %v", err)
	}
	if shutdown == nil {
		t.Fatal("expected shutdown function")
	}
	if err := shutdown(context.Background()); err != nil {
		t.Fatalf("shutdown returned error: %v", err)
	}
}

func TestInitRequiresServiceNameWhenEnabled(t *testing.T) {
	_, err := Init(context.Background(), "", "localhost:4317")
	if err == nil {
		t.Fatal("expected missing service name to be rejected")
	}
}
