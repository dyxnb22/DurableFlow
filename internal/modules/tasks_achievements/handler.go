package tasksachievements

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
	r.Get("/modules/tasks/definitions", h.listTasks)
	r.Get("/modules/tasks/progress/{userId}", h.getProgress)
	r.Get("/modules/tasks/achievements/{userId}", h.getAchievements)
	r.Post("/modules/tasks/checkin", h.checkin)
	r.Post("/modules/tasks/complete", h.completeTask)
}

func (h *Handler) listTasks(w http.ResponseWriter, r *http.Request) {
	tasks, err := h.repo.ListTasks(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("list tasks: %v", err))
		return
	}
	writeJSON(w, http.StatusOK, tasks)
}

func (h *Handler) getProgress(w http.ResponseWriter, r *http.Request) {
	userID := chi.URLParam(r, "userId")
	progress, err := h.repo.ListUserProgress(r.Context(), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("list progress: %v", err))
		return
	}
	writeJSON(w, http.StatusOK, progress)
}

func (h *Handler) getAchievements(w http.ResponseWriter, r *http.Request) {
	userID := chi.URLParam(r, "userId")
	achievements, err := h.repo.ListAchievements(r.Context(), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("list achievements: %v", err))
		return
	}
	writeJSON(w, http.StatusOK, achievements)
}

type checkinRequest struct {
	UserID string `json:"user_id"`
}

func (h *Handler) checkin(w http.ResponseWriter, r *http.Request) {
	var req checkinRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("invalid request: %v", err))
		return
	}
	if req.UserID == "" {
		writeError(w, http.StatusBadRequest, "user_id is required")
		return
	}

	runID, err := h.triggerRun(r.Context(), "streak-checkin", req.UserID, "checkin", "daily-checkin")
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("trigger checkin: %v", err))
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"run_id": runID})
}

type completeTaskRequest struct {
	UserID    string `json:"user_id"`
	TaskID    string `json:"task_id"`
	EventType string `json:"event_type"`
}

func (h *Handler) completeTask(w http.ResponseWriter, r *http.Request) {
	var req completeTaskRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("invalid request: %v", err))
		return
	}
	if req.UserID == "" || req.TaskID == "" {
		writeError(w, http.StatusBadRequest, "user_id and task_id are required")
		return
	}
	if req.EventType == "" {
		req.EventType = "task_event"
	}

	runID, err := h.triggerRun(r.Context(), "daily-task-complete", req.UserID, req.EventType, req.TaskID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("trigger task: %v", err))
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"run_id": runID})
}

func (h *Handler) triggerRun(ctx context.Context, wfName, userID, eventType, taskID string) (string, error) {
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
		WorkflowRunID: runID,
		UserID:        userID,
		TaskID:        taskID,
		EventType:     eventType,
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
