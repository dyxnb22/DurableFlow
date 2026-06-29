# DurableFlow Roadmap and Implementation Steps

## Roadmap Overview

DurableFlow should be developed in small, stable versions.

The main idea is:

```text
v0.1: Build the core workflow engine.
v0.2: Add more realistic executors.
v0.3: Improve reliability and crash recovery.
v0.4: Add dashboard.
v0.5: Add worker model.
v1.0: Polish into a complete resume-ready infrastructure project.
```

## Version Roadmap

## v0.1 — Single-Node Workflow Engine

Goal:

Build the smallest usable durable workflow engine.

Scope:

```text
Go backend
SQLite persistence
Workflow definition
Ordered step execution
Workflow run state
Step run state
Retry policy
Timeout handling
Execution history
REST API
Mock executor
Unit tests
```

Do not include:

```text
Dashboard
Distributed workers
DAG
Authentication
Message queue
Real shell execution
Real HTTP calls
```

Completion criteria:

```text
A workflow can be created.
A workflow run can be started.
Steps execute in order.
Failed steps retry.
Timed-out steps are handled.
Execution events are recorded.
Run status can be queried through API.
Tests cover core state transitions.
```

## v0.2 — Shell and HTTP Executors

Goal:

Make workflow steps more realistic.

Scope:

```text
Shell executor
HTTP executor
Executor abstraction cleanup
Manual retry API
Step output recording
Better error messages
Example workflows
```

Example step types:

```text
mock
shell
http
```

Shell step example:

```json
{
  "name": "run_tests",
  "type": "shell",
  "timeoutSeconds": 30,
  "maxAttempts": 2,
  "backoffSeconds": 5,
  "config": {
    "command": "go test ./..."
  }
}
```

HTTP step example:

```json
{
  "name": "notify_service",
  "type": "http",
  "timeoutSeconds": 10,
  "maxAttempts": 3,
  "backoffSeconds": 2,
  "config": {
    "method": "POST",
    "url": "http://localhost:8080/mock/notify"
  }
}
```

## v0.3 — Crash Recovery

Goal:

Make the engine more durable.

Scope:

```text
Startup recovery scanner
Recover running workflow runs
Detect stale running steps
Mark stale steps as timeout
Retry recoverable steps
Record recovery events
Add tests for recovery behavior
```

Recovery example:

```text
Before crash:
create_order success
send_email running

After restart:
send_email timeout
send_email retrying
send_email running
```

This is one of the strongest resume points.

## v0.4 — TypeScript Dashboard

Goal:

Add product completeness and visual observability.

Tech stack:

```text
Next.js
TypeScript
Tailwind CSS
```

Pages:

```text
/workflows
/runs
/runs/:id
```

Dashboard features:

```text
Workflow list
Run list
Run detail
Step timeline
Execution events
Failure reason display
Manual retry button
```

## v0.5 — Worker Polling Model

Goal:

Move from built-in execution to worker-based task execution.

Scope:

```text
Task table
Worker registration
Worker polling API
Task lease
Worker heartbeat
Task result reporting
Retry after worker failure
```

Architecture:

```text
DurableFlow Server
        ↓
Task Queue Table
        ↓
Worker Polling
        ↓
Worker Execution
        ↓
Result Reporting
```

Important concepts:

```text
task lease
heartbeat
worker timeout
at-least-once execution
idempotency notes
```

## v0.6 — SDK and Demo Applications

Goal:

Make the project easier to demonstrate.

Scope:

```text
Go SDK
Java SDK optional
TypeScript SDK optional
Order processing demo
Data import demo
Notification workflow demo
README demo guide
```

## v1.0 — Resume-Ready Release

Goal:

Polish the project into a complete portfolio project.

Scope:

```text
Stable API
Clean documentation
Architecture diagrams
Demo screenshots
Test coverage
Docker Compose
Release notes
Resume bullet points
```

## Implementation Steps for v0.1

## Step 1 — Initialize Project

Create project structure:

```text
durableflow/
├── cmd/durableflow-server/
├── internal/api/
├── internal/model/
├── internal/storage/
├── internal/engine/
├── internal/executor/
├── internal/scheduler/
├── docs/
├── examples/
└── README.md
```

Initialize Go module:

```bash
go mod init github.com/yourname/durableflow
```

Add basic dependencies:

```text
HTTP router
SQLite driver
Testing utilities
```

Recommended options:

```text
net/http for simple MVP
chi if a lightweight router is preferred
modernc.org/sqlite or mattn/go-sqlite3 for SQLite
```

## Step 2 — Define Domain Models

Create core models:

```text
Workflow
WorkflowStep
WorkflowRun
StepRun
ExecutionEvent
```

Define status constants:

```text
WorkflowStatusPending
WorkflowStatusRunning
WorkflowStatusSuccess
WorkflowStatusFailed
WorkflowStatusCanceled
```

Define step status constants:

```text
StepStatusPending
StepStatusRunning
StepStatusSuccess
StepStatusFailed
StepStatusRetrying
StepStatusSkipped
StepStatusTimeout
```

## Step 3 — Add SQLite Storage

Create database initialization:

```text
Open database
Run migrations
Create tables
```

