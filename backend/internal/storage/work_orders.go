package storage

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

type WorkOrder struct {
	WorkOrderID  string     `json:"work_order_id"`
	PredictionID string     `json:"prediction_id"`
	MachineID    string     `json:"machine_id"`
	Title        string     `json:"title"`
	Description  string     `json:"description"`
	Priority     string     `json:"priority"`
	Status       string     `json:"status"`
	AssignedTo   *string    `json:"assigned_to"`
	DueAt        *time.Time `json:"due_at"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
	CompletedAt  *time.Time `json:"completed_at"`
}

func scanWorkOrder(row pgx.Row) (WorkOrder, error) {
	var item WorkOrder
	err := row.Scan(&item.WorkOrderID, &item.PredictionID, &item.MachineID, &item.Title,
		&item.Description, &item.Priority, &item.Status, &item.AssignedTo, &item.DueAt,
		&item.CreatedAt, &item.UpdatedAt, &item.CompletedAt)
	return item, err
}

const workOrderColumns = `work_order_id, prediction_id, machine_id, title, description,
    priority, status, assigned_to, due_at, created_at, updated_at, completed_at`

func (store *Store) CreateWorkOrder(ctx context.Context, item WorkOrder) (WorkOrder, bool, bool, error) {
	// Keep the storage method safe for callers that bypass HTTP request validation.
	// An explicit empty value overrides the SQL column default, so normalize it here.
	if item.Priority == "" {
		item.Priority = "normal"
	}

	query := `INSERT INTO maintenance_work_orders
        (work_order_id, prediction_id, machine_id, title, description, priority, assigned_to, due_at)
        SELECT $1, p.prediction_id, p.machine_id, $3, $4, $5, NULLIF($6, ''), $7
        FROM anomaly_predictions p
        WHERE p.prediction_id = $2 AND p.is_anomaly = TRUE
        ON CONFLICT (prediction_id) DO NOTHING
        RETURNING ` + workOrderColumns
	created, err := scanWorkOrder(store.pool.QueryRow(ctx, query,
		item.WorkOrderID, item.PredictionID, item.Title, item.Description,
		item.Priority, valueOrEmpty(item.AssignedTo), item.DueAt))
	if err == nil {
		return created, true, true, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return WorkOrder{}, false, false, fmt.Errorf("create maintenance work order: %w", err)
	}

	existing, err := scanWorkOrder(store.pool.QueryRow(ctx,
		`SELECT `+workOrderColumns+` FROM maintenance_work_orders WHERE prediction_id = $1`, item.PredictionID))
	if err == nil {
		return existing, false, true, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return WorkOrder{}, false, false, fmt.Errorf("find existing maintenance work order: %w", err)
	}

	var alertExists bool
	if err := store.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM anomaly_predictions WHERE prediction_id=$1 AND is_anomaly=TRUE)`, item.PredictionID).Scan(&alertExists); err != nil {
		return WorkOrder{}, false, false, fmt.Errorf("check source alert: %w", err)
	}
	return WorkOrder{}, false, alertExists, nil
}

func valueOrEmpty(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func (store *Store) ListWorkOrders(ctx context.Context, machineID, status, priority string, limit, offset int) ([]WorkOrder, int, error) {
	var total int
	if err := store.pool.QueryRow(ctx, `SELECT COUNT(*) FROM maintenance_work_orders WHERE ($1 = '' OR machine_id = $1) AND ($2 = '' OR status = $2) AND ($3 = '' OR priority = $3)`, machineID, status, priority).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count maintenance work orders: %w", err)
	}
	rows, err := store.pool.Query(ctx, `SELECT `+workOrderColumns+`
        FROM maintenance_work_orders
        WHERE ($1 = '' OR machine_id = $1) AND ($2 = '' OR status = $2) AND ($3 = '' OR priority = $3)
        ORDER BY CASE WHEN status IN ('completed','cancelled') THEN 1 ELSE 0 END,
                 due_at ASC NULLS LAST, created_at DESC, work_order_id DESC
        LIMIT $4 OFFSET $5`, machineID, status, priority, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("query maintenance work orders: %w", err)
	}
	defer rows.Close()
	items := make([]WorkOrder, 0)
	for rows.Next() {
		item, err := scanWorkOrder(rows)
		if err != nil {
			return nil, 0, fmt.Errorf("scan maintenance work order: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate maintenance work orders: %w", err)
	}
	return items, total, nil
}

func (store *Store) UpdateWorkOrder(ctx context.Context, id, status, assignedTo string) (WorkOrder, bool, error) {
	query := `UPDATE maintenance_work_orders
        SET status=$2, assigned_to=NULLIF($3,''), updated_at=now(),
            completed_at=CASE WHEN $2='completed' THEN COALESCE(completed_at, now()) ELSE NULL END
        WHERE work_order_id=$1
        RETURNING ` + workOrderColumns
	item, err := scanWorkOrder(store.pool.QueryRow(ctx, query, id, status, assignedTo))
	if errors.Is(err, pgx.ErrNoRows) {
		return WorkOrder{}, false, nil
	}
	if err != nil {
		return WorkOrder{}, false, fmt.Errorf("update maintenance work order: %w", err)
	}
	return item, true, nil
}
