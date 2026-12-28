package telemetry

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"
)

const MaxPayloadBytes = 16 * 1024

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[1-8][0-9a-fA-F]{3}-[89abAB][0-9a-fA-F]{3}-[0-9a-fA-F]{12}$`)

type SensorReadings struct {
	TemperatureC float64 `json:"temperature_c"`
	VibrationMMS float64 `json:"vibration_mm_s"`
	RPM          float64 `json:"rpm"`
	LoadPercent  float64 `json:"load_percent"`
}

type Event struct {
	SchemaVersion  int            `json:"schema_version"`
	EventID        string         `json:"event_id"`
	RunID          string         `json:"run_id"`
	MachineID      string         `json:"machine_id"`
	Timestamp      time.Time      `json:"timestamp"`
	Sequence       uint64         `json:"sequence"`
	OperatingState string         `json:"operating_state"`
	Sensors        SensorReadings `json:"sensors"`
	Fault          *string        `json:"fault"`
}

func Decode(payload []byte) (Event, error) {
	if len(payload) == 0 {
		return Event{}, fmt.Errorf("telemetry payload must not be empty")
	}
	if len(payload) > MaxPayloadBytes {
		return Event{}, fmt.Errorf("telemetry payload exceeds %d bytes", MaxPayloadBytes)
	}

	var fields map[string]json.RawMessage
	if err := json.Unmarshal(payload, &fields); err != nil {
		return Event{}, fmt.Errorf("decode telemetry JSON: %w", err)
	}
	for _, required := range []string{
		"schema_version", "event_id", "run_id", "machine_id", "timestamp",
		"sequence", "operating_state", "sensors", "fault",
	} {
		if _, exists := fields[required]; !exists {
			return Event{}, fmt.Errorf("missing required field %q", required)
		}
	}

	var sensorFields map[string]json.RawMessage
	if err := json.Unmarshal(fields["sensors"], &sensorFields); err != nil || sensorFields == nil {
		return Event{}, fmt.Errorf("sensors must be an object")
	}
	for _, required := range []string{
		"temperature_c", "vibration_mm_s", "rpm", "load_percent",
	} {
		if _, exists := sensorFields[required]; !exists {
			return Event{}, fmt.Errorf("missing required sensor field %q", required)
		}
	}

	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()
	var event Event
	if err := decoder.Decode(&event); err != nil {
		return Event{}, fmt.Errorf("decode telemetry event: %w", err)
	}
	if err := event.Validate(); err != nil {
		return Event{}, err
	}
	return event, nil
}

func (e Event) Validate() error {
	if e.SchemaVersion != 1 {
		return fmt.Errorf("unsupported schema_version %d", e.SchemaVersion)
	}
	if !uuidPattern.MatchString(e.EventID) {
		return fmt.Errorf("event_id must be a valid UUID")
	}
	if !uuidPattern.MatchString(e.RunID) {
		return fmt.Errorf("run_id must be a valid UUID")
	}
	if strings.TrimSpace(e.MachineID) == "" || strings.ContainsAny(e.MachineID, "/+#") {
		return fmt.Errorf("machine_id must be non-empty and contain no MQTT topic separators or wildcards")
	}
	if e.Timestamp.IsZero() {
		return fmt.Errorf("timestamp must be a valid RFC3339 timestamp")
	}
	if e.Sequence == 0 {
		return fmt.Errorf("sequence must be greater than zero")
	}

	switch e.OperatingState {
	case "RUNNING", "IDLE", "STOPPED":
	default:
		return fmt.Errorf("unsupported operating_state %q", e.OperatingState)
	}

	values := map[string]float64{
		"temperature_c":  e.Sensors.TemperatureC,
		"vibration_mm_s": e.Sensors.VibrationMMS,
		"rpm":            e.Sensors.RPM,
		"load_percent":   e.Sensors.LoadPercent,
	}
	for name, value := range values {
		if math.IsNaN(value) || math.IsInf(value, 0) {
			return fmt.Errorf("%s must be a finite number", name)
		}
	}

	if e.Sensors.TemperatureC < -50 || e.Sensors.TemperatureC > 250 {
		return fmt.Errorf("temperature_c is outside the accepted simulator range")
	}
	if e.Sensors.VibrationMMS < 0 || e.Sensors.VibrationMMS > 100 {
		return fmt.Errorf("vibration_mm_s must be between 0 and 100")
	}
	if e.Sensors.RPM < 0 || e.Sensors.RPM > 100000 {
		return fmt.Errorf("rpm is outside the accepted simulator range")
	}
	if e.Sensors.LoadPercent < 0 || e.Sensors.LoadPercent > 100 {
		return fmt.Errorf("load_percent must be between 0 and 100")
	}

	if e.Fault != nil {
		switch *e.Fault {
		case "BEARING_WEAR", "OVERHEATING":
		default:
			return fmt.Errorf("unsupported fault label %q", *e.Fault)
		}
	}

	return nil
}

func ValidateTopic(topic string, event Event) error {
	parts := strings.Split(topic, "/")
	if len(parts) != 5 ||
		parts[0] != "lapsesense" ||
		parts[1] != "v1" ||
		parts[2] != "machines" ||
		parts[4] != "telemetry" {
		return fmt.Errorf("topic %q does not match the v1 machine telemetry namespace", topic)
	}
	if parts[3] != event.MachineID {
		return fmt.Errorf("topic machine_id %q does not match payload machine_id %q", parts[3], event.MachineID)
	}
	return nil
}