Create repositories:

```text
WorkflowRepository
RunRepository
EventRepository
```

Required operations:

```text
CreateWorkflow
ListWorkflows
GetWorkflow
CreateWorkflowRun
GetWorkflowRun
UpdateWorkflowRunStatus
CreateStepRun
UpdateStepRunStatus
AppendExecutionEvent
ListExecutionEvents
```

## Step 4 — Implement State Machine

Create state transition logic.

Workflow transitions:

```text
pending -> running
running -> success
running -> failed
running -> canceled
```

Step transitions:

```text
pending -> running
running -> success
running -> failed
running -> timeout
failed -> retrying
timeout -> retrying
retrying -> running
failed -> skipped      (when workflow fails, remaining pending steps are marked skipped)
timeout -> skipped     (same as above)
```

Timeout handling rule:

```text
If step times out and attempt < maxAttempts:
    mark timeout -> retrying -> running (retry)
If step times out and attempt >= maxAttempts:
    mark timeout -> failed -> workflow failed
    mark all remaining pending steps as skipped
```

Add validation so invalid transitions are rejected.

Example invalid transitions:

```text
success -> running
failed -> success
canceled -> running
skipped -> running
```

## Step 5 — Implement Retry Policy

Create retry policy model:

```text
maxAttempts
backoffSeconds
```

Implement decision logic:

```text
CanRetry(attempt, maxAttempts) bool
NextBackoff(backoffSeconds) duration
```

Behavior:

```text
If step fails and attempt < maxAttempts:
    mark retrying
    wait backoff
    run again

If step fails and attempt >= maxAttempts:
    mark failed
    mark workflow failed
```

## Step 6 — Implement Mock Executor

Create executor interface and result type:

```go
type ExecutionResult struct {
    Success bool
    Output  string
    Error   string
}

type Executor interface {
    Execute(ctx context.Context, step WorkflowStep, attempt int) ExecutionResult
}
```

Create mock executor behavior:

```text
durationMs
shouldFailTimes
output
```

Example:

```json
{
  "durationMs": 500,
  "shouldFailTimes": 2
}
```

Expected behavior:

```text
attempt 1 failed
attempt 2 failed
attempt 3 success
```

## Step 7 — Implement Workflow Engine

The engine should handle:

```text
Start workflow run
Load workflow steps
Create step runs
Execute steps in order
Apply retry policy
Apply timeout
Record events
Update run status
```

Core loop:

```text
mark workflow running
for each step:
    execute step with retry
    if step success:
        continue
    if step failed permanently:
        mark workflow failed
        stop
mark workflow success
```

## Step 8 — Add REST API

Implement handlers:

```text
POST /api/workflows
GET /api/workflows
POST /api/workflows/{id}/runs
GET /api/runs/{id}
GET /api/runs/{id}/events
```

Keep response format simple and consistent.

Example run response:

```json
{
  "id": "run_001",
  "workflowId": "workflow_001",
  "status": "success",
  "startedAt": "2026-06-29T10:00:00Z",
  "finishedAt": "2026-06-29T10:00:05Z",
  "steps": [
    {
      "name": "create_order",
      "status": "success",
      "attempt": 1
    },
    {
      "name": "send_email",
      "status": "success",
      "attempt": 3
    }
  ]
}
```

## Step 9 — Add Tests

Minimum tests:

```text
Test successful workflow execution
Test step retry then success
Test retry exhausted causes workflow failure
Test timeout causes retry
Test execution events are recorded
Test invalid state transition is rejected
```

Testing priority:

```text
engine tests first
state machine tests second
repository tests third
API tests last
```

## Step 10 — Add Example Workflow

Create:

```text
examples/order_processing.json
```

Example should demonstrate:

```text
multiple steps
retry behavior
final success
execution history
```

## Step 11 — Add README Usage Guide

README should include:

```text
Project description
Feature list
Architecture overview
API examples
Local run instructions
Example workflow
Roadmap
Resume bullet points
```

## Step 12 — Final v0.1 Checklist

Before tagging v0.1, verify:

```text
go test ./... passes
server starts locally
workflow can be created
workflow run can be started
retry behavior works
timeout behavior works
events can be queried
README is accurate
docs are updated
example workflow works
```

## Suggested Claude Code Prompt for v0.1

```text
Implement DurableFlow v0.1 based on the existing README and docs.

Hard constraints:
- Go backend only.
- SQLite persistence.
- No AI.
- No agent behavior.
- No dashboard yet.
- No distributed worker yet.
- Keep implementation small, clean, and testable.

Implement:
1. Domain models.
2. SQLite storage and migrations.
3. Workflow and step repositories.
4. Workflow state machine.
5. Retry policy.
6. Timeout handling.
7. Mock executor.
8. Workflow engine.
9. REST APIs.
10. Execution events.
11. Unit tests.
12. Example workflow.

Before coding:
- List files to create.
- Explain implementation order.
- Then implement in small patches.

After coding:
- Run go test ./...
- Summarize implemented features.
- List remaining TODOs for v0.2.
```

---

## Implementation Steps for v0.2

## v0.2 Goal

