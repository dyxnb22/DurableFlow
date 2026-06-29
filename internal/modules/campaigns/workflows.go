package campaigns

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
		buildCampaignLaunchWorkflow(),
		buildBatchNotificationWorkflow(),
		buildCampaignSettlementWorkflow(),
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

func buildCampaignWF(name, desc string, steps []struct {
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

func buildCampaignLaunchWorkflow() model.Workflow {
	return buildCampaignWF("campaign-launch", "Activates a campaign and makes it visible to users", []struct {
		name, stype    string
		timeout, maxAt int
		backoff        int
	}{
		{"activate-campaign", "ca:activate-campaign", 30, 3, 5},
	})
}

func buildBatchNotificationWorkflow() model.Workflow {
	return buildCampaignWF("batch-notification", "Builds target user list, sends notifications in batches with resumable offset", []struct {
		name, stype    string
		timeout, maxAt int
		backoff        int
	}{
		{"build-target-list", "ca:build-target-list", 60, 3, 5},
		{"process-batch-notify", "ca:process-batch-notify", 3600, 3, 30},
		{"verify-delivery-stats", "ca:verify-delivery-stats", 30, 3, 5},
	})
}

func buildCampaignSettlementWorkflow() model.Workflow {
	return buildCampaignWF("campaign-settlement", "Freezes campaign data, distributes rewards to all participants", []struct {
		name, stype    string
		timeout, maxAt int
		backoff        int
	}{
		{"freeze-campaign-data", "ca:freeze-campaign-data", 30, 3, 5},
		{"execute-batch-reward", "ca:execute-batch-reward", 3600, 3, 60},
		{"deactivate-campaign", "ca:deactivate-campaign", 30, 3, 5},
	})
}
