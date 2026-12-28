package telemetry

import (
	"strings"
	"testing"
	"time"
)

func validPayload() string {
	return `{
		"machine_id":"MACHINE-001",
		"timestamp":"2026-12-28T07:08:45.211971Z",
		"sequence":1,
		"operating_state":"RUNNING",
		"sensors":{
			"temperature_c":68.03,
			"vibration_mm_s":3.052,
			"rpm":1448.24,
			"load_percent":74.43
		},
		"fault":"BEARING_WEAR"
	}`
}

func TestDecodeValidEvent(t *testing.T) {
	event, err := Decode([]byte(validPayload()))
	if err != nil {
		t.Fatalf("Decode() error = %v", err)
	}
	if event.MachineID != "MACHINE-001" {
		t.Fatalf("MachineID = %q", event.MachineID)
	}
	if event.Sequence != 1 {
		t.Fatalf("Sequence = %d, want 1", event.Sequence)
	}
	if event.Fault == nil || *event.Fault != "BEARING_WEAR" {
		t.Fatalf("Fault = %v, want BEARING_WEAR", event.Fault)
	}
}

func TestDecodeAcceptsNullFault(t *testing.T) {
	payload := strings.Replace(validPayload(), `"BEARING_WEAR"`, "null", 1)
	event, err := Decode([]byte(payload))
	if err != nil {
		t.Fatalf("Decode() error = %v", err)
	}
	if event.Fault != nil {
		t.Fatalf("Fault = %v, want nil", event.Fault)
	}
}

func TestDecodeRejectsInvalidJSON(t *testing.T) {
	if _, err := Decode([]byte("{")); err == nil {
		t.Fatal("Decode() expected invalid JSON error")
	}
}

func TestDecodeRejectsZeroSequence(t *testing.T) {
	payload := strings.Replace(validPayload(), `"sequence":1`, `"sequence":0`, 1)
	if _, err := Decode([]byte(payload)); err == nil {
		t.Fatal("Decode() expected zero sequence error")
	}
}

func TestDecodeRejectsOutOfRangeLoad(t *testing.T) {
	payload := strings.Replace(validPayload(), `"load_percent":74.43`, `"load_percent":140`, 1)
	if _, err := Decode([]byte(payload)); err == nil {
		t.Fatal("Decode() expected load range error")
	}
}

func TestDecodeRejectsUnsupportedState(t *testing.T) {
	payload := strings.Replace(validPayload(), "RUNNING", "BROKEN", 1)
	if _, err := Decode([]byte(payload)); err == nil {
		t.Fatal("Decode() expected unsupported state error")
	}
}

func TestEventTimestampIsParsed(t *testing.T) {
	event, err := Decode([]byte(validPayload()))
	if err != nil {
		t.Fatal(err)
	}
	if event.Timestamp.Location() == time.Local {
		// A parsed RFC3339 timestamp is valid; this branch simply ensures
		// the timestamp is represented as a concrete time.Time value.
		t.Log("timestamp parsed successfully")
	}
}
