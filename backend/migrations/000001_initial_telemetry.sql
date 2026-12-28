-- LapseSense Phase 2: durable telemetry storage.
-- PostgreSQL owns event identity and history. All timestamps are stored as timestamptz.

CREATE TABLE IF NOT EXISTS machines (
    machine_id       TEXT PRIMARY KEY,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_seen_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS simulation_runs (
    run_id           UUID PRIMARY KEY,
    machine_id       TEXT NOT NULL REFERENCES machines(machine_id),
    started_at       TIMESTAMPTZ NOT NULL,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT simulation_runs_machine_run_unique UNIQUE (machine_id, run_id)
);

CREATE TABLE IF NOT EXISTS telemetry_events (
    event_id          UUID PRIMARY KEY,
    schema_version    SMALLINT NOT NULL CHECK (schema_version = 1),
    run_id            UUID NOT NULL,
    machine_id        TEXT NOT NULL,
    event_timestamp   TIMESTAMPTZ NOT NULL,
    ingested_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    sequence          BIGINT NOT NULL CHECK (sequence > 0),
    operating_state   TEXT NOT NULL CHECK (operating_state IN ('RUNNING', 'IDLE', 'STOPPED')),
    temperature_c     DOUBLE PRECISION NOT NULL CHECK (temperature_c BETWEEN -50 AND 250),
    vibration_mm_s    DOUBLE PRECISION NOT NULL CHECK (vibration_mm_s BETWEEN 0 AND 100),
    rpm               DOUBLE PRECISION NOT NULL CHECK (rpm BETWEEN 0 AND 100000),
    load_percent      DOUBLE PRECISION NOT NULL CHECK (load_percent BETWEEN 0 AND 100),
    fault             TEXT NULL CHECK (fault IS NULL OR fault IN ('BEARING_WEAR', 'OVERHEATING')),
    CONSTRAINT telemetry_events_run_machine_fk
        FOREIGN KEY (machine_id, run_id)
        REFERENCES simulation_runs(machine_id, run_id),
    CONSTRAINT telemetry_events_machine_run_sequence_unique
        UNIQUE (machine_id, run_id, sequence)
);

CREATE INDEX IF NOT EXISTS telemetry_events_machine_time_idx
    ON telemetry_events (machine_id, event_timestamp DESC);

CREATE INDEX IF NOT EXISTS telemetry_events_machine_ingested_idx
    ON telemetry_events (machine_id, ingested_at DESC);

CREATE INDEX IF NOT EXISTS telemetry_events_fault_time_idx
    ON telemetry_events (event_timestamp DESC)
    WHERE fault IS NOT NULL;
