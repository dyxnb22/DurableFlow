package storage

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/diaoyuxuan/durableflow/internal/model"
)

type SQLiteRunRepository struct {
	db *sql.DB
}

func NewRunRepository(db *sql.DB) *SQLiteRunRepository {
	return &SQLiteRunRepository{db: db}
}

func (r *SQLiteRunRepository) CreateRun(ctx context.Context, run model.WorkflowRun) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO workflow_runs (id, workflow_id, status, current_step_index, started_at, finished_at, error_message, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		run.ID, run.WorkflowID, string(run.Status), run.CurrentStepIndex,
		nullableTimeStr(run.StartedAt), nullableTimeStr(run.FinishedAt),
		run.ErrorMessage,
		run.CreatedAt.UTC().Format(timeLayout),
		run.UpdatedAt.UTC().Format(timeLayout),
	)
	if err != nil {
		return fmt.Errorf("create run: %w", err)
	}
	return nil
}

func (r *SQLiteRunRepository) GetRun(ctx context.Context, id string) (model.WorkflowRun, error) {
	var run model.WorkflowRun
	var status, createdAt, updatedAt string
	var startedAt, finishedAt sql.NullString

	err := r.db.QueryRowContext(ctx,
		`SELECT id, workflow_id, status, current_step_index, started_at, finished_at, error_message, created_at, updated_at
		 FROM workflow_runs WHERE id = ?`, id,
	).Scan(
		&run.ID, &run.WorkflowID, &status, &run.CurrentStepIndex,
		&startedAt, &finishedAt, &run.ErrorMessage, &createdAt, &updatedAt,
	)
	if err == sql.ErrNoRows {
		return model.WorkflowRun{}, fmt.Errorf("run %s not found", id)
	}
	if err != nil {
		return model.WorkflowRun{}, fmt.Errorf("get run: %w", err)
	}

	run.Status = model.WorkflowStatus(status)
	run.CreatedAt, _ = time.Parse(timeLayout, createdAt)
	run.UpdatedAt, _ = time.Parse(timeLayout, updatedAt)
	run.StartedAt = parseNullableTime(startedAt)
	run.FinishedAt = parseNullableTime(finishedAt)
	return run, nil
}

func (r *SQLiteRunRepository) ListRuns(ctx context.Context, workflowID string) ([]model.WorkflowRun, error) {
	query := `SELECT id, workflow_id, status, current_step_index, started_at, finished_at, error_message, created_at, updated_at
	          FROM workflow_runs`
	args := []any{}
	if workflowID != "" {
		query += ` WHERE workflow_id = ?`
		args = append(args, workflowID)
	}
	query += ` ORDER BY created_at DESC LIMIT 100`

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list runs: %w", err)
	}
	defer rows.Close()

	var runs []model.WorkflowRun
	for rows.Next() {
		var run model.WorkflowRun
		var status, createdAt, updatedAt string
		var startedAt, finishedAt sql.NullString
		err := rows.Scan(
			&run.ID, &run.WorkflowID, &status, &run.CurrentStepIndex,
			&startedAt, &finishedAt, &run.ErrorMessage, &createdAt, &updatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("scan run: %w", err)
		}
		run.Status = model.WorkflowStatus(status)
		run.CreatedAt, _ = time.Parse(timeLayout, createdAt)
		run.UpdatedAt, _ = time.Parse(timeLayout, updatedAt)
		run.StartedAt = parseNullableTime(startedAt)
		run.FinishedAt = parseNullableTime(finishedAt)
		runs = append(runs, run)
	}
	return runs, rows.Err()
}

func (r *SQLiteRunRepository) ListRunsByStatus(ctx context.Context, status model.WorkflowStatus) ([]model.WorkflowRun, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, workflow_id, status, current_step_index, started_at, finished_at, error_message, created_at, updated_at
		 FROM workflow_runs WHERE status = ? ORDER BY created_at ASC`,
		string(status),
	)
	if err != nil {
		return nil, fmt.Errorf("list runs by status: %w", err)
	}
	defer rows.Close()

	var runs []model.WorkflowRun
	for rows.Next() {
		var run model.WorkflowRun
		var status, createdAt, updatedAt string
		var startedAt, finishedAt sql.NullString
		err := rows.Scan(
			&run.ID, &run.WorkflowID, &status, &run.CurrentStepIndex,
			&startedAt, &finishedAt, &run.ErrorMessage, &createdAt, &updatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("scan run: %w", err)
		}
		run.Status = model.WorkflowStatus(status)
		run.CreatedAt, _ = time.Parse(timeLayout, createdAt)
		run.UpdatedAt, _ = time.Parse(timeLayout, updatedAt)
		run.StartedAt = parseNullableTime(startedAt)
		run.FinishedAt = parseNullableTime(finishedAt)
		runs = append(runs, run)
	}
	return runs, rows.Err()
}

func (r *SQLiteRunRepository) UpdateRun(ctx context.Context, run model.WorkflowRun) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE workflow_runs SET status=?, current_step_index=?, started_at=?, finished_at=?, error_message=?, updated_at=? WHERE id=?`,
		string(run.Status), run.CurrentStepIndex,
		nullableTimeStr(run.StartedAt), nullableTimeStr(run.FinishedAt),
		run.ErrorMessage,
		run.UpdatedAt.UTC().Format(timeLayout),
		run.ID,
	)
	if err != nil {
		return fmt.Errorf("update run: %w", err)
	}
	return nil
}

