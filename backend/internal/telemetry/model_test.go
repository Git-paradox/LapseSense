package telemetry

import (
	"os"
	"strings"
	"testing"
)

func validPayload(t *testing.T) []byte {
	t.Helper()
	payload, err := os.ReadFile("../../../contracts/telemetry/v1/valid-event.json")
	if err != nil {
		t.Fatalf("read shared fixture: %v", err)
	}
	return payload
}

func TestDecodeValidSharedFixture(t *testing.T) {
	event, err := Decode(validPayload(t))
	if err != nil {
		t.Fatalf("Decode() error = %v", err)
	}
	if event.MachineID != "MACHINE-001" || event.Sequence != 1 {
		t.Fatalf("unexpected event identity: %+v", event)
	}
	if event.SchemaVersion != 1 {
		t.Fatalf("SchemaVersion = %d, want 1", event.SchemaVersion)
	}
}

func TestDecodeRejectsInvalidPayloads(t *testing.T) {
	tests := []struct {
		name string
		edit func(string) string
	}{
		{"unknown field", func(s string) string {
			return strings.Replace(s, "\"schema_version\": 1,", "\"schema_version\": 1,\n  \"unexpected\": true,", 1)
		}},
		{"unsupported version", func(s string) string {
			return strings.Replace(s, "\"schema_version\": 1", "\"schema_version\": 2", 1)
		}},
		{"missing event id", func(s string) string {
			return strings.Replace(s, "\"event_id\": \"018f3e2a-7b4c-7d91-8e6f-1234567890ab\"", "\"event_id\": \"\"", 1)
		}},
		{"zero sequence", func(s string) string {
			return strings.Replace(s, "\"sequence\": 1", "\"sequence\": 0", 1)
		}},
		{"invalid load", func(s string) string {
			return strings.Replace(s, "\"load_percent\": 72.5", "\"load_percent\": 140", 1)
		}},
		{"unsupported state", func(s string) string {
			return strings.Replace(s, "RUNNING", "BROKEN", 1)
		}},
		{"invalid fault", func(s string) string {
			return strings.Replace(s, "\"fault\": null", "\"fault\": \"UNKNOWN\"", 1)
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			payload := test.edit(string(validPayload(t)))
			if _, err := Decode([]byte(payload)); err == nil {
				t.Fatal("Decode() expected validation error")
			}
		})
	}
}

func TestDecodeRejectsOversizedPayload(t *testing.T) {
	payload := make([]byte, MaxPayloadBytes+1)
	if _, err := Decode(payload); err == nil {
		t.Fatal("Decode() expected oversized payload error")
	}
}

func TestValidateTopic(t *testing.T) {
	event, err := Decode(validPayload(t))
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateTopic("lapsesense/v1/machines/MACHINE-001/telemetry", event); err != nil {
		t.Fatalf("ValidateTopic() error = %v", err)
	}
	if err := ValidateTopic("lapsesense/v1/machines/MACHINE-002/telemetry", event); err == nil {
		t.Fatal("ValidateTopic() expected machine mismatch error")
	}
}
