package api

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/diaoyuxuan/durableflow/internal/storage"
)

const workerIDHeader = "X-Worker-ID"
const defaultLeaseSeconds = 30

type WorkerHandler struct {
	taskRepo storage.TaskRepository
}

func NewWorkerHandler(taskRepo storage.TaskRepository) *WorkerHandler {
	return &WorkerHandler{taskRepo: taskRepo}
}

func (h *WorkerHandler) RegisterRoutes(r chi.Router) {
	r.Post("/api/workers/poll", h.poll)
	r.Post("/api/tasks/{taskId}/heartbeat", h.heartbeat)
	r.Post("/api/tasks/{taskId}/complete", h.complete)
	r.Post("/api/tasks/{taskId}/fail", h.fail)
}

func (h *WorkerHandler) poll(w http.ResponseWriter, r *http.Request) {
	workerID := r.Header.Get(workerIDHeader)
	if workerID == "" {
		writeError(w, http.StatusBadRequest, "X-Worker-ID header is required")
		return
	}

	task, ok, err := h.taskRepo.ClaimTask(r.Context(), workerID, defaultLeaseSeconds)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to claim task")
		return
	}
	if !ok {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"taskId":     task.ID,
		"stepType":   task.StepType,
		"configJson": task.ConfigJSON,
		"attempt":    task.Attempt,
	})
}

func (h *WorkerHandler) heartbeat(w http.ResponseWriter, r *http.Request) {
	taskID := chi.URLParam(r, "taskId")
	workerID := r.Header.Get(workerIDHeader)
	if workerID == "" {
		writeError(w, http.StatusBadRequest, "X-Worker-ID header is required")
		return
	}
	if err := h.taskRepo.HeartbeatTask(r.Context(), taskID, workerID, defaultLeaseSeconds); err != nil {
		writeError(w, http.StatusNotFound, "task not found or worker mismatch")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *WorkerHandler) complete(w http.ResponseWriter, r *http.Request) {
	taskID := chi.URLParam(r, "taskId")
	workerID := r.Header.Get(workerIDHeader)
	if workerID == "" {
		writeError(w, http.StatusBadRequest, "X-Worker-ID header is required")
		return
	}
	var body struct {
		Output string `json:"output"`
	}
	json.NewDecoder(r.Body).Decode(&body)

	if err := h.taskRepo.CompleteTask(r.Context(), taskID, workerID, body.Output); err != nil {
		writeError(w, http.StatusNotFound, "task not found or worker mismatch")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *WorkerHandler) fail(w http.ResponseWriter, r *http.Request) {
	taskID := chi.URLParam(r, "taskId")
	workerID := r.Header.Get(workerIDHeader)
	if workerID == "" {
		writeError(w, http.StatusBadRequest, "X-Worker-ID header is required")
		return
	}
	var body struct {
		Error string `json:"error"`
	}
	json.NewDecoder(r.Body).Decode(&body)

	if err := h.taskRepo.FailTask(r.Context(), taskID, workerID, body.Error); err != nil {
		writeError(w, http.StatusNotFound, "task not found or worker mismatch")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
