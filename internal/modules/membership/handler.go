package membership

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
	r.Get("/modules/membership/plans", h.listPlans)
	r.Post("/modules/membership/subscribe", h.subscribe)
	r.Get("/modules/membership/status/{userId}", h.getStatus)
	r.Post("/modules/membership/payment/callback", h.paymentCallback)
	r.Post("/modules/membership/cancel/{userId}", h.cancelSubscription)
	r.Post("/modules/membership/renewal/{userId}", h.renewSubscription)
}

func (h *Handler) listPlans(w http.ResponseWriter, r *http.Request) {
	plans, err := h.repo.ListPlans(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("list plans: %v", err))
		return
	}
	writeJSON(w, http.StatusOK, plans)
}

type subscribeRequest struct {
	UserID string `json:"user_id"`
	PlanID string `json:"plan_id"`
}

func (h *Handler) subscribe(w http.ResponseWriter, r *http.Request) {
	var req subscribeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("invalid request: %v", err))
		return
	}
	if req.UserID == "" || req.PlanID == "" {
		writeError(w, http.StatusBadRequest, "user_id and plan_id are required")
		return
	}

	wf, err := h.findWorkflowByName(r.Context(), "subscription-activate")
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("find workflow: %v", err))
		return
	}

	now := time.Now()
	runID := uuid.New().String()
	run := model.WorkflowRun{
		ID:         runID,
		WorkflowID: wf.ID,
		Status:     model.WorkflowStatusPending,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	if err := h.runRepo.CreateRun(r.Context(), run); err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("create run: %v", err))
		return
	}

	rc := RunContext{
		WorkflowRunID: runID,
		UserID:        req.UserID,
		PlanID:        req.PlanID,
	}
	if err := h.repo.SetRunContext(r.Context(), rc); err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("set run context: %v", err))
		return
	}

	h.sched.TriggerRun(runID)
	writeJSON(w, http.StatusAccepted, map[string]string{"run_id": runID})
}

func (h *Handler) getStatus(w http.ResponseWriter, r *http.Request) {
	userID := chi.URLParam(r, "userId")
	sub, err := h.repo.GetSubscription(r.Context(), userID)
	if err != nil {
		writeError(w, http.StatusNotFound, fmt.Sprintf("get subscription: %v", err))
		return
	}
	writeJSON(w, http.StatusOK, sub)
}

type paymentCallbackRequest struct {
	OrderID string `json:"order_id"`
}

func (h *Handler) paymentCallback(w http.ResponseWriter, r *http.Request) {
	var req paymentCallbackRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("invalid request: %v", err))
		return
	}
	if req.OrderID == "" {
		writeError(w, http.StatusBadRequest, "order_id is required")
		return
	}
	if err := h.repo.MarkPaymentPaid(r.Context(), req.OrderID); err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("mark payment paid: %v", err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "paid"})
}

func (h *Handler) cancelSubscription(w http.ResponseWriter, r *http.Request) {
	userID := chi.URLParam(r, "userId")

	wf, err := h.findWorkflowByName(r.Context(), "subscription-cancel")
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("find workflow: %v", err))
		return
	}

	now := time.Now()
	runID := uuid.New().String()
	run := model.WorkflowRun{
		ID:         runID,
		WorkflowID: wf.ID,
		Status:     model.WorkflowStatusPending,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	if err := h.runRepo.CreateRun(r.Context(), run); err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("create run: %v", err))
		return
	}

	rc := RunContext{
		WorkflowRunID: runID,
		UserID:        userID,
	}
	if err := h.repo.SetRunContext(r.Context(), rc); err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("set run context: %v", err))
		return
	}

	h.sched.TriggerRun(runID)
	writeJSON(w, http.StatusAccepted, map[string]string{"run_id": runID})
}

func (h *Handler) renewSubscription(w http.ResponseWriter, r *http.Request) {
	userID := chi.URLParam(r, "userId")

	wf, err := h.findWorkflowByName(r.Context(), "subscription-renewal")
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("find workflow: %v", err))
		return
	}

	// Find current plan for run context.
	sub, err := h.repo.GetSubscription(r.Context(), userID)
	planID := "plan-free"
	if err == nil {
		planID = sub.PlanID
	}

	now := time.Now()
	runID := uuid.New().String()
	run := model.WorkflowRun{
		ID:         runID,
		WorkflowID: wf.ID,
		Status:     model.WorkflowStatusPending,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	if err := h.runRepo.CreateRun(r.Context(), run); err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("create run: %v", err))
		return
	}

	rc := RunContext{
		WorkflowRunID: runID,
		UserID:        userID,
		PlanID:        planID,
	}
	if err := h.repo.SetRunContext(r.Context(), rc); err != nil {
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