Make workflow steps executable with real shell commands and real HTTP calls.
Add a manual retry API so operators can re-run failed workflows.

## v0.2 Step 1 — Add ExecutorRegistry

The engine currently accepts a single `executor.Executor`.
Replace it with a registry that dispatches by step type.

Create `internal/executor/registry.go`:

```go
type Registry struct {
    executors map[string]Executor
}

func NewRegistry() *Registry {
    return &Registry{executors: make(map[string]Executor)}
}

func (r *Registry) Register(stepType string, exec Executor) {
    r.executors[stepType] = exec
}

func (r *Registry) Execute(ctx context.Context, step model.WorkflowStep, attempt int) ExecutionResult {
    exec, ok := r.executors[string(step.Type)]
    if !ok {
        return ExecutionResult{Error: fmt.Sprintf("no executor registered for step type: %s", step.Type)}
    }
    return exec.Execute(ctx, step, attempt)
}
```

`Registry` implements the `Executor` interface.
Wire it in `main.go`:

```go
registry := executor.NewRegistry()
registry.Register("mock", executor.NewMockExecutor())
registry.Register("shell", executor.NewShellExecutor())
registry.Register("http", executor.NewHTTPExecutor())
eng := engine.NewWorkflowEngine(wfRepo, runRepo, registry)
```

No changes to the engine itself.

## v0.2 Step 2 — Implement Shell Executor

Create `internal/executor/shell_executor.go`.

Config fields parsed from `config_json`:

```json
{
  "command": "go test ./..."
}
```

Behavior:

```text
Parse command string using shell splitting (split on spaces, or use sh -c).
Run with exec.CommandContext(ctx, "sh", "-c", command).
Capture combined stdout+stderr as Output.
Non-zero exit code = failure.
Context cancellation = timeout.
```

Implementation notes:

```text
Use os/exec package.
Set cmd.Dir to a working directory if provided in config.
Capture output with cmd.CombinedOutput() or pipe stdout/stderr separately.
Return error message = stderr on failure.
```

Add step type constant:

```go
StepTypeShell StepType = "shell"
```

## v0.2 Step 3 — Implement HTTP Executor

Create `internal/executor/http_executor.go`.

Config fields:

```json
{
  "method": "POST",
  "url": "http://localhost:8080/hook/notify",
  "body": "{\"key\": \"value\"}",
  "expectedStatus": 200
}
```

Behavior:

```text
Build http.Request with method, url, and optional body.
Send request using http.Client with context (respects timeout).
If response status == expectedStatus (default 200): success.
If response status != expectedStatus: failure, include status code in error.
Capture response body as Output (truncated to 4KB).
```

Implementation notes:

```text
Use net/http package only.
Set Content-Type: application/json when body is provided.
Do not follow redirects if status is not 2xx.
```

Add step type constant:

```go
StepTypeHTTP StepType = "http"
```

## v0.2 Step 4 — Manual Retry API

Add endpoint:

```http
POST /api/runs/{runId}/retry
```

Behavior:

```text
1. Load the existing run. If not found, return 404.
2. If run.Status != "failed", return 409 with message "run is not in failed state".
3. Create a new WorkflowRun with the same WorkflowID and status=pending.
4. Trigger the new run via scheduler.
5. Return {"id": "<new-run-id>", "status": "pending"}.
```

This creates a fresh run rather than modifying the failed one.
The failed run is preserved for historical reference.

Register in `run_handler.go`:

```go
r.Post("/api/runs/{runId}/retry", h.retryRun)
```

## v0.2 Step 5 — Add Example Workflows

Create `examples/data_import.json`:

```json
{
  "name": "data-import",
  "steps": [
    {
      "name": "download_file",
      "type": "shell",
      "timeoutSeconds": 30,
      "maxAttempts": 2,
      "backoffSeconds": 5,
      "config": { "command": "curl -o /tmp/data.csv https://example.com/data.csv" }
    },
    {
      "name": "validate_file",
      "type": "shell",
      "config": { "command": "wc -l /tmp/data.csv" }
    },
    {
      "name": "notify_completion",
      "type": "http",
      "timeoutSeconds": 10,
      "maxAttempts": 3,
      "backoffSeconds": 2,
      "config": {
        "method": "POST",
        "url": "http://localhost:9000/webhook/done",
        "expectedStatus": 200
      }
    }
  ]
}
```

## v0.2 Step 6 — Add Tests for New Executors

Tests to add in `tests/`:

```text
TestShellExecutorSuccess          — command exits 0
TestShellExecutorFailure          — command exits non-zero
TestShellExecutorTimeout          — command exceeds context deadline
TestHTTPExecutorSuccess           — server returns expected status
TestHTTPExecutorUnexpectedStatus  — server returns unexpected status
TestHTTPExecutorTimeout           — server hangs past deadline
TestRegistryUnknownType           — returns error for unregistered type
TestManualRetryCreatesNewRun      — POST /runs/{id}/retry returns new run ID
TestManualRetryRejectsNonFailed   — POST /runs/{id}/retry on running run returns 409
```

For HTTP executor tests, use `httptest.NewServer` to spin up a local test server.

## v0.2 Step 7 — Final v0.2 Checklist

