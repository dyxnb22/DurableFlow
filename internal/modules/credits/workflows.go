package credits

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
		buildCreditRechargeWorkflow(),
		buildCreditGrantWorkflow(),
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

func buildWorkflow(name, desc string, steps []struct {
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

func buildCreditRechargeWorkflow() model.Workflow {
	return buildWorkflow("credit-recharge", "User purchases a credit package and receives credits on payment", []struct {
		name, stype    string
		timeout, maxAt int
		backoff        int
	}{
		{"validate-recharge", "cr:validate-recharge", 30, 3, 5},
		{"create-recharge-order", "cr:create-recharge-order", 30, 3, 5},
		{"await-recharge-payment", "cr:await-recharge-payment", 1800, 1, 0},
		{"credit-account", "cr:credit-account", 30, 3, 5},
		{"send-receipt", "cr:send-receipt", 30, 3, 5},
	})
}

func buildCreditGrantWorkflow() model.Workflow {
	return buildWorkflow("credit-grant", "Internal grant of credits to a user with idempotency check", []struct {
		name, stype    string
		timeout, maxAt int
		backoff        int
	}{
		{"validate-grant", "cr:validate-grant", 30, 3, 5},
		{"check-idempotency", "cr:check-idempotency", 30, 3, 5},
		{"grant-credits", "cr:grant-credits", 30, 3, 5},
	})
}
