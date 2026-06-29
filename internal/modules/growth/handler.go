package growth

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
	r.Post("/modules/growth/referral/generate-code", h.generateCode)
	r.Get("/modules/growth/referral/code/{userId}", h.getCode)
	r.Get("/modules/growth/referral/records/{userId}", h.getReferralRecords)
	r.Post("/modules/growth/referral/trigger", h.triggerReferral)
	r.Post("/modules/growth/referral/trigger-complete", h.triggerReferralComplete)
	r.Get("/modules/growth/promotions", h.listPromotions)
	r.Post("/modules/growth/promotions", h.createPromotion)
	r.Post("/modules/growth/promotions/{promotionId}/join", h.joinPromotion)
}

type generateCodeRequest struct {
	UserID string `json:"user_id"`
}

func (h *Handler) generateCode(w http.ResponseWriter, r *http.Request) {
	var req generateCodeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("invalid request: %v", err))
		return
	}
	if req.UserID == "" {
		writeError(w, http.StatusBadRequest, "user_id is required")
		return
	}
	code, err := h.repo.GetOrCreateReferralCode(r.Context(), req.UserID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("generate code: %v", err))
		return
	}
	writeJSON(w, http.StatusOK, code)
}

func (h *Handler) getCode(w http.ResponseWriter, r *http.Request) {
	userID := chi.URLParam(r, "userId")
	code, err := h.repo.GetOrCreateReferralCode(r.Context(), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("get code: %v", err))
		return
	}
	writeJSON(w, http.StatusOK, code)
}

func (h *Handler) getReferralRecords(w http.ResponseWriter, r *http.Request) {
	userID := chi.URLParam(r, "userId")
	records, err := h.repo.ListReferralRecords(r.Context(), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("list records: %v", err))
		return
	}
	writeJSON(w, http.StatusOK, records)
}

type triggerReferralRequest struct {
	InviterUserID string `json:"inviter_user_id"`
	InviteeUserID string `json:"invitee_user_id"`
}

func (h *Handler) triggerReferral(w http.ResponseWriter, r *http.Request) {
	var req triggerReferralRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("invalid request: %v", err))
		return
	}
	if req.InviterUserID == "" || req.InviteeUserID == "" {
		writeError(w, http.StatusBadRequest, "inviter_user_id and invitee_user_id are required")
		return
	}

	wf, err := h.findWorkflowByName(r.Context(), "referral-reward")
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

	// Create the referral record now, store its ID in run context.
	record, err := h.repo.CreateReferralRecord(r.Context(), req.InviterUserID, req.InviteeUserID, runID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("create referral record: %v", err))
		return
	}

	if err := h.repo.SetRunContext(r.Context(), RunContext{
		WorkflowRunID: runID,
		UserID:        req.InviterUserID,
		RefType:       "referral",
		RefID:         record.ID,
	}); err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("set run context: %v", err))
		return
	}
	h.sched.TriggerRun(runID)
	writeJSON(w, http.StatusAccepted, map[string]string{"run_id": runID, "referral_record_id": record.ID})
}

// triggerReferralComplete marks a referral as triggered (simulates invitee completing first payment).
// POST /modules/growth/referral/trigger-complete {"referral_record_id": "..."}
func (h *Handler) triggerReferralComplete(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ReferralRecordID string `json:"referral_record_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("invalid request: %v", err))
		return
	}
	if err := h.repo.UpdateReferralStatus(r.Context(), req.ReferralRecordID, "triggered"); err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("update status: %v", err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "triggered"})
}

func (h *Handler) listPromotions(w http.ResponseWriter, r *http.Request) {
	promos, err := h.repo.ListActivePromotions(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("list promotions: %v", err))
		return
	}
	writeJSON(w, http.StatusOK, promos)
}

type createPromotionRequest struct {
	Name       string `json:"name"`
	Type       string `json:"type"`
	ConfigJSON string `json:"config_json"`
	StartAt    string `json:"start_at"`
	EndAt      string `json:"end_at"`
}

func (h *Handler) createPromotion(w http.ResponseWriter, r *http.Request) {
	var req createPromotionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("invalid request: %v", err))
		return
	}
	if req.Name == "" || req.EndAt == "" {
		writeError(w, http.StatusBadRequest, "name and end_at are required")
		return
	}
	if req.Type == "" {
		req.Type = "instant"
	}
	if req.ConfigJSON == "" {
		req.ConfigJSON = "{}"
	}
	startAt := time.Now()
	if req.StartAt != "" {
		startAt, _ = time.Parse(time.RFC3339, req.StartAt)
	}
	endAt, err := time.Parse(time.RFC3339, req.EndAt)
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("invalid end_at: %v", err))
		return
	}

	promo, err := h.repo.CreatePromotion(r.Context(), req.Name, req.Type, req.ConfigJSON, startAt, endAt)
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("create promotion: %v", err))
		return
	}
	writeJSON(w, http.StatusCreated, promo)
}

type joinPromotionRequest struct {
	UserID string `json:"user_id"`
}

func (h *Handler) joinPromotion(w http.ResponseWriter, r *http.Request) {
	promotionID := chi.URLParam(r, "promotionId")
	var req joinPromotionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("invalid request: %v", err))
		return
	}
	if req.UserID == "" {
		writeError(w, http.StatusBadRequest, "user_id is required")
		return
	}

	wf, err := h.findWorkflowByName(r.Context(), "promotion-join")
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
	if err := h.repo.SetRunContext(r.Context(), RunContext{
		WorkflowRunID: runID, UserID: req.UserID,
		RefType: "promotion", RefID: promotionID,
	}); err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("set run context: %v", err))
		return
	}
	h.sched.TriggerRun(runID)
	writeJSON(w, http.StatusAccepted, map[string]string{"run_id": runID})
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
