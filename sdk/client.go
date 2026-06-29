package sdk

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Client is a DurableFlow API client.
type Client struct {
	baseURL    string
	httpClient *http.Client
}

// NewClient creates a new Client pointing at baseURL (e.g. "http://localhost:8080").
func NewClient(baseURL string) *Client {
	return &Client{
		baseURL:    strings.TrimRight(baseURL, "/"),
		httpClient: &http.Client{Timeout: 30 * time.Second},
	}
}

func (c *Client) do(ctx context.Context, method, path string, body, out any) error {
	var reqBody io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("marshal request: %w", err)
		}
		reqBody = bytes.NewReader(data)
	}

	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, reqBody)
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("%s %s: %w", method, path, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		msg, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("%s %s: status %d: %s", method, path, resp.StatusCode, msg)
	}
	if out != nil && resp.ContentLength != 0 {
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			return fmt.Errorf("decode response: %w", err)
		}
	}
	return nil
}

// CreateWorkflow registers a new workflow definition.
func (c *Client) CreateWorkflow(ctx context.Context, def WorkflowDef) (Workflow, error) {
	var wf Workflow
	return wf, c.do(ctx, http.MethodPost, "/api/workflows", def, &wf)
}

// ListWorkflows returns all workflow definitions.
func (c *Client) ListWorkflows(ctx context.Context) ([]Workflow, error) {
	var wfs []Workflow
	return wfs, c.do(ctx, http.MethodGet, "/api/workflows", nil, &wfs)
}

// GetWorkflow returns one workflow by ID.
func (c *Client) GetWorkflow(ctx context.Context, id string) (Workflow, error) {
	var wf Workflow
	return wf, c.do(ctx, http.MethodGet, "/api/workflows/"+id, nil, &wf)
}

// StartRun triggers a new execution of a workflow.
func (c *Client) StartRun(ctx context.Context, workflowID string) (RunSummary, error) {
	var rs RunSummary
	return rs, c.do(ctx, http.MethodPost, "/api/workflows/"+workflowID+"/runs", nil, &rs)
}

// GetRun returns the current state of a run including all step statuses.
func (c *Client) GetRun(ctx context.Context, runID string) (Run, error) {
	var run Run
	return run, c.do(ctx, http.MethodGet, "/api/runs/"+runID, nil, &run)
}

// ListRuns returns recent runs, optionally filtered by workflowID.
func (c *Client) ListRuns(ctx context.Context, workflowID string) ([]RunSummary, error) {
	path := "/api/runs"
	if workflowID != "" {
		path += "?workflowId=" + workflowID
	}
	var runs []RunSummary
	return runs, c.do(ctx, http.MethodGet, path, nil, &runs)
}

// GetEvents returns the full execution event history for a run.
func (c *Client) GetEvents(ctx context.Context, runID string) ([]Event, error) {
	var events []Event
	return events, c.do(ctx, http.MethodGet, "/api/runs/"+runID+"/events", nil, &events)
}

// RetryRun creates a new run from a failed run's workflow.
func (c *Client) RetryRun(ctx context.Context, runID string) (RunSummary, error) {
	var rs RunSummary
	return rs, c.do(ctx, http.MethodPost, "/api/runs/"+runID+"/retry", nil, &rs)
}

// WaitForRun polls until the run reaches a terminal state or the timeout elapses.
// It returns the final Run on success or an error if timed out.
func (c *Client) WaitForRun(ctx context.Context, runID string, timeout time.Duration) (Run, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return Run{}, fmt.Errorf("WaitForRun %s: timed out after %s", runID, timeout)
		case <-ticker.C:
			run, err := c.GetRun(ctx, runID)
			if err != nil {
				return Run{}, err
			}
			if run.Status.IsTerminal() {
				return run, nil
			}
		}
	}
}
