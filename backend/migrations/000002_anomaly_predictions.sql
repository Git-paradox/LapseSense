-- LapseSense Phase 6 foundation: durable model predictions and alert inbox source.
-- Predictions are separate from simulator ground-truth fault labels.
CREATE TABLE IF NOT EXISTS anomaly_predictions (
    prediction_id             UUID PRIMARY KEY,
    machine_id                TEXT NOT NULL REFERENCES machines(machine_id),
    run_id                    UUID NOT NULL,
    predicted_at              TIMESTAMPTZ NOT NULL,
    model_name                TEXT NOT NULL CHECK (length(trim(model_name)) > 0),
    model_version             TEXT NOT NULL CHECK (length(trim(model_version)) > 0),
    anomaly_score             DOUBLE PRECISION NOT NULL,
    threshold                 DOUBLE PRECISION NOT NULL,
    is_anomaly                BOOLEAN NOT NULL,
    severity                  TEXT NULL CHECK (severity IS NULL OR severity IN ('low', 'medium', 'high')),
    top_feature               TEXT NULL,
    top_feature_contribution  DOUBLE PRECISION NULL,
    feature_contributions     JSONB NOT NULL DEFAULT '{}'::jsonb,
    model_metadata            JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at                TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT anomaly_predictions_machine_run_fk
        FOREIGN KEY (machine_id, run_id)
        REFERENCES simulation_runs(machine_id, run_id),
    CONSTRAINT anomaly_predictions_alert_fields_check
        CHECK (
            (is_anomaly = FALSE AND severity IS NULL)
            OR
            (is_anomaly = TRUE AND severity IS NOT NULL)
        )
);

CREATE INDEX IF NOT EXISTS anomaly_predictions_machine_time_idx
    ON anomaly_predictions (machine_id, predicted_at DESC);

CREATE INDEX IF NOT EXISTS anomaly_predictions_alert_time_idx
    ON anomaly_predictions (predicted_at DESC)
    WHERE is_anomaly = TRUE;
