package engine

import (
	"testing"

	"github.com/diaoyuxuan/durableflow/internal/model"
)

func TestValidWorkflowTransitions(t *testing.T) {
	cases := []struct {
		from model.WorkflowStatus
		to   model.WorkflowStatus
	}{
		{model.WorkflowStatusPending, model.WorkflowStatusRunning},
		{model.WorkflowStatusRunning, model.WorkflowStatusSuccess},
		{model.WorkflowStatusRunning, model.WorkflowStatusFailed},
		{model.WorkflowStatusRunning, model.WorkflowStatusCanceled},
	}
	for _, c := range cases {
		if err := ValidateWorkflowTransition(c.from, c.to); err != nil {
			t.Errorf("expected valid transition %s->%s, got error: %v", c.from, c.to, err)
		}
	}
}

func TestInvalidWorkflowTransitions(t *testing.T) {
	cases := []struct {
		from model.WorkflowStatus
		to   model.WorkflowStatus
	}{
		{model.WorkflowStatusPending, model.WorkflowStatusSuccess},
		{model.WorkflowStatusSuccess, model.WorkflowStatusRunning},
		{model.WorkflowStatusFailed, model.WorkflowStatusRunning},
		{model.WorkflowStatusCanceled, model.WorkflowStatusRunning},
		{model.WorkflowStatusRunning, model.WorkflowStatusPending},
	}
	for _, c := range cases {
		if err := ValidateWorkflowTransition(c.from, c.to); err == nil {
			t.Errorf("expected invalid transition %s->%s to return error", c.from, c.to)
		}
	}
}

func TestValidStepTransitions(t *testing.T) {
	cases := []struct {
		from model.StepStatus
		to   model.StepStatus
	}{
		{model.StepStatusPending, model.StepStatusRunning},
		{model.StepStatusRunning, model.StepStatusSuccess},
		{model.StepStatusRunning, model.StepStatusFailed},
		{model.StepStatusRunning, model.StepStatusTimeout},
		{model.StepStatusFailed, model.StepStatusRetrying},
		{model.StepStatusFailed, model.StepStatusSkipped},
		{model.StepStatusTimeout, model.StepStatusRetrying},
		{model.StepStatusTimeout, model.StepStatusSkipped},
		{model.StepStatusRetrying, model.StepStatusRunning},
	}
	for _, c := range cases {
		if err := ValidateStepTransition(c.from, c.to); err != nil {
			t.Errorf("expected valid step transition %s->%s, got error: %v", c.from, c.to, err)
		}
	}
}

func TestInvalidStepTransitions(t *testing.T) {
	cases := []struct {
		from model.StepStatus
		to   model.StepStatus
	}{
		{model.StepStatusSuccess, model.StepStatusRunning},
		{model.StepStatusFailed, model.StepStatusSuccess},
		{model.StepStatusSkipped, model.StepStatusRunning},
		{model.StepStatusPending, model.StepStatusSuccess},
		{model.StepStatusRunning, model.StepStatusRetrying},
		{model.StepStatusRunning, model.StepStatusSkipped},
	}
	for _, c := range cases {
		if err := ValidateStepTransition(c.from, c.to); err == nil {
			t.Errorf("expected invalid step transition %s->%s to return error", c.from, c.to)
		}
	}
}
