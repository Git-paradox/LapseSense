package telemetry

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"
)

type SensorReadings struct {
	TemperatureC  float64 `json:"temperature_c"`
	VibrationMMS float64 `json:"vibration_mm_s"`
	RPM           float64 `json:"rpm"`
	LoadPercent   float64 `json:"load_percent"`
}

type Event struct {
	MachineID      string         `json:"machine_id"`
	Timestamp      time.Time      `json:"timestamp"`
	Sequence       uint64         `json:"sequence"`
	OperatingState string         `json:"operating_state"`
	Sensors        SensorReadings `json:"sensors"`
	Fault          *string        `json:"fault"`
}

func Decode(payload []byte) (Event, error) {
	var event Event
	if err := json.Unmarshal(payload, &event); err != nil {
		return Event{}, fmt.Errorf("decode telemetry JSON: %w", err)
	}
	if err := event.Validate(); err != nil {
		return Event{}, err
	}
	return event, nil
}

func (e Event) Validate() error {
	if strings.TrimSpace(e.MachineID) == "" {
		return fmt.Errorf("machine_id must not be empty")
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
	if e.Sensors.VibrationMMS < 0 {
		return fmt.Errorf("vibration_mm_s must not be negative")
	}
	if e.Sensors.RPM < 0 {
		return fmt.Errorf("rpm must not be negative")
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
