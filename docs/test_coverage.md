# DurableFlow Test Coverage

## Summary

| Package                     | Coverage | Status |
|-----------------------------|----------|--------|
| `internal/engine`           | 85.2%    | ✅     |
| `internal/executor`         | 86.7%    | ✅     |
| `internal/storage`          | 81.8%    | ✅     |
| `sdk`                       | 74.5%    | ✅     |
| `internal/api`              | —        | HTTP integration tested manually |
| `internal/model`            | —        | Pure types, no logic |
| `internal/scheduler`        | —        | Thin goroutine wrapper |

## Test Count: 54 tests across 4 packages

## Running Tests

```bash
# All tests
go test ./... -count=1 -timeout 90s

# With coverage
go test ./internal/... ./sdk/... -count=1 -coverprofile=coverage.out
go tool cover -html=coverage.out -o coverage.html
```

## Coverage Notes

- **engine**: State machine, retry policy, workflow execution loop,
  crash recovery, and task mode are all covered.
  The uncovered lines are log-only error paths in `emit()`.

- **executor**: Shell, HTTP, mock, and registry are all covered.
  Uncovered lines are error-path branches (bad JSON, build-request errors)
  that require simulated network failures.

- **storage**: Repository CRUD operations for all five tables are covered.
  `OpenDB` (tested via migration in each test's openTestDB helper) and
  a few scanner rows are the remaining gaps.

- **sdk**: Client methods, WaitForRun polling, timeout, and error
  propagation are covered. Uncovered: the `do()` decode-error path.
