package engine

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/google/uuid"

	"github.com/diaoyuxuan/durableflow/internal/executor"
	"github.com/diaoyuxuan/durableflow/internal/model"
	"github.com/diaoyuxuan/durableflow/internal/storage"
)

type WorkflowEngine struct {
	wfRepo   storage.WorkflowRepository
	runRepo  storage.RunRepository
	exec     executor.Executor
	taskRepo storage.TaskRepository // non-nil = worker task mode
}

func NewWorkflowEngine(wfRepo storage.WorkflowRepository, runRepo storage.RunRepository, exec executor.Executor) *WorkflowEngine {
	return &WorkflowEngine{wfRepo: wfRepo, runRepo: runRepo, exec: exec}
}

// NewWorkflowEngineWithTasks returns an engine that creates tasks for external workers
// instead of executing steps in-process.
func NewWorkflowEngineWithTasks(wfRepo storage.WorkflowRepository, runRepo storage.RunRepository, taskRepo storage.TaskRepository) *WorkflowEngine {
	return &WorkflowEngine{wfRepo: wfRepo, runRepo: runRepo, taskRepo: taskRepo}
}

func (e *WorkflowEngine) Run(ctx context.Context, runID string) {
	if err := e.run(ctx, runID); err != nil {
		log.Printf("engine: run %s fatal error: %v", runID, err)
	}
}

func (e *WorkflowEngine) run(ctx context.Context, runID string) error {
	run, err := e.runRepo.GetRun(ctx, runID)
	if err != nil {
		return fmt.Errorf("get run: %w", err)
	}

	wf, err := e.wfRepo.Get(ctx, run.WorkflowID)
	if err != nil {
		return fmt.Errorf("get workflow: %w", err)
	}

	// Load any existing step runs (non-empty = crash recovery).
	existingRuns, err := e.runRepo.ListStepRuns(ctx, runID)
	if err != nil {
		return fmt.Errorf("list step runs: %w", err)
	}
	existingByStepID := make(map[string]model.StepRun, len(existingRuns))
	for _, sr := range existingRuns {
		existingByStepID[sr.StepID] = sr
	}

	// Build step run slice — reuse existing records or create fresh ones.
	stepRuns := make([]model.StepRun, len(wf.Steps))
	now := time.Now()
	for i, step := range wf.Steps {
		if sr, ok := existingByStepID[step.ID]; ok {
			stepRuns[i] = sr
		} else {
			sr = model.StepRun{
				ID:            uuid.New().String(),
				WorkflowRunID: runID,
				StepID:        step.ID,
				Status:        model.StepStatusPending,
				Attempt:       0,
				CreatedAt:     now,
				UpdatedAt:     now,
			}
			if err := e.runRepo.CreateStepRun(ctx, sr); err != nil {
				return fmt.Errorf("create step run for %s: %w", step.Name, err)
			}
			stepRuns[i] = sr
		}
	}

	// Mark workflow as running only if not already (fresh start vs. resume).
	if run.Status != model.WorkflowStatusRunning {
		startedAt := time.Now()
		run.Status = model.WorkflowStatusRunning
		run.StartedAt = &startedAt
		run.UpdatedAt = startedAt
		if err := e.runRepo.UpdateRun(ctx, run); err != nil {
			return fmt.Errorf("mark workflow running: %w", err)
		}
		e.emit(ctx, runID, "", model.EventWorkflowStarted, "")
	}

	// Execute steps sequentially; skip steps already completed successfully.
	for i, step := range wf.Steps {
		if stepRuns[i].Status == model.StepStatusSuccess {
			continue // Already done in a prior execution.
		}

		run.CurrentStepIndex = i
		run.UpdatedAt = time.Now()
		_ = e.runRepo.UpdateRun(ctx, run)

		stepErr := e.executeStep(ctx, run, step, &stepRuns[i])
		if stepErr == nil {
			continue
		}

		// Mark all remaining pending steps as skipped.
		for j := i + 1; j < len(stepRuns); j++ {
			e.markSkipped(ctx, &stepRuns[j], wf.Steps[j].Name)
		}

		finishedAt := time.Now()
		run.Status = model.WorkflowStatusFailed
		run.FinishedAt = &finishedAt
		run.ErrorMessage = stepErr.Error()
		run.UpdatedAt = finishedAt
		_ = e.runRepo.UpdateRun(ctx, run)
		e.emit(ctx, runID, "", model.EventWorkflowFailed,
			fmt.Sprintf("step=%s error=%s", step.Name, stepErr.Error()))
		return nil
	}

	finishedAt := time.Now()
	run.Status = model.WorkflowStatusSuccess
	run.FinishedAt = &finishedAt
	run.UpdatedAt = finishedAt
	_ = e.runRepo.UpdateRun(ctx, run)
	e.emit(ctx, runID, "", model.EventWorkflowSucceeded, "")
	return nil
}

