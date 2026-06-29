package api

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/diaoyuxuan/durableflow/internal/model"
	"github.com/diaoyuxuan/durableflow/internal/storage"
)

type Triggerer interface {
	TriggerRun(runID string)
}

type RunHandler struct {
	wfRepo    storage.WorkflowRepository
	runRepo   storage.RunRepository
	scheduler Triggerer
}

func NewRunHandler(wfRepo storage.WorkflowRepository, runRepo storage.RunRepository, scheduler Triggerer) *RunHandler {
	return &RunHandler{wfRepo: wfRepo, runRepo: runRepo, scheduler: scheduler}
}

func (h *RunHandler) RegisterRoutes(r chi.Router) {
	r.Get("/api/runs", h.listRuns)
	r.Post("/api/workflows/{workflowId}/runs", h.startRun)
	r.Get("/api/runs/{runId}", h.getRun)
	r.Get("/api/runs/{runId}/events", h.getEvents)
	r.Post("/api/runs/{runId}/retry", h.retryRun)
}

func (h *RunHandler) listRuns(w http.ResponseWriter, r *http.Request) {
	workflowID := r.URL.Query().Get("workflowId")
	runs, err := h.runRepo.ListRuns(r.Context(), workflowID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list runs")
		return
	}
	type runSummary struct {
		ID         string     `json:"id"`
		WorkflowID string     `json:"workflowId"`
		Status     string     `json:"status"`
		StartedAt  *time.Time `json:"startedAt,omitempty"`
		FinishedAt *time.Time `json:"finishedAt,omitempty"`
		CreatedAt  time.Time  `json:"createdAt"`
	}
	resp := make([]runSummary, len(runs))
	for i, run := range runs {
		resp[i] = runSummary{
			ID:         run.ID,
			WorkflowID: run.WorkflowID,
			Status:     string(run.Status),
			StartedAt:  run.StartedAt,
			FinishedAt: run.FinishedAt,
			CreatedAt:  run.CreatedAt,
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

type runResponse struct {
	ID           string         `json:"id"`
	WorkflowID   string         `json:"workflowId"`
	Status       string         `json:"status"`
	StartedAt    *time.Time     `json:"startedAt,omitempty"`
	FinishedAt   *time.Time     `json:"finishedAt,omitempty"`
	ErrorMessage string         `json:"errorMessage,omitempty"`
	Steps        []stepRunResp  `json:"steps"`
}

type stepRunResp struct {
	Name         string     `json:"name"`
	Status       string     `json:"status"`
	Attempt      int        `json:"attempt"`
	StartedAt    *time.Time `json:"startedAt,omitempty"`
	FinishedAt   *time.Time `json:"finishedAt,omitempty"`
	ErrorMessage string     `json:"errorMessage,omitempty"`
	Output       string     `json:"output,omitempty"`
}

type eventResponse struct {
	EventType string    `json:"eventType"`
	Message   string    `json:"message"`
	CreatedAt time.Time `json:"createdAt"`
}

func (h *RunHandler) startRun(w http.ResponseWriter, r *http.Request) {
	workflowID := chi.URLParam(r, "workflowId")

	if _, err := h.wfRepo.Get(r.Context(), workflowID); err != nil {
		writeError(w, http.StatusNotFound, "workflow not found")
		return
	}

	now := time.Now()
	run := model.WorkflowRun{
		ID:         uuid.New().String(),
		WorkflowID: workflowID,
		Status:     model.WorkflowStatusPending,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	if err := h.runRepo.CreateRun(r.Context(), run); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create run")
		return
	}

	h.scheduler.TriggerRun(run.ID)

	writeJSON(w, http.StatusCreated, map[string]string{"id": run.ID, "status": string(run.Status)})
}

func (h *RunHandler) getRun(w http.ResponseWriter, r *http.Request) {
	runID := chi.URLParam(r, "runId")

	run, err := h.runRepo.GetRun(r.Context(), runID)
	if err != nil {
		writeError(w, http.StatusNotFound, "run not found")
		return
	}

	wf, err := h.wfRepo.Get(r.Context(), run.WorkflowID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load workflow")
		return
	}
	stepNames := make(map[string]string, len(wf.Steps))
	for _, s := range wf.Steps {
		stepNames[s.ID] = s.Name
	}

	stepRuns, err := h.runRepo.ListStepRuns(r.Context(), runID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list step runs")
		return
	}

	resp := runResponse{
		ID:           run.ID,
		WorkflowID:   run.WorkflowID,
		Status:       string(run.Status),
		StartedAt:    run.StartedAt,
		FinishedAt:   run.FinishedAt,
		ErrorMessage: run.ErrorMessage,
	}
	for _, sr := range stepRuns {
		resp.Steps = append(resp.Steps, stepRunResp{
			Name:         stepNames[sr.StepID],
			Status:       string(sr.Status),
			Attempt:      sr.Attempt,
			StartedAt:    sr.StartedAt,
			FinishedAt:   sr.FinishedAt,
			ErrorMessage: sr.ErrorMessage,
			Output:       sr.Output,
		})
	}

	writeJSON(w, http.StatusOK, resp)
}

func (h *RunHandler) getEvents(w http.ResponseWriter, r *http.Request) {
	runID := chi.URLParam(r, "runId")

	if _, err := h.runRepo.GetRun(r.Context(), runID); err != nil {
		writeError(w, http.StatusNotFound, "run not found")
		return
	}

	events, err := h.runRepo.ListEvents(r.Context(), runID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list events")
		return
	}

	resp := make([]eventResponse, len(events))
	for i, ev := range events {
		resp[i] = eventResponse{
			EventType: string(ev.EventType),
			Message:   ev.Message,
			CreatedAt: ev.CreatedAt,
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

func (h *RunHandler) retryRun(w http.ResponseWriter, r *http.Request) {
	runID := chi.URLParam(r, "runId")

	existing, err := h.runRepo.GetRun(r.Context(), runID)
	if err != nil {
		writeError(w, http.StatusNotFound, "run not found")
		return
	}
	if existing.Status != model.WorkflowStatusFailed {
		writeError(w, http.StatusConflict, "run is not in failed state")
		return
	}

	now := time.Now()
	newRun := model.WorkflowRun{
		ID:         uuid.New().String(),
		WorkflowID: existing.WorkflowID,
		Status:     model.WorkflowStatusPending,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	if err := h.runRepo.CreateRun(r.Context(), newRun); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create retry run")
		return
	}

	h.scheduler.TriggerRun(newRun.ID)

	writeJSON(w, http.StatusCreated, map[string]string{"id": newRun.ID, "status": string(newRun.Status)})
}
