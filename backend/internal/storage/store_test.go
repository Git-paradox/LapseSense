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

	machines, machineTotal, err := store.ListMachines(ctx, "storage-test", 50, 0)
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
	if machineTotal < 1 {
		t.Fatalf("machine total = %d, want at least 1", machineTotal)
	}
	if !foundMachine {
		t.Fatalf("ListMachines() did not return %q", machineID)
	}

	from := event.Timestamp.Add(-time.Minute)
	to := event.Timestamp.Add(time.Minute)
	events, eventTotal, err := store.ListTelemetry(ctx, machineID, from, to, 10, 0)
	if err != nil {
		t.Fatalf("ListTelemetry() error = %v", err)
	}
	if eventTotal != 1 {
		t.Fatalf("telemetry total = %d, want 1", eventTotal)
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

func TestListTelemetryAppliesTimeRangeOrderingAndLimit(t *testing.T) {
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

	machineID := "history-test-" + testUUID(t)
	runID := testUUID(t)
	base := time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)
	for index, offset := range []time.Duration{-time.Minute, 0, time.Minute, 2 * time.Minute} {
		event := telemetry.Event{
			SchemaVersion:  1,
			EventID:        testUUID(t),
			RunID:          runID,
			MachineID:      machineID,
			Timestamp:      base.Add(offset),
			Sequence:       uint64(index + 1),
			OperatingState: "RUNNING",
			Sensors: telemetry.SensorReadings{
				TemperatureC: 60 + float64(index),
				VibrationMMS: 2,
				RPM:          1400,
				LoadPercent:  65,
			},
		}
		if _, err := store.Save(ctx, event); err != nil {
			t.Fatalf("Save() event %d: %v", index, err)
		}
	}
	t.Cleanup(func() {
		_, _ = store.pool.Exec(ctx, "DELETE FROM telemetry_events WHERE machine_id = $1", machineID)
		_, _ = store.pool.Exec(ctx, "DELETE FROM simulation_runs WHERE machine_id = $1", machineID)
		_, _ = store.pool.Exec(ctx, "DELETE FROM machines WHERE machine_id = $1", machineID)
	})

	// The lower bound is inclusive and upper bound is exclusive.
	events, total, err := store.ListTelemetry(ctx, machineID, base, base.Add(2*time.Minute), 10, 0)
	if err != nil {
		t.Fatalf("ListTelemetry() error = %v", err)
	}
	if total != 2 {
		t.Fatalf("range total = %d, want 2", total)
	}
	if len(events) != 2 {
		t.Fatalf("range returned %d events, want 2", len(events))
	}
	if events[0].Sequence != 3 || events[1].Sequence != 2 {
		t.Fatalf("events are not newest-first: sequences %d, %d", events[0].Sequence, events[1].Sequence)
	}

	limited, limitedTotal, err := store.ListTelemetry(ctx, machineID, base.Add(-time.Minute), base.Add(3*time.Minute), 2, 1)
	if err != nil {
		t.Fatalf("limited ListTelemetry() error = %v", err)
	}
	if limitedTotal != 4 {
		t.Fatalf("limited total = %d, want 4", limitedTotal)
	}
	if len(limited) != 2 || limited[0].Sequence != 3 || limited[1].Sequence != 2 {
		t.Fatalf("limited result = %+v, want newest sequences 4 and 3", limited)
	}

	empty, emptyTotal, err := store.ListTelemetry(ctx, machineID+"-missing", base.Add(-time.Hour), base.Add(time.Hour), 10, 0)
	if err != nil {
		t.Fatalf("empty ListTelemetry() error = %v", err)
	}
	if emptyTotal != 0 {
		t.Fatalf("empty total = %d, want 0", emptyTotal)
	}
	if len(empty) != 0 {
		t.Fatalf("unknown machine returned %d events, want 0", len(empty))
	}
}

func TestTelemetryHistoryMigrationIndexesExist(t *testing.T) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("TEST_DATABASE_URL is not set; skipping PostgreSQL migration integration test")
	}

	ctx := context.Background()
	store, err := New(ctx, databaseURL)
	if err != nil {
		t.Fatalf("connect to test PostgreSQL: %v", err)
	}
	defer store.Close()

	for _, indexName := range []string{
		"telemetry_events_machine_time_idx",
		"telemetry_events_machine_ingested_idx",
		"telemetry_events_fault_time_idx",
	} {
		var exists bool
		err := store.pool.QueryRow(ctx,
			"SELECT EXISTS (SELECT 1 FROM pg_indexes WHERE schemaname = current_schema() AND indexname = $1)",
			indexName,
		).Scan(&exists)
		if err != nil {
			t.Fatalf("inspect migration index %q: %v", indexName, err)
		}
		if !exists {
			t.Errorf("migration index %q does not exist", indexName)
		}
	}
}
