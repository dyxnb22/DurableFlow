# DurableFlow

DurableFlow is a lightweight durable workflow orchestration engine built for reliable background job execution.

It is designed as a resume-worthy backend infrastructure project, focusing on workflow state machines, persistent execution state, retry policies, timeout handling, execution history, and later worker-based task scheduling.

This project is intentionally not an AI agent project. Its goal is to demonstrate solid backend engineering, reliability design, and system-level thinking.

## Why DurableFlow?

In many backend systems, business operations are not single-step actions. They are multi-step workflows.

For example, an order processing flow may look like this:

```text
create_order -> deduct_stock -> charge_payment -> send_email -> write_audit_log
```

If one step fails, times out, or the service crashes halfway through, normal application code often struggles to answer:

-   Which step has already completed?
-   Which step failed?
-   Should the failed step be retried?
-   How many times has it retried?
-   Can the workflow recover after a service restart?
-   Can we inspect the full execution history?

DurableFlow solves this by turning workflows into persistent, observable, and recoverable executions.

## Core Features

Phase 1 focuses on a single-node MVP:

-   Workflow definition
-   Ordered step execution
-   Persistent workflow run state
-   Step-level state machine
-   Retry policy
-   Timeout handling
-   Execution event history
-   REST APIs
-   Built-in mock executor
-   Unit tests for workflow transitions and retry behavior

Future phases will add:

-   Shell executor
-   HTTP executor
-   Manual retry API
-   Crash recovery
-   Worker polling model
-   Worker heartbeat and task lease
-   TypeScript dashboard
-   Go / Java / TypeScript SDKs
-   DAG workflow support

## MVP Scope

The first version of DurableFlow should support the following flow:

```text
Create workflow definition
        ↓
Start workflow run
        ↓
Execute steps in order
        ↓
Persist every state transition
        ↓
Retry failed steps according to policy
        ↓
Mark workflow as success or failed
        ↓
Expose run status and execution history through APIs
```

## Example Workflow

```json
{
  "name": "order-processing",
  "description": "Demo order workflow",
  "steps": [
    {
      "name": "create_order",
      "type": "mock",
      "timeoutSeconds": 5,
      "maxAttempts": 3,
      "backoffSeconds": 2,
      "config": {
        "durationMs": 300,
        "shouldFailTimes": 0
      }
    },
    {
      "name": "send_email",
      "type": "mock",
      "timeoutSeconds": 10,
      "maxAttempts": 3,
      "backoffSeconds": 2,
      "config": {
        "durationMs": 500,
        "shouldFailTimes": 2
      }
    }
  ]
}
```

In this example, the `send_email` step fails twice and succeeds on the third attempt.

DurableFlow should record events like:

```text
WORKFLOW_STARTED
STEP_STARTED create_order attempt=1
STEP_SUCCEEDED create_order attempt=1
STEP_STARTED send_email attempt=1
STEP_FAILED send_email attempt=1
STEP_RETRY_SCHEDULED send_email
STEP_STARTED send_email attempt=2
STEP_FAILED send_email attempt=2
STEP_RETRY_SCHEDULED send_email
STEP_STARTED send_email attempt=3
STEP_SUCCEEDED send_email attempt=3
WORKFLOW_SUCCEEDED
```

## Tech Stack

Initial MVP:

```text
Go
SQLite
REST API
Mock Executor
Unit Tests
```

Later phases:

```text
TypeScript / Next.js Dashboard
PostgreSQL
Redis
Worker Runtime
SDKs
```

## Project Structure

```text
durableflow/
├── cmd/
│   └── durableflow-server/
│       └── main.go
│
├── internal/
│   ├── api/
│   │   ├── workflow_handler.go
│   │   └── run_handler.go
│   │
│   ├── model/
│   │   ├── workflow.go
│   │   ├── step.go
│   │   └── run.go
│   │
│   ├── storage/
│   │   ├── sqlite.go
│   │   ├── migration.go
│   │   ├── workflow_repository.go
│   │   └── run_repository.go
│   │
│   ├── engine/
│   │   ├── workflow_engine.go
│   │   ├── state_machine.go
│   │   └── retry_policy.go
│   │
│   ├── executor/
│   │   ├── executor.go
│   │   └── mock_executor.go
│   │
│   └── scheduler/
│       └── scheduler.go
│
├── docs/
│   ├── 00_project_plan.md
│   └── 01_roadmap_and_implementation_steps.md
│
├── examples/
│   └── order_processing.json
│
├── tests/
├── go.mod
└── README.md
```

## Main API Design

### Create Workflow

```http
POST /api/workflows
```

### List Workflows

```http
GET /api/workflows
```

### Start Workflow Run

```http
POST /api/workflows/{workflowId}/runs
```

### Get Run Status

```http
GET /api/runs/{runId}
```

### Get Run Events

```http
GET /api/runs/{runId}/events
```

## State Model

Workflow run status:

```text
pending
running
success
failed
canceled
```

Step run status:

