package growth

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
		buildReferralRewardWorkflow(),
		buildPromotionJoinWorkflow(),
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

func buildGrowthWF(name, desc string, steps []struct {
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

func buildReferralRewardWorkflow() model.Workflow {
	return buildGrowthWF("referral-reward", "Validates referral relationship, waits for invitee to pay, then rewards both parties", []struct {
		name, stype    string
		timeout, maxAt int
		backoff        int
	}{
		{"validate-referral", "gr:validate-referral", 30, 3, 5},
		{"await-trigger-condition", "gr:await-trigger-condition", 2592000, 1, 0}, // 30-day timeout
		{"validate-trigger-event", "gr:validate-trigger-event", 30, 3, 5},
		{"grant-referee-reward", "gr:grant-referee-reward", 30, 3, 5},
		{"grant-inviter-reward", "gr:grant-inviter-reward", 30, 3, 5},
		{"record-referral-completion", "gr:record-referral-completion", 30, 3, 5},
	})
}

func buildPromotionJoinWorkflow() model.Workflow {
	return buildGrowthWF("promotion-join", "Validates promotion eligibility and records participation with immediate benefit", []struct {
		name, stype    string
		timeout, maxAt int
		backoff        int
	}{
		{"validate-promotion-eligibility", "gr:validate-promotion-eligibility", 30, 3, 5},
		{"record-participation", "gr:record-participation", 30, 3, 5},
		{"execute-promotion-benefit", "gr:execute-promotion-benefit", 30, 3, 5},
		{"send-join-notify", "gr:send-join-notify", 30, 3, 5},
	})
}
