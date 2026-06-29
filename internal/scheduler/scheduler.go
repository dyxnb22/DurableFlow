package scheduler

import (
	"context"
	"log"
)

type Runner interface {
	Run(ctx context.Context, runID string)
}

type Scheduler struct {
	engine Runner
}

func NewScheduler(engine Runner) *Scheduler {
	return &Scheduler{engine: engine}
}

// TriggerRun starts a workflow run asynchronously in a new goroutine.
func (s *Scheduler) TriggerRun(runID string) {
	go func() {
		log.Printf("scheduler: starting run %s", runID)
		s.engine.Run(context.Background(), runID)
		log.Printf("scheduler: run %s finished", runID)
	}()
}
