package engine

import (
	"context"
	"log"
	"time"

	"github.com/diaoyuxuan/durableflow/internal/storage"
)

type TaskReclaimer struct {
	taskRepo storage.TaskRepository
	interval time.Duration
}

func NewTaskReclaimer(taskRepo storage.TaskRepository) *TaskReclaimer {
	return &TaskReclaimer{taskRepo: taskRepo, interval: 10 * time.Second}
}

// Run loops indefinitely, reclaiming tasks with expired leases.
// Call in a goroutine; cancel ctx to stop.
func (r *TaskReclaimer) Run(ctx context.Context) {
	ticker := time.NewTicker(r.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			n, err := r.taskRepo.ReclaimStaleTasks(ctx)
			if err != nil {
				log.Printf("task-reclaimer: %v", err)
				continue
			}
			if n > 0 {
				log.Printf("task-reclaimer: reclaimed %d stale task(s)", n)
			}
		}
	}
}
