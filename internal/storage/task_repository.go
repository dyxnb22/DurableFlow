package storage

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/diaoyuxuan/durableflow/internal/model"
)

type SQLiteTaskRepository struct {
	db *sql.DB
}

func NewTaskRepository(db *sql.DB) *SQLiteTaskRepository {
	return &SQLiteTaskRepository{db: db}
}

func (r *SQLiteTaskRepository) CreateTask(ctx context.Context, task model.Task) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO tasks
		 (id, workflow_run_id, step_run_id, step_id, step_type, config_json, attempt, status,
		  worker_id, lease_expires_at, result_output, result_error, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		task.ID, task.WorkflowRunID, task.StepRunID, task.StepID,
		task.StepType, task.ConfigJSON, task.Attempt, string(task.Status),
		task.WorkerID, nullableTimeStr(task.LeaseExpiresAt),
		task.ResultOutput, task.ResultError,
		task.CreatedAt.UTC().Format(timeLayout),
		task.UpdatedAt.UTC().Format(timeLayout),
	)
	if err != nil {
		return fmt.Errorf("create task: %w", err)
	}
	return nil
}

func (r *SQLiteTaskRepository) GetTask(ctx context.Context, id string) (model.Task, error) {
	var task model.Task
	var status, createdAt, updatedAt string
	var leaseExpiresAt sql.NullString

	err := r.db.QueryRowContext(ctx,
		`SELECT id, workflow_run_id, step_run_id, step_id, step_type, config_json, attempt, status,
		        worker_id, lease_expires_at, result_output, result_error, created_at, updated_at
		 FROM tasks WHERE id = ?`, id,
	).Scan(
		&task.ID, &task.WorkflowRunID, &task.StepRunID, &task.StepID,
		&task.StepType, &task.ConfigJSON, &task.Attempt, &status,
		&task.WorkerID, &leaseExpiresAt,
		&task.ResultOutput, &task.ResultError, &createdAt, &updatedAt,
	)
	if err == sql.ErrNoRows {
		return model.Task{}, fmt.Errorf("task %s not found", id)
	}
	if err != nil {
		return model.Task{}, fmt.Errorf("get task: %w", err)
	}
	task.Status = model.TaskStatus(status)
	task.CreatedAt, _ = time.Parse(timeLayout, createdAt)
	task.UpdatedAt, _ = time.Parse(timeLayout, updatedAt)
	task.LeaseExpiresAt = parseNullableTime(leaseExpiresAt)
	return task, nil
}

func (r *SQLiteTaskRepository) ClaimTask(ctx context.Context, workerID string, leaseSeconds int) (model.Task, bool, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return model.Task{}, false, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	var taskID string
	err = tx.QueryRowContext(ctx,
		`SELECT id FROM tasks WHERE status='pending' ORDER BY created_at ASC LIMIT 1`,
	).Scan(&taskID)
	if err == sql.ErrNoRows {
		return model.Task{}, false, nil
	}
	if err != nil {
		return model.Task{}, false, fmt.Errorf("find pending task: %w", err)
	}

	now := time.Now()
	leaseExpires := now.Add(time.Duration(leaseSeconds) * time.Second)
	res, err := tx.ExecContext(ctx,
		`UPDATE tasks SET status='claimed', worker_id=?, lease_expires_at=?, updated_at=?
		 WHERE id=? AND status='pending'`,
		workerID,
		leaseExpires.UTC().Format(timeLayout),
		now.UTC().Format(timeLayout),
		taskID,
	)
	if err != nil {
		return model.Task{}, false, fmt.Errorf("claim task: %w", err)
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return model.Task{}, false, nil // Claimed by another worker concurrently.
	}
	if err := tx.Commit(); err != nil {
		return model.Task{}, false, fmt.Errorf("commit claim: %w", err)
	}

	task, err := r.GetTask(ctx, taskID)
	return task, true, err
}

func (r *SQLiteTaskRepository) HeartbeatTask(ctx context.Context, taskID, workerID string, leaseSeconds int) error {
	now := time.Now()
	leaseExpires := now.Add(time.Duration(leaseSeconds) * time.Second)
	res, err := r.db.ExecContext(ctx,
		`UPDATE tasks SET lease_expires_at=?, updated_at=?
		 WHERE id=? AND worker_id=? AND status='claimed'`,
		leaseExpires.UTC().Format(timeLayout),
		now.UTC().Format(timeLayout),
		taskID, workerID,
	)
	if err != nil {
		return fmt.Errorf("heartbeat task: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("task %s not found or worker mismatch", taskID)
	}
	return nil
}

func (r *SQLiteTaskRepository) CompleteTask(ctx context.Context, taskID, workerID, output string) error {
	now := time.Now()
	res, err := r.db.ExecContext(ctx,
		`UPDATE tasks SET status='completed', result_output=?, updated_at=?
		 WHERE id=? AND worker_id=? AND status='claimed'`,
		output, now.UTC().Format(timeLayout), taskID, workerID,
	)
	if err != nil {
		return fmt.Errorf("complete task: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("task %s not found or worker mismatch", taskID)
	}
	return nil
}

func (r *SQLiteTaskRepository) FailTask(ctx context.Context, taskID, workerID, errMsg string) error {
	now := time.Now()
	res, err := r.db.ExecContext(ctx,
		`UPDATE tasks SET status='failed', result_error=?, updated_at=?
		 WHERE id=? AND worker_id=? AND status='claimed'`,
		errMsg, now.UTC().Format(timeLayout), taskID, workerID,
	)
	if err != nil {
		return fmt.Errorf("fail task: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("task %s not found or worker mismatch", taskID)
	}
	return nil
}

func (r *SQLiteTaskRepository) ReclaimStaleTasks(ctx context.Context) (int, error) {
	now := time.Now()
	res, err := r.db.ExecContext(ctx,
		`UPDATE tasks SET status='pending', worker_id='', lease_expires_at=NULL, updated_at=?
		 WHERE status='claimed' AND lease_expires_at < ?`,
		now.UTC().Format(timeLayout),
		now.UTC().Format(timeLayout),
	)
	if err != nil {
		return 0, fmt.Errorf("reclaim stale tasks: %w", err)
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}
