package userlifecycle

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/diaoyuxuan/durableflow/internal/model"
	"github.com/diaoyuxuan/durableflow/internal/storage"
)

// RegisterWorkflows registers all user lifecycle workflow definitions.
// It is idempotent — if a workflow with the same name already exists it is skipped.
func RegisterWorkflows(ctx context.Context, wfRepo storage.WorkflowRepository) error {
	definitions := []model.Workflow{
		buildUserActivationWorkflow(),
		buildAccountDeletionWorkflow(),
		buildAccountSuspensionWorkflow(),
		buildAccountReinstatementWorkflow(),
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

func buildUserActivationWorkflow() model.Workflow {
	now := time.Now()
	wfID := uuid.New().String()
	steps := []struct {
		name    string
		stype   string
		timeout int
		maxAtt  int
		backoff int
	}{
		{"create-profile", "ul:create-profile", 30, 3, 5},
		{"send-verification-email", "ul:send-email", 30, 3, 10},
		{"await-email-verification", "ul:await-email-verification", 86400, 1, 0},
		{"init-credits", "ul:init-credits", 30, 3, 5},
		{"grant-welcome-credits", "ul:grant-credits", 30, 3, 5},
		{"send-welcome-notification", "ul:send-notification", 30, 3, 5},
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
		Name:        "user-activation",
		Description: "Onboards a new user: creates profile, verifies email, initialises credits",
		Steps:       wfSteps,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
}

func buildAccountDeletionWorkflow() model.Workflow {
	now := time.Now()
	wfID := uuid.New().String()
	steps := []struct {
		name    string
		stype   string
		timeout int
		maxAtt  int
		backoff int
	}{
		{"validate-deletion", "ul:validate-deletion", 30, 3, 5},
		{"send-deletion-notification", "ul:send-notification", 30, 3, 5},
		{"await-user-confirmation", "ul:await-user-confirm", 604800, 1, 0},
		{"freeze-account", "ul:freeze-account", 30, 3, 5},
		{"archive-data", "ul:archive-data", 300, 3, 30},
		{"purge-data", "ul:purge-data", 300, 3, 30},
		{"send-deletion-complete-notification", "ul:send-notification", 30, 3, 5},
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
		Name:        "account-deletion",
		Description: "Handles account deletion with user confirmation, archiving, and purging",
		Steps:       wfSteps,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
}

func buildAccountSuspensionWorkflow() model.Workflow {
	now := time.Now()
	wfID := uuid.New().String()
	steps := []struct {
		name    string
		stype   string
		timeout int
		maxAtt  int
		backoff int
	}{
		{"record-suspension", "ul:record-suspension", 30, 3, 5},
		{"freeze-account", "ul:freeze-account", 30, 3, 5},
		{"revoke-sessions", "ul:revoke-sessions", 30, 3, 5},
		{"send-suspension-notification", "ul:send-notification", 30, 3, 5},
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
		Name:        "account-suspension",
		Description: "Suspends an account: records reason, freezes, revokes sessions, notifies",
		Steps:       wfSteps,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
}

func buildAccountReinstatementWorkflow() model.Workflow {
	now := time.Now()
	wfID := uuid.New().String()
	steps := []struct {
		name    string
		stype   string
		timeout int
		maxAtt  int
		backoff int
	}{
		{"restore-account", "ul:restore-account", 30, 3, 5},
		{"send-reinstatement-notification", "ul:send-notification", 30, 3, 5},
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
		Name:        "account-reinstatement",
		Description: "Reinstates a suspended account and notifies the user",
		Steps:       wfSteps,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
}
