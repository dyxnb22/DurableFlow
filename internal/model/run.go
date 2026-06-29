package model

import "time"

type StepStatus string

const (
	StepStatusPending  StepStatus = "pending"
	StepStatusRunning  StepStatus = "running"
	StepStatusSuccess  StepStatus = "success"
	StepStatusFailed   StepStatus = "failed"
	StepStatusRetrying StepStatus = "retrying"
	StepStatusTimeout  StepStatus = "timeout"
	StepStatusSkipped  StepStatus = "skipped"
)

type EventType string

const (
	EventWorkflowStarted    EventType = "WORKFLOW_STARTED"
	EventStepStarted        EventType = "STEP_STARTED"
	EventStepSucceeded      EventType = "STEP_SUCCEEDED"
	EventStepFailed         EventType = "STEP_FAILED"
	EventStepRetryScheduled EventType = "STEP_RETRY_SCHEDULED"
	EventStepTimeout        EventType = "STEP_TIMEOUT"
	EventWorkflowSucceeded       EventType = "WORKFLOW_SUCCEEDED"
	EventWorkflowFailed          EventType = "WORKFLOW_FAILED"
	EventStepRecoveredAsTimeout  EventType = "STEP_RECOVERED_AS_TIMEOUT"
)

type WorkflowRun struct {
	ID               string
	WorkflowID       string
	Status           WorkflowStatus
	CurrentStepIndex int
	StartedAt        *time.Time
	FinishedAt       *time.Time
	ErrorMessage     string
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

type StepRun struct {
	ID            string
	WorkflowRunID string
	StepID        string
	Status        StepStatus
	Attempt       int
	StartedAt     *time.Time
	FinishedAt    *time.Time
	ErrorMessage  string
	Output        string
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

type ExecutionEvent struct {
	ID            string
	WorkflowRunID string
	StepRunID     string
	EventType     EventType
	Message       string
	CreatedAt     time.Time
}
