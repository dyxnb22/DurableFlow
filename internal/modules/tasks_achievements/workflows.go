package tasksachievements

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/diaoyuxuan/durableflow/internal/model"
	"github.com/diaoyuxuan/durableflow/internal/storage"
)

func RegisterWorkflows(ctx context.Context, wfRepo storage.WorkflowRepository) error {
	definitions := []model.Workflow{
		buildStreakCheckinWorkflow(),
		buildDailyTaskCompleteWorkflow(),
	}

	existing, err := wfRepo.List(ctx)
	if err != nil {
		return fmt.Errorf("list workflows: %w", err)
	}
	existingNames := make(map[string]bool, len(existing))
	for _, wf := range existing {
		existingNames[wf.Name] = true
	}
	for _, wf := range definitions {
		if existingNames[wf.Name] {
			continue
		}
		if err := wfRepo.Create(ctx, wf); err != nil {
			return fmt.Errorf("register workflow %s: %w", wf.Name, err)
		}
	}
	return nil
}

func buildWF(name, desc string, steps []struct {
	name, stype    string
	timeout, maxAt int
	backoff        int
}) model.Workflow {
	now := time.Now()
	wfID := uuid.New().String()
	wfSteps := make([]model.WorkflowStep, len(steps))
	for i, s := range steps {
		wfSteps[i] = model.WorkflowStep{
			ID:             uuid.New().String(),
			WorkflowID:     wfID,
			Name:           s.name,
			StepOrder:      i + 1,
			Type:           model.StepType(s.stype),
			TimeoutSeconds: s.timeout,
			MaxAttempts:    s.maxAt,
			BackoffSeconds: s.backoff,
			CreatedAt:      now,
			UpdatedAt:      now,
		}
	}
	return model.Workflow{
		ID: wfID, Name: name, Description: desc,
		Steps: wfSteps, CreatedAt: now, UpdatedAt: now,
	}
}

func buildStreakCheckinWorkflow() model.Workflow {
	return buildWF("streak-checkin", "Daily checkin: records streak and grants base + milestone bonus rewards", []struct {
		name, stype    string
		timeout, maxAt int
		backoff        int
	}{
		{"validate-checkin", "ta:validate-checkin", 30, 3, 5},
		{"record-checkin", "ta:record-checkin", 30, 3, 5},
		{"grant-base-reward", "ta:grant-base-reward", 30, 3, 5},
		{"check-streak-bonus", "ta:check-streak-bonus", 30, 3, 5},
		{"grant-streak-bonus", "ta:grant-streak-bonus", 30, 3, 5},
	})
}

func buildDailyTaskCompleteWorkflow() model.Workflow {
	return buildWF("daily-task-complete", "User completes a trackable daily task and receives reward if conditions met", []struct {
		name, stype    string
		timeout, maxAt int
		backoff        int
	}{
		{"validate-task-event", "ta:validate-task-event", 30, 3, 5},
		{"update-task-progress", "ta:update-task-progress", 30, 3, 5},
		{"check-task-completion", "ta:check-task-completion", 30, 3, 5},
		{"grant-task-reward", "ta:grant-task-reward", 30, 3, 5},
		{"check-achievement-unlock", "ta:check-achievement-unlock", 30, 3, 5},
	})
}
