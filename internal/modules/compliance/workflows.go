package compliance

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
		buildContentModerationWorkflow(),
		buildComplaintHandlingWorkflow(),
		buildDataExportWorkflow(),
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

func buildComplianceWF(name, desc string, steps []struct {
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

func buildContentModerationWorkflow() model.Workflow {
	return buildComplianceWF("content-moderation", "Checks content via keyword precheck, AI scoring, and routes to human review or rejection", []struct {
		name, stype    string
		timeout, maxAt int
		backoff        int
	}{
		{"keyword-precheck", "co:keyword-precheck", 5, 3, 2},
		{"ai-moderation-api", "co:ai-moderation-api", 10, 3, 2},
		{"evaluate-moderation", "co:evaluate-moderation", 30, 3, 5},
		{"handle-high-risk", "co:handle-high-risk", 30, 3, 5},
		{"queue-human-review", "co:queue-human-review", 30, 3, 5},
	})
}

func buildComplaintHandlingWorkflow() model.Workflow {
	return buildComplianceWF("complaint-handling", "Validates, classifies, assigns and resolves user complaints with 72h decision timeout", []struct {
		name, stype    string
		timeout, maxAt int
		backoff        int
	}{
		{"validate-complaint", "co:validate-complaint", 30, 3, 5},
		{"auto-classify-complaint", "co:auto-classify-complaint", 30, 3, 5},
		{"assign-to-handler", "co:assign-to-handler", 30, 3, 5},
		{"await-handler-decision", "co:await-handler-decision", 259200, 1, 0}, // 72h
		{"execute-complaint-decision", "co:execute-complaint-decision", 30, 3, 5},
		{"send-complaint-result", "co:send-complaint-result", 30, 3, 5},
	})
}

func buildDataExportWorkflow() model.Workflow {
	return buildComplianceWF("data-export", "GDPR data export: validates request, collects cross-module data, packages and delivers download link", []struct {
		name, stype    string
		timeout, maxAt int
		backoff        int
	}{
		{"validate-export-request", "co:validate-export-request", 30, 3, 5},
		{"notify-export-received", "co:notify-export-received", 30, 3, 5},
		{"collect-user-data", "co:collect-user-data", 300, 3, 30},
		{"package-export-file", "co:package-export-file", 300, 3, 30},
		{"send-download-link", "co:send-download-link", 30, 3, 5},
		{"schedule-link-expiry", "co:schedule-link-expiry", 30, 3, 5},
	})
}