```text
go test ./... passes
shell executor executes real commands
http executor calls real endpoints
unknown step type returns clear error
manual retry creates a new run
manual retry on non-failed run returns 409
examples/data_import.json works
existing mock executor behavior unchanged
```

## Suggested Claude Code Prompt for v0.2

```text
Implement DurableFlow v0.2 based on the existing codebase and docs/01_roadmap_and_implementation_steps.md.

The v0.1 engine, storage, and API are already implemented.

Hard constraints:
- Do not modify the engine's core execution loop.
- Do not modify the state machine or retry policy.
- Do not touch the DB schema.
- The Registry must implement the Executor interface so the engine requires no changes.

Implement:
1. ExecutorRegistry in internal/executor/registry.go.
2. ShellExecutor in internal/executor/shell_executor.go.
3. HTTPExecutor in internal/executor/http_executor.go.
4. Manual retry API endpoint in internal/api/run_handler.go.
5. Wire new executors in cmd/main.go.
6. Tests for all new executors and the retry endpoint.
7. Example workflow examples/data_import.json.

After coding:
- Run go test ./...
- Verify shell executor runs a real command.
- Verify HTTP executor calls a httptest server.
```

---

## Implementation Steps for v0.3

## v0.3 Goal

Make the engine survive server crashes.
On restart, automatically detect and recover stale in-progress runs.

## v0.3 Step 1 — Support Resuming a Partial Run

The current engine always creates all step runs from scratch at the start of `Run()`.
This must change so the engine can resume a run that already has step runs.

Modify `internal/engine/workflow_engine.go`:

```text
At the start of run():
  Load existing step runs for this run via runRepo.ListStepRuns().
  If step runs already exist:
    Skip the "create step runs" block.
    Start the execution loop from run.CurrentStepIndex.
    The step run for the current index may be in state timeout or retrying — treat it as pending.
  If step runs do not exist:
    Create them as before (fresh start).
```

This change also enables the manual retry in v0.2 to eventually support "resume from failure" instead of "create new run" — but that is deferred to v0.3.

## v0.3 Step 2 — Add Recovery Scanner

Create `internal/engine/recovery.go`:

```go
type RecoveryScanner struct {
    runRepo   storage.RunRepository
    scheduler Scheduler
}

func (s *RecoveryScanner) ScanAndRecover(ctx context.Context) error
```

Logic:

```text
1. Query workflow_runs WHERE status = 'running'.
2. For each stale run:
   a. Query step_runs WHERE workflow_run_id = <runID> AND status IN ('running', 'retrying').
   b. For each stale step run:
      - Mark status = 'timeout', error_message = 'recovered after server restart'.
      - Append event: STEP_TIMEOUT with message "recovered_on_restart=true".
   c. Re-trigger the run via scheduler.TriggerRun(runID).
3. Log how many runs were recovered.
```

## v0.3 Step 3 — Add Recovery Event Type

Add to `internal/model/run.go`:

```go
EventStepRecoveredAsTimeout EventType = "STEP_RECOVERED_AS_TIMEOUT"
```

## v0.3 Step 4 — Call Scanner at Startup

In `cmd/durableflow-server/main.go`, after migration and before starting the HTTP server:

```go
scanner := engine.NewRecoveryScanner(runRepo, sched)
if err := scanner.ScanAndRecover(context.Background()); err != nil {
    log.Printf("recovery scan error: %v", err)
}
```

Errors during recovery are logged but must not prevent the server from starting.

## v0.3 Step 5 — Add Tests for Recovery

Tests to add:

```text
TestEngineResumesFromCurrentStepIndex
  — create a run with step_runs where step 0 is success, step 1 is timeout
  — call engine.Run(ctx, runID)
  — verify engine picks up from step 1, not step 0

TestRecoveryScannerMarksStaleStepsAsTimeout
  — insert a workflow_run with status=running and a step_run with status=running
  — call ScanAndRecover
  — verify step_run.status = timeout
  — verify event STEP_RECOVERED_AS_TIMEOUT was written

TestRecoveryScannerRetriggersStalRuns
  — same setup as above
  — verify TriggerRun was called with the correct runID

TestRecoveryDoesNotAffectCompletedRuns
  — insert a workflow_run with status=success
  — call ScanAndRecover
  — verify no changes were made
```

## v0.3 Step 6 — Final v0.3 Checklist

```text
go test ./... passes
engine can resume a partial run from CurrentStepIndex
recovery scanner marks stale running steps as timeout
recovery scanner re-triggers stale runs
completed and failed runs are not touched by scanner
server logs how many runs were recovered on startup
```

## Suggested Claude Code Prompt for v0.3

```text
Implement DurableFlow v0.3 crash recovery based on the existing codebase and docs/01_roadmap_and_implementation_steps.md.

v0.1 and v0.2 are already implemented.

Hard constraints:
- Do not change the DB schema.
- Do not change existing event types except to add STEP_RECOVERED_AS_TIMEOUT.
- Recovery errors must not prevent server startup.
- The engine must resume from CurrentStepIndex, not restart from step 0.

Implement:
1. Modify engine Run() to support resuming partial runs (internal/engine/workflow_engine.go).
2. RecoveryScanner in internal/engine/recovery.go.
3. Call scanner in main.go before HTTP server starts.
4. Tests for resume behavior and recovery scanner.

After coding:
- Run go test ./...
- Simulate crash by manually inserting a "running" run into the DB and verifying recovery on restart.
```

