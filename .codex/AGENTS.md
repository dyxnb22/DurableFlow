# DurableFlow — Codex Agent Instructions

## Project Summary

DurableFlow is a **Go-based durable workflow orchestration engine** using SQLite for persistence.

This is a backend infrastructure project. It is NOT an AI project, NOT an agent framework.

## Language and Runtime

- **Go only**. Do not generate Python, TypeScript, or any other language for backend logic.
- Target Go 1.21+.
- Module: `github.com/diaoyuxuan/durableflow`

## Allowed Dependencies

```
modernc.org/sqlite    — SQLite driver (CGO-free, preferred)
github.com/go-chi/chi — lightweight HTTP router (optional; net/http is also fine)
github.com/google/uuid — UUID generation
```

Do NOT add ORMs, web frameworks (Gin/Fiber/Echo), or any service dependencies (Redis, PostgreSQL, etc.).

## Project Structure

Work only within this structure:

```
cmd/durableflow-server/main.go
internal/api/
internal/model/
internal/storage/
internal/engine/
internal/executor/
internal/scheduler/
docs/           ← read-only during coding tasks
examples/
tests/
go.mod
README.md
```

## Domain Rules

### Status Types

```go
// Workflow run statuses
"pending" | "running" | "success" | "failed" | "canceled"

// Step run statuses
"pending" | "running" | "success" | "failed" | "retrying" | "timeout" | "skipped"
```

### State Machine — Enforce These Transitions

Workflow:
```
pending → running → success
                  → failed
                  → canceled
```

Step:
```
pending → running → success
                  → failed   → retrying → running
                  → timeout  → retrying → running
failed/timeout    → skipped  (when workflow permanently fails)
```

Invalid transitions must return an error, never be silently accepted.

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

### Mock Executor

Config fields parsed from `config_json`:
- `durationMs int` — simulated execution time; must respect context cancellation
- `shouldFailTimes int` — number of leading failures before returning success

### Execution Events

Every state transition produces a persisted event. Required event types:
```
WORKFLOW_STARTED, STEP_STARTED, STEP_SUCCEEDED, STEP_FAILED,
STEP_RETRY_SCHEDULED, STEP_TIMEOUT, WORKFLOW_SUCCEEDED, WORKFLOW_FAILED
```

Always include attempt number in step event messages.

## Database

- `database/sql` + SQLite only. No ORM.
- Use `?` placeholders. Never concatenate user input into SQL strings.
- Run migrations on startup from Go code, not external files.
- Use UUIDs for all primary keys.
- Use a transaction when writing multiple tables atomically.

## Error Handling

- Return `error` as last value. No panics for expected failures.
- Wrap errors: `fmt.Errorf("context: %w", err)`.
- Pass `context.Context` as the first argument to all I/O functions.

## Testing

Tests go in `tests/` or as `_test.go` files.

Required before v0.1 is complete:
```
TestWorkflowSuccessfulExecution
TestStepRetryThenSuccess
TestStepRetryExhausted
TestTimeoutTriggersRetry
TestInvalidStateTransitionRejected
TestExecutionEventsRecorded
```

Use in-memory SQLite (`:memory:`) for repository tests — no file system or network required.

## REST API

```
POST   /api/workflows
GET    /api/workflows
GET    /api/workflows/{workflowId}
POST   /api/workflows/{workflowId}/runs
GET    /api/runs/{runId}
GET    /api/runs/{runId}/events
```

Error responses: `{"error": "message"}` with correct HTTP status codes (400, 404, 409, 500).

## What NOT to Build in v0.1

```
Dashboard (TypeScript/Next.js)
PostgreSQL or Redis
Distributed workers
Shell or HTTP executors
Manual retry API
Authentication
DAG / parallel steps
Docker Compose
SDKs
```

## Version Scope

```
v0.1  ← CURRENT: core engine, mock executor, SQLite, REST API, unit tests
v0.2  Shell + HTTP executors, manual retry API
v0.3  Crash recovery
v0.4  TypeScript dashboard
v0.5  Worker polling model
v0.6  SDKs and demo apps
v1.0  Polish and stable release
```
