package storage

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/diaoyuxuan/durableflow/internal/model"
)

func makeTask(wfRunID, stepRunID, stepID string) model.Task {
	now := time.Now()
	return model.Task{
		ID: uuid.New().String(), WorkflowRunID: wfRunID, StepRunID: stepRunID,
		StepID: stepID, StepType: "mock", ConfigJSON: `{}`, Attempt: 1,
		Status: model.TaskStatusPending, CreatedAt: now, UpdatedAt: now,
	}
}

// scaffoldRun creates minimal workflow+run+stepRun rows so task FKs are satisfied.
func scaffoldRun(t *testing.T, wfRepo *SQLiteWorkflowRepository, runRepo *SQLiteRunRepository) (string, string, string) {
	t.Helper()
	ctx := context.Background()
	now := time.Now()

	stepID := uuid.New().String()
	wfID := uuid.New().String()
	wf := model.Workflow{
		ID: wfID, Name: "task-test-" + wfID[:6],
		Steps: []model.WorkflowStep{{
			ID: stepID, WorkflowID: wfID, Name: "s", Type: model.StepTypeMock,
			StepOrder: 0, TimeoutSeconds: 5, MaxAttempts: 1,
			CreatedAt: now, UpdatedAt: now,
		}},
		CreatedAt: now, UpdatedAt: now,
	}
	wfRepo.Create(ctx, wf)

	runID := uuid.New().String()
	runRepo.CreateRun(ctx, model.WorkflowRun{
		ID: runID, WorkflowID: wfID, Status: model.WorkflowStatusRunning,
		CreatedAt: now, UpdatedAt: now,
	})

	srID := uuid.New().String()
	runRepo.CreateStepRun(ctx, model.StepRun{
		ID: srID, WorkflowRunID: runID, StepID: stepID,
		Status: model.StepStatusRunning, Attempt: 1, CreatedAt: now, UpdatedAt: now,
	})
	return runID, srID, stepID
}

func TestTaskCreateAndGet(t *testing.T) {
	db := openTestDB(t)
	wfRepo := NewWorkflowRepository(db)
	runRepo := NewRunRepository(db)
	taskRepo := NewTaskRepository(db)

	runID, srID, stepID := scaffoldRun(t, wfRepo, runRepo)
	task := makeTask(runID, srID, stepID)
	if err := taskRepo.CreateTask(context.Background(), task); err != nil {
		t.Fatalf("create task: %v", err)
	}
	got, err := taskRepo.GetTask(context.Background(), task.ID)
	if err != nil {
		t.Fatalf("get task: %v", err)
	}
	if got.Status != model.TaskStatusPending {
		t.Errorf("expected pending, got %s", got.Status)
	}
}

func TestTaskClaimGivesExclusiveLease(t *testing.T) {
	db := openTestDB(t)
	wfRepo := NewWorkflowRepository(db)
	runRepo := NewRunRepository(db)
	taskRepo := NewTaskRepository(db)

	runID, srID, stepID := scaffoldRun(t, wfRepo, runRepo)
	task := makeTask(runID, srID, stepID)
	taskRepo.CreateTask(context.Background(), task)

	// First claim succeeds.
	t1, ok1, _ := taskRepo.ClaimTask(context.Background(), "worker-1", 30)
	if !ok1 {
		t.Fatal("expected first claim to succeed")
	}
	if t1.WorkerID != "worker-1" {
		t.Errorf("expected worker-1, got %s", t1.WorkerID)
	}

	// Second claim finds nothing (task already claimed).
	_, ok2, _ := taskRepo.ClaimTask(context.Background(), "worker-2", 30)
	if ok2 {
		t.Error("expected second claim to fail (task already claimed)")
	}
}

func TestTaskClaimNoPendingTasks(t *testing.T) {
	db := openTestDB(t)
	taskRepo := NewTaskRepository(db)
	_, ok, err := taskRepo.ClaimTask(context.Background(), "worker-1", 30)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ok {
		t.Error("expected no task available")
	}
}

