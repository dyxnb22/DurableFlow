package executor

import (
	"context"
	"fmt"

	"github.com/diaoyuxuan/durableflow/internal/model"
)

type Registry struct {
	executors map[string]Executor
}

func NewRegistry() *Registry {
	return &Registry{executors: make(map[string]Executor)}
}

func (r *Registry) Register(stepType string, exec Executor) {
	r.executors[stepType] = exec
}

func (r *Registry) Execute(ctx context.Context, step model.WorkflowStep, attempt int) ExecutionResult {
	exec, ok := r.executors[string(step.Type)]
	if !ok {
		return ExecutionResult{Error: fmt.Sprintf("no executor registered for step type: %s", step.Type)}
	}
	return exec.Execute(ctx, step, attempt)
}