```text
pending   — not yet started
running   — currently executing
success   — completed successfully
failed    — all retry attempts exhausted
retrying  — scheduled for another attempt
timeout   — exceeded timeoutSeconds; treated as failed for retry purposes
skipped   — workflow failed before this step could run
```

## Development Goals

DurableFlow is designed to show the following backend engineering abilities:

-   Clean Go project structure
-   REST API design
-   SQLite persistence
-   Repository pattern
-   Workflow state machine
-   Retry and timeout control
-   Execution history modeling
-   Testable business logic
-   Future extensibility for workers and dashboards

## Quick Start

### Option A — Docker Compose (recommended)

```bash
git clone https://github.com/diaoyuxuan/durableflow
cd durableflow
docker compose up --build
```

- API: http://localhost:8080
- Dashboard: http://localhost:3000

### Option B — Run locally

```bash
# Start the server
go run ./cmd/durableflow-server/

# In another terminal: run a demo
go run ./demos/order_processing/
```

### Run all demos

```bash
# Start server first
DB_PATH=/tmp/df.db go run ./cmd/durableflow-server/ &

go run ./demos/order_processing/   # multi-step with retry
go run ./demos/data_import/        # shell executor
go run ./demos/notification/       # failure + manual retry
```

### Worker mode (v0.5+)

```bash
# Start server in worker-task mode
WORKER_MODE=true DB_PATH=/tmp/df.db go run ./cmd/durableflow-server/ &

# Start one or more external workers
go run ./cmd/demo-worker/ &

# Create a workflow and start a run — workers will claim and execute steps
go run ./demos/order_processing/
```

## API Reference

### Workflow Management

```
POST   /api/workflows                  Create workflow definition
GET    /api/workflows                  List all workflows
GET    /api/workflows/{id}             Get workflow detail
```

### Run Management

```
POST   /api/workflows/{id}/runs        Start a new run
GET    /api/runs?workflowId={id}       List runs (optionally filtered)
GET    /api/runs/{id}                  Get run status + step statuses
GET    /api/runs/{id}/events           Get full execution event history
POST   /api/runs/{id}/retry            Create a new run from a failed run
```

### Worker API (v0.5+)

```
POST   /api/workers/poll               Claim a pending task (X-Worker-ID header required)
POST   /api/tasks/{id}/heartbeat       Extend task lease by 30s
POST   /api/tasks/{id}/complete        Report task success
POST   /api/tasks/{id}/fail            Report task failure
```

### Example: create and run a workflow

```bash
# Create
curl -s -X POST http://localhost:8080/api/workflows \
  -H "Content-Type: application/json" \
  -d '{
    "name": "my-workflow",
    "steps": [
      {"name": "step1", "type": "mock", "maxAttempts": 3,
       "config": {"durationMs": 200, "shouldFailTimes": 1}},
      {"name": "step2", "type": "shell",
       "config": {"command": "echo hello"}}
    ]
  }'

# Start
curl -s -X POST http://localhost:8080/api/workflows/{id}/runs

# Poll
curl -s http://localhost:8080/api/runs/{run_id}

# Events
curl -s http://localhost:8080/api/runs/{run_id}/events
```

## Go SDK

```go
import "github.com/diaoyuxuan/durableflow/sdk"

client := sdk.NewClient("http://localhost:8080")

wf, _ := client.CreateWorkflow(ctx, sdk.WorkflowDef{
    Name: "order-processing",
    Steps: []sdk.StepDef{
        {Name: "create_order", Type: "mock", MaxAttempts: 3,
         Config: map[string]any{"durationMs": 300, "shouldFailTimes": 0}},
    },
})

rs, _  := client.StartRun(ctx, wf.ID)
run, _ := client.WaitForRun(ctx, rs.ID, 60*time.Second)

fmt.Println(run.Status) // "success"
```

## Running Tests

```bash
go test ./... -count=1 -timeout 90s
```

Coverage targets (v1.0):

| Package              | Coverage |
|----------------------|----------|
| internal/engine      | 85.2%    |
| internal/executor    | 86.7%    |
| internal/storage     | 81.8%    |
| sdk                  | 74.5%    |

## Resume Description

```text
DurableFlow — Lightweight Workflow Orchestration Engine

Designed and implemented a durable workflow orchestration engine in Go with
persistent state machines, retry policies, timeout handling, crash recovery,
step-level execution history, and REST APIs. Built an optional worker polling
model with task lease management and heartbeat. Delivered a TypeScript/Next.js
dashboard and Go SDK.

Tech: Go · SQLite · chi · Next.js · TypeScript · Tailwind CSS · Docker
```

## Roadmap

```text
v0.1  Single-node workflow engine (complete)
v0.2  Shell / HTTP executor and manual retry (complete)
v0.3  Crash recovery (complete)
v0.4  TypeScript dashboard (complete)
v0.5  Worker polling, heartbeat, and task lease (complete)
v0.6  Go SDK and demo applications (complete)
v1.0  Docker Compose, architecture docs, stable release (complete)
```