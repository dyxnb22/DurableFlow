package tasksachievements

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"github.com/diaoyuxuan/durableflow/internal/engine"
	"github.com/diaoyuxuan/durableflow/internal/executor"
	"github.com/diaoyuxuan/durableflow/internal/model"
	"github.com/diaoyuxuan/durableflow/internal/modules/shared"
)

func runIDFromCtx(ctx context.Context) (string, bool) {
	v, ok := ctx.Value(engine.RunIDContextKey).(string)
	return v, ok && v != ""
}

func runCtx(ctx context.Context, repo *Repository) (RunContext, error) {
	runID, ok := runIDFromCtx(ctx)
	if !ok {
		return RunContext{}, fmt.Errorf("missing run id in context")
	}
	return repo.GetRunContext(ctx, runID)
}

// RegisterExecutors registers all tasks & achievements executors.
func RegisterExecutors(reg *executor.Registry, repo *Repository, credits *shared.CreditService) {
	reg.Register("ta:validate-checkin", &validateCheckinExec{repo: repo})
	reg.Register("ta:record-checkin", &recordCheckinExec{repo: repo})
	reg.Register("ta:grant-base-reward", &grantBaseRewardExec{repo: repo, credits: credits})
	reg.Register("ta:check-streak-bonus", &checkStreakBonusExec{repo: repo})
	reg.Register("ta:grant-streak-bonus", &grantStreakBonusExec{repo: repo, credits: credits})
	reg.Register("ta:validate-task-event", &validateTaskEventExec{repo: repo})
	reg.Register("ta:update-task-progress", &updateTaskProgressExec{repo: repo})
	reg.Register("ta:check-task-completion", &checkTaskCompletionExec{repo: repo})
	reg.Register("ta:grant-task-reward", &grantTaskRewardExec{repo: repo, credits: credits})
	reg.Register("ta:check-achievement-unlock", &checkAchievementUnlockExec{repo: repo})
}

// --- Checkin executors ---

type validateCheckinExec struct{ repo *Repository }

func (e *validateCheckinExec) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	rc, err := runCtx(ctx, e.repo)
	if err != nil {
		return executor.ExecutionResult{Error: err.Error()}
	}
	already, err := e.repo.HasCheckinToday(ctx, rc.UserID)
	if err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("check checkin: %v", err)}
	}
	if already {
		return executor.ExecutionResult{Error: "already checked in today"}
	}
	return executor.ExecutionResult{Success: true, Output: fmt.Sprintf("user=%s checkin_valid", rc.UserID)}
}

type recordCheckinExec struct{ repo *Repository }

func (e *recordCheckinExec) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	rc, err := runCtx(ctx, e.repo)
	if err != nil {
		return executor.ExecutionResult{Error: err.Error()}
	}
	last, _ := e.repo.GetLastCheckin(ctx, rc.UserID)
	streak := 1
	if last.CheckinDate != "" {
		yesterday := time.Now().UTC().AddDate(0, 0, -1).Format("2006-01-02")
		if last.CheckinDate == yesterday {
			streak = last.StreakCount + 1
		}
	}
	runID, _ := runIDFromCtx(ctx)
	record, err := e.repo.RecordCheckin(ctx, rc.UserID, runID, streak)
	if err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("record checkin: %v", err)}
	}
	return executor.ExecutionResult{Success: true, Output: fmt.Sprintf("streak=%d date=%s", record.StreakCount, record.CheckinDate)}
}

type grantBaseRewardExec struct {
	repo    *Repository
	credits *shared.CreditService
}

func (e *grantBaseRewardExec) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	rc, err := runCtx(ctx, e.repo)
	if err != nil {
		return executor.ExecutionResult{Error: err.Error()}
	}
	const baseReward = 5
	if err := e.credits.Grant(ctx, rc.UserID, baseReward); err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("grant: %v", err)}
	}
	log.Printf("ta:grant-base user=%s +%d credits", rc.UserID, baseReward)
	return executor.ExecutionResult{Success: true, Output: fmt.Sprintf("granted=%d", baseReward)}
}

type checkStreakBonusExec struct{ repo *Repository }

func (e *checkStreakBonusExec) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	rc, err := runCtx(ctx, e.repo)
	if err != nil {
		return executor.ExecutionResult{Error: err.Error()}
	}
	last, err := e.repo.GetLastCheckin(ctx, rc.UserID)
	if err != nil {
		return executor.ExecutionResult{Success: true, Output: "no_bonus"}
	}
	bonusMilestones := map[int]int{3: 15, 7: 50, 14: 100, 30: 200}
	if bonus, ok := bonusMilestones[last.StreakCount]; ok {
		return executor.ExecutionResult{Success: true, Output: fmt.Sprintf("streak=%d bonus=%d", last.StreakCount, bonus)}
	}
	return executor.ExecutionResult{Success: true, Output: "no_bonus"}
}

type grantStreakBonusExec struct {
	repo    *Repository
	credits *shared.CreditService
}

