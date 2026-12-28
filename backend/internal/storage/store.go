package storage

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/exaring/otelpgx"

	"github.com/Git-paradox/LapseSense/backend/internal/telemetry"
)

type Store struct {
	pool *pgxpool.Pool
}

func New(ctx context.Context, databaseURL string) (*Store, error) {
	if databaseURL == "" {
		return nil, fmt.Errorf("database URL must not be empty")
	}
	config, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse PostgreSQL connection configuration: %w", err)
	}
	config.ConnConfig.Tracer = otelpgx.NewTracer(
		otelpgx.WithTrimSQLInSpanName(),
		otelpgx.WithDisableSQLStatementInAttributes(),
	)
	pool, err := pgxpool.NewWithConfig(ctx, config)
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
