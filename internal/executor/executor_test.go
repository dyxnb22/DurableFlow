package executor

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/diaoyuxuan/durableflow/internal/model"
)

func step(stepType model.StepType, config string) model.WorkflowStep {
	return model.WorkflowStep{
		Name:           "test-step",
		Type:           stepType,
		TimeoutSeconds: 5,
		MaxAttempts:    1,
		ConfigJSON:     config,
	}
}

// --- Registry ---

func TestRegistryDispatchesCorrectExecutor(t *testing.T) {
	reg := NewRegistry()
	reg.Register("mock", NewMockExecutor())

	s := step(model.StepTypeMock, `{"durationMs":0,"shouldFailTimes":0}`)
	result := reg.Execute(context.Background(), s, 1)
	if !result.Success {
		t.Errorf("expected success, got error: %s", result.Error)
	}
}

func TestRegistryUnknownTypeReturnsError(t *testing.T) {
	reg := NewRegistry()
	s := step("unknown-type", `{}`)
	result := reg.Execute(context.Background(), s, 1)
	if result.Success {
		t.Error("expected failure for unknown step type")
	}
	if result.Error == "" {
		t.Error("expected non-empty error message")
	}
}

// --- Shell Executor ---

func TestShellExecutorSuccess(t *testing.T) {
	exec := NewShellExecutor()
	s := step(model.StepTypeShell, `{"command":"echo hello"}`)
	result := exec.Execute(context.Background(), s, 1)
	if !result.Success {
		t.Errorf("expected success, got: %s", result.Error)
	}
	if result.Output == "" {
		t.Error("expected non-empty output")
	}
}

func TestShellExecutorFailure(t *testing.T) {
	exec := NewShellExecutor()
	s := step(model.StepTypeShell, `{"command":"exit 1"}`)
	result := exec.Execute(context.Background(), s, 1)
	if result.Success {
		t.Error("expected failure for non-zero exit")
	}
}

func TestShellExecutorTimeout(t *testing.T) {
	exec := NewShellExecutor()
	s := step(model.StepTypeShell, `{"command":"sleep 10"}`)
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	result := exec.Execute(ctx, s, 1)
	if result.Success {
		t.Error("expected timeout failure")
	}
}

func TestShellExecutorMissingCommand(t *testing.T) {
	exec := NewShellExecutor()
	s := step(model.StepTypeShell, `{"command":""}`)
	result := exec.Execute(context.Background(), s, 1)
	if result.Success {
		t.Error("expected error for empty command")
	}
}

// --- HTTP Executor ---

func TestHTTPExecutorSuccess(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	exec := NewHTTPExecutor()
	s := step(model.StepTypeHTTP, `{"method":"GET","url":"`+srv.URL+`","expectedStatus":200}`)
	result := exec.Execute(context.Background(), s, 1)
	if !result.Success {
		t.Errorf("expected success, got: %s", result.Error)
	}
	if result.Output == "" {
		t.Error("expected non-empty response body")
	}
}

func TestHTTPExecutorUnexpectedStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	exec := NewHTTPExecutor()
	s := step(model.StepTypeHTTP, `{"method":"GET","url":"`+srv.URL+`","expectedStatus":200}`)
	result := exec.Execute(context.Background(), s, 1)
	if result.Success {
		t.Error("expected failure for unexpected status code")
	}
}

func TestHTTPExecutorTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(5 * time.Second)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	exec := NewHTTPExecutor()
	s := step(model.StepTypeHTTP, `{"method":"GET","url":"`+srv.URL+`"}`)
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	result := exec.Execute(ctx, s, 1)
	if result.Success {
		t.Error("expected timeout failure")
	}
}

func TestHTTPExecutorMissingURL(t *testing.T) {
	exec := NewHTTPExecutor()
	s := step(model.StepTypeHTTP, `{"method":"GET"}`)
	result := exec.Execute(context.Background(), s, 1)
	if result.Success {
		t.Error("expected error for missing URL")
	}
}

func TestHTTPExecutorPostWithBody(t *testing.T) {
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotBody = make([]byte, r.ContentLength)
		r.Body.Read(gotBody)
		w.WriteHeader(http.StatusCreated)
	}))
	defer srv.Close()

	exec := NewHTTPExecutor()
	s := step(model.StepTypeHTTP, `{"method":"POST","url":"`+srv.URL+`","body":"{\"key\":\"val\"}","expectedStatus":201}`)
	result := exec.Execute(context.Background(), s, 1)
	if !result.Success {
		t.Errorf("expected success, got: %s", result.Error)
	}
}

// --- Manual Retry (via API, tested at handler level in integration) ---
// RetryRun API test is in internal/api package.
