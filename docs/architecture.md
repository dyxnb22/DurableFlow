# DurableFlow Architecture

## System Overview

```
┌─────────────────────────────────────────────────────────────────┐
│                        Client / Dashboard                        │
│                      (Next.js · localhost:3000)                  │
└─────────────────────────┬───────────────────────────────────────┘
                          │  REST API (JSON over HTTP)
                          ▼
┌─────────────────────────────────────────────────────────────────┐
│                    DurableFlow Server :8080                       │
│                                                                   │
│   ┌──────────────────────────────────────────────────────────┐   │
│   │                     API Layer (chi)                       │   │
│   │  POST /api/workflows       GET  /api/runs/{id}           │   │
│   │  GET  /api/workflows       GET  /api/runs/{id}/events    │   │
│   │  POST /api/workflows/{id}/runs                           │   │
│   │  POST /api/runs/{id}/retry                               │   │
│   │  POST /api/workers/poll    POST /api/tasks/{id}/complete │   │
│   │  POST /api/tasks/{id}/heartbeat  POST /api/tasks/{id}/fail│  │
│   └──────────────────────────┬───────────────────────────────┘   │
│                              │                                    │
│   ┌───────────────┐   ┌──────▼──────────────────────────────┐   │
│   │   Scheduler   │   │          Workflow Engine             │   │
│   │               │──▶│                                      │   │
│   │ TriggerRun()  │   │  ┌─────────────┐ ┌───────────────┐  │   │
│   │ (goroutine)   │   │  │ StateMachine│ │  RetryPolicy  │  │   │
│   └───────────────┘   │  └─────────────┘ └───────────────┘  │   │
│                        │                                      │   │
│   ┌───────────────┐   │  ┌──────────────────────────────┐   │   │
│   │RecoveryScanner│   │  │         Executors            │   │   │
│   │               │   │  │  MockExecutor                │   │   │
│   │ on startup:   │   │  │  ShellExecutor  (os/exec)    │   │   │
│   │ detect stale  │   │  │  HTTPExecutor   (net/http)   │   │   │
│   │ runs, re-run  │   │  │  Registry       (dispatch)   │   │   │
│   └───────────────┘   │  └──────────────────────────────┘   │   │
│                        └──────────────────────┬──────────────┘   │
│   ┌───────────────┐                           │                   │
│   │TaskReclaimer  │   ┌───────────────────────▼──────────────┐   │
│   │               │   │          Storage Layer                │   │
│   │ every 10s:    │   │                                       │   │
│   │ reset expired │   │  WorkflowRepository  RunRepository   │   │
│   │ task leases   │   │  TaskRepository                      │   │
│   └───────────────┘   │                                       │   │
│                        │  ┌─────────────────────────────────┐ │   │
│                        │  │       SQLite Database           │ │   │
│                        │  │  workflows      workflow_steps  │ │   │
│                        │  │  workflow_runs  step_runs       │ │   │
│                        │  │  execution_events  tasks        │ │   │
│                        │  └─────────────────────────────────┘ │   │
│                        └───────────────────────────────────────┘   │
└─────────────────────────────────────────────────────────────────┘
                          │  Worker Polling API
                          ▼
┌─────────────────────────────────────────────────────────────────┐
│               External Workers (optional, v0.5+)                 │
│                                                                   │
│   demo-worker polls POST /api/workers/poll every 2s              │
│   Claims tasks → executes (mock/shell/http) → reports result     │
│   Sends heartbeat every 10s to extend 30s lease                  │
└─────────────────────────────────────────────────────────────────┘
```

## Data Flow: Workflow Execution

```
Client                 API             Scheduler         Engine           DB
  │                     │                  │                │              │
  │  POST /workflows    │                  │                │              │
  │────────────────────▶│                  │                │              │
  │  POST /runs         │                  │                │              │
  │────────────────────▶│                  │                │              │
  │                     │  TriggerRun()    │                │              │
  │                     │─────────────────▶│                │              │
  │  201 {run_id}       │                  │  Run() goroutine              │
  │◀────────────────────│                  │───────────────▶│              │
  │                     │                  │                │  UPDATE run  │
  │                     │                  │                │  status=running
  │                     │                  │                │─────────────▶│
  │                     │                  │  for each step:               │
  │                     │                  │                │  execute     │
  │                     │                  │                │  retry if needed
  │                     │                  │                │  write events│
  │                     │                  │                │─────────────▶│
  │                     │                  │                │  UPDATE run  │
  │                     │                  │                │  status=success
  │                     │                  │                │─────────────▶│
  │  GET /runs/{id}     │                  │                │              │
  │────────────────────▶│                  │                │              │
  │  {status:success}   │                  │                │              │
  │◀────────────────────│                  │                │              │
```

## Step State Machine

```
                ┌─────────┐
                │ pending │
                └────┬────┘
                     │
                     ▼
                ┌─────────┐
          ┌────▶│ running │────────┐
          │     └────┬────┘        │
          │          │             │
          │       success       failed / timeout
          │          │             │
          │          ▼             ▼
          │     ┌─────────┐   ┌──────────┐
          │     │ success │   │  failed  │──────────────────┐
          │     └─────────┘   │ timeout  │                  │
          │                   └────┬─────┘                  │
          │              can retry │                         │ cannot retry
          │                        ▼                        │
          │                  ┌──────────┐                   ▼
          └──────────────────│ retrying │              ┌─────────┐
                             └──────────┘              │ skipped │
                                                       └─────────┘
                                              (remaining steps when
                                               workflow fails)
```

## Module Dependencies

```
cmd/durableflow-server  →  api, engine, executor, scheduler, storage
cmd/demo-worker         →  executor
demos/*                 →  sdk
sdk                     →  (net/http only, no internal deps)
internal/api            →  engine, model, storage
internal/engine         →  executor, model, storage
internal/executor       →  model
internal/scheduler      →  engine
internal/storage        →  model
internal/model          →  (no internal deps — leaf package)
```

## Versioned Feature Map

| Feature                  | Version |
|--------------------------|---------|
| Core engine + SQLite     | v0.1    |
| Shell + HTTP executors   | v0.2    |
| Manual retry API         | v0.2    |
| Crash recovery           | v0.3    |
| TypeScript dashboard     | v0.4    |
| Worker polling model     | v0.5    |
| Task lease + heartbeat   | v0.5    |
| Go SDK                   | v0.6    |
| Demo applications        | v0.6    |
| Docker Compose           | v1.0    |