---

## Implementation Steps for v0.4

## v0.4 Goal

Add a TypeScript dashboard to make the project visually demonstrable.
The dashboard reads from the existing REST API — no backend changes required.

## v0.4 Step 1 — Initialize Next.js Project

Create `dashboard/` directory at the project root.

```bash
cd dashboard
npx create-next-app@latest . --typescript --tailwind --app --no-src-dir --import-alias "@/*"
```

Add an API base URL config in `dashboard/.env.local`:

```text
NEXT_PUBLIC_API_URL=http://localhost:8080
```

## v0.4 Step 2 — Create API Client

Create `dashboard/lib/api.ts`:

```typescript
const BASE = process.env.NEXT_PUBLIC_API_URL

export async function listWorkflows(): Promise<Workflow[]>
export async function getWorkflow(id: string): Promise<Workflow>
export async function listRuns(): Promise<Run[]>          // GET /api/runs — add this endpoint in backend
export async function getRun(id: string): Promise<Run>
export async function getEvents(runId: string): Promise<Event[]>
export async function startRun(workflowId: string): Promise<{ id: string }>
export async function retryRun(runId: string): Promise<{ id: string }>
```

Note: `GET /api/runs` does not exist in v0.1. Add it to the backend as part of v0.4:

```http
GET /api/runs?workflowId={id}   (optional filter)
```

## v0.4 Step 3 — Add Run List Endpoint to Backend

Add to `internal/storage/repository.go`:

```go
ListRuns(ctx context.Context, workflowID string) ([]model.WorkflowRun, error)
```

Add to `internal/storage/run_repository.go`:

```go
func (r *SQLiteRunRepository) ListRuns(ctx context.Context, workflowID string) ([]model.WorkflowRun, error)
```

SQL:

```sql
SELECT ... FROM workflow_runs
WHERE (workflow_id = ? OR ? = '')
ORDER BY created_at DESC
LIMIT 100
```

Register in `run_handler.go`:

```go
r.Get("/api/runs", h.listRuns)
```

## v0.4 Step 4 — Build Dashboard Pages

### /workflows page

`dashboard/app/workflows/page.tsx`

```text
Fetch GET /api/workflows on load.
Render a table: name, step count, created date, "Start Run" button.
"Start Run" calls POST /api/workflows/{id}/runs, then redirects to /runs/{newRunId}.
```

### /runs page

`dashboard/app/runs/page.tsx`

```text
Fetch GET /api/runs on load, auto-refresh every 3 seconds.
Render a table: run ID (first 8 chars), workflow name, status badge, started at, duration.
Click a row to navigate to /runs/{runId}.
```

### /runs/[runId] page

`dashboard/app/runs/[runId]/page.tsx`

```text
Fetch GET /api/runs/{runId} and GET /api/runs/{runId}/events.
Auto-refresh every 2 seconds while status is "running" or "pending".
Render:
  - Run metadata: ID, workflow, status, started/finished, error.
  - Step timeline: each step as a row with status badge, attempt count, duration.
  - Event log: scrollable list of all execution events with timestamps.
  - "Retry" button: visible only when status = "failed", calls POST /api/runs/{id}/retry.
```

## v0.4 Step 5 — Build Shared Components

```text
dashboard/components/StatusBadge.tsx
  — color-coded chip: pending=gray, running=blue, success=green, failed=red, skipped=gray, timeout=orange

dashboard/components/StepTimeline.tsx
  — list of steps with status, attempt, duration bar

dashboard/components/EventLog.tsx
  — scrollable list of execution events
```

## v0.4 Step 6 — Handle CORS on Backend

The dashboard runs on `localhost:3000`, the API on `localhost:8080`.
Add CORS middleware to the Go server:

In `cmd/main.go`, use chi middleware or write a simple one:

```go
r.Use(func(next http.Handler) http.Handler {
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        w.Header().Set("Access-Control-Allow-Origin", "*")
        w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
        w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
        if r.Method == http.MethodOptions {
            w.WriteHeader(http.StatusNoContent)
            return
        }
        next.ServeHTTP(w, r)
    })
})
```

## v0.4 Step 7 — Final v0.4 Checklist

```text
Dashboard runs with npm run dev
Workflow list page shows all workflows
Start Run button triggers a run and redirects
Run list shows live status updates via polling
Run detail shows step timeline and event log
Retry button is visible for failed runs and works
Status badges are color-coded correctly
Backend CORS allows localhost:3000
go test ./... still passes (no backend regressions)
```

## Suggested Claude Code Prompt for v0.4

