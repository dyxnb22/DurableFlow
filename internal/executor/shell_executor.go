package executor

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"

	"github.com/diaoyuxuan/durableflow/internal/model"
)

type shellConfig struct {
	Command string `json:"command"`
}

type ShellExecutor struct{}

func NewShellExecutor() *ShellExecutor {
	return &ShellExecutor{}
}

func (e *ShellExecutor) Execute(ctx context.Context, step model.WorkflowStep, _ int) ExecutionResult {
	var cfg shellConfig
	if err := json.Unmarshal([]byte(step.ConfigJSON), &cfg); err != nil {
		return ExecutionResult{Error: fmt.Sprintf("invalid shell config: %v", err)}
	}
	if cfg.Command == "" {
		return ExecutionResult{Error: "shell executor: command is required"}
	}

	cmd := exec.CommandContext(ctx, "sh", "-c", cfg.Command)
	out, err := cmd.CombinedOutput()
	output := string(out)

	if err != nil {
		if ctx.Err() != nil {
			return ExecutionResult{Error: ctx.Err().Error()}
		}
		return ExecutionResult{Error: fmt.Sprintf("exit error: %v\n%s", err, output)}
	}
	return ExecutionResult{Success: true, Output: output}
}
