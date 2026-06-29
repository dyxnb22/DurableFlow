// Demo: order processing workflow with automatic retry.
// Demonstrates: multi-step execution, retry on failure, event history.
//
// Usage:
//
//	go run ./demos/order_processing/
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

	fmt.Println("=== DurableFlow Demo: Order Processing ===")
	fmt.Printf("API: %s\n\n", apiURL)

	// 1. Create workflow.
	wf, err := client.CreateWorkflow(ctx, sdk.WorkflowDef{
		Name:        "order-processing-demo",
		Description: "Demonstrates multi-step execution with retry",
		Steps: []sdk.StepDef{
			{
				Name: "create_order", Type: "mock",
				TimeoutSeconds: 5, MaxAttempts: 3, BackoffSeconds: 0,
				Config: map[string]any{"durationMs": 200, "shouldFailTimes": 0},
			},
			{
				Name: "deduct_stock", Type: "mock",
				TimeoutSeconds: 5, MaxAttempts: 3, BackoffSeconds: 0,
				Config: map[string]any{"durationMs": 150, "shouldFailTimes": 0},
			},
			{
				Name: "charge_payment", Type: "mock",
				TimeoutSeconds: 5, MaxAttempts: 3, BackoffSeconds: 1,
				Config: map[string]any{"durationMs": 300, "shouldFailTimes": 1},
			},
			{
				Name: "send_email", Type: "mock",
				TimeoutSeconds: 5, MaxAttempts: 3, BackoffSeconds: 1,
				Config: map[string]any{"durationMs": 200, "shouldFailTimes": 2},
			},
		},
	})
	if err != nil {
		log.Fatalf("CreateWorkflow: %v", err)
	}
	fmt.Printf("✓ Created workflow: %s (%s)\n", wf.Name, wf.ID[:8])

	// 2. Start run.
	rs, err := client.StartRun(ctx, wf.ID)
	if err != nil {
		log.Fatalf("StartRun: %v", err)
	}
	fmt.Printf("✓ Started run: %s\n\n", rs.ID[:8])

	// 3. Wait for completion.
	fmt.Println("Waiting for run to complete...")
	run, err := client.WaitForRun(ctx, rs.ID, 60*time.Second)
	if err != nil {
		log.Fatalf("WaitForRun: %v", err)
	}

	// 4. Print step results.
	fmt.Printf("\n=== Result: %s ===\n", run.Status)
	for _, s := range run.Steps {
		mark := "✓"
		if s.Status == "failed" || s.Status == "skipped" {
			mark = "✗"
		}
		dur := ""
		if s.StartedAt != nil && s.FinishedAt != nil {
			dur = fmt.Sprintf(" (%dms)", s.FinishedAt.Sub(*s.StartedAt).Milliseconds())
		}
		fmt.Printf("  %s %-16s  status=%-8s  attempt=%d%s\n",
			mark, s.Name, s.Status, s.Attempt, dur)
		if s.ErrorMessage != "" {
			fmt.Printf("    error: %s\n", s.ErrorMessage)
		}
	}

	// 5. Print events.
	events, _ := client.GetEvents(ctx, run.ID)
	fmt.Printf("\n=== Execution Events (%d) ===\n", len(events))
	for _, ev := range events {
		ts := ev.CreatedAt.Format("15:04:05.000")
		if ev.Message != "" {
			fmt.Printf("  [%s] %-28s  %s\n", ts, ev.EventType, ev.Message)
		} else {
			fmt.Printf("  [%s] %s\n", ts, ev.EventType)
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
