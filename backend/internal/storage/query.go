package storage

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Git-paradox/LapseSense/backend/internal/telemetry"
)

type MachineSummary struct {
	MachineID  string    `json:"machine_id"`
	CreatedAt  time.Time `json:"created_at"`
	LastSeenAt time.Time `json:"last_seen_at"`
	EventCount int64     `json:"event_count"`
}

type TelemetryRecord struct {
	EventID        string                   `json:"event_id"`
	SchemaVersion  int                      `json:"schema_version"`
	RunID          string                   `json:"run_id"`
	MachineID      string                   `json:"machine_id"`
	Timestamp      time.Time                `json:"timestamp"`
	IngestedAt     time.Time                `json:"ingested_at"`
	Sequence       int64                    `json:"sequence"`
	OperatingState string                   `json:"operating_state"`
	Sensors        telemetry.SensorReadings `json:"sensors"`
	Fault          *string                  `json:"fault"`
}

func (store *Store) Ping(ctx context.Context) error {
	return store.pool.Ping(ctx)
}

func (store *Store) ListMachines(ctx context.Context, search string, limit, offset int) ([]MachineSummary, int, error) {
	var total int
	if err := store.pool.QueryRow(ctx, `SELECT COUNT(*) FROM machines WHERE ($1 = '' OR machine_id ILIKE '%' || $1 || '%')`, search).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count machines: %w", err)
	}
	rows, err := store.pool.Query(ctx, `
		SELECT m.machine_id, m.created_at, m.last_seen_at, COUNT(t.event_id)
		FROM machines m
		LEFT JOIN telemetry_events t ON t.machine_id = m.machine_id
		WHERE ($1 = '' OR m.machine_id ILIKE '%' || $1 || '%')
		GROUP BY m.machine_id, m.created_at, m.last_seen_at
		ORDER BY m.machine_id
		LIMIT $2 OFFSET $3
	`, search, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("query machines: %w", err)
	}
	defer rows.Close()

	machines := make([]MachineSummary, 0)
	for rows.Next() {
		var machine MachineSummary
		if err := rows.Scan(&machine.MachineID, &machine.CreatedAt, &machine.LastSeenAt, &machine.EventCount); err != nil {
			return nil, 0, fmt.Errorf("scan machine: %w", err)
		}
		machines = append(machines, machine)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate machines: %w", err)
	}
	return machines, total, nil
}

func (store *Store) ListTelemetry(ctx context.Context, machineID string, from, to time.Time, limit, offset int) ([]TelemetryRecord, int, error) {
	var total int
	if err := store.pool.QueryRow(ctx, `SELECT COUNT(*) FROM telemetry_events WHERE machine_id = $1 AND event_timestamp >= $2 AND event_timestamp < $3`, machineID, from, to).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count telemetry history: %w", err)
	}
	rows, err := store.pool.Query(ctx, `
		SELECT event_id, schema_version, run_id, machine_id, event_timestamp,
		       ingested_at, sequence, operating_state, temperature_c,
		       vibration_mm_s, rpm, load_percent, fault
		FROM telemetry_events
		WHERE machine_id = $1 AND event_timestamp >= $2 AND event_timestamp < $3
		ORDER BY event_timestamp DESC, sequence DESC
		LIMIT $4 OFFSET $5
	`, machineID, from, to, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("query telemetry history: %w", err)
	}
	defer rows.Close()

	events := make([]TelemetryRecord, 0)
	for rows.Next() {
		var event TelemetryRecord
		var fault pgtype.Text
		if err := rows.Scan(
			&event.EventID, &event.SchemaVersion, &event.RunID, &event.MachineID,
			&event.Timestamp, &event.IngestedAt, &event.Sequence, &event.OperatingState,
			&event.Sensors.TemperatureC, &event.Sensors.VibrationMMS,
			&event.Sensors.RPM, &event.Sensors.LoadPercent, &fault,
		); err != nil {
			return nil, 0, fmt.Errorf("scan telemetry event: %w", err)
		}
		if fault.Valid {
			value := fault.String
			event.Fault = &value
		}
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate telemetry events: %w", err)
	}
	return events, total, nil
}
