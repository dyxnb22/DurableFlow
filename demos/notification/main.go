// Demo: notification workflow showing retry behavior and failure handling.
// Demonstrates: retry exhaustion, workflow failure, RetryRun API.
//
// Usage:
//
//	go run ./demos/notification/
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

	fmt.Println("=== DurableFlow Demo: Notification Workflow ===")
	fmt.Printf("API: %s\n\n", apiURL)

	// Part 1: show a workflow that fails (exhausts retries).
	fmt.Println("--- Part 1: Workflow that fails (push_notification exhausts 2 retries) ---")
	failWf, err := client.CreateWorkflow(ctx, sdk.WorkflowDef{
		Name: "notification-fail-demo",
		Steps: []sdk.StepDef{
			{
				Name: "fetch_preferences", Type: "mock",
				TimeoutSeconds: 5, MaxAttempts: 1,
				Config: map[string]any{"durationMs": 100, "shouldFailTimes": 0},
			},
			{
				Name: "push_notification", Type: "mock",
				TimeoutSeconds: 5, MaxAttempts: 2, BackoffSeconds: 0,
				// Fails 3 times but only 2 attempts → permanently fails.
				Config: map[string]any{"durationMs": 100, "shouldFailTimes": 3},
			},
			{
				Name: "log_audit", Type: "mock",
				TimeoutSeconds: 5, MaxAttempts: 1,
				Config: map[string]any{"durationMs": 50, "shouldFailTimes": 0},
			},
		},
	})
	if err != nil {
		log.Fatalf("CreateWorkflow: %v", err)
	}

	failRS, _ := client.StartRun(ctx, failWf.ID)
	failRun, err := client.WaitForRun(ctx, failRS.ID, 30*time.Second)
	if err != nil {
		log.Fatalf("WaitForRun: %v", err)
	}

	printSteps(failRun)
	fmt.Printf("  → workflow status: %s\n", failRun.Status)
	fmt.Printf("  → log_audit was: %s (skipped because push_notification failed)\n\n",
		failRun.Steps[2].Status)

	// Part 2: manual retry creates a new run (same workflow, might succeed).
	fmt.Println("--- Part 2: Manual retry via POST /api/runs/{id}/retry ---")
	retryRS, err := client.RetryRun(ctx, failRun.ID)
	if err != nil {
		log.Fatalf("RetryRun: %v", err)
	}
	fmt.Printf("✓ New run created: %s\n", retryRS.ID[:8])

	// This retry will also fail (same config), but demonstrates the API.
	retryRun, _ := client.WaitForRun(ctx, retryRS.ID, 30*time.Second)
	fmt.Printf("  → retry run status: %s\n\n", retryRun.Status)

	// Part 3: show a workflow that succeeds with retries.
	fmt.Println("--- Part 3: Workflow that succeeds with retries (3 attempts) ---")
	successWf, err := client.CreateWorkflow(ctx, sdk.WorkflowDef{
		Name: "notification-success-demo",
		Steps: []sdk.StepDef{
			{
				Name: "fetch_preferences", Type: "mock",
				TimeoutSeconds: 5, MaxAttempts: 1,
				Config: map[string]any{"durationMs": 100, "shouldFailTimes": 0},
			},
			{
				Name: "push_notification", Type: "mock",
				TimeoutSeconds: 5, MaxAttempts: 3, BackoffSeconds: 0,
				// Fails 2 times, succeeds on attempt 3.
				Config: map[string]any{"durationMs": 100, "shouldFailTimes": 2},
			},
			{
				Name: "log_audit", Type: "mock",
				TimeoutSeconds: 5, MaxAttempts: 1,
				Config: map[string]any{"durationMs": 50, "shouldFailTimes": 0},
			},
		},
	})
	if err != nil {
		log.Fatalf("CreateWorkflow: %v", err)
	}

	successRS, _ := client.StartRun(ctx, successWf.ID)
	successRun, _ := client.WaitForRun(ctx, successRS.ID, 30*time.Second)
	printSteps(successRun)
	fmt.Printf("  → workflow status: %s\n", successRun.Status)
	fmt.Printf("  → push_notification succeeded on attempt %d\n",
		successRun.Steps[1].Attempt)

	if successRun.Status != sdk.RunStatusSuccess {
		os.Exit(1)
	}
}

func printSteps(run sdk.Run) {
	for _, s := range run.Steps {
		icon := "✓"
		if s.Status == "failed" || s.Status == "skipped" {
			icon = "✗"
		}
		fmt.Printf("  %s %-20s status=%-8s attempt=%d\n", icon, s.Name, s.Status, s.Attempt)
	}
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
