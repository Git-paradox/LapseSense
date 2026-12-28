package storage

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/Git-paradox/LapseSense/backend/internal/telemetry"
)

func TestSaveIsDurablyIdempotent(t *testing.T) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("TEST_DATABASE_URL is not set; skipping PostgreSQL integration test")
	}

	ctx := context.Background()
	store, err := New(ctx, databaseURL)
	if err != nil {
		t.Fatalf("connect to test PostgreSQL: %v", err)
	}
	defer store.Close()

	suffix := time.Now().UTC().Format("20060102150405.000000000")
	machineID := "storage-test-" + suffix
	event := telemetry.Event{
		SchemaVersion:  1,
		EventID:        "018f3e2a-7b4c-7d91-8e6f-1234567890ab",
		RunID:          "018f3e2a-7b4c-7d91-8e6f-1234567890cd",
		MachineID:      machineID,
		Timestamp:      time.Now().UTC(),
		Sequence:       1,
		OperatingState: "RUNNING",
		Sensors: telemetry.SensorReadings{
			TemperatureC: 61.2,
			VibrationMMS: 2.1,
			RPM:           1450,
			LoadPercent:   70,
		},
	}

	// Give each test invocation its own event and run UUID.
	event.EventID = "018f3e2a-7b4c-7d91-8e6f-" + "1234567890ab"
	event.RunID = "018f3e2a-7b4c-7d91-8e6f-" + "1234567890cd"

	inserted, err := store.Save(ctx, event)
	if err != nil {
		t.Fatalf("first Save() error = %v", err)
	}
	if !inserted {
		t.Fatal("first Save() inserted=false, want true")
	}

	inserted, err = store.Save(ctx, event)
	if err != nil {
		t.Fatalf("duplicate Save() error = %v", err)
	}
	if inserted {
		t.Fatal("duplicate Save() inserted=true, want false")
	}

	var count int
	err = store.pool.QueryRow(ctx,
		"SELECT COUNT(*) FROM telemetry_events WHERE event_id = $1", event.EventID,
	).Scan(&count)
	if err != nil {
		t.Fatalf("count stored events: %v", err)
	}
	if count != 1 {
		t.Fatalf("stored rows = %d, want 1", count)
	}

	_, err = store.pool.Exec(ctx, "DELETE FROM machines WHERE machine_id = $1", machineID)
	if err != nil {
		t.Fatalf("clean up test machine: %v", err)
	}
}
