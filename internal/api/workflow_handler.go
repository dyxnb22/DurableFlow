package api

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/diaoyuxuan/durableflow/internal/model"
	"github.com/diaoyuxuan/durableflow/internal/storage"
)

type WorkflowHandler struct {
	repo storage.WorkflowRepository
}

func NewWorkflowHandler(repo storage.WorkflowRepository) *WorkflowHandler {
	return &WorkflowHandler{repo: repo}
}

func (h *WorkflowHandler) RegisterRoutes(r chi.Router) {
	r.Post("/api/workflows", h.create)
	r.Get("/api/workflows", h.list)
	r.Get("/api/workflows/{workflowId}", h.get)
}

type createWorkflowRequest struct {
	Name        string           `json:"name"`
	Description string           `json:"description"`
	Steps       []stepDefinition `json:"steps"`
}

type stepDefinition struct {
	Name           string          `json:"name"`
	Type           string          `json:"type"`
	TimeoutSeconds int             `json:"timeoutSeconds"`
	MaxAttempts    int             `json:"maxAttempts"`
	BackoffSeconds int             `json:"backoffSeconds"`
	Config         json.RawMessage `json:"config"`
}

type workflowResponse struct {
	ID          string             `json:"id"`
	Name        string             `json:"name"`
	Description string             `json:"description"`
	Steps       []stepDefResponse  `json:"steps"`
	CreatedAt   time.Time          `json:"createdAt"`
}

type stepDefResponse struct {
	Name           string `json:"name"`
	Type           string `json:"type"`
	TimeoutSeconds int    `json:"timeoutSeconds"`
	MaxAttempts    int    `json:"maxAttempts"`
	BackoffSeconds int    `json:"backoffSeconds"`
}

func (h *WorkflowHandler) create(w http.ResponseWriter, r *http.Request) {
	var req createWorkflowRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Name == "" {
		writeError(w, http.StatusBadRequest, "name is required")
		return
	}
	if len(req.Steps) == 0 {
		writeError(w, http.StatusBadRequest, "at least one step is required")
		return
	}

	now := time.Now()
	wfID := uuid.New().String()
	wf := model.Workflow{
		ID:          wfID,
		Name:        req.Name,
		Description: req.Description,
		CreatedAt:   now,
		UpdatedAt:   now,
	}

	for i, s := range req.Steps {
		if s.Name == "" {
			writeError(w, http.StatusBadRequest, "step name is required")
			return
		}
		if s.Type == "" {
			s.Type = string(model.StepTypeMock)
		}
		if s.TimeoutSeconds == 0 {
			s.TimeoutSeconds = 30
		}
		if s.MaxAttempts == 0 {
			s.MaxAttempts = 1
		}
		configJSON := ""
		if s.Config != nil {
			configJSON = string(s.Config)
		}
		wf.Steps = append(wf.Steps, model.WorkflowStep{
			ID:             uuid.New().String(),
			WorkflowID:     wfID,
			Name:           s.Name,
			StepOrder:      i,
			Type:           model.StepType(s.Type),
			TimeoutSeconds: s.TimeoutSeconds,
			MaxAttempts:    s.MaxAttempts,
			BackoffSeconds: s.BackoffSeconds,
			ConfigJSON:     configJSON,
			CreatedAt:      now,
			UpdatedAt:      now,
		})
	}

	if err := h.repo.Create(r.Context(), wf); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create workflow")
		return
	}

	writeJSON(w, http.StatusCreated, toWorkflowResponse(wf))
}

func (h *WorkflowHandler) list(w http.ResponseWriter, r *http.Request) {
	workflows, err := h.repo.List(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list workflows")
		return
	}
	resp := make([]workflowResponse, len(workflows))
	for i, wf := range workflows {
		resp[i] = toWorkflowResponse(wf)
	}
	writeJSON(w, http.StatusOK, resp)
}

func (h *WorkflowHandler) get(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "workflowId")
	wf, err := h.repo.Get(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusNotFound, "workflow not found")
		return
	}
	writeJSON(w, http.StatusOK, toWorkflowResponse(wf))
}

func toWorkflowResponse(wf model.Workflow) workflowResponse {
	steps := make([]stepDefResponse, len(wf.Steps))
	for i, s := range wf.Steps {
		steps[i] = stepDefResponse{
			Name:           s.Name,
			Type:           string(s.Type),
			TimeoutSeconds: s.TimeoutSeconds,
			MaxAttempts:    s.MaxAttempts,
			BackoffSeconds: s.BackoffSeconds,
		}
	}
	return workflowResponse{
		ID:          wf.ID,
		Name:        wf.Name,
		Description: wf.Description,
		Steps:       steps,
		CreatedAt:   wf.CreatedAt,
	}
}
