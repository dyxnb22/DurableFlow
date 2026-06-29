package sdk

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func newTestServer(t *testing.T, mux *http.ServeMux) (*Client, func()) {
	t.Helper()
	srv := httptest.NewServer(mux)
	return NewClient(srv.URL), srv.Close
}

func TestCreateWorkflow(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/workflows", func(w http.ResponseWriter, r *http.Request) {
		var req WorkflowDef
		json.NewDecoder(r.Body).Decode(&req)
		if req.Name == "" {
			http.Error(w, "name required", 400)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(201)
		json.NewEncoder(w).Encode(Workflow{ID: "wf-1", Name: req.Name, CreatedAt: time.Now()})
	})

	client, stop := newTestServer(t, mux)
	defer stop()

	wf, err := client.CreateWorkflow(context.Background(), WorkflowDef{Name: "test-wf", Steps: []StepDef{}})
	if err != nil {
		t.Fatalf("CreateWorkflow: %v", err)
	}
	if wf.ID != "wf-1" {
		t.Errorf("expected wf-1, got %s", wf.ID)
	}
}

func TestListWorkflows(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/workflows", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode([]Workflow{{ID: "wf-1"}, {ID: "wf-2"}})
	})

	client, stop := newTestServer(t, mux)
	defer stop()

	wfs, err := client.ListWorkflows(context.Background())
	if err != nil {
		t.Fatalf("ListWorkflows: %v", err)
	}
	if len(wfs) != 2 {
		t.Errorf("expected 2 workflows, got %d", len(wfs))
	}
}

func TestStartAndGetRun(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/workflows/wf-1/runs", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(201)
		json.NewEncoder(w).Encode(RunSummary{ID: "run-1", WorkflowID: "wf-1", Status: RunStatusPending})
	})
	mux.HandleFunc("GET /api/runs/run-1", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(Run{ID: "run-1", WorkflowID: "wf-1", Status: RunStatusSuccess})
	})

	client, stop := newTestServer(t, mux)
	defer stop()

	rs, err := client.StartRun(context.Background(), "wf-1")
	if err != nil {
		t.Fatalf("StartRun: %v", err)
	}
	if rs.ID != "run-1" {
		t.Errorf("expected run-1, got %s", rs.ID)
	}

	run, err := client.GetRun(context.Background(), "run-1")
	if err != nil {
		t.Fatalf("GetRun: %v", err)
	}
	if run.Status != RunStatusSuccess {
		t.Errorf("expected success, got %s", run.Status)
	}
}

func TestWaitForRunTerminatesOnSuccess(t *testing.T) {
	calls := 0
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/runs/run-1", func(w http.ResponseWriter, r *http.Request) {
		calls++
		status := RunStatusRunning
		if calls >= 2 {
			status = RunStatusSuccess
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(Run{ID: "run-1", Status: status})
	})

	client, stop := newTestServer(t, mux)
	defer stop()

	run, err := client.WaitForRun(context.Background(), "run-1", 10*time.Second)
	if err != nil {
		t.Fatalf("WaitForRun: %v", err)
	}
	if run.Status != RunStatusSuccess {
		t.Errorf("expected success, got %s", run.Status)
	}
	if calls < 2 {
		t.Errorf("expected at least 2 poll calls, got %d", calls)
	}
}

func TestWaitForRunTimeout(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/runs/run-1", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(Run{ID: "run-1", Status: RunStatusRunning})
	})

	client, stop := newTestServer(t, mux)
	defer stop()

	_, err := client.WaitForRun(context.Background(), "run-1", 1500*time.Millisecond)
	if err == nil {
		t.Error("expected timeout error")
	}
}

func TestRunStatusIsTerminal(t *testing.T) {
	for _, s := range []RunStatus{RunStatusSuccess, RunStatusFailed, RunStatusCanceled} {
		if !s.IsTerminal() {
			t.Errorf("%s should be terminal", s)
		}
	}
	for _, s := range []RunStatus{RunStatusPending, RunStatusRunning} {
		if s.IsTerminal() {
			t.Errorf("%s should not be terminal", s)
		}
	}
}

func TestAPIErrorPropagated(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/workflows/missing", func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"error":"not found"}`, 404)
	})

	client, stop := newTestServer(t, mux)
	defer stop()

	_, err := client.GetWorkflow(context.Background(), "missing")
	if err == nil {
		t.Error("expected error for 404 response")
	}
}
