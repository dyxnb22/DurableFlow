package engine

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/google/uuid"

	"github.com/diaoyuxuan/durableflow/internal/model"
	"github.com/diaoyuxuan/durableflow/internal/storage"
)

type Triggerer interface {
	TriggerRun(runID string)
}

type RecoveryScanner struct {
	runRepo   storage.RunRepository
	scheduler Triggerer
}

func NewRecoveryScanner(runRepo storage.RunRepository, scheduler Triggerer) *RecoveryScanner {
	return &RecoveryScanner{runRepo: runRepo, scheduler: scheduler}
}

// ScanAndRecover finds all stale running workflow runs left over from a crash,
// marks their in-progress step runs as timeout, and re-triggers execution.
func (s *RecoveryScanner) ScanAndRecover(ctx context.Context) error {
	staleRuns, err := s.runRepo.ListRunsByStatus(ctx, model.WorkflowStatusRunning)
	if err != nil {
		return fmt.Errorf("list running runs: %w", err)
	}

	recovered := 0
	for _, run := range staleRuns {
		if err := s.recoverRun(ctx, run); err != nil {
			log.Printf("recovery: run %s: %v", run.ID, err)
			continue
		}
		recovered++
	}

	if recovered > 0 {
		log.Printf("recovery: re-triggered %d stale run(s)", recovered)
	}
	return nil
}

func (s *RecoveryScanner) recoverRun(ctx context.Context, run model.WorkflowRun) error {
	stepRuns, err := s.runRepo.ListStepRuns(ctx, run.ID)
	if err != nil {
		return fmt.Errorf("list step runs: %w", err)
	}

	for _, sr := range stepRuns {
		if sr.Status != model.StepStatusRunning && sr.Status != model.StepStatusRetrying {
			continue
		}

		now := time.Now()
		sr.Status = model.StepStatusTimeout
		sr.ErrorMessage = "recovered after server restart"
		sr.UpdatedAt = now

		if err := s.runRepo.UpdateStepRun(ctx, sr); err != nil {
			return fmt.Errorf("mark step %s as timeout: %w", sr.ID, err)
		}

		s.runRepo.AppendEvent(ctx, model.ExecutionEvent{
			ID:            uuid.New().String(),
			WorkflowRunID: run.ID,
			StepRunID:     sr.ID,
			EventType:     model.EventStepRecoveredAsTimeout,
			Message:       fmt.Sprintf("step_run=%s recovered_on_restart=true", sr.ID),
			CreatedAt:     now,
		})
	}

	s.scheduler.TriggerRun(run.ID)
	return nil
}
