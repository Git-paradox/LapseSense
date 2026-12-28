package storage

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/Git-paradox/LapseSense/backend/internal/telemetry"
)

func testUUID(t *testing.T) string {
	t.Helper()
	var value [16]byte
	if _, err := rand.Read(value[:]); err != nil {
		t.Fatalf("generate test UUID: %v", err)
	}
	value[6] = (value[6] & 0x0f) | 0x40
	value[8] = (value[8] & 0x3f) | 0x80
	encoded := hex.EncodeToString(value[:])
	return fmt.Sprintf("%s-%s-%s-%s-%s",
		encoded[0:8], encoded[8:12], encoded[12:16],
		encoded[16:20], encoded[20:32])
}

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

	machineID := "storage-test-" + time.Now().UTC().Format("20060102150405.000000000")
	event := telemetry.Event{
		SchemaVersion:  1,
		EventID:        testUUID(t),
		RunID:          testUUID(t),
		MachineID:      machineID,
		Timestamp:      time.Now().UTC(),
		Sequence:       1,
		OperatingState: "RUNNING",
		Sensors: telemetry.SensorReadings{
			TemperatureC: 61.2,
			VibrationMMS: 2.1,
			RPM:          1450,
			LoadPercent:  70,
		},
	}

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

	machines, err := store.ListMachines(ctx)
	if err != nil {
		t.Fatalf("ListMachines() error = %v", err)
	}
	foundMachine := false
	for _, machine := range machines {
		if machine.MachineID == machineID {
			foundMachine = true
			if machine.EventCount != 1 {
				t.Fatalf("machine event count = %d, want 1", machine.EventCount)
			}
		}
	}
	if !foundMachine {
		t.Fatalf("ListMachines() did not return %q", machineID)
	}

	from := event.Timestamp.Add(-time.Minute)
	to := event.Timestamp.Add(time.Minute)
	events, err := store.ListTelemetry(ctx, machineID, from, to, 10)
	if err != nil {
		t.Fatalf("ListTelemetry() error = %v", err)
	}
	if len(events) != 1 || events[0].EventID != event.EventID {
		t.Fatalf("ListTelemetry() = %+v, want one event %q", events, event.EventID)
	}

	_, err = store.pool.Exec(ctx, "DELETE FROM telemetry_events WHERE machine_id = $1", machineID)
	if err != nil {
		t.Fatalf("clean up test telemetry: %v", err)
	}
	_, err = store.pool.Exec(ctx, "DELETE FROM simulation_runs WHERE machine_id = $1", machineID)
	if err != nil {
		t.Fatalf("clean up test runs: %v", err)
	}
	_, err = store.pool.Exec(ctx, "DELETE FROM machines WHERE machine_id = $1", machineID)
	if err != nil {
		t.Fatalf("clean up test machine: %v", err)
	}
}
