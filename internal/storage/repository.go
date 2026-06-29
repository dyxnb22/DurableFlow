package storage

import (
	"context"

	"github.com/diaoyuxuan/durableflow/internal/model"
)

type WorkflowRepository interface {
	Create(ctx context.Context, wf model.Workflow) error
	List(ctx context.Context) ([]model.Workflow, error)
	Get(ctx context.Context, id string) (model.Workflow, error)
}

type TaskRepository interface {
	CreateTask(ctx context.Context, task model.Task) error
	GetTask(ctx context.Context, id string) (model.Task, error)
	// ClaimTask atomically claims the oldest pending task for workerID.
	// Returns (task, true, nil) on success, (zero, false, nil) when no task is available.
	ClaimTask(ctx context.Context, workerID string, leaseSeconds int) (model.Task, bool, error)
	HeartbeatTask(ctx context.Context, taskID, workerID string, leaseSeconds int) error
	CompleteTask(ctx context.Context, taskID, workerID, output string) error
	FailTask(ctx context.Context, taskID, workerID, errMsg string) error
	ReclaimStaleTasks(ctx context.Context) (int, error)
}

type RunRepository interface {
	CreateRun(ctx context.Context, run model.WorkflowRun) error
	GetRun(ctx context.Context, id string) (model.WorkflowRun, error)
	UpdateRun(ctx context.Context, run model.WorkflowRun) error
	ListRuns(ctx context.Context, workflowID string) ([]model.WorkflowRun, error)
	ListRunsByStatus(ctx context.Context, status model.WorkflowStatus) ([]model.WorkflowRun, error)
	CreateStepRun(ctx context.Context, sr model.StepRun) error
	UpdateStepRun(ctx context.Context, sr model.StepRun) error
	ListStepRuns(ctx context.Context, runID string) ([]model.StepRun, error)
	AppendEvent(ctx context.Context, ev model.ExecutionEvent) error
	ListEvents(ctx context.Context, runID string) ([]model.ExecutionEvent, error)
}
