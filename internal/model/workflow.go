package model

import "time"

type WorkflowStatus string

const (
	WorkflowStatusPending  WorkflowStatus = "pending"
	WorkflowStatusRunning  WorkflowStatus = "running"
	WorkflowStatusSuccess  WorkflowStatus = "success"
	WorkflowStatusFailed   WorkflowStatus = "failed"
	WorkflowStatusCanceled WorkflowStatus = "canceled"
)

type StepType string

const (
	StepTypeMock  StepType = "mock"
	StepTypeShell StepType = "shell"
	StepTypeHTTP  StepType = "http"
)

type Workflow struct {
	ID          string
	Name        string
	Description string
	Steps       []WorkflowStep
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type WorkflowStep struct {
	ID             string
	WorkflowID     string
	Name           string
	StepOrder      int
	Type           StepType
	TimeoutSeconds int
	MaxAttempts    int
	BackoffSeconds int
	ConfigJSON     string
	CreatedAt      time.Time
	UpdatedAt      time.Time
}
