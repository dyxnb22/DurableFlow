package engine

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/google/uuid"
	_ "modernc.org/sqlite"

	"github.com/diaoyuxuan/durableflow/internal/executor"
	"github.com/diaoyuxuan/durableflow/internal/model"
	"github.com/diaoyuxuan/durableflow/internal/storage"
)

// openTestDB returns an in-memory SQLite DB with migrations applied.
func openTestDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open test db: %v", err)
	}
	db.SetMaxOpenConns(1)
	if err := storage.Migrate(db); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

// setupWorkflow inserts a workflow + steps and creates a pending run.
func setupWorkflow(t *testing.T, wfRepo storage.WorkflowRepository, runRepo storage.RunRepository, steps []model.WorkflowStep) (model.Workflow, model.WorkflowRun) {
	t.Helper()
	ctx := context.Background()
	now := time.Now()

	wfID := uuid.New().String()
	for i := range steps {
		steps[i].ID = uuid.New().String()
		steps[i].WorkflowID = wfID
		steps[i].StepOrder = i
		steps[i].CreatedAt = now
		steps[i].UpdatedAt = now
	}
	wf := model.Workflow{
		ID:        wfID,
		Name:      "test-workflow-" + wfID[:8],
		Steps:     steps,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := wfRepo.Create(ctx, wf); err != nil {
		t.Fatalf("create workflow: %v", err)
	}

	run := model.WorkflowRun{
		ID:         uuid.New().String(),
		WorkflowID: wfID,
		Status:     model.WorkflowStatusPending,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	if err := runRepo.CreateRun(ctx, run); err != nil {
		t.Fatalf("create run: %v", err)
	}
	return wf, run
}

func TestWorkflowSuccessfulExecution(t *testing.T) {
	db := openTestDB(t)
	wfRepo := storage.NewWorkflowRepository(db)
	runRepo := storage.NewRunRepository(db)

	steps := []model.WorkflowStep{
		{Name: "step1", Type: model.StepTypeMock, TimeoutSeconds: 5, MaxAttempts: 1, ConfigJSON: `{"durationMs":10,"shouldFailTimes":0}`},
		{Name: "step2", Type: model.StepTypeMock, TimeoutSeconds: 5, MaxAttempts: 1, ConfigJSON: `{"durationMs":10,"shouldFailTimes":0}`},
	}
	_, run := setupWorkflow(t, wfRepo, runRepo, steps)

	eng := NewWorkflowEngine(wfRepo, runRepo, executor.NewMockExecutor())
	eng.Run(context.Background(), run.ID)

	result, err := runRepo.GetRun(context.Background(), run.ID)
	if err != nil {
		t.Fatalf("get run: %v", err)
	}
	if result.Status != model.WorkflowStatusSuccess {
		t.Errorf("expected status success, got %s", result.Status)
	}

	stepRuns, _ := runRepo.ListStepRuns(context.Background(), run.ID)
	for _, sr := range stepRuns {
		if sr.Status != model.StepStatusSuccess {
			t.Errorf("step %s: expected success, got %s", sr.StepID, sr.Status)
		}
		if sr.Attempt != 1 {
			t.Errorf("step %s: expected attempt 1, got %d", sr.StepID, sr.Attempt)
		}
	}
}

func TestStepRetryThenSuccess(t *testing.T) {
	db := openTestDB(t)
	wfRepo := storage.NewWorkflowRepository(db)
	runRepo := storage.NewRunRepository(db)

	steps := []model.WorkflowStep{
		{Name: "flaky", Type: model.StepTypeMock, TimeoutSeconds: 5, MaxAttempts: 3, BackoffSeconds: 0,
			ConfigJSON: `{"durationMs":10,"shouldFailTimes":2}`},
	}
	_, run := setupWorkflow(t, wfRepo, runRepo, steps)

	eng := NewWorkflowEngine(wfRepo, runRepo, executor.NewMockExecutor())
	eng.Run(context.Background(), run.ID)

	result, _ := runRepo.GetRun(context.Background(), run.ID)
	if result.Status != model.WorkflowStatusSuccess {
		t.Errorf("expected success, got %s", result.Status)
	}

	stepRuns, _ := runRepo.ListStepRuns(context.Background(), run.ID)
	if len(stepRuns) != 1 {
		t.Fatalf("expected 1 step run, got %d", len(stepRuns))
	}
	if stepRuns[0].Attempt != 3 {
		t.Errorf("expected 3 attempts, got %d", stepRuns[0].Attempt)
	}
	if stepRuns[0].Status != model.StepStatusSuccess {
		t.Errorf("expected success, got %s", stepRuns[0].Status)
	}
}

func TestStepRetryExhaustedCausesWorkflowFailure(t *testing.T) {
	db := openTestDB(t)
	wfRepo := storage.NewWorkflowRepository(db)
	runRepo := storage.NewRunRepository(db)

	steps := []model.WorkflowStep{
		{Name: "always-fail", Type: model.StepTypeMock, TimeoutSeconds: 5, MaxAttempts: 2, BackoffSeconds: 0,
			ConfigJSON: `{"durationMs":10,"shouldFailTimes":99}`},
		{Name: "never-runs", Type: model.StepTypeMock, TimeoutSeconds: 5, MaxAttempts: 1,
			ConfigJSON: `{"durationMs":10,"shouldFailTimes":0}`},
	}
	_, run := setupWorkflow(t, wfRepo, runRepo, steps)

	eng := NewWorkflowEngine(wfRepo, runRepo, executor.NewMockExecutor())
	eng.Run(context.Background(), run.ID)

	result, _ := runRepo.GetRun(context.Background(), run.ID)
	if result.Status != model.WorkflowStatusFailed {
		t.Errorf("expected failed, got %s", result.Status)
	}

	stepRuns, _ := runRepo.ListStepRuns(context.Background(), run.ID)
	if len(stepRuns) != 2 {
		t.Fatalf("expected 2 step runs, got %d", len(stepRuns))
	}

	if stepRuns[0].Status != model.StepStatusFailed {
		t.Errorf("first step: expected failed, got %s", stepRuns[0].Status)
	}
	if stepRuns[0].Attempt != 2 {
		t.Errorf("first step: expected 2 attempts, got %d", stepRuns[0].Attempt)
	}
	if stepRuns[1].Status != model.StepStatusSkipped {
		t.Errorf("second step: expected skipped, got %s", stepRuns[1].Status)
	}
}

func TestTimeoutTriggersRetry(t *testing.T) {
	db := openTestDB(t)
	wfRepo := storage.NewWorkflowRepository(db)
	runRepo := storage.NewRunRepository(db)

	// durationMs=200 > timeoutSeconds=0 (rounds to ~1ms internally — use 1s step with 500ms sleep)
	steps := []model.WorkflowStep{
		{Name: "slow-then-fast", Type: model.StepTypeMock, TimeoutSeconds: 1, MaxAttempts: 3, BackoffSeconds: 0,
			// First two attempts sleep 1500ms (will timeout at 1s), third attempt sleeps 10ms (succeeds).
			// We simulate this by using shouldFailTimes=0 but durationMs switches per attempt.
			// Since mock executor doesn't support per-attempt duration, we use a stub executor instead.
			ConfigJSON: `{"durationMs":10,"shouldFailTimes":0}`},
	}
	_, run := setupWorkflow(t, wfRepo, runRepo, steps)

	eng := NewWorkflowEngine(wfRepo, runRepo, &timeoutOnFirstAttemptExecutor{})
	eng.Run(context.Background(), run.ID)

	result, _ := runRepo.GetRun(context.Background(), run.ID)
	if result.Status != model.WorkflowStatusSuccess {
		t.Errorf("expected success after timeout+retry, got %s", result.Status)
	}

	stepRuns, _ := runRepo.ListStepRuns(context.Background(), run.ID)
	if stepRuns[0].Attempt != 2 {
		t.Errorf("expected 2 attempts (1 timeout + 1 success), got %d", stepRuns[0].Attempt)
	}
}

// timeoutOnFirstAttemptExecutor simulates a step that times out on attempt 1 and succeeds on attempt 2.
type timeoutOnFirstAttemptExecutor struct{}

func (e *timeoutOnFirstAttemptExecutor) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	if attempt == 1 {
		// Block until context is cancelled (simulates timeout).
		<-ctx.Done()
		return executor.ExecutionResult{Error: ctx.Err().Error()}
	}
	return executor.ExecutionResult{Success: true, Output: "ok"}
}

func TestExecutionEventsRecorded(t *testing.T) {
	db := openTestDB(t)
	wfRepo := storage.NewWorkflowRepository(db)
	runRepo := storage.NewRunRepository(db)

	steps := []model.WorkflowStep{
		{Name: "step1", Type: model.StepTypeMock, TimeoutSeconds: 5, MaxAttempts: 2, BackoffSeconds: 0,
			ConfigJSON: `{"durationMs":10,"shouldFailTimes":1}`},
	}
	_, run := setupWorkflow(t, wfRepo, runRepo, steps)

	eng := NewWorkflowEngine(wfRepo, runRepo, executor.NewMockExecutor())
	eng.Run(context.Background(), run.ID)

	events, err := runRepo.ListEvents(context.Background(), run.ID)
	if err != nil {
		t.Fatalf("list events: %v", err)
	}

	wantTypes := []model.EventType{
		model.EventWorkflowStarted,
		model.EventStepStarted,
		model.EventStepFailed,
		model.EventStepRetryScheduled,
		model.EventStepStarted,
		model.EventStepSucceeded,
		model.EventWorkflowSucceeded,
	}

	if len(events) != len(wantTypes) {
		t.Errorf("expected %d events, got %d", len(wantTypes), len(events))
		for _, ev := range events {
			t.Logf("  %s: %s", ev.EventType, ev.Message)
		}
		return
	}
	for i, ev := range events {
		if ev.EventType != wantTypes[i] {
			t.Errorf("event[%d]: expected %s, got %s", i, wantTypes[i], ev.EventType)
		}
	}
}
