package compliance

import (
	"context"
	"crypto/sha256"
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
	r.Post("/modules/compliance/moderation", h.submitModeration)
	r.Get("/modules/compliance/moderation/{runId}", h.getModerationResult)
	r.Post("/modules/compliance/complaints", h.submitComplaint)
	r.Get("/modules/compliance/complaints/{userId}", h.getUserComplaints)
	r.Put("/modules/compliance/complaints/{complaintId}/resolve", h.resolveComplaint)
	r.Post("/modules/compliance/data-export", h.requestDataExport)
	r.Get("/modules/compliance/data-export/download/{token}", h.downloadExport)
}

type moderationRequest struct {
	UserID      string `json:"user_id"`
	ContentType string `json:"content_type"` // user_input | ai_output
	Content     string `json:"content"`
}

func (h *Handler) submitModeration(w http.ResponseWriter, r *http.Request) {
	var req moderationRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("invalid request: %v", err))
		return
	}
	if req.UserID == "" || req.Content == "" {
		writeError(w, http.StatusBadRequest, "user_id and content are required")
		return
	}
	if req.ContentType == "" {
		req.ContentType = "user_input"
	}

	// Hash content (don't store raw text).
	hash := fmt.Sprintf("%x", sha256.Sum256([]byte(req.Content)))

	wf, err := h.findWorkflowByName(r.Context(), "content-moderation")
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("find workflow: %v", err))
		return
	}

	now := time.Now()
	runID := uuid.New().String()
	run := model.WorkflowRun{
		ID: runID, WorkflowID: wf.ID,
		Status:    model.WorkflowStatusPending,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := h.runRepo.CreateRun(r.Context(), run); err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("create run: %v", err))
		return
	}

	// Create moderation record before triggering workflow.
	record, err := h.repo.CreateModerationRecord(r.Context(), req.UserID, runID, req.ContentType, hash)
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("create moderation record: %v", err))
		return
	}

	if err := h.repo.SetRunContext(r.Context(), RunContext{
		WorkflowRunID: runID, UserID: req.UserID,
		TargetType: "moderation", TargetID: record.ID,
	}); err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("set run context: %v", err))
		return
	}
	h.sched.TriggerRun(runID)
	writeJSON(w, http.StatusAccepted, map[string]string{"run_id": runID, "record_id": record.ID})
}

func (h *Handler) getModerationResult(w http.ResponseWriter, r *http.Request) {
	runID := chi.URLParam(r, "runId")
	record, err := h.repo.GetModerationRecordByRun(r.Context(), runID)
	if err != nil {
		writeError(w, http.StatusNotFound, fmt.Sprintf("get moderation result: %v", err))
		return
	}
	writeJSON(w, http.StatusOK, record)
}

type complaintRequest struct {
	UserID      string `json:"user_id"`
	TargetType  string `json:"target_type"`
	TargetID    string `json:"target_id"`
	Category    string `json:"category"`
	Description string `json:"description"`
}

func (h *Handler) submitComplaint(w http.ResponseWriter, r *http.Request) {
	var req complaintRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("invalid request: %v", err))
		return
	}
	if req.UserID == "" || req.Description == "" {
		writeError(w, http.StatusBadRequest, "user_id and description are required")
		return
	}
	if req.TargetType == "" {
		req.TargetType = "other"
	}
	if req.Category == "" {
		req.Category = "other"
	}

	wf, err := h.findWorkflowByName(r.Context(), "complaint-handling")
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("find workflow: %v", err))
		return
	}

	now := time.Now()
	runID := uuid.New().String()
	run := model.WorkflowRun{
		ID: runID, WorkflowID: wf.ID,
		Status:    model.WorkflowStatusPending,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := h.runRepo.CreateRun(r.Context(), run); err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("create run: %v", err))
		return
	}

	complaint, err := h.repo.CreateComplaint(r.Context(), req.UserID, req.TargetType, req.TargetID, req.Category, req.Description, runID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("create complaint: %v", err))
		return
	}

	if err := h.repo.SetRunContext(r.Context(), RunContext{
		WorkflowRunID: runID, UserID: req.UserID,
		TargetType: "complaint", TargetID: complaint.ID,
	}); err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("set run context: %v", err))
		return
	}
	h.sched.TriggerRun(runID)
	writeJSON(w, http.StatusAccepted, map[string]string{"run_id": runID, "complaint_id": complaint.ID})
}

func (h *Handler) getUserComplaints(w http.ResponseWriter, r *http.Request) {
	userID := chi.URLParam(r, "userId")
	complaints, err := h.repo.ListComplaintsByUser(r.Context(), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("list complaints: %v", err))
		return
	}
	writeJSON(w, http.StatusOK, complaints)
}

type resolveComplaintRequest struct {
	Resolution string `json:"resolution"`
}

func (h *Handler) resolveComplaint(w http.ResponseWriter, r *http.Request) {
	complaintID := chi.URLParam(r, "complaintId")
	var req resolveComplaintRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("invalid request: %v", err))
		return
	}
	if err := h.repo.ResolveComplaint(r.Context(), complaintID, req.Resolution); err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("resolve complaint: %v", err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "resolved"})
}

type dataExportRequest struct {
	UserID string `json:"user_id"`
}

func (h *Handler) requestDataExport(w http.ResponseWriter, r *http.Request) {
	var req dataExportRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("invalid request: %v", err))
		return
	}
	if req.UserID == "" {
		writeError(w, http.StatusBadRequest, "user_id is required")
		return
	}

	wf, err := h.findWorkflowByName(r.Context(), "data-export")
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("find workflow: %v", err))
		return
	}

	now := time.Now()
	runID := uuid.New().String()
	run := model.WorkflowRun{
		ID: runID, WorkflowID: wf.ID,
		Status:    model.WorkflowStatusPending,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := h.runRepo.CreateRun(r.Context(), run); err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("create run: %v", err))
		return
	}

	exportReq, err := h.repo.CreateDataExportRequest(r.Context(), req.UserID, runID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("create export request: %v", err))
		return
	}

	if err := h.repo.SetRunContext(r.Context(), RunContext{
		WorkflowRunID: runID, UserID: req.UserID,
		TargetType: "data_export", TargetID: exportReq.ID,
	}); err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("set run context: %v", err))
		return
	}
	h.sched.TriggerRun(runID)
	writeJSON(w, http.StatusAccepted, map[string]string{"run_id": runID, "request_id": exportReq.ID})
}

func (h *Handler) downloadExport(w http.ResponseWriter, r *http.Request) {
	token := chi.URLParam(r, "token")
	exportReq, err := h.repo.GetDataExportByToken(r.Context(), token)
	if err != nil {
		writeError(w, http.StatusNotFound, fmt.Sprintf("export not found: %v", err))
		return
	}
	if exportReq.Status != "ready" {
		writeError(w, http.StatusNotFound, fmt.Sprintf("export is not ready (status=%s)", exportReq.Status))
		return
	}
	writeJSON(w, http.StatusOK, exportReq)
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
