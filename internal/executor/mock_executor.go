package executor

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/diaoyuxuan/durableflow/internal/model"
)

type mockConfig struct {
	DurationMs      int `json:"durationMs"`
	ShouldFailTimes int `json:"shouldFailTimes"`
}

type MockExecutor struct{}

func NewMockExecutor() *MockExecutor {
	return &MockExecutor{}
}

func (e *MockExecutor) Execute(ctx context.Context, step model.WorkflowStep, attempt int) ExecutionResult {
	var cfg mockConfig
	if step.ConfigJSON != "" {
		if err := json.Unmarshal([]byte(step.ConfigJSON), &cfg); err != nil {
			return ExecutionResult{Error: fmt.Sprintf("invalid config: %v", err)}
		}
	}

	select {
	case <-time.After(time.Duration(cfg.DurationMs) * time.Millisecond):
	case <-ctx.Done():
		return ExecutionResult{Error: ctx.Err().Error()}
	}

	if attempt <= cfg.ShouldFailTimes {
		return ExecutionResult{Error: fmt.Sprintf("mock failure on attempt %d", attempt)}
	}

	return ExecutionResult{
		Success: true,
		Output:  fmt.Sprintf("step %s completed on attempt %d", step.Name, attempt),
	}
}
