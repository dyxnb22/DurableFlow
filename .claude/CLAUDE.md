# DurableFlow — Claude Code Instructions

## Project Overview

DurableFlow is a lightweight durable workflow orchestration engine written in Go.

Purpose: backend infrastructure learning project and resume portfolio piece.
It is NOT an AI project, NOT an agent framework, and NOT a CRUD app.

## Tech Stack — Hard Constraints

```
Language:    Go (no other backend language)
Database:    SQLite (modernc.org/sqlite or mattn/go-sqlite3)
HTTP:        net/http (standard library) or chi (lightweight router only)
Testing:     Go standard testing package
```

Do NOT introduce:
- ORMs (GORM, ent, etc.)
- Heavy frameworks (Gin, Fiber, Echo) — chi is the maximum acceptable router
- Redis, PostgreSQL, Kafka, or any external service in v0.1
- AI/LLM libraries
- gRPC (REST only for now)

## Module Path

```
github.com/diaoyuxuan/durableflow
```

## Directory Structure

Strictly follow this layout. Do not create directories outside of it without discussion.

```
durableflow/
├── cmd/
│   └── durableflow-server/
│       └── main.go
├── internal/
│   ├── api/
│   │   ├── workflow_handler.go
│   │   └── run_handler.go
│   ├── model/
│   │   ├── workflow.go
│   │   ├── step.go
│   │   └── run.go
│   ├── storage/
│   │   ├── sqlite.go
│   │   ├── migration.go
│   │   ├── workflow_repository.go
│   │   └── run_repository.go
│   ├── engine/
│   │   ├── workflow_engine.go
│   │   ├── state_machine.go
│   │   └── retry_policy.go
│   ├── executor/
│   │   ├── executor.go
│   │   └── mock_executor.go
│   └── scheduler/
│       └── scheduler.go
├── docs/
├── examples/
│   └── order_processing.json
├── tests/
├── go.mod
└── README.md
```

## Domain Models

### Status Enums

Workflow run statuses (use typed string constants):
```
pending | running | success | failed | canceled
```

Step run statuses:
```
pending | running | success | failed | retrying | timeout | skipped
```

### State Machine — Valid Transitions Only

Workflow run:
```
pending  -> running
running  -> success
running  -> failed
running  -> canceled
```

Step run:
```
pending  -> running
running  -> success
running  -> failed
running  -> timeout
failed   -> retrying
timeout  -> retrying
retrying -> running
failed   -> skipped    (when workflow fails, mark all remaining pending steps skipped)
timeout  -> skipped    (same condition)
```

Any transition not listed above MUST be rejected with an error. Never silently allow invalid transitions.

### Executor Interface

```go
type ExecutionResult struct {
    Success bool
    Output  string
    Error   string
}

type Executor interface {
    Execute(ctx context.Context, step model.WorkflowStep, attempt int) ExecutionResult
}
```

### Execution Events

Every important transition MUST produce an event record:
```
WORKFLOW_STARTED
STEP_STARTED      (include attempt number)
STEP_SUCCEEDED    (include attempt number)
STEP_FAILED       (include attempt number)
STEP_RETRY_SCHEDULED
STEP_TIMEOUT      (include attempt number)
WORKFLOW_SUCCEEDED
WORKFLOW_FAILED
```

## Database Schema

Table: `workflows`
```sql
id TEXT PRIMARY KEY,
name TEXT NOT NULL UNIQUE,
description TEXT,
created_at DATETIME NOT NULL,
updated_at DATETIME NOT NULL
```

Table: `workflow_steps`
```sql
id TEXT PRIMARY KEY,
workflow_id TEXT NOT NULL REFERENCES workflows(id),
name TEXT NOT NULL,
step_order INTEGER NOT NULL,
type TEXT NOT NULL,
timeout_seconds INTEGER NOT NULL DEFAULT 30,
max_attempts INTEGER NOT NULL DEFAULT 1,
backoff_seconds INTEGER NOT NULL DEFAULT 0,
config_json TEXT,
created_at DATETIME NOT NULL,
updated_at DATETIME NOT NULL
```

