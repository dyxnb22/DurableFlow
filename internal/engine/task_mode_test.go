package engine

import (
	"context"
	"testing"
	"time"

	"github.com/diaoyuxuan/durableflow/internal/model"
	"github.com/diaoyuxuan/durableflow/internal/storage"
)

func TestEngineTaskModeCreatesAndPollsTask(t *testing.T) {
	db := openTestDB(t)
	wfRepo := storage.NewWorkflowRepository(db)
	runRepo := storage.NewRunRepository(db)
	taskRepo := storage.NewTaskRepository(db)

	steps := []model.WorkflowStep{
		{Name: "worker-step", Type: model.StepTypeMock, TimeoutSeconds: 10, MaxAttempts: 1,
			ConfigJSON: `{"durationMs":0,"shouldFailTimes":0}`},
	}
	_, run := setupWorkflow(t, wfRepo, runRepo, steps)

	eng := NewWorkflowEngineWithTasks(wfRepo, runRepo, taskRepo)

	// Simulate worker completing the task after 200ms.
	go func() {
		time.Sleep(200 * time.Millisecond)
		ctx := context.Background()
		task, ok, _ := taskRepo.ClaimTask(ctx, "test-worker", 30)
		if !ok {
			return
		}
		taskRepo.CompleteTask(ctx, task.ID, "test-worker", "worker output")
	}()

	eng.Run(context.Background(), run.ID)

	result, _ := runRepo.GetRun(context.Background(), run.ID)
	if result.Status != model.WorkflowStatusSuccess {
		t.Errorf("expected success, got %s", result.Status)
	}
	stepRuns, _ := runRepo.ListStepRuns(context.Background(), run.ID)
	if stepRuns[0].Output != "worker output" {
		t.Errorf("expected 'worker output', got %q", stepRuns[0].Output)
	}
}

func TestEngineTaskModeWorkerFailureCausesStepFailure(t *testing.T) {
	db := openTestDB(t)
	wfRepo := storage.NewWorkflowRepository(db)
	runRepo := storage.NewRunRepository(db)
	taskRepo := storage.NewTaskRepository(db)

	steps := []model.WorkflowStep{
		{Name: "failing-step", Type: model.StepTypeMock, TimeoutSeconds: 10, MaxAttempts: 1,
			ConfigJSON: `{}`},
	}
	_, run := setupWorkflow(t, wfRepo, runRepo, steps)

	eng := NewWorkflowEngineWithTasks(wfRepo, runRepo, taskRepo)

	go func() {
		time.Sleep(200 * time.Millisecond)
		ctx := context.Background()
		task, ok, _ := taskRepo.ClaimTask(ctx, "test-worker", 30)
		if !ok {
			return
		}
		taskRepo.FailTask(ctx, task.ID, "test-worker", "worker error")
	}()

	eng.Run(context.Background(), run.ID)

	result, _ := runRepo.GetRun(context.Background(), run.ID)
	if result.Status != model.WorkflowStatusFailed {
		t.Errorf("expected failed, got %s", result.Status)
	}
}

func TestEngineTaskModeTimeoutIfNoWorker(t *testing.T) {
	db := openTestDB(t)
	wfRepo := storage.NewWorkflowRepository(db)
	runRepo := storage.NewRunRepository(db)
	taskRepo := storage.NewTaskRepository(db)

	steps := []model.WorkflowStep{
		// TimeoutSeconds=1 so context expires after 1s with no worker.
		{Name: "orphan-step", Type: model.StepTypeMock, TimeoutSeconds: 1, MaxAttempts: 1,
			ConfigJSON: `{}`},
	}
	_, run := setupWorkflow(t, wfRepo, runRepo, steps)

	eng := NewWorkflowEngineWithTasks(wfRepo, runRepo, taskRepo)
	eng.Run(context.Background(), run.ID)

	result, _ := runRepo.GetRun(context.Background(), run.ID)
	if result.Status != model.WorkflowStatusFailed {
		t.Errorf("expected failed due to timeout, got %s", result.Status)
	}
}
