package model

import "time"

type TaskStatus string

const (
	TaskStatusPending   TaskStatus = "pending"
	TaskStatusClaimed   TaskStatus = "claimed"
	TaskStatusCompleted TaskStatus = "completed"
	TaskStatusFailed    TaskStatus = "failed"
)

type Task struct {
	ID             string
	WorkflowRunID  string
	StepRunID      string
	StepID         string
	StepType       string
	ConfigJSON     string
	Attempt        int
	Status         TaskStatus
	WorkerID       string
	LeaseExpiresAt *time.Time
	ResultOutput   string
	ResultError    string
	CreatedAt      time.Time
	UpdatedAt      time.Time
}
