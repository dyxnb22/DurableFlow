package executor

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/diaoyuxuan/durableflow/internal/model"
)

type httpConfig struct {
	Method         string `json:"method"`
	URL            string `json:"url"`
	Body           string `json:"body"`
	ExpectedStatus int    `json:"expectedStatus"`
}

type HTTPExecutor struct {
	client *http.Client
}

func NewHTTPExecutor() *HTTPExecutor {
	return &HTTPExecutor{client: &http.Client{}}
}

func (e *HTTPExecutor) Execute(ctx context.Context, step model.WorkflowStep, _ int) ExecutionResult {
	var cfg httpConfig
	if err := json.Unmarshal([]byte(step.ConfigJSON), &cfg); err != nil {
		return ExecutionResult{Error: fmt.Sprintf("invalid http config: %v", err)}
	}
	if cfg.URL == "" {
		return ExecutionResult{Error: "http executor: url is required"}
	}
	if cfg.Method == "" {
		cfg.Method = http.MethodGet
	}
	if cfg.ExpectedStatus == 0 {
		cfg.ExpectedStatus = http.StatusOK
	}

	var bodyReader io.Reader
	if cfg.Body != "" {
		bodyReader = strings.NewReader(cfg.Body)
	}

	req, err := http.NewRequestWithContext(ctx, cfg.Method, cfg.URL, bodyReader)
	if err != nil {
		return ExecutionResult{Error: fmt.Sprintf("build request: %v", err)}
	}
	if cfg.Body != "" {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := e.client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ExecutionResult{Error: ctx.Err().Error()}
		}
		return ExecutionResult{Error: fmt.Sprintf("http request: %v", err)}
	}
	defer resp.Body.Close()

	const maxBody = 4 * 1024
	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	output := string(respBody)

	if resp.StatusCode != cfg.ExpectedStatus {
		return ExecutionResult{
			Error: fmt.Sprintf("unexpected status %d (expected %d)", resp.StatusCode, cfg.ExpectedStatus),
		}
	}
	return ExecutionResult{Success: true, Output: output}
}