```text
Implement DurableFlow v0.4 TypeScript dashboard based on the existing codebase and docs/01_roadmap_and_implementation_steps.md.

Backend (Go) changes required:
1. Add GET /api/runs endpoint to internal/api/run_handler.go.
2. Add ListRuns to RunRepository interface and SQLiteRunRepository.
3. Add CORS middleware in cmd/main.go.

Frontend (Next.js + TypeScript + Tailwind):
1. Initialize Next.js app in dashboard/.
2. Create API client in dashboard/lib/api.ts.
3. Create /workflows page with workflow list and Start Run button.
4. Create /runs page with run list and auto-refresh.
5. Create /runs/[runId] page with step timeline, event log, and Retry button.
6. Create StatusBadge, StepTimeline, EventLog shared components.

Hard constraints:
- Dashboard only calls existing REST API endpoints.
- No new backend business logic in this version.
- Auto-refresh must stop when run reaches terminal state (success/failed).
- Use Tailwind CSS only, no third-party UI component libraries.
```

---

## Implementation Steps for v0.5

## v0.5 Goal

Move step execution from in-process (built-in executors) to an external worker model.
Workers are separate processes that poll for tasks, execute them, and report results.

## v0.5 Step 1 — Add Tasks Table

Add to `internal/storage/migration.go`:

```sql
CREATE TABLE IF NOT EXISTS tasks (
    id               TEXT PRIMARY KEY,
    workflow_run_id  TEXT NOT NULL REFERENCES workflow_runs(id),
    step_run_id      TEXT NOT NULL REFERENCES step_runs(id),
    step_id          TEXT NOT NULL REFERENCES workflow_steps(id),
    status           TEXT NOT NULL DEFAULT 'pending',
    worker_id        TEXT NOT NULL DEFAULT '',
    lease_expires_at TEXT,
    result_success   INTEGER,
    result_output    TEXT NOT NULL DEFAULT '',
    result_error     TEXT NOT NULL DEFAULT '',
    created_at       TEXT NOT NULL,
    updated_at       TEXT NOT NULL
)
```

Task statuses:

```text
pending   — waiting to be claimed by a worker
claimed   — a worker holds the lease
completed — worker reported success
failed    — worker reported failure
```

Add `TaskRepository` interface to `internal/storage/repository.go`:

```go
type TaskRepository interface {
    CreateTask(ctx context.Context, task model.Task) error
    ClaimTask(ctx context.Context, workerID string, leaseSeconds int) (model.Task, bool, error)
    HeartbeatTask(ctx context.Context, taskID, workerID string, leaseSeconds int) error
    CompleteTask(ctx context.Context, taskID, workerID, output string) error
    FailTask(ctx context.Context, taskID, workerID, errMsg string) error
    GetTask(ctx context.Context, taskID string) (model.Task, error)
    ReclaimStaleTasks(ctx context.Context) (int, error)
}
```

## v0.5 Step 2 — Add Task Model

Add `internal/model/task.go`:

```go
type TaskStatus string

const (
    TaskStatusPending   TaskStatus = "pending"
    TaskStatusClaimed   TaskStatus = "claimed"
    TaskStatusCompleted TaskStatus = "completed"
    TaskStatusFailed    TaskStatus = "failed"
)

type Task struct {
    ID            string
    WorkflowRunID string
    StepRunID     string
    StepID        string
    Status        TaskStatus
    WorkerID      string
    LeaseExpiresAt *time.Time
    ResultSuccess  *bool
    ResultOutput  string
    ResultError   string
    CreatedAt     time.Time
    UpdatedAt     time.Time
}
```

## v0.5 Step 3 — Modify Engine to Create Tasks

Add a `TaskMode` flag to `WorkflowEngine`.
When enabled, instead of calling `exec.Execute()`, the engine:

```text
1. Creates a task record with status=pending.
2. Polls task.Status every 1 second until status IN (completed, failed) or context is cancelled.
3. On completed: treat as ExecutionResult{Success: true, Output: task.ResultOutput}.
4. On failed: treat as ExecutionResult{Success: false, Error: task.ResultError}.
```

This keeps the engine's retry and timeout logic unchanged.

The polling loop respects the step's `timeoutSeconds` via `context.WithTimeout`.

## v0.5 Step 4 — Add Worker API Endpoints

Add `internal/api/worker_handler.go`:

```text
POST /api/workers/poll
  — ClaimTask(workerID from header, lease=30s)
  — If no task available: 204 No Content
  — If task claimed: 200 with task payload including step config

POST /api/tasks/{taskId}/heartbeat
  — HeartbeatTask(taskID, workerID, lease=30s)
  — Extends lease by 30 more seconds
  — 404 if task not found or workerID mismatch

POST /api/tasks/{taskId}/complete
  — Body: { "output": "..." }
  — CompleteTask(taskID, workerID, output)
  — Engine's polling loop detects completed status

POST /api/tasks/{taskId}/fail
  — Body: { "error": "..." }
  — FailTask(taskID, workerID, error)
```

Worker ID must be passed in the `X-Worker-ID` header.

## v0.5 Step 5 — Add Stale Task Reclaimer

Create `internal/engine/task_reclaimer.go`:

```go
func (r *TaskReclaimer) Run(ctx context.Context)
```

Behavior:

```text
Loop every 10 seconds:
  Call taskRepo.ReclaimStaleTasks()
  This resets claimed tasks where lease_expires_at < now() back to pending status.
  Log how many tasks were reclaimed.
```

