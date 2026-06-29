package campaigns

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/diaoyuxuan/durableflow/internal/model"
	"github.com/diaoyuxuan/durableflow/internal/scheduler"
	"github.com/diaoyuxuan/durableflow/internal/storage"
)

type Handler struct {
	repo    *Repository
	wfRepo  storage.WorkflowRepository
	runRepo storage.RunRepository
	sched   *scheduler.Scheduler
}

func NewHandler(repo *Repository, wfRepo storage.WorkflowRepository, runRepo storage.RunRepository, sched *scheduler.Scheduler) *Handler {
	return &Handler{repo: repo, wfRepo: wfRepo, runRepo: runRepo, sched: sched}
}

func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Get("/modules/campaigns", h.listCampaigns)
	r.Post("/modules/campaigns", h.createCampaign)
	r.Get("/modules/campaigns/{campaignId}", h.getCampaign)
	r.Post("/modules/campaigns/{campaignId}/launch", h.launchCampaign)
	r.Post("/modules/campaigns/{campaignId}/notify", h.batchNotify)
	r.Post("/modules/campaigns/{campaignId}/settle", h.settleCampaign)
	r.Post("/modules/campaigns/{campaignId}/participants", h.addParticipant)
}

func (h *Handler) listCampaigns(w http.ResponseWriter, r *http.Request) {
	campaigns, err := h.repo.ListCampaigns(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("list campaigns: %v", err))
		return
	}
	writeJSON(w, http.StatusOK, campaigns)
}

type createCampaignRequest struct {
	Name       string `json:"name"`
	Type       string `json:"type"`
	ConfigJSON string `json:"config_json"`
	CreatedBy  string `json:"created_by"`
	EndAt      string `json:"end_at"`
}

func (h *Handler) createCampaign(w http.ResponseWriter, r *http.Request) {
	var req createCampaignRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("invalid request: %v", err))
		return
	}
	if req.Name == "" || req.EndAt == "" {
		writeError(w, http.StatusBadRequest, "name and end_at are required")
		return
	}
	if req.Type == "" {
		req.Type = "instant_reward"
	}
	if req.ConfigJSON == "" {
		req.ConfigJSON = "{}"
	}
	if req.CreatedBy == "" {
		req.CreatedBy = "admin"
	}
	endAt, err := time.Parse(time.RFC3339, req.EndAt)
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("invalid end_at format: %v", err))
		return
	}
	campaign, err := h.repo.CreateCampaign(r.Context(), req.Name, req.Type, req.ConfigJSON, req.CreatedBy, endAt)
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("create campaign: %v", err))
		return
	}
	writeJSON(w, http.StatusCreated, campaign)
}

func (h *Handler) getCampaign(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "campaignId")
	campaign, err := h.repo.GetCampaign(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusNotFound, fmt.Sprintf("get campaign: %v", err))
		return
	}
	writeJSON(w, http.StatusOK, campaign)
}

func (h *Handler) launchCampaign(w http.ResponseWriter, r *http.Request) {
	campaignID := chi.URLParam(r, "campaignId")
	runID, err := h.triggerCampaignRun(r.Context(), "campaign-launch", campaignID, "launch")
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("launch: %v", err))
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"run_id": runID})
}

func (h *Handler) batchNotify(w http.ResponseWriter, r *http.Request) {
	campaignID := chi.URLParam(r, "campaignId")
	runID, err := h.triggerCampaignRun(r.Context(), "batch-notification", campaignID, "notify")
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("batch notify: %v", err))
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"run_id": runID})
}

func (h *Handler) settleCampaign(w http.ResponseWriter, r *http.Request) {
	campaignID := chi.URLParam(r, "campaignId")
	runID, err := h.triggerCampaignRun(r.Context(), "campaign-settlement", campaignID, "settle")
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("settle: %v", err))
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"run_id": runID})
}

type addParticipantRequest struct {
	UserID string `json:"user_id"`
}

func (h *Handler) addParticipant(w http.ResponseWriter, r *http.Request) {
	campaignID := chi.URLParam(r, "campaignId")
	var req addParticipantRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("invalid request: %v", err))
		return
	}
	if req.UserID == "" {
		writeError(w, http.StatusBadRequest, "user_id is required")
		return
	}
	if err := h.repo.AddParticipant(r.Context(), campaignID, req.UserID); err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("add participant: %v", err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "joined"})
}

func (h *Handler) triggerCampaignRun(ctx context.Context, wfName, campaignID, action string) (string, error) {
	wf, err := h.findWorkflowByName(ctx, wfName)
	if err != nil {
		return "", fmt.Errorf("find workflow: %w", err)
	}
	now := time.Now()
	runID := uuid.New().String()
	run := model.WorkflowRun{
		ID: runID, WorkflowID: wf.ID,
		Status:    model.WorkflowStatusPending,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := h.runRepo.CreateRun(ctx, run); err != nil {
		return "", fmt.Errorf("create run: %w", err)
	}
	if err := h.repo.SetRunContext(ctx, RunContext{
		WorkflowRunID: runID, CampaignID: campaignID, Action: action,
	}); err != nil {
		return "", fmt.Errorf("set run context: %w", err)
	}
	h.sched.TriggerRun(runID)
	return runID, nil
}

func (h *Handler) findWorkflowByName(ctx context.Context, name string) (model.Workflow, error) {
	workflows, err := h.wfRepo.List(ctx)
	if err != nil {
		return model.Workflow{}, fmt.Errorf("list workflows: %w", err)
	}
	for _, wf := range workflows {
		if wf.Name == name {
			return h.wfRepo.Get(ctx, wf.ID)
		}
	}
	return model.Workflow{}, fmt.Errorf("workflow %q not found", name)
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