func (r *SQLiteRunRepository) CreateStepRun(ctx context.Context, sr model.StepRun) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO step_runs (id, workflow_run_id, step_id, status, attempt, started_at, finished_at, error_message, output, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		sr.ID, sr.WorkflowRunID, sr.StepID, string(sr.Status), sr.Attempt,
		nullableTimeStr(sr.StartedAt), nullableTimeStr(sr.FinishedAt),
		sr.ErrorMessage, sr.Output,
		sr.CreatedAt.UTC().Format(timeLayout),
		sr.UpdatedAt.UTC().Format(timeLayout),
	)
	if err != nil {
		return fmt.Errorf("create step run: %w", err)
	}
	return nil
}

func (r *SQLiteRunRepository) UpdateStepRun(ctx context.Context, sr model.StepRun) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE step_runs SET status=?, attempt=?, started_at=?, finished_at=?, error_message=?, output=?, updated_at=? WHERE id=?`,
		string(sr.Status), sr.Attempt,
		nullableTimeStr(sr.StartedAt), nullableTimeStr(sr.FinishedAt),
		sr.ErrorMessage, sr.Output,
		sr.UpdatedAt.UTC().Format(timeLayout),
		sr.ID,
	)
	if err != nil {
		return fmt.Errorf("update step run: %w", err)
	}
	return nil
}

func (r *SQLiteRunRepository) ListStepRuns(ctx context.Context, runID string) ([]model.StepRun, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, workflow_run_id, step_id, status, attempt, started_at, finished_at, error_message, output, created_at, updated_at
		 FROM step_runs WHERE workflow_run_id = ? ORDER BY created_at ASC`,
		runID,
	)
	if err != nil {
		return nil, fmt.Errorf("list step runs: %w", err)
	}
	defer rows.Close()

	var stepRuns []model.StepRun
	for rows.Next() {
		var sr model.StepRun
		var status, createdAt, updatedAt string
		var startedAt, finishedAt sql.NullString
		err := rows.Scan(
			&sr.ID, &sr.WorkflowRunID, &sr.StepID, &status, &sr.Attempt,
			&startedAt, &finishedAt, &sr.ErrorMessage, &sr.Output,
			&createdAt, &updatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("scan step run: %w", err)
		}
		sr.Status = model.StepStatus(status)
		sr.CreatedAt, _ = time.Parse(timeLayout, createdAt)
		sr.UpdatedAt, _ = time.Parse(timeLayout, updatedAt)
		sr.StartedAt = parseNullableTime(startedAt)
		sr.FinishedAt = parseNullableTime(finishedAt)
		stepRuns = append(stepRuns, sr)
	}
	return stepRuns, rows.Err()
}

func (r *SQLiteRunRepository) AppendEvent(ctx context.Context, ev model.ExecutionEvent) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO execution_events (id, workflow_run_id, step_run_id, event_type, message, created_at)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		ev.ID, ev.WorkflowRunID, ev.StepRunID, string(ev.EventType), ev.Message,
		ev.CreatedAt.UTC().Format(timeLayout),
	)
	if err != nil {
		return fmt.Errorf("append event: %w", err)
	}
	return nil
}

func (r *SQLiteRunRepository) ListEvents(ctx context.Context, runID string) ([]model.ExecutionEvent, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, workflow_run_id, step_run_id, event_type, message, created_at
		 FROM execution_events WHERE workflow_run_id = ? ORDER BY created_at ASC`,
		runID,
	)
	if err != nil {
		return nil, fmt.Errorf("list events: %w", err)
	}
	defer rows.Close()

	var events []model.ExecutionEvent
	for rows.Next() {
		var ev model.ExecutionEvent
		var eventType, createdAt string
		if err := rows.Scan(&ev.ID, &ev.WorkflowRunID, &ev.StepRunID, &eventType, &ev.Message, &createdAt); err != nil {
			return nil, fmt.Errorf("scan event: %w", err)
		}
		ev.EventType = model.EventType(eventType)
		ev.CreatedAt, _ = time.Parse(timeLayout, createdAt)
		events = append(events, ev)
	}
	return events, rows.Err()
}

func nullableTimeStr(t *time.Time) sql.NullString {
	if t == nil {
		return sql.NullString{Valid: false}
	}
	return sql.NullString{String: t.UTC().Format(timeLayout), Valid: true}
}

func parseNullableTime(ns sql.NullString) *time.Time {
	if !ns.Valid || ns.String == "" {
		return nil
	}
	t, err := time.Parse(timeLayout, ns.String)
	if err != nil {
		return nil
	}
	return &t
}
