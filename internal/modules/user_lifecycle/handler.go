package userlifecycle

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
	r.Post("/modules/user-lifecycle/users", h.createUser)
	r.Get("/modules/user-lifecycle/users/{userId}", h.getUser)
	r.Post("/modules/user-lifecycle/users/{userId}/verify-email", h.verifyEmail)
	r.Post("/modules/user-lifecycle/users/{userId}/delete", h.deleteUser)
	r.Put("/modules/user-lifecycle/deletion/{runId}/confirm", h.confirmDeletion)
	r.Post("/modules/user-lifecycle/users/{userId}/suspend", h.suspendUser)
	r.Post("/modules/user-lifecycle/users/{userId}/reinstate", h.reinstateUser)
}

type createUserRequest struct {
	Email    string `json:"email"`
	Username string `json:"username"`
}

type createUserResponse struct {
	UserID string `json:"user_id"`
	RunID  string `json:"run_id"`
}

func (h *Handler) createUser(w http.ResponseWriter, r *http.Request) {
	var req createUserRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("invalid request: %v", err))
		return
	}
	if req.Email == "" || req.Username == "" {
		writeError(w, http.StatusBadRequest, "email and username are required")
		return
	}

	now := time.Now()
	userID := uuid.New().String()
	user := User{
		ID:        userID,
		Email:     req.Email,
		Username:  req.Username,
		Status:    "pending",
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := h.repo.CreateUser(r.Context(), user); err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("create user: %v", err))
		return
	}

	wf, err := h.findWorkflowByName(r.Context(), "user-activation")
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("find workflow: %v", err))
		return
	}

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

	urc := UserRunContext{
		WorkflowRunID: runID,
		UserID:        userID,
	}
	if err := h.repo.SetUserRunContext(r.Context(), urc); err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("set run context: %v", err))
		return
	}

	h.sched.TriggerRun(runID)

	writeJSON(w, http.StatusCreated, createUserResponse{UserID: userID, RunID: runID})
}

func (h *Handler) getUser(w http.ResponseWriter, r *http.Request) {
	userID := chi.URLParam(r, "userId")
	user, err := h.repo.GetUser(r.Context(), userID)
	if err != nil {
		writeError(w, http.StatusNotFound, fmt.Sprintf("get user: %v", err))
		return
	}
	writeJSON(w, http.StatusOK, user)
}

func (h *Handler) verifyEmail(w http.ResponseWriter, r *http.Request) {
	userID := chi.URLParam(r, "userId")
	user, err := h.repo.GetUser(r.Context(), userID)
	if err != nil {
		writeError(w, http.StatusNotFound, fmt.Sprintf("get user: %v", err))
		return
	}
	user.EmailVerified = true
	user.Status = "active"
	user.UpdatedAt = time.Now()
	if err := h.repo.UpdateUser(r.Context(), user); err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("update user: %v", err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "email verified"})
}

type suspendUserRequest struct {
	Reason string `json:"reason"`
}

func (h *Handler) deleteUser(w http.ResponseWriter, r *http.Request) {
	userID := chi.URLParam(r, "userId")
	if _, err := h.repo.GetUser(r.Context(), userID); err != nil {
		writeError(w, http.StatusNotFound, fmt.Sprintf("get user: %v", err))
		return
	}

	wf, err := h.findWorkflowByName(r.Context(), "account-deletion")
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

	urc := UserRunContext{WorkflowRunID: runID, UserID: userID}
	if err := h.repo.SetUserRunContext(r.Context(), urc); err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("set run context: %v", err))
		return
	}

	dr := DeletionRequest{
		ID:            uuid.New().String(),
		UserID:        userID,
		WorkflowRunID: runID,
		Status:        "pending",
		CreatedAt:     now,
	}
	if err := h.repo.CreateDeletionRequest(r.Context(), dr); err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("create deletion request: %v", err))
		return
	}

	h.sched.TriggerRun(runID)
	writeJSON(w, http.StatusAccepted, map[string]string{"run_id": runID})
}

func (h *Handler) confirmDeletion(w http.ResponseWriter, r *http.Request) {
	runID := chi.URLParam(r, "runId")
	if err := h.repo.ConfirmDeletion(r.Context(), runID); err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("confirm deletion: %v", err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "confirmed"})
}

func (h *Handler) suspendUser(w http.ResponseWriter, r *http.Request) {
	userID := chi.URLParam(r, "userId")
	var req suspendUserRequest
	_ = json.NewDecoder(r.Body).Decode(&req)
	if req.Reason == "" {
		req.Reason = "suspended by admin"
	}

	if _, err := h.repo.GetUser(r.Context(), userID); err != nil {
		writeError(w, http.StatusNotFound, fmt.Sprintf("get user: %v", err))
		return
	}

	wf, err := h.findWorkflowByName(r.Context(), "account-suspension")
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

	urc := UserRunContext{WorkflowRunID: runID, UserID: userID}
	if err := h.repo.SetUserRunContext(r.Context(), urc); err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("set run context: %v", err))
		return
	}

	h.sched.TriggerRun(runID)
	writeJSON(w, http.StatusAccepted, map[string]string{"run_id": runID})
}

func (h *Handler) reinstateUser(w http.ResponseWriter, r *http.Request) {
	userID := chi.URLParam(r, "userId")
	if _, err := h.repo.GetUser(r.Context(), userID); err != nil {
		writeError(w, http.StatusNotFound, fmt.Sprintf("get user: %v", err))
		return
	}

	wf, err := h.findWorkflowByName(r.Context(), "account-reinstatement")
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

	urc := UserRunContext{WorkflowRunID: runID, UserID: userID}
	if err := h.repo.SetUserRunContext(r.Context(), urc); err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("set run context: %v", err))
		return
	}

	h.sched.TriggerRun(runID)
	writeJSON(w, http.StatusAccepted, map[string]string{"run_id": runID})
}

// findWorkflowByName looks up a workflow by name from the repository.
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
