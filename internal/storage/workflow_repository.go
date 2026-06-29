package storage

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/diaoyuxuan/durableflow/internal/model"
)

const timeLayout = time.RFC3339

type SQLiteWorkflowRepository struct {
	db *sql.DB
}

func NewWorkflowRepository(db *sql.DB) *SQLiteWorkflowRepository {
	return &SQLiteWorkflowRepository{db: db}
}

func (r *SQLiteWorkflowRepository) Create(ctx context.Context, wf model.Workflow) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	_, err = tx.ExecContext(ctx,
		`INSERT INTO workflows (id, name, description, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`,
		wf.ID, wf.Name, wf.Description,
		wf.CreatedAt.UTC().Format(timeLayout),
		wf.UpdatedAt.UTC().Format(timeLayout),
	)
	if err != nil {
		return fmt.Errorf("insert workflow: %w", err)
	}

	for _, step := range wf.Steps {
		_, err = tx.ExecContext(ctx,
			`INSERT INTO workflow_steps
				(id, workflow_id, name, step_order, type, timeout_seconds, max_attempts, backoff_seconds, config_json, created_at, updated_at)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			step.ID, step.WorkflowID, step.Name, step.StepOrder, string(step.Type),
			step.TimeoutSeconds, step.MaxAttempts, step.BackoffSeconds, step.ConfigJSON,
			step.CreatedAt.UTC().Format(timeLayout),
			step.UpdatedAt.UTC().Format(timeLayout),
		)
		if err != nil {
			return fmt.Errorf("insert step %s: %w", step.Name, err)
		}
	}

	return tx.Commit()
}

func (r *SQLiteWorkflowRepository) List(ctx context.Context) ([]model.Workflow, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, name, description, created_at, updated_at FROM workflows ORDER BY created_at ASC`,
	)
	if err != nil {
		return nil, fmt.Errorf("list workflows: %w", err)
	}
	defer rows.Close()

	var workflows []model.Workflow
	for rows.Next() {
		var wf model.Workflow
		var createdAt, updatedAt string
		if err := rows.Scan(&wf.ID, &wf.Name, &wf.Description, &createdAt, &updatedAt); err != nil {
			return nil, fmt.Errorf("scan workflow: %w", err)
		}
		wf.CreatedAt, _ = time.Parse(timeLayout, createdAt)
		wf.UpdatedAt, _ = time.Parse(timeLayout, updatedAt)
		workflows = append(workflows, wf)
	}
	return workflows, rows.Err()
}

func (r *SQLiteWorkflowRepository) Get(ctx context.Context, id string) (model.Workflow, error) {
	var wf model.Workflow
	var createdAt, updatedAt string

	err := r.db.QueryRowContext(ctx,
		`SELECT id, name, description, created_at, updated_at FROM workflows WHERE id = ?`, id,
	).Scan(&wf.ID, &wf.Name, &wf.Description, &createdAt, &updatedAt)
	if err == sql.ErrNoRows {
		return model.Workflow{}, fmt.Errorf("workflow %s not found", id)
	}
	if err != nil {
		return model.Workflow{}, fmt.Errorf("get workflow: %w", err)
	}
	wf.CreatedAt, _ = time.Parse(timeLayout, createdAt)
	wf.UpdatedAt, _ = time.Parse(timeLayout, updatedAt)

	steps, err := r.listSteps(ctx, id)
	if err != nil {
		return model.Workflow{}, err
	}
	wf.Steps = steps
	return wf, nil
}

func (r *SQLiteWorkflowRepository) listSteps(ctx context.Context, workflowID string) ([]model.WorkflowStep, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, workflow_id, name, step_order, type, timeout_seconds, max_attempts, backoff_seconds, config_json, created_at, updated_at
		 FROM workflow_steps WHERE workflow_id = ? ORDER BY step_order ASC`,
		workflowID,
	)
	if err != nil {
		return nil, fmt.Errorf("list steps: %w", err)
	}
	defer rows.Close()

	var steps []model.WorkflowStep
	for rows.Next() {
		var s model.WorkflowStep
		var stepType, createdAt, updatedAt string
		err := rows.Scan(
			&s.ID, &s.WorkflowID, &s.Name, &s.StepOrder, &stepType,
			&s.TimeoutSeconds, &s.MaxAttempts, &s.BackoffSeconds, &s.ConfigJSON,
			&createdAt, &updatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("scan step: %w", err)
		}
		s.Type = model.StepType(stepType)
		s.CreatedAt, _ = time.Parse(timeLayout, createdAt)
		s.UpdatedAt, _ = time.Parse(timeLayout, updatedAt)
		steps = append(steps, s)
	}
	return steps, rows.Err()
}
