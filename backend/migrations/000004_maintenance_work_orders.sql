-- Durable maintenance work orders linked to model-generated anomaly alerts.
CREATE TABLE IF NOT EXISTS maintenance_work_orders (
    work_order_id UUID PRIMARY KEY,
    prediction_id UUID NOT NULL UNIQUE REFERENCES anomaly_predictions(prediction_id) ON DELETE RESTRICT,
    machine_id TEXT NOT NULL REFERENCES machines(machine_id),
    title TEXT NOT NULL CHECK (length(trim(title)) BETWEEN 3 AND 120),
    description TEXT NOT NULL DEFAULT '' CHECK (length(description) <= 2000),
    priority TEXT NOT NULL DEFAULT 'normal' CHECK (priority IN ('low', 'normal', 'high')),
    status TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'in_progress', 'completed', 'cancelled')),
    assigned_to TEXT NULL CHECK (assigned_to IS NULL OR length(trim(assigned_to)) BETWEEN 1 AND 120),
    due_at TIMESTAMPTZ NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    completed_at TIMESTAMPTZ NULL,
    CONSTRAINT maintenance_work_orders_completion_check
      CHECK ((status = 'completed' AND completed_at IS NOT NULL) OR (status <> 'completed' AND completed_at IS NULL))
);
CREATE INDEX IF NOT EXISTS maintenance_work_orders_status_due_idx
    ON maintenance_work_orders (status, due_at ASC NULLS LAST, created_at DESC);
CREATE INDEX IF NOT EXISTS maintenance_work_orders_machine_created_idx
    ON maintenance_work_orders (machine_id, created_at DESC);