func (e *WorkflowEngine) executeStep(ctx context.Context, run model.WorkflowRun, step model.WorkflowStep, sr *model.StepRun) error {
	for {
		sr.Attempt++
		startedAt := time.Now()
		sr.Status = model.StepStatusRunning
		sr.StartedAt = &startedAt
		sr.UpdatedAt = startedAt
		_ = e.runRepo.UpdateStepRun(ctx, *sr)
		e.emit(ctx, run.ID, sr.ID, model.EventStepStarted,
			fmt.Sprintf("step=%s attempt=%d", step.Name, sr.Attempt))

		var result executor.ExecutionResult
		var timedOut bool
		if e.taskRepo != nil {
			execCtx, cancel := context.WithTimeout(ctx, time.Duration(step.TimeoutSeconds)*time.Second)
			execCtx = context.WithValue(execCtx, RunIDContextKey, run.ID)
			result = e.executeViaTask(execCtx, step, sr)
			timedOut = execCtx.Err() == context.DeadlineExceeded
			cancel()
		} else {
			execCtx, cancel := context.WithTimeout(ctx, time.Duration(step.TimeoutSeconds)*time.Second)
			execCtx = context.WithValue(execCtx, RunIDContextKey, run.ID)
			result = e.exec.Execute(execCtx, step, sr.Attempt)
			timedOut = execCtx.Err() == context.DeadlineExceeded
			cancel()
		}

		finishedAt := time.Now()
		sr.FinishedAt = &finishedAt
		sr.UpdatedAt = finishedAt

		if timedOut {
			sr.Status = model.StepStatusTimeout
			sr.ErrorMessage = "step timed out"
			_ = e.runRepo.UpdateStepRun(ctx, *sr)
			e.emit(ctx, run.ID, sr.ID, model.EventStepTimeout,
				fmt.Sprintf("step=%s attempt=%d", step.Name, sr.Attempt))

			if CanRetry(sr.Attempt, step.MaxAttempts) {
				e.scheduleRetry(ctx, run.ID, sr, step)
				continue
			}
			return fmt.Errorf("step %s timed out after %d attempt(s)", step.Name, sr.Attempt)
		}

		if !result.Success {
			sr.Status = model.StepStatusFailed
			sr.ErrorMessage = result.Error
			sr.Output = result.Output
			_ = e.runRepo.UpdateStepRun(ctx, *sr)
			e.emit(ctx, run.ID, sr.ID, model.EventStepFailed,
				fmt.Sprintf("step=%s attempt=%d error=%s", step.Name, sr.Attempt, result.Error))

			if CanRetry(sr.Attempt, step.MaxAttempts) {
				e.scheduleRetry(ctx, run.ID, sr, step)
				continue
			}
			return fmt.Errorf("step %s failed after %d attempt(s): %s", step.Name, sr.Attempt, result.Error)
		}

		sr.Status = model.StepStatusSuccess
		sr.Output = result.Output
		_ = e.runRepo.UpdateStepRun(ctx, *sr)
		e.emit(ctx, run.ID, sr.ID, model.EventStepSucceeded,
			fmt.Sprintf("step=%s attempt=%d", step.Name, sr.Attempt))
		return nil
	}
}

func (e *WorkflowEngine) executeViaTask(ctx context.Context, step model.WorkflowStep, sr *model.StepRun) executor.ExecutionResult {
	taskID := uuid.New().String()
	now := time.Now()
	task := model.Task{
		ID:            taskID,
		WorkflowRunID: sr.WorkflowRunID,
		StepRunID:     sr.ID,
		StepID:        sr.StepID,
		StepType:      string(step.Type),
		ConfigJSON:    step.ConfigJSON,
		Attempt:       sr.Attempt,
		Status:        model.TaskStatusPending,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	if err := e.taskRepo.CreateTask(ctx, task); err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("create task: %v", err)}
	}

	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return executor.ExecutionResult{Error: ctx.Err().Error()}
		case <-ticker.C:
			t, err := e.taskRepo.GetTask(ctx, taskID)
			if err != nil {
				return executor.ExecutionResult{Error: fmt.Sprintf("poll task: %v", err)}
			}
			switch t.Status {
			case model.TaskStatusCompleted:
				return executor.ExecutionResult{Success: true, Output: t.ResultOutput}
			case model.TaskStatusFailed:
				return executor.ExecutionResult{Error: t.ResultError}
			}
		}
	}
}

func (e *WorkflowEngine) scheduleRetry(ctx context.Context, runID string, sr *model.StepRun, step model.WorkflowStep) {
	sr.Status = model.StepStatusRetrying
	sr.UpdatedAt = time.Now()
	_ = e.runRepo.UpdateStepRun(ctx, *sr)
	e.emit(ctx, runID, sr.ID, model.EventStepRetryScheduled,
		fmt.Sprintf("step=%s next_attempt=%d backoff=%ds", step.Name, sr.Attempt+1, step.BackoffSeconds))
	time.Sleep(NextBackoff(step.BackoffSeconds))
}

func (e *WorkflowEngine) markSkipped(ctx context.Context, sr *model.StepRun, stepName string) {
	sr.Status = model.StepStatusSkipped
	sr.UpdatedAt = time.Now()
	_ = e.runRepo.UpdateStepRun(ctx, *sr)
}

func (e *WorkflowEngine) emit(ctx context.Context, runID, stepRunID string, eventType model.EventType, message string) {
	ev := model.ExecutionEvent{
		ID:            uuid.New().String(),
		WorkflowRunID: runID,
		StepRunID:     stepRunID,
		EventType:     eventType,
		Message:       message,
		CreatedAt:     time.Now(),
	}
	if err := e.runRepo.AppendEvent(ctx, ev); err != nil {
		log.Printf("engine: append event %s: %v", eventType, err)
	}
}