`ReclaimStaleTasks` SQL:

```sql
UPDATE tasks SET status='pending', worker_id='', lease_expires_at=NULL, updated_at=?
WHERE status='claimed' AND lease_expires_at < ?
```

Start the reclaimer goroutine in `main.go`.

## v0.5 Step 6 — Write a Demo Worker (Go)

Create `cmd/demo-worker/main.go`:

```text
1. Read DURABLEFLOW_API_URL from env (default: http://localhost:8080).
2. Loop:
   a. POST /api/workers/poll with X-Worker-ID header.
   b. If 204: sleep 2s, continue.
   c. If task received:
      - Dispatch to local executor (shell or mock) based on step type.
      - Every 10s, POST /api/tasks/{id}/heartbeat.
      - On success: POST /api/tasks/{id}/complete.
      - On failure: POST /api/tasks/{id}/fail.
```

This demonstrates the worker model end-to-end.

## v0.5 Step 7 — Add Tests

```text
TestTaskClaimGivesExclusiveLease
  — two concurrent workers poll; only one gets the task

TestStaleLeasedTaskIsReclaimed
  — manually set lease_expires_at to the past, call ReclaimStaleTasks
  — verify task returns to pending

TestEngineWaitsForTaskCompletion
  — engine creates a task; simulate a worker completing it; engine marks step success

TestHeartbeatExtendLease
  — claim a task, heartbeat, verify lease_expires_at was extended

TestWorkerIDMismatchRejected
  — wrong worker ID on heartbeat/complete/fail returns 403
```

## v0.5 Step 8 — Final v0.5 Checklist

```text
go test ./... passes
demo-worker polls and processes tasks end-to-end
two workers do not claim the same task simultaneously
stale tasks are automatically reclaimed after lease expiry
worker heartbeat prevents reclaim while worker is active
engine retry and timeout logic works through the task polling path
dashboard shows worker-executed steps correctly (no dashboard changes needed)
```

## Suggested Claude Code Prompt for v0.5

```text
Implement DurableFlow v0.5 worker polling model based on the existing codebase and docs/01_roadmap_and_implementation_steps.md.

v0.1–v0.4 are already implemented.

Hard constraints:
- Do not change the state machine or existing step status values.
- The engine's retry and timeout logic must remain in the engine, not in workers.
- Worker identity is passed via X-Worker-ID header only.
- Task lease must use optimistic locking (UPDATE WHERE status='pending') to ensure exclusive claim.

Implement:
1. Task model in internal/model/task.go.
2. Tasks table migration in internal/storage/migration.go.
3. TaskRepository interface and SQLite implementation.
4. Engine task-mode: create task, poll for result.
5. Worker API endpoints in internal/api/worker_handler.go.
6. TaskReclaimer in internal/engine/task_reclaimer.go.
7. Demo worker in cmd/demo-worker/main.go.
8. Tests for exclusive claim, heartbeat, stale reclaim, and engine polling.

After coding:
- Run go test ./...
- Start server + demo-worker, create and start a workflow run, verify end-to-end.
```

---

## Implementation Steps for v0.6

## v0.6 Goal

Make DurableFlow easy to use from other projects via SDKs.
Ship demo applications that show real use cases.

## v0.6 Step 1 — Go SDK

Create `sdk/go/durableflow/`:

```text
client.go         — DurableFlowClient struct, constructor, HTTP methods
workflow.go       — CreateWorkflow, ListWorkflows, GetWorkflow
run.go            — StartRun, GetRun, WaitForRun, GetEvents, RetryRun
types.go          — SDK-facing types (WorkflowDef, StepDef, RunStatus, etc.)
```

Key SDK methods:

```go
client := durableflow.NewClient("http://localhost:8080")

wf, err := client.CreateWorkflow(ctx, durableflow.WorkflowDef{
    Name: "order-processing",
    Steps: []durableflow.StepDef{...},
})

run, err := client.StartRun(ctx, wf.ID)

// Blocks until terminal state or timeout.
finalRun, err := client.WaitForRun(ctx, run.ID, 60*time.Second)

events, err := client.GetEvents(ctx, run.ID)
```

`WaitForRun` polls `GET /api/runs/{id}` every 1 second until status is `success` or `failed`.

Include a `go.mod` for the SDK as a separate module: `github.com/diaoyuxuan/durableflow/sdk/go`.

## v0.6 Step 2 — TypeScript SDK (Optional)

Create `sdk/typescript/`:

```text
src/client.ts
src/types.ts
src/index.ts
package.json
tsconfig.json
```

Key functions mirror the Go SDK:

```typescript
const client = new DurableFlowClient("http://localhost:8080")
const wf = await client.createWorkflow({ name: "...", steps: [...] })
const run = await client.startRun(wf.id)
const result = await client.waitForRun(run.id, { timeoutMs: 60000 })
```

## v0.6 Step 3 — Demo Applications

Create `demos/` directory with self-contained demo scripts:

### Order Processing Demo

`demos/order_processing/main.go`

```text
Uses Go SDK to:
1. Create the order-processing workflow.
2. Start a run.
3. Wait for completion.
4. Print the full execution event log.
```

### Data Import Demo

