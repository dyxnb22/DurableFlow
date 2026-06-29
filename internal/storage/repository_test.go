package storage

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/google/uuid"
	_ "modernc.org/sqlite"

	"github.com/diaoyuxuan/durableflow/internal/model"
)

func openTestDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	db.SetMaxOpenConns(1)
	if err := Migrate(db); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func makeWorkflow(name string, steps []model.WorkflowStep) model.Workflow {
	now := time.Now()
	wfID := uuid.New().String()
	for i := range steps {
		steps[i].ID = uuid.New().String()
		steps[i].WorkflowID = wfID
		steps[i].StepOrder = i
		steps[i].CreatedAt = now
		steps[i].UpdatedAt = now
	}
	return model.Workflow{
		ID:          wfID,
		Name:        name,
		Description: "test",
		Steps:       steps,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
}

func TestWorkflowCreateAndGet(t *testing.T) {
	ctx := context.Background()
	repo := NewWorkflowRepository(openTestDB(t))

	wf := makeWorkflow("test-wf", []model.WorkflowStep{
		{Name: "step1", Type: model.StepTypeMock, TimeoutSeconds: 5, MaxAttempts: 3},
		{Name: "step2", Type: model.StepTypeMock, TimeoutSeconds: 10, MaxAttempts: 1},
	})
	if err := repo.Create(ctx, wf); err != nil {
		t.Fatalf("create: %v", err)
	}

	got, err := repo.Get(ctx, wf.ID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.Name != wf.Name {
		t.Errorf("name: got %q, want %q", got.Name, wf.Name)
	}
	if len(got.Steps) != 2 {
		t.Errorf("steps: got %d, want 2", len(got.Steps))
	}
	if got.Steps[0].Name != "step1" {
		t.Errorf("step[0].name: got %q, want step1", got.Steps[0].Name)
	}
	if got.Steps[1].MaxAttempts != 1 {
		t.Errorf("step[1].maxAttempts: got %d, want 1", got.Steps[1].MaxAttempts)
	}
}

func TestWorkflowList(t *testing.T) {
	ctx := context.Background()
	repo := NewWorkflowRepository(openTestDB(t))

	for _, name := range []string{"wf-a", "wf-b", "wf-c"} {
		if err := repo.Create(ctx, makeWorkflow(name, nil)); err != nil {
			t.Fatalf("create %s: %v", name, err)
		}
	}

	list, err := repo.List(ctx)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(list) != 3 {
		t.Errorf("expected 3 workflows, got %d", len(list))
	}
}

func TestWorkflowGetNotFound(t *testing.T) {
	ctx := context.Background()
	repo := NewWorkflowRepository(openTestDB(t))
	if _, err := repo.Get(ctx, "nonexistent"); err == nil {
		t.Error("expected error for nonexistent workflow, got nil")
	}
}

func TestRunCreateAndGet(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	wfRepo := NewWorkflowRepository(db)
	runRepo := NewRunRepository(db)

	wf := makeWorkflow("run-test", nil)
	wfRepo.Create(ctx, wf)

	now := time.Now()
	run := model.WorkflowRun{
		ID:         uuid.New().String(),
		WorkflowID: wf.ID,
		Status:     model.WorkflowStatusPending,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	if err := runRepo.CreateRun(ctx, run); err != nil {
		t.Fatalf("create run: %v", err)
	}

	got, err := runRepo.GetRun(ctx, run.ID)
	if err != nil {
		t.Fatalf("get run: %v", err)
	}
	if got.Status != model.WorkflowStatusPending {
		t.Errorf("status: got %s, want pending", got.Status)
	}
	if got.StartedAt != nil {
		t.Errorf("startedAt: expected nil, got %v", got.StartedAt)
	}
}

func TestRunUpdate(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	wfRepo := NewWorkflowRepository(db)
	runRepo := NewRunRepository(db)

	wf := makeWorkflow("update-test", nil)
	wfRepo.Create(ctx, wf)

	now := time.Now()
	run := model.WorkflowRun{
		ID: uuid.New().String(), WorkflowID: wf.ID,
		Status: model.WorkflowStatusPending, CreatedAt: now, UpdatedAt: now,
	}
	runRepo.CreateRun(ctx, run)

	startedAt := time.Now()
	run.Status = model.WorkflowStatusRunning
	run.StartedAt = &startedAt
	run.UpdatedAt = time.Now()
	if err := runRepo.UpdateRun(ctx, run); err != nil {
		t.Fatalf("update run: %v", err)
	}

	got, _ := runRepo.GetRun(ctx, run.ID)
	if got.Status != model.WorkflowStatusRunning {
		t.Errorf("status: got %s, want running", got.Status)
	}
	if got.StartedAt == nil {
		t.Error("startedAt: expected non-nil after update")
	}
}

func TestStepRunCreateUpdateList(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	wfRepo := NewWorkflowRepository(db)
	runRepo := NewRunRepository(db)

	wf := makeWorkflow("step-run-test", []model.WorkflowStep{
		{Name: "s1", Type: model.StepTypeMock, TimeoutSeconds: 5, MaxAttempts: 3},
	})
	wfRepo.Create(ctx, wf)
	now := time.Now()
	run := model.WorkflowRun{
		ID: uuid.New().String(), WorkflowID: wf.ID,
		Status: model.WorkflowStatusRunning, CreatedAt: now, UpdatedAt: now,
	}
	runRepo.CreateRun(ctx, run)

	sr := model.StepRun{
		ID: uuid.New().String(), WorkflowRunID: run.ID, StepID: wf.Steps[0].ID,
		Status: model.StepStatusPending, Attempt: 0, CreatedAt: now, UpdatedAt: now,
	}
	if err := runRepo.CreateStepRun(ctx, sr); err != nil {
		t.Fatalf("create step run: %v", err)
	}

	// Update to running.
	startedAt := time.Now()
	sr.Status = model.StepStatusRunning
	sr.Attempt = 1
	sr.StartedAt = &startedAt
	sr.UpdatedAt = time.Now()
	if err := runRepo.UpdateStepRun(ctx, sr); err != nil {
		t.Fatalf("update step run: %v", err)
	}

	// List and verify.
	stepRuns, err := runRepo.ListStepRuns(ctx, run.ID)
	if err != nil {
		t.Fatalf("list step runs: %v", err)
	}
	if len(stepRuns) != 1 {
		t.Fatalf("expected 1 step run, got %d", len(stepRuns))
	}
	if stepRuns[0].Status != model.StepStatusRunning {
		t.Errorf("expected running, got %s", stepRuns[0].Status)
	}
	if stepRuns[0].Attempt != 1 {
		t.Errorf("expected attempt 1, got %d", stepRuns[0].Attempt)
	}
	if stepRuns[0].StartedAt == nil {
		t.Error("expected startedAt to be set")
	}
}

func TestListRuns(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	wfRepo := NewWorkflowRepository(db)
	runRepo := NewRunRepository(db)

	wfA := makeWorkflow("wf-list-a", nil)
	wfB := makeWorkflow("wf-list-b", nil)
	wfRepo.Create(ctx, wfA)
	wfRepo.Create(ctx, wfB)

	now := time.Now()
	for i := 0; i < 3; i++ {
		runRepo.CreateRun(ctx, model.WorkflowRun{
			ID: uuid.New().String(), WorkflowID: wfA.ID,
			Status: model.WorkflowStatusSuccess, CreatedAt: now, UpdatedAt: now,
		})
	}
	runRepo.CreateRun(ctx, model.WorkflowRun{
		ID: uuid.New().String(), WorkflowID: wfB.ID,
		Status: model.WorkflowStatusFailed, CreatedAt: now, UpdatedAt: now,
	})

	// List all.
	all, err := runRepo.ListRuns(ctx, "")
	if err != nil {
		t.Fatalf("list all runs: %v", err)
	}
	if len(all) != 4 {
		t.Errorf("expected 4 runs, got %d", len(all))
	}

	// List by workflow.
	byWf, err := runRepo.ListRuns(ctx, wfA.ID)
	if err != nil {
		t.Fatalf("list runs by workflow: %v", err)
	}
	if len(byWf) != 3 {
		t.Errorf("expected 3 runs for wfA, got %d", len(byWf))
	}
}

func TestListRunsByStatus(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	wfRepo := NewWorkflowRepository(db)
	runRepo := NewRunRepository(db)

	wf := makeWorkflow("wf-status", nil)
	wfRepo.Create(ctx, wf)
	now := time.Now()

	runRepo.CreateRun(ctx, model.WorkflowRun{
		ID: uuid.New().String(), WorkflowID: wf.ID,
		Status: model.WorkflowStatusRunning, CreatedAt: now, UpdatedAt: now,
	})
	runRepo.CreateRun(ctx, model.WorkflowRun{
		ID: uuid.New().String(), WorkflowID: wf.ID,
		Status: model.WorkflowStatusRunning, CreatedAt: now, UpdatedAt: now,
	})
	runRepo.CreateRun(ctx, model.WorkflowRun{
		ID: uuid.New().String(), WorkflowID: wf.ID,
		Status: model.WorkflowStatusSuccess, CreatedAt: now, UpdatedAt: now,
	})

	running, err := runRepo.ListRunsByStatus(ctx, model.WorkflowStatusRunning)
	if err != nil {
		t.Fatalf("list by status: %v", err)
	}
	if len(running) != 2 {
		t.Errorf("expected 2 running runs, got %d", len(running))
	}
}

func TestEventAppendAndList(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	wfRepo := NewWorkflowRepository(db)
	runRepo := NewRunRepository(db)

	wf := makeWorkflow("event-test", nil)
	wfRepo.Create(ctx, wf)
	now := time.Now()
	run := model.WorkflowRun{
		ID: uuid.New().String(), WorkflowID: wf.ID,
		Status: model.WorkflowStatusRunning, CreatedAt: now, UpdatedAt: now,
	}
	runRepo.CreateRun(ctx, run)

	evTypes := []model.EventType{
		model.EventWorkflowStarted,
		model.EventStepStarted,
		model.EventStepSucceeded,
		model.EventWorkflowSucceeded,
	}
	for _, et := range evTypes {
		runRepo.AppendEvent(ctx, model.ExecutionEvent{
			ID:            uuid.New().String(),
			WorkflowRunID: run.ID,
			EventType:     et,
			CreatedAt:     time.Now(),
		})
	}

	events, err := runRepo.ListEvents(ctx, run.ID)
	if err != nil {
		t.Fatalf("list events: %v", err)
	}
	if len(events) != len(evTypes) {
		t.Errorf("expected %d events, got %d", len(evTypes), len(events))
	}
	for i, ev := range events {
		if ev.EventType != evTypes[i] {
			t.Errorf("event[%d]: got %s, want %s", i, ev.EventType, evTypes[i])
		}
	}
}