Table: `workflow_runs`
```sql
id TEXT PRIMARY KEY,
workflow_id TEXT NOT NULL REFERENCES workflows(id),
status TEXT NOT NULL DEFAULT 'pending',
current_step_index INTEGER NOT NULL DEFAULT 0,
started_at DATETIME,
finished_at DATETIME,
error_message TEXT,
created_at DATETIME NOT NULL,
updated_at DATETIME NOT NULL
```

Table: `step_runs`
```sql
id TEXT PRIMARY KEY,
workflow_run_id TEXT NOT NULL REFERENCES workflow_runs(id),
step_id TEXT NOT NULL REFERENCES workflow_steps(id),
status TEXT NOT NULL DEFAULT 'pending',
attempt INTEGER NOT NULL DEFAULT 0,
started_at DATETIME,
finished_at DATETIME,
error_message TEXT,
output TEXT,
created_at DATETIME NOT NULL,
updated_at DATETIME NOT NULL
```

Table: `execution_events`
```sql
id TEXT PRIMARY KEY,
workflow_run_id TEXT NOT NULL REFERENCES workflow_runs(id),
step_run_id TEXT,
event_type TEXT NOT NULL,
message TEXT,
created_at DATETIME NOT NULL
```

Use UUIDs (or `uuid` package) for all primary keys.

## REST API

```
POST   /api/workflows                     Create workflow definition
GET    /api/workflows                     List all workflows
GET    /api/workflows/{workflowId}        Get workflow detail
POST   /api/workflows/{workflowId}/runs   Start a workflow run
GET    /api/runs/{runId}                  Get run status + step statuses
GET    /api/runs/{runId}/events           Get execution event history
```

All responses use JSON. Use consistent envelope or plain struct — pick one and stick to it.

## Retry & Timeout Rules

```
Retry:
  if attempt < maxAttempts AND failure is not a context cancellation:
    wait backoffSeconds
    increment attempt
    re-execute

Timeout:
  wrap executor call with context.WithTimeout(timeoutSeconds)
  if context deadline exceeded: treat as timeout, apply retry rule above
```

## Coding Standards

- Use `internal/` for all packages — nothing is exported to external callers in v0.1.
- Use repository interfaces to keep storage swappable.
- No global state. Pass dependencies via constructor or function arguments.
- Use `context.Context` as the first parameter in any function that involves I/O.
- Return `error` as the last return value. Never panic on expected failures.
- Do not add comments explaining what code does. Only comment WHY when non-obvious.
- Do not add dead code, unused parameters, or TODO stubs unless explicitly asked.

## Testing Requirements

Write tests in `tests/` or alongside the package as `_test.go` files.

Minimum test coverage for v0.1:
```
- Successful workflow execution (all steps pass)
- Step retry then success
- Step retry exhausted → workflow failed → remaining steps skipped
- Timeout treated as failed attempt, retried if possible
- Invalid state transition returns error
- Execution events recorded correctly
```

Priority order: engine → state_machine → repository → api

## What is Explicitly OUT OF SCOPE for v0.1

Do not build these unless the user explicitly changes the scope:

```
- TypeScript / Next.js dashboard
- PostgreSQL migration
- Redis
- Distributed workers
- Worker heartbeat / task lease
- Shell executor
- HTTP executor
- Manual retry API endpoint
- Authentication / authorization
- Multi-tenant namespacing
- DAG (parallel step execution)
- Docker Compose
- SDKs
```

## Version Scope Reference

```
v0.1  Core engine, mock executor, SQLite, REST API, unit tests   ← CURRENT
v0.2  Shell executor, HTTP executor, manual retry API
v0.3  Crash recovery — startup scanner for stale running steps
v0.4  TypeScript dashboard (Next.js + Tailwind)
v0.5  Worker polling model, heartbeat, task lease
v0.6  Go/TS SDKs, demo applications
v1.0  Docker Compose, architecture diagrams, stable release
```
