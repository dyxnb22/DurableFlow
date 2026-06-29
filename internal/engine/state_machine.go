package engine

import (
	"fmt"

	"github.com/diaoyuxuan/durableflow/internal/model"
)

var validWorkflowTransitions = map[model.WorkflowStatus]map[model.WorkflowStatus]bool{
	model.WorkflowStatusPending: {
		model.WorkflowStatusRunning: true,
	},
	model.WorkflowStatusRunning: {
		model.WorkflowStatusSuccess:  true,
		model.WorkflowStatusFailed:   true,
		model.WorkflowStatusCanceled: true,
	},
}

var validStepTransitions = map[model.StepStatus]map[model.StepStatus]bool{
	model.StepStatusPending: {
		model.StepStatusRunning: true,
	},
	model.StepStatusRunning: {
		model.StepStatusSuccess: true,
		model.StepStatusFailed:  true,
		model.StepStatusTimeout: true,
	},
	model.StepStatusFailed: {
		model.StepStatusRetrying: true,
		model.StepStatusSkipped:  true,
	},
	model.StepStatusTimeout: {
		model.StepStatusRetrying: true,
		model.StepStatusSkipped:  true,
	},
	model.StepStatusRetrying: {
		model.StepStatusRunning: true,
	},
}

func ValidateWorkflowTransition(from, to model.WorkflowStatus) error {
	targets, ok := validWorkflowTransitions[from]
	if !ok || !targets[to] {
		return fmt.Errorf("invalid workflow transition: %s -> %s", from, to)
	}
	return nil
}

func ValidateStepTransition(from, to model.StepStatus) error {
	targets, ok := validStepTransitions[from]
	if !ok || !targets[to] {
		return fmt.Errorf("invalid step transition: %s -> %s", from, to)
	}
	return nil
}