`demos/data_import/main.go`

```text
Uses Go SDK with shell steps to:
1. Download a file (curl command).
2. Count lines (wc -l).
3. Send completion webhook (HTTP step).
```

### Notification Workflow Demo

`demos/notification/main.go`

```text
Uses Go SDK with mock steps to simulate:
1. Fetch user preferences.
2. Send push notification.
3. Log audit event.
Demonstrates retry behavior with shouldFailTimes.
```

## v0.6 Step 4 — Update README Demo Guide

Add a "Quick Start" section to `README.md`:

```text
1. Build and start the server.
2. Run a demo.
3. Watch the output.
4. Open the dashboard.
```

Include copy-paste commands for each demo.

## v0.6 Step 5 — Final v0.6 Checklist

```text
Go SDK compiles and all methods work against a running server
WaitForRun returns correct final status
All three demos run end-to-end without errors
TypeScript SDK compiles (if included)
README Quick Start is accurate and reproducible
```

---

## Implementation Steps for v1.0

## v1.0 Goal

Polish the project into a complete portfolio piece ready for resume and public showcase.

## v1.0 Step 1 — Docker Compose

Create `docker-compose.yml` at the project root:

```yaml
services:
  server:
    build:
      context: .
      dockerfile: Dockerfile
    ports:
      - "8080:8080"
    environment:
      - DB_PATH=/data/durableflow.db
      - ADDR=:8080
    volumes:
      - durableflow-data:/data

  dashboard:
    build:
      context: ./dashboard
      dockerfile: Dockerfile
    ports:
      - "3000:3000"
    environment:
      - NEXT_PUBLIC_API_URL=http://localhost:8080
    depends_on:
      - server

volumes:
  durableflow-data:
```

Create `Dockerfile` for the Go server:

```dockerfile
FROM golang:1.21-alpine AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN go build -o durableflow-server ./cmd/durableflow-server

FROM alpine:3.19
WORKDIR /app
COPY --from=builder /app/durableflow-server .
EXPOSE 8080
CMD ["./durableflow-server"]
```

Create `dashboard/Dockerfile`:

```dockerfile
FROM node:20-alpine AS builder
WORKDIR /app
COPY package*.json ./
RUN npm ci
COPY . .
RUN npm run build

FROM node:20-alpine
WORKDIR /app
COPY --from=builder /app/.next/standalone ./
COPY --from=builder /app/.next/static ./.next/static
EXPOSE 3000
CMD ["node", "server.js"]
```

## v1.0 Step 2 — Stable API

Review all API endpoints for consistency:

```text
All IDs returned as strings (UUID).
All timestamps in RFC3339 format.
All error responses: {"error": "message"}.
All list responses: JSON arrays (not {"data": [...]}).
HTTP status codes are correct (201 for create, 204 for no content).
```

No breaking changes are allowed after v1.0.

## v1.0 Step 3 — Architecture Diagram

Create `docs/architecture.md` with an ASCII or Mermaid diagram showing:

```text
[Client / Dashboard]
       ↓ REST API
[DurableFlow Server]
  ├── API Layer (chi router)
  ├── Workflow Engine
  │    ├── State Machine
  │    └── Retry Policy
  ├── Executors (mock, shell, http)
  ├── Scheduler
  └── Storage Layer (SQLite)
       ├── workflows
       ├── workflow_steps
       ├── workflow_runs
       ├── step_runs
       ├── execution_events
       └── tasks (v0.5+)

[External Workers] ← poll tasks via /api/workers/poll
```

## v1.0 Step 4 — Test Coverage Report

Run and include test coverage:

```bash
go test ./... -coverprofile=coverage.out
go tool cover -html=coverage.out -o coverage.html
```

Target: 70%+ coverage on `internal/engine` and `internal/storage`.
Document coverage results in `docs/test_coverage.md`.

## v1.0 Step 5 — Final v1.0 Checklist

```text
docker compose up starts server + dashboard
server is reachable at localhost:8080
dashboard is reachable at localhost:3000
all demos run against the Docker environment
go test ./... passes with 70%+ engine/storage coverage
architecture diagram is accurate
README is complete with Quick Start, API reference, and roadmap
all API responses conform to stable contract
resume bullet points in README are accurate
```

## Suggested Claude Code Prompt for v1.0

```text
Implement DurableFlow v1.0 polish based on the existing codebase.

v0.1–v0.6 are already implemented.

Hard constraints:
- Do not change the DB schema.
- Do not introduce breaking API changes.
- Dockerfile must produce a working image with go build.
- docker compose up must start both services with no manual steps.

Implement:
1. Dockerfile for Go server (multi-stage build).
2. dashboard/Dockerfile for Next.js (standalone output).
3. docker-compose.yml wiring both services.
4. API consistency review — fix any mismatched status codes or response shapes.
5. Architecture diagram in docs/architecture.md (Mermaid format).
6. Test coverage report in docs/test_coverage.md.
7. Final README polish: Quick Start, API reference, demo guide, resume section.

After coding:
- docker compose up --build
- curl http://localhost:8080/api/workflows
- Open http://localhost:3000
- Run all demos.
- Confirm go test ./... passes.
```