package engine

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/diaoyuxuan/durableflow/internal/executor"
	"github.com/diaoyuxuan/durableflow/internal/model"
	"github.com/diaoyuxuan/durableflow/internal/storage"
)

// mockScheduler records which run IDs were triggered.
type mockScheduler struct {
	triggered []string
}

func (m *mockScheduler) TriggerRun(runID string) {
	m.triggered = append(m.triggered, runID)
}

// insertStaleRun creates a workflow + a run in "running" state with one step_run in "running" state.
func insertStaleRun(t *testing.T, wfRepo storage.WorkflowRepository, runRepo storage.RunRepository) (model.WorkflowRun, model.StepRun) {
	t.Helper()
	ctx := context.Background()
	now := time.Now()

	stepID := uuid.New().String()
	wfID := uuid.New().String()
	wf := model.Workflow{
		ID:   wfID,
		Name: "stale-wf-" + wfID[:8],
		Steps: []model.WorkflowStep{{
			ID: stepID, WorkflowID: wfID, Name: "stale-step",
			Type: model.StepTypeMock, StepOrder: 0,
			TimeoutSeconds: 5, MaxAttempts: 3,
			ConfigJSON: `{"durationMs":0,"shouldFailTimes":0}`,
			CreatedAt: now, UpdatedAt: now,
		}},
		CreatedAt: now, UpdatedAt: now,
	}
	wfRepo.Create(ctx, wf)

	startedAt := now
	run := model.WorkflowRun{
		ID:         uuid.New().String(),
		WorkflowID: wfID,
		Status:     model.WorkflowStatusRunning,
		StartedAt:  &startedAt,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	runRepo.CreateRun(ctx, run)

	sr := model.StepRun{
		ID:            uuid.New().String(),
		WorkflowRunID: run.ID,
		StepID:        stepID,
		Status:        model.StepStatusRunning,
		Attempt:       1,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	runRepo.CreateStepRun(ctx, sr)

	return run, sr
}

func TestRecoveryScannerMarksStaleStepAsTimeout(t *testing.T) {
	db := openTestDB(t)
	wfRepo := storage.NewWorkflowRepository(db)
	runRepo := storage.NewRunRepository(db)

	_, sr := insertStaleRun(t, wfRepo, runRepo)

	sched := &mockScheduler{}
	scanner := NewRecoveryScanner(runRepo, sched)
	if err := scanner.ScanAndRecover(context.Background()); err != nil {
		t.Fatalf("ScanAndRecover: %v", err)
	}

	// Verify step run is now timeout.
	stepRuns, _ := runRepo.ListStepRuns(context.Background(), sr.WorkflowRunID)
	if len(stepRuns) != 1 {
		t.Fatalf("expected 1 step run, got %d", len(stepRuns))
	}
	if stepRuns[0].Status != model.StepStatusTimeout {
		t.Errorf("expected timeout, got %s", stepRuns[0].Status)
	}
	if stepRuns[0].ErrorMessage != "recovered after server restart" {
		t.Errorf("unexpected error message: %s", stepRuns[0].ErrorMessage)
	}
}

func TestRecoveryScannerReTriggersRun(t *testing.T) {
	db := openTestDB(t)
	wfRepo := storage.NewWorkflowRepository(db)
	runRepo := storage.NewRunRepository(db)

	run, _ := insertStaleRun(t, wfRepo, runRepo)

	sched := &mockScheduler{}
	scanner := NewRecoveryScanner(runRepo, sched)
	scanner.ScanAndRecover(context.Background())

	if len(sched.triggered) != 1 {
		t.Fatalf("expected 1 triggered run, got %d", len(sched.triggered))
	}
	if sched.triggered[0] != run.ID {
		t.Errorf("expected run %s to be triggered, got %s", run.ID, sched.triggered[0])
	}
}

func TestRecoveryScannerWritesRecoveryEvent(t *testing.T) {
	db := openTestDB(t)
	wfRepo := storage.NewWorkflowRepository(db)
	runRepo := storage.NewRunRepository(db)

	run, _ := insertStaleRun(t, wfRepo, runRepo)

	sched := &mockScheduler{}
	scanner := NewRecoveryScanner(runRepo, sched)
	scanner.ScanAndRecover(context.Background())

	events, _ := runRepo.ListEvents(context.Background(), run.ID)
	found := false
	for _, ev := range events {
		if ev.EventType == model.EventStepRecoveredAsTimeout {
			found = true
			break
		}
	}
	if !found {
		t.Error("expected STEP_RECOVERED_AS_TIMEOUT event, not found")
	}
}

func TestRecoveryScannerIgnoresCompletedRuns(t *testing.T) {
	db := openTestDB(t)
	wfRepo := storage.NewWorkflowRepository(db)
	runRepo := storage.NewRunRepository(db)

	// Insert a completed (success) run — should not be touched.
	now := time.Now()
	wf := model.Workflow{
		ID: uuid.New().String(), Name: "done-wf",
		CreatedAt: now, UpdatedAt: now,
	}
	wfRepo.Create(context.Background(), wf)
	finishedAt := now
	doneRun := model.WorkflowRun{
		ID: uuid.New().String(), WorkflowID: wf.ID,
		Status: model.WorkflowStatusSuccess, FinishedAt: &finishedAt,
		CreatedAt: now, UpdatedAt: now,
	}
	runRepo.CreateRun(context.Background(), doneRun)

	sched := &mockScheduler{}
	scanner := NewRecoveryScanner(runRepo, sched)
	scanner.ScanAndRecover(context.Background())

	if len(sched.triggered) != 0 {
		t.Errorf("expected 0 triggered runs, got %d", len(sched.triggered))
	}
}

func TestEngineResumesFromSuccessfulSteps(t *testing.T) {
	db := openTestDB(t)
	wfRepo := storage.NewWorkflowRepository(db)
	runRepo := storage.NewRunRepository(db)

	// Two-step workflow. Simulate crash after step 0 succeeded:
	// step_run[0] = success, step_run[1] = timeout (marked by scanner).
	steps := []model.WorkflowStep{
		{Name: "step0", Type: model.StepTypeMock, TimeoutSeconds: 5, MaxAttempts: 3,
			ConfigJSON: `{"durationMs":0,"shouldFailTimes":0}`},
		{Name: "step1", Type: model.StepTypeMock, TimeoutSeconds: 5, MaxAttempts: 3,
			ConfigJSON: `{"durationMs":0,"shouldFailTimes":0}`},
	}
	_, run := setupWorkflow(t, wfRepo, runRepo, steps)

	ctx := context.Background()
	now := time.Now()

	// Manually insert step runs as they would look after a crash:
	// step 0 = success (already done), step 1 = timeout (scanner marked).
	wf, _ := wfRepo.Get(ctx, run.WorkflowID)
	sr0 := model.StepRun{
		ID: uuid.New().String(), WorkflowRunID: run.ID, StepID: wf.Steps[0].ID,
		Status: model.StepStatusSuccess, Attempt: 1, CreatedAt: now, UpdatedAt: now,
	}
	sr1 := model.StepRun{
		ID: uuid.New().String(), WorkflowRunID: run.ID, StepID: wf.Steps[1].ID,
		Status: model.StepStatusTimeout, Attempt: 1,
		ErrorMessage: "recovered after server restart", CreatedAt: now, UpdatedAt: now,
	}
	runRepo.CreateStepRun(ctx, sr0)
	runRepo.CreateStepRun(ctx, sr1)

	// Mark run as already running (it was when crash happened).
	startedAt := now
	run.Status = model.WorkflowStatusRunning
	run.StartedAt = &startedAt
	run.CurrentStepIndex = 1
	run.UpdatedAt = now
	runRepo.UpdateRun(ctx, run)

	// Engine resumes.
	eng := NewWorkflowEngine(wfRepo, runRepo, executor.NewMockExecutor())
	eng.Run(ctx, run.ID)

	result, _ := runRepo.GetRun(ctx, run.ID)
	if result.Status != model.WorkflowStatusSuccess {
		t.Errorf("expected success after resume, got %s", result.Status)
	}

	stepRuns, _ := runRepo.ListStepRuns(ctx, run.ID)
	// step 0 must remain success with attempt=1 (not re-executed).
	if stepRuns[0].Attempt != 1 || stepRuns[0].Status != model.StepStatusSuccess {
		t.Errorf("step0: expected success/attempt=1, got %s/attempt=%d", stepRuns[0].Status, stepRuns[0].Attempt)
	}
	// step 1 was timeout at attempt=1, engine retries → attempt=2.
	if stepRuns[1].Attempt != 2 {
		t.Errorf("step1: expected attempt=2 after retry, got %d", stepRuns[1].Attempt)
	}
	if stepRuns[1].Status != model.StepStatusSuccess {
		t.Errorf("step1: expected success, got %s", stepRuns[1].Status)
	}
}
