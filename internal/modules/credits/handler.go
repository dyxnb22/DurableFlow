package credits

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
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
	r.Get("/modules/credits/packages", h.listPackages)
	r.Get("/modules/credits/balance/{userId}", h.getBalance)
	r.Get("/modules/credits/transactions/{userId}", h.listTransactions)
	r.Post("/modules/credits/recharge", h.recharge)
	r.Post("/modules/credits/recharge/callback", h.rechargeCallback)
	r.Post("/modules/credits/grant", h.grant)
}

func (h *Handler) listPackages(w http.ResponseWriter, r *http.Request) {
	pkgs, err := h.repo.ListPackages(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("list packages: %v", err))
		return
	}
	writeJSON(w, http.StatusOK, pkgs)
}

func (h *Handler) getBalance(w http.ResponseWriter, r *http.Request) {
	userID := chi.URLParam(r, "userId")
	balance, err := h.repo.Balance(r.Context(), userID)
	if err != nil {
		writeError(w, http.StatusNotFound, fmt.Sprintf("get balance: %v", err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"balance": balance})
}

func (h *Handler) listTransactions(w http.ResponseWriter, r *http.Request) {
	userID := chi.URLParam(r, "userId")
	limitStr := r.URL.Query().Get("limit")
	limit := 50
	if limitStr != "" {
		if v, err := strconv.Atoi(limitStr); err == nil && v > 0 {
			limit = v
		}
	}
	txs, err := h.repo.ListTransactions(r.Context(), userID, limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("list transactions: %v", err))
		return
	}
	writeJSON(w, http.StatusOK, txs)
}

type rechargeRequest struct {
	UserID    string `json:"user_id"`
	PackageID string `json:"package_id"`
}

func (h *Handler) recharge(w http.ResponseWriter, r *http.Request) {
	var req rechargeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("invalid request: %v", err))
		return
	}
	if req.UserID == "" || req.PackageID == "" {
		writeError(w, http.StatusBadRequest, "user_id and package_id are required")
		return
	}

	wf, err := h.findWorkflowByName(r.Context(), "credit-recharge")
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("find workflow: %v", err))
		return
	}

	now := time.Now()
	runID := uuid.New().String()
	run := model.WorkflowRun{
		ID: runID, WorkflowID: wf.ID,
		Status: model.WorkflowStatusPending,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := h.runRepo.CreateRun(r.Context(), run); err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("create run: %v", err))
		return
	}
	if err := h.repo.SetRunContext(r.Context(), RunContext{
		WorkflowRunID: runID, UserID: req.UserID, PackageID: req.PackageID,
	}); err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("set run context: %v", err))
		return
	}
	h.sched.TriggerRun(runID)
	writeJSON(w, http.StatusAccepted, map[string]string{"run_id": runID})
}

type rechargeCallbackRequest struct {
	OrderID string `json:"order_id"`
}

func (h *Handler) rechargeCallback(w http.ResponseWriter, r *http.Request) {
	var req rechargeCallbackRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("invalid request: %v", err))
		return
	}
	if req.OrderID == "" {
		writeError(w, http.StatusBadRequest, "order_id is required")
		return
	}
	if err := h.repo.MarkOrderPaid(r.Context(), req.OrderID); err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("mark paid: %v", err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "paid"})
}

type grantRequest struct {
	UserID string `json:"user_id"`
	Amount int    `json:"amount"`
	Type   string `json:"type"`
	Note   string `json:"note"`
}

func (h *Handler) grant(w http.ResponseWriter, r *http.Request) {
	var req grantRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("invalid request: %v", err))
		return
	}
	if req.UserID == "" || req.Amount <= 0 {
		writeError(w, http.StatusBadRequest, "user_id and amount > 0 are required")
		return
	}
	if req.Type == "" {
		req.Type = "task_reward"
	}

	wf, err := h.findWorkflowByName(r.Context(), "credit-grant")
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("find workflow: %v", err))
		return
	}

	now := time.Now()
	runID := uuid.New().String()
	run := model.WorkflowRun{
		ID: runID, WorkflowID: wf.ID,
		Status: model.WorkflowStatusPending,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := h.runRepo.CreateRun(r.Context(), run); err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("create run: %v", err))
		return
	}
	if err := h.repo.SetRunContext(r.Context(), RunContext{
		WorkflowRunID: runID, UserID: req.UserID,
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
