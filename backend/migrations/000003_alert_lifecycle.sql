-- Alert workflow state is separate from the immutable model prediction payload.
ALTER TABLE anomaly_predictions
    ADD COLUMN IF NOT EXISTS status TEXT NOT NULL DEFAULT 'open'
        CHECK (status IN ('open', 'acknowledged', 'resolved')),
    ADD COLUMN IF NOT EXISTS assigned_to TEXT NULL
        CHECK (assigned_to IS NULL OR length(trim(assigned_to)) BETWEEN 1 AND 120),
    ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT now();

CREATE INDEX IF NOT EXISTS anomaly_predictions_status_time_idx
    ON anomaly_predictions (status, predicted_at DESC)
    WHERE is_anomaly = TRUE;
