package executor

import (
	"context"

	"github.com/diaoyuxuan/durableflow/internal/model"
)

type ExecutionResult struct {
	Success bool
	Output  string
	Error   string
}

type Executor interface {
	Execute(ctx context.Context, step model.WorkflowStep, attempt int) ExecutionResult
}
