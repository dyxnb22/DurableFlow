// Package sdk provides a Go client for the DurableFlow workflow engine API.
package sdk

import "time"

// RunStatus represents the lifecycle state of a workflow run.
type RunStatus string

const (
	RunStatusPending  RunStatus = "pending"
	RunStatusRunning  RunStatus = "running"
	RunStatusSuccess  RunStatus = "success"
	RunStatusFailed   RunStatus = "failed"
	RunStatusCanceled RunStatus = "canceled"
)

// IsTerminal returns true when the run has reached a final state.
func (s RunStatus) IsTerminal() bool {
	return s == RunStatusSuccess || s == RunStatusFailed || s == RunStatusCanceled
}

// StepDef describes one step in a workflow definition.
type StepDef struct {
	Name           string `json:"name"`
	Type           string `json:"type"`
	TimeoutSeconds int    `json:"timeoutSeconds,omitempty"`
	MaxAttempts    int    `json:"maxAttempts,omitempty"`
	BackoffSeconds int    `json:"backoffSeconds,omitempty"`
	Config         any    `json:"config,omitempty"`
}

// WorkflowDef is the input payload for creating a workflow.
type WorkflowDef struct {
	Name        string    `json:"name"`
	Description string    `json:"description,omitempty"`
	Steps       []StepDef `json:"steps"`
}

// Workflow is a stored workflow definition returned by the API.
type Workflow struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Steps       []StepDef `json:"steps"`
	CreatedAt   time.Time `json:"createdAt"`
}

// StepRun is the execution record for one step within a run.
type StepRun struct {
	Name         string     `json:"name"`
	Status       string     `json:"status"`
	Attempt      int        `json:"attempt"`
	StartedAt    *time.Time `json:"startedAt,omitempty"`
	FinishedAt   *time.Time `json:"finishedAt,omitempty"`
	Output       string     `json:"output,omitempty"`
	ErrorMessage string     `json:"errorMessage,omitempty"`
}

// Run is a single execution instance of a workflow.
type Run struct {
	ID           string     `json:"id"`
	WorkflowID   string     `json:"workflowId"`
	Status       RunStatus  `json:"status"`
	StartedAt    *time.Time `json:"startedAt,omitempty"`
	FinishedAt   *time.Time `json:"finishedAt,omitempty"`
	ErrorMessage string     `json:"errorMessage,omitempty"`
	Steps        []StepRun  `json:"steps"`
}

// RunSummary is a lightweight run record returned by the list endpoint.
type RunSummary struct {
	ID         string     `json:"id"`
	WorkflowID string     `json:"workflowId"`
	Status     RunStatus  `json:"status"`
	StartedAt  *time.Time `json:"startedAt,omitempty"`
	FinishedAt *time.Time `json:"finishedAt,omitempty"`
	CreatedAt  time.Time  `json:"createdAt"`
}

// Event is a single execution event within a run.
type Event struct {
	EventType string    `json:"eventType"`
	Message   string    `json:"message"`
	CreatedAt time.Time `json:"createdAt"`
}
