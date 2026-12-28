package storage

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Git-paradox/LapseSense/backend/internal/telemetry"
)

type Store struct {
	pool *pgxpool.Pool
}

type MachineSummary struct {
	MachineID  string    `json:"machine_id"`
	CreatedAt  time.Time `json:"created_at"`
	LastSeenAt time.Time `json:"last_seen_at"`
	EventCount int64     `json:"event_count"`
}

type TelemetryRecord struct {
	EventID        string                  `json:"event_id"`
	SchemaVersion  int                     `json:"schema_version"`
	RunID          string                  `json:"run_id"`
	MachineID      string                  `json:"machine_id"`
	Timestamp      time.Time               `json:"timestamp"`
	IngestedAt     time.Time               `json:"ingested_at"`
	Sequence       uint64                  `json:"sequence"`
	OperatingState string                  `json:"operating_state"`
	Sensors        telemetry.SensorReadings `json:"sensors"`
	Fault          *string                 `json:"fault"`
}

func New(ctx context.Context, databaseURL string) (*Store, error) {
	if databaseURL == "" {
		return nil, fmt.Errorf("database URL must not be empty")
	}
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return nil, fmt.Errorf("create PostgreSQL connection pool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping PostgreSQL: %w", err)
	}
	return &Store{pool: pool}, nil
}

func (store *Store) Close() {
	store.pool.Close()
}

func (store *Store) Ping(ctx context.Context) error {
	return store.pool.Ping(ctx)
}

// Save inserts one telemetry event atomically. It returns inserted=false when
// event_id already exists, making redelivery safe across process restarts.
func (store *Store) Save(ctx context.Context, event telemetry.Event) (inserted bool, err error) {
	tx, err := store.pool.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("begin telemetry transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	_, err = tx.Exec(ctx, `
		INSERT INTO machines (machine_id)
		VALUES ($1)
		ON CONFLICT (machine_id) DO UPDATE SET last_seen_at = now()
	`, event.MachineID)
	if err != nil {
		return false, fmt.Errorf("upsert machine: %w", err)
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO simulation_runs (run_id, machine_id, started_at)
		VALUES ($1, $2, $3)
		ON CONFLICT (run_id) DO NOTHING
	`, event.RunID, event.MachineID, event.Timestamp)
	if err != nil {
		return false, fmt.Errorf("upsert simulation run: %w", err)
	}

	tag, err := tx.Exec(ctx, `
		INSERT INTO telemetry_events (
			event_id, schema_version, run_id, machine_id, event_timestamp,
			sequence, operating_state, temperature_c, vibration_mm_s, rpm,
			load_percent, fault
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
		ON CONFLICT (event_id) DO NOTHING
	`, event.EventID, event.SchemaVersion, event.RunID, event.MachineID,
		event.Timestamp, event.Sequence, event.OperatingState,
		event.Sensors.TemperatureC, event.Sensors.VibrationMMS,
		event.Sensors.RPM, event.Sensors.LoadPercent, event.Fault)
	if err != nil {
		return false, fmt.Errorf("insert telemetry event: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("commit telemetry transaction: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

func (store *Store) Count(ctx context.Context) (int64, error) {
	var count int64
	err := store.pool.QueryRow(ctx, "SELECT COUNT(*) FROM telemetry_events").Scan(&count)
	return count, err
}

func (store *Store) ListMachines(ctx context.Context) ([]MachineSummary, error) {
	rows, err := store.pool.Query(ctx, `
		SELECT m.machine_id, m.created_at, m.last_seen_at, COUNT(t.event_id)
		FROM machines m
		LEFT JOIN telemetry_events t ON t.machine_id = m.machine_id
		GROUP BY m.machine_id, m.created_at, m.last_seen_at
		ORDER BY m.machine_id
	`)
	if err != nil {
		return nil, fmt.Errorf("query machines: %w", err)
	}
	defer rows.Close()

	machines := make([]MachineSummary, 0)
	for rows.Next() {
		var machine MachineSummary
		if err := rows.Scan(&machine.MachineID, &machine.CreatedAt, &machine.LastSeenAt, &machine.EventCount); err != nil {
			return nil, fmt.Errorf("scan machine: %w", err)
		}
		machines = append(machines, machine)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate machines: %w", err)
	}
	return machines, nil
}

func (store *Store) ListTelemetry(ctx context.Context, machineID string, from, to time.Time, limit int) ([]TelemetryRecord, error) {
	rows, err := store.pool.Query(ctx, `
		SELECT event_id, schema_version, run_id, machine_id, event_timestamp,
		       ingested_at, sequence, operating_state, temperature_c,
		       vibration_mm_s, rpm, load_percent, fault
		FROM telemetry_events
		WHERE machine_id = $1 AND event_timestamp >= $2 AND event_timestamp < $3
		ORDER BY event_timestamp DESC, sequence DESC
		LIMIT $4
	`, machineID, from, to, limit)
	if err != nil {
		return nil, fmt.Errorf("query telemetry history: %w", err)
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
			return nil, fmt.Errorf("scan telemetry event: %w", err)
		}
		if fault.Valid {
			value := fault.String
			event.Fault = &value
		}
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate telemetry events: %w", err)
	}
	return events, nil
}

var _ = pgx.ErrNoRows
