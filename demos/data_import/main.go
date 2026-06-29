// Demo: data import pipeline using shell executor.
// Demonstrates: shell steps, real command execution, step output capture.
//
// Usage:
//
//	go run ./demos/data_import/
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/diaoyuxuan/durableflow/sdk"
)

func main() {
	apiURL := env("DURABLEFLOW_API_URL", "http://localhost:8080")
	client := sdk.NewClient(apiURL)
	ctx := context.Background()

	fmt.Println("=== DurableFlow Demo: Data Import Pipeline ===")
	fmt.Printf("API: %s\n\n", apiURL)

	wf, err := client.CreateWorkflow(ctx, sdk.WorkflowDef{
		Name:        "data-import-demo",
		Description: "Shell-based data import pipeline",
		Steps: []sdk.StepDef{
			{
				Name: "check_disk_space", Type: "shell",
				TimeoutSeconds: 10, MaxAttempts: 1,
				Config: map[string]any{"command": "df -h / | tail -1"},
			},
			{
				Name: "list_project_files", Type: "shell",
				TimeoutSeconds: 10, MaxAttempts: 1,
				Config: map[string]any{"command": "find . -name '*.go' | wc -l | tr -d ' '"},
			},
			{
				Name: "count_tests", Type: "shell",
				TimeoutSeconds: 10, MaxAttempts: 1,
				Config: map[string]any{"command": "grep -r 'func Test' . --include='*.go' | wc -l | tr -d ' '"},
			},
			{
				Name: "check_go_version", Type: "shell",
				TimeoutSeconds: 10, MaxAttempts: 2, BackoffSeconds: 1,
				Config: map[string]any{"command": "go version"},
			},
		},
	})
	if err != nil {
		log.Fatalf("CreateWorkflow: %v", err)
	}
	fmt.Printf("✓ Created workflow: %s (%s)\n", wf.Name, wf.ID[:8])

	rs, err := client.StartRun(ctx, wf.ID)
	if err != nil {
		log.Fatalf("StartRun: %v", err)
	}
	fmt.Printf("✓ Started run: %s\n\nExecuting shell steps...\n", rs.ID[:8])

	run, err := client.WaitForRun(ctx, rs.ID, 30*time.Second)
	if err != nil {
		log.Fatalf("WaitForRun: %v", err)
	}

	fmt.Printf("\n=== Result: %s ===\n", run.Status)
	for _, s := range run.Steps {
		fmt.Printf("\n▶ %s  [%s]\n", s.Name, s.Status)
		if s.Output != "" {
			fmt.Printf("  output: %s", s.Output)
		}
		if s.ErrorMessage != "" {
			fmt.Printf("  error:  %s\n", s.ErrorMessage)
		}
	}

	if run.Status != sdk.RunStatusSuccess {
		os.Exit(1)
	}
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