func TestTaskCompleteFlow(t *testing.T) {
	db := openTestDB(t)
	wfRepo := NewWorkflowRepository(db)
	runRepo := NewRunRepository(db)
	taskRepo := NewTaskRepository(db)

	runID, srID, stepID := scaffoldRun(t, wfRepo, runRepo)
	task := makeTask(runID, srID, stepID)
	taskRepo.CreateTask(context.Background(), task)

	_, _, _ = taskRepo.ClaimTask(context.Background(), "w1", 30)
	if err := taskRepo.CompleteTask(context.Background(), task.ID, "w1", "done"); err != nil {
		t.Fatalf("complete: %v", err)
	}
	got, _ := taskRepo.GetTask(context.Background(), task.ID)
	if got.Status != model.TaskStatusCompleted {
		t.Errorf("expected completed, got %s", got.Status)
	}
	if got.ResultOutput != "done" {
		t.Errorf("expected output 'done', got %q", got.ResultOutput)
	}
}

func TestTaskFailFlow(t *testing.T) {
	db := openTestDB(t)
	wfRepo := NewWorkflowRepository(db)
	runRepo := NewRunRepository(db)
	taskRepo := NewTaskRepository(db)

	runID, srID, stepID := scaffoldRun(t, wfRepo, runRepo)
	task := makeTask(runID, srID, stepID)
	taskRepo.CreateTask(context.Background(), task)

	taskRepo.ClaimTask(context.Background(), "w1", 30)
	taskRepo.FailTask(context.Background(), task.ID, "w1", "something went wrong")

	got, _ := taskRepo.GetTask(context.Background(), task.ID)
	if got.Status != model.TaskStatusFailed {
		t.Errorf("expected failed, got %s", got.Status)
	}
	if got.ResultError != "something went wrong" {
		t.Errorf("unexpected error: %q", got.ResultError)
	}
}

func TestWorkerIDMismatchRejected(t *testing.T) {
	db := openTestDB(t)
	wfRepo := NewWorkflowRepository(db)
	runRepo := NewRunRepository(db)
	taskRepo := NewTaskRepository(db)

	runID, srID, stepID := scaffoldRun(t, wfRepo, runRepo)
	task := makeTask(runID, srID, stepID)
	taskRepo.CreateTask(context.Background(), task)
	taskRepo.ClaimTask(context.Background(), "real-worker", 30)

	if err := taskRepo.CompleteTask(context.Background(), task.ID, "fake-worker", ""); err == nil {
		t.Error("expected error for wrong worker ID")
	}
	if err := taskRepo.HeartbeatTask(context.Background(), task.ID, "fake-worker", 30); err == nil {
		t.Error("expected error for wrong worker ID on heartbeat")
	}
}

func TestStaleLeasedTaskIsReclaimed(t *testing.T) {
	db := openTestDB(t)
	wfRepo := NewWorkflowRepository(db)
	runRepo := NewRunRepository(db)
	taskRepo := NewTaskRepository(db)

	runID, srID, stepID := scaffoldRun(t, wfRepo, runRepo)
	task := makeTask(runID, srID, stepID)
	taskRepo.CreateTask(context.Background(), task)
	taskRepo.ClaimTask(context.Background(), "w1", 30)

	// Manually expire the lease.
	past := time.Now().Add(-1 * time.Minute).UTC().Format(timeLayout)
	db.Exec(`UPDATE tasks SET lease_expires_at=? WHERE id=?`, past, task.ID)

	n, err := taskRepo.ReclaimStaleTasks(context.Background())
	if err != nil {
		t.Fatalf("reclaim: %v", err)
	}
	if n != 1 {
		t.Errorf("expected 1 reclaimed, got %d", n)
	}
	got, _ := taskRepo.GetTask(context.Background(), task.ID)
	if got.Status != model.TaskStatusPending {
		t.Errorf("expected pending after reclaim, got %s", got.Status)
	}
	if got.WorkerID != "" {
		t.Errorf("expected empty worker_id after reclaim, got %q", got.WorkerID)
	}
}
