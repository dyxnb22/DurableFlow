package membership

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/diaoyuxuan/durableflow/internal/model"
	"github.com/diaoyuxuan/durableflow/internal/storage"
)

// RegisterWorkflows registers all membership workflow definitions idempotently.
func RegisterWorkflows(ctx context.Context, wfRepo storage.WorkflowRepository) error {
	definitions := []model.Workflow{
		buildSubscriptionActivateWorkflow(),
		buildSubscriptionRenewalWorkflow(),
		buildSubscriptionCancelWorkflow(),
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

func buildSubscriptionActivateWorkflow() model.Workflow {
	now := time.Now()
	wfID := uuid.New().String()
	steps := []struct {
		name    string
		stype   string
		timeout int
		maxAtt  int
		backoff int
	}{
		{"validate-plan", "ms:validate-plan", 30, 3, 5},
		{"create-payment-order", "ms:create-payment-order", 30, 3, 5},
		{"await-payment", "ms:await-payment", 3600, 1, 0},
		{"upgrade-membership", "ms:upgrade-membership", 30, 3, 5},
		{"grant-monthly-credits", "ms:grant-monthly-credits", 30, 3, 5},
		{"unlock-features", "ms:unlock-features", 30, 3, 5},
		{"send-welcome-notification", "ms:send-notify", 30, 3, 5},
	}

	wfSteps := make([]model.WorkflowStep, len(steps))
	for i, s := range steps {
		wfSteps[i] = model.WorkflowStep{
			ID:             uuid.New().String(),
			WorkflowID:     wfID,
			Name:           s.name,
			StepOrder:      i + 1,
			Type:           model.StepType(s.stype),
			TimeoutSeconds: s.timeout,
			MaxAttempts:    s.maxAtt,
			BackoffSeconds: s.backoff,
			CreatedAt:      now,
			UpdatedAt:      now,
		}
	}

	return model.Workflow{
		ID:          wfID,
		Name:        "subscription-activate",
		Description: "Activates a new subscription: validates plan, collects payment, upgrades membership",
		Steps:       wfSteps,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
}

func buildSubscriptionRenewalWorkflow() model.Workflow {
	now := time.Now()
	wfID := uuid.New().String()
	steps := []struct {
		name    string
		stype   string
		timeout int
		maxAtt  int
		backoff int
	}{
		{"renew-subscription", "ms:renew-subscription", 30, 3, 5},
		{"grant-monthly-credits", "ms:grant-monthly-credits", 30, 3, 5},
		{"send-renewal-notification", "ms:send-notify", 30, 3, 5},
	}

	wfSteps := make([]model.WorkflowStep, len(steps))
	for i, s := range steps {
		wfSteps[i] = model.WorkflowStep{
			ID:             uuid.New().String(),
			WorkflowID:     wfID,
			Name:           s.name,
			StepOrder:      i + 1,
			Type:           model.StepType(s.stype),
			TimeoutSeconds: s.timeout,
			MaxAttempts:    s.maxAtt,
			BackoffSeconds: s.backoff,
			CreatedAt:      now,
			UpdatedAt:      now,
		}
	}

	return model.Workflow{
		ID:          wfID,
		Name:        "subscription-renewal",
		Description: "Renews an existing subscription and grants monthly credits",
		Steps:       wfSteps,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
}

func buildSubscriptionCancelWorkflow() model.Workflow {
	now := time.Now()
	wfID := uuid.New().String()
	steps := []struct {
		name    string
		stype   string
		timeout int
		maxAtt  int
		backoff int
	}{
		{"record-cancel", "ms:record-cancel", 30, 3, 5},
		{"downgrade-membership", "ms:downgrade-membership", 30, 3, 5},
		{"send-cancel-notification", "ms:send-notify", 30, 3, 5},
		{"send-goodbye-notification", "ms:send-notify", 30, 3, 5},
	}

	wfSteps := make([]model.WorkflowStep, len(steps))
	for i, s := range steps {
		wfSteps[i] = model.WorkflowStep{
			ID:             uuid.New().String(),
			WorkflowID:     wfID,
			Name:           s.name,
			StepOrder:      i + 1,
			Type:           model.StepType(s.stype),
			TimeoutSeconds: s.timeout,
			MaxAttempts:    s.maxAtt,
			BackoffSeconds: s.backoff,
			CreatedAt:      now,
			UpdatedAt:      now,
		}
	}

	return model.Workflow{
		ID:          wfID,
		Name:        "subscription-cancel",
		Description: "Cancels a subscription, schedules downgrade, and notifies the user",
		Steps:       wfSteps,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
}
