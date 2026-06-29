package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/diaoyuxuan/durableflow/internal/executor"
	"github.com/diaoyuxuan/durableflow/internal/model"
)

func main() {
	apiURL := os.Getenv("DURABLEFLOW_API_URL")
	if apiURL == "" {
		apiURL = "http://localhost:8080"
	}
	workerID := os.Getenv("WORKER_ID")
	if workerID == "" {
		workerID = fmt.Sprintf("demo-worker-%d", os.Getpid())
	}

	log.Printf("demo-worker %s starting, api=%s", workerID, apiURL)

	registry := executor.NewRegistry()
	registry.Register("mock", executor.NewMockExecutor())
	registry.Register("shell", executor.NewShellExecutor())
	registry.Register("http", executor.NewHTTPExecutor())

	for {
		if err := pollAndExecute(apiURL, workerID, registry); err != nil {
			log.Printf("poll error: %v", err)
			time.Sleep(2 * time.Second)
		}
	}
}

type pollResponse struct {
	TaskID     string `json:"taskId"`
	StepType   string `json:"stepType"`
	ConfigJSON string `json:"configJson"`
	Attempt    int    `json:"attempt"`
}

func pollAndExecute(apiURL, workerID string, registry *executor.Registry) error {
	req, _ := http.NewRequest(http.MethodPost, apiURL+"/api/workers/poll", nil)
	req.Header.Set("X-Worker-ID", workerID)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("poll: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNoContent {
		time.Sleep(2 * time.Second)
		return nil
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("poll returned %d", resp.StatusCode)
	}

	var task pollResponse
	if err := json.NewDecoder(resp.Body).Decode(&task); err != nil {
		return fmt.Errorf("decode task: %w", err)
	}

	log.Printf("claimed task %s (type=%s attempt=%d)", task.TaskID, task.StepType, task.Attempt)
	executeTask(apiURL, workerID, task, registry)
	return nil
}

func executeTask(apiURL, workerID string, task pollResponse, registry *executor.Registry) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Heartbeat every 10s in background.
	go func() {
		ticker := time.NewTicker(10 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				heartbeat(apiURL, workerID, task.TaskID)
			}
		}
	}()

	step := model.WorkflowStep{
		Type:           model.StepType(task.StepType),
		ConfigJSON:     task.ConfigJSON,
		TimeoutSeconds: 60,
	}
	result := registry.Execute(ctx, step, task.Attempt)

	if result.Success {
		log.Printf("task %s completed", task.TaskID)
		postJSON(apiURL+"/api/tasks/"+task.TaskID+"/complete", workerID, map[string]string{"output": result.Output})
	} else {
		log.Printf("task %s failed: %s", task.TaskID, result.Error)
		postJSON(apiURL+"/api/tasks/"+task.TaskID+"/fail", workerID, map[string]string{"error": result.Error})
	}
}

func heartbeat(apiURL, workerID, taskID string) {
	req, _ := http.NewRequest(http.MethodPost, apiURL+"/api/tasks/"+taskID+"/heartbeat", nil)
	req.Header.Set("X-Worker-ID", workerID)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		log.Printf("heartbeat task %s: %v", taskID, err)
		return
	}
	resp.Body.Close()
}

func postJSON(url, workerID string, body any) {
	data, _ := json.Marshal(body)
	req, _ := http.NewRequest(http.MethodPost, url, bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Worker-ID", workerID)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		log.Printf("postJSON %s: %v", url, err)
		return
	}
	resp.Body.Close()
}