func (e *grantStreakBonusExec) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	rc, err := runCtx(ctx, e.repo)
	if err != nil {
		return executor.ExecutionResult{Error: err.Error()}
	}
	last, _ := e.repo.GetLastCheckin(ctx, rc.UserID)
	bonusMilestones := map[int]int{3: 15, 7: 50, 14: 100, 30: 200}
	bonus, ok := bonusMilestones[last.StreakCount]
	if !ok {
		return executor.ExecutionResult{Success: true, Output: "no_streak_bonus_due"}
	}
	if err := e.credits.Grant(ctx, rc.UserID, bonus); err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("grant streak bonus: %v", err)}
	}
	_ = e.repo.RecordAchievement(ctx, rc.UserID, fmt.Sprintf("streak-%d", last.StreakCount), last.WorkflowRunID)
	return executor.ExecutionResult{Success: true, Output: fmt.Sprintf("streak_bonus=%d", bonus)}
}

// --- Daily task executors ---

type validateTaskEventExec struct{ repo *Repository }

func (e *validateTaskEventExec) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	rc, err := runCtx(ctx, e.repo)
	if err != nil {
		return executor.ExecutionResult{Error: err.Error()}
	}
	if rc.TaskID == "" || rc.EventType == "" {
		return executor.ExecutionResult{Error: "task_id and event_type are required"}
	}
	_, err = e.repo.GetTask(ctx, rc.TaskID)
	if err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("task not found: %v", err)}
	}
	return executor.ExecutionResult{Success: true, Output: fmt.Sprintf("task=%s event=%s", rc.TaskID, rc.EventType)}
}

type updateTaskProgressExec struct{ repo *Repository }

func (e *updateTaskProgressExec) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	rc, err := runCtx(ctx, e.repo)
	if err != nil {
		return executor.ExecutionResult{Error: err.Error()}
	}
	task, err := e.repo.GetTask(ctx, rc.TaskID)
	if err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("get task: %v", err)}
	}
	periodKey := periodKeyForTask(task)
	progress, err := e.repo.GetOrCreateProgress(ctx, rc.UserID, rc.TaskID, periodKey)
	if err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("get progress: %v", err)}
	}
	if progress.Status == "rewarded" {
		return executor.ExecutionResult{Success: true, Output: "already_rewarded"}
	}
	newProgress, err := e.repo.IncrementProgress(ctx, progress.ID)
	if err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("increment: %v", err)}
	}
	return executor.ExecutionResult{Success: true, Output: fmt.Sprintf("progress=%d progress_id=%s", newProgress, progress.ID)}
}

type checkTaskCompletionExec struct{ repo *Repository }

func (e *checkTaskCompletionExec) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	rc, err := runCtx(ctx, e.repo)
	if err != nil {
		return executor.ExecutionResult{Error: err.Error()}
	}
	task, err := e.repo.GetTask(ctx, rc.TaskID)
	if err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("get task: %v", err)}
	}
	periodKey := periodKeyForTask(task)
	progress, err := e.repo.GetOrCreateProgress(ctx, rc.UserID, rc.TaskID, periodKey)
	if err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("get progress: %v", err)}
	}
	var cond struct{ Count int `json:"count"` }
	cond.Count = 1
	if task.ConditionJSON != "" {
		json.Unmarshal([]byte(task.ConditionJSON), &cond)
	}
	if progress.Progress >= cond.Count {
		_ = e.repo.MarkTaskCompleted(ctx, progress.ID)
		return executor.ExecutionResult{Success: true, Output: fmt.Sprintf("completed progress_id=%s", progress.ID)}
	}
	return executor.ExecutionResult{Success: true, Output: fmt.Sprintf("not_yet progress=%d required=%d", progress.Progress, cond.Count)}
}

type grantTaskRewardExec struct {
	repo    *Repository
	credits *shared.CreditService
}

func (e *grantTaskRewardExec) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	rc, err := runCtx(ctx, e.repo)
	if err != nil {
		return executor.ExecutionResult{Error: err.Error()}
	}
	task, err := e.repo.GetTask(ctx, rc.TaskID)
	if err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("get task: %v", err)}
	}
	periodKey := periodKeyForTask(task)
	progress, err := e.repo.GetOrCreateProgress(ctx, rc.UserID, rc.TaskID, periodKey)
	if err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("get progress: %v", err)}
	}
	if progress.Status != "completed" {
		return executor.ExecutionResult{Success: true, Output: "task_not_completed_skip"}
	}
	var reward struct{ Credits int `json:"credits"` }
	reward.Credits = 10
	if task.RewardJSON != "" {
		json.Unmarshal([]byte(task.RewardJSON), &reward)
	}
	if err := e.credits.Grant(ctx, rc.UserID, reward.Credits); err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("grant: %v", err)}
	}
	_ = e.repo.MarkTaskRewarded(ctx, progress.ID)
	return executor.ExecutionResult{Success: true, Output: fmt.Sprintf("rewarded=%d task=%s", reward.Credits, task.Name)}
}

type checkAchievementUnlockExec struct{ repo *Repository }

func (e *checkAchievementUnlockExec) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	rc, err := runCtx(ctx, e.repo)
	if err != nil {
		return executor.ExecutionResult{Error: err.Error()}
	}
	log.Printf("ta:check-achievement user=%s task=%s (milestone check deferred)", rc.UserID, rc.TaskID)
	return executor.ExecutionResult{Success: true, Output: "achievement_check_logged"}
}

func periodKeyForTask(t TaskDefinition) string {
	now := time.Now().UTC()
	switch t.Type {
	case "daily":
		return now.Format("2006-01-02")
	case "weekly":
		y, w := now.ISOWeek()
		return fmt.Sprintf("%d-W%02d", y, w)
	default:
		return "lifetime"
	}
}
