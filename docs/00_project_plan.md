# DurableFlow Project Plan

## 1. Project Background

DurableFlow is a lightweight durable workflow orchestration engine.

The project is designed for backend infrastructure learning and resume building. It focuses on reliable execution of multi-step workflows, persistent state management, retry policies, timeout handling, execution history, and later distributed worker execution.

The project is not intended to be a business CRUD system, AI application, or agent framework. It is a backend infrastructure project that demonstrates system design and engineering depth.

## 2. Problem Statement

Many backend operations are naturally multi-step workflows.

Examples:

```text
Order processing:
create_order -> deduct_stock -> charge_payment -> send_email

Data import:
download_file -> validate_file -> parse_data -> write_database -> notify_user

Account registration:
create_user -> send_verification_email -> initialize_profile -> write_audit_log
```

In normal code, these steps are often executed directly inside one service method. This approach becomes fragile when:

-   A step fails halfway.
-   A service crashes during execution.
-   A step times out.
-   A failed step needs retry.
-   The system needs to know what happened historically.
-   Developers need to manually inspect or retry failed runs.

DurableFlow solves this by treating the workflow as a persistent execution model.

## 3. Project Goal

The goal is to build a small but realistic workflow engine with the following capabilities:

```text
Workflow definition
Persistent workflow run state
Ordered step execution
Step-level state machine
Retry policy
Timeout handling
Execution event history
REST APIs
Testable engine logic
```

The first version should be simple enough for solo development, but designed in a way that can evolve into a more complete workflow orchestration platform.

## 4. Non-Goals

The MVP should not include:

```text
AI features
Agent behavior
Complex DAG workflow
Distributed worker cluster
Kubernetes deployment
Authentication system
Multi-tenant namespace
Complex frontend dashboard
Message queue dependency
```

These features can be considered later, but they should not block the first version.

## 5. Target Users

The project is mainly designed for:

```text
Backend developers
Platform engineering learners
Students preparing backend resumes
Developers who want to understand workflow engines
Developers who want to learn Go infrastructure projects
```

## 6. Core Concepts

### Workflow

A workflow is a reusable definition of a process.

Example:

```text
order-processing
```

It contains multiple ordered steps.

### Step

A step is one executable unit inside a workflow.

Example:

```text
create_order
deduct_stock
send_email
```

Each step has execution settings:

```text
type
timeoutSeconds
maxAttempts
backoffSeconds
config
```

### Workflow Run

A workflow run is one execution instance of a workflow.

For example, `order-processing` may run many times:

```text
run_001
run_002
run_003
```

Each run has its own status and history.

### Step Run

A step run is the execution record of one step inside a workflow run.

It records:

```text
status
attempt
startedAt
finishedAt
errorMessage
output
```

### Execution Event

An execution event records what happened during workflow execution.

Example events:

```text
WORKFLOW_STARTED
STEP_STARTED
STEP_SUCCEEDED
STEP_FAILED
STEP_RETRY_SCHEDULED
STEP_TIMEOUT
WORKFLOW_SUCCEEDED
WORKFLOW_FAILED
```

## 7. MVP Features

### 7.1 Workflow Management

The system should support:

```text
Create workflow
List workflows
Read workflow detail
Store workflow steps
Validate workflow definition
```

### 7.2 Workflow Run Management

The system should support:

```text
Start workflow run
Get workflow run status
Get step run status
Get execution history
```

### 7.3 Ordered Step Execution

The MVP should execute steps in order.

Example:

```text
step_1 success -> step_2 success -> step_3 success -> workflow success
```

If a step fails and cannot be retried:

```text
step_1 success -> step_2 failed -> workflow failed
```

### 7.4 Retry Policy

Each step should support:

```text
maxAttempts
backoffSeconds
```

Example:

```text
attempt 1 failed
attempt 2 failed
attempt 3 success
```

If all attempts fail, the step and workflow should be marked as failed.

### 7.5 Timeout Handling

Each step should support:

```text
timeoutSeconds
```

If execution exceeds the timeout, the step is marked as `timeout`. It is then retried if attempts remain, or marked `failed` if all attempts are exhausted. All subsequent pending steps are marked `skipped` when the workflow fails.

### 7.6 Execution History

Every important transition should be recorded as an event.

This makes the system observable and easier to debug.

## 8. Data Model

### workflows

```text
id
name
description
created_at
updated_at
```

### workflow_steps

```text
id
workflow_id
name
step_order
type
timeout_seconds
max_attempts
backoff_seconds
config_json
created_at
updated_at
```

### workflow_runs

```text
id
workflow_id
status
current_step_index    (integer, 0-based index into workflow_steps order)
started_at
finished_at
error_message
created_at
updated_at
```

### step_runs

```text
id
workflow_run_id
step_id
status
attempt
started_at
finished_at
error_message
output
created_at
updated_at
```

### execution_events

```text
id
workflow_run_id
step_run_id
event_type
message
created_at
```

## 9. Architecture

The backend should be split into clear modules.

```text
api
model
storage
engine
executor
scheduler
```

### api

Handles HTTP requests and responses.

### model

Defines core domain objects.

### storage

Handles SQLite connection, migrations, and repositories.

### engine

Contains workflow execution logic, state transitions, retry decisions, and timeout handling.

### executor

Executes step logic.

Phase 1 only needs a mock executor.

### scheduler

In Phase 1, this can be simple. It can trigger execution when a workflow run starts.

Later, it can be extended to scan pending tasks and support worker polling.

## 10. API Design

### Create Workflow

```http
POST /api/workflows
```

Request:

```json
{
  "name": "order-processing",
  "description": "Demo workflow",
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
    }
  ]
}
```

### List Workflows

```http
GET /api/workflows
```

### Start Workflow Run

```http
POST /api/workflows/{workflowId}/runs
```

### Get Workflow Run

```http
GET /api/runs/{runId}
```

### Get Execution Events

```http
GET /api/runs/{runId}/events
```

## 11. Testing Plan

The MVP should include tests for:

```text
Successful workflow execution
Step retry success
Step retry exhausted failure
Timeout behavior
Workflow failed after step failure
Execution event recording
State transition validation
```

## 12. Resume Value

DurableFlow can be written on a resume as:

```text
Built a lightweight durable workflow orchestration engine in Go with persistent state machines, retry policies, timeout handling, execution history, SQLite persistence, and REST APIs.
```

It demonstrates:

```text
Backend architecture
State machine design
Reliability engineering
Data modeling
Testing
Go concurrency basics
API design
System design thinking
```

## 13. Expected Final Outcome

The final MVP should allow a user to:

```text
1. Create a workflow.
2. Start a workflow run.
3. Watch the workflow execute steps in order.
4. See failed steps retry automatically.
5. Query the final workflow status.
6. Inspect execution history.
7. Run tests to verify retry and state transition behavior.
```

The project should be simple, stable, and extensible.