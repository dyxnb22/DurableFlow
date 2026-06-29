package campaigns

import (
	"context"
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

// RegisterExecutors registers all campaign module executors.
func RegisterExecutors(reg *executor.Registry, repo *Repository, credits *shared.CreditService) {
	reg.Register("ca:activate-campaign", &activateCampaignExec{repo: repo})
	reg.Register("ca:build-target-list", &buildTargetListExec{repo: repo})
	reg.Register("ca:process-batch-notify", &processBatchNotifyExec{repo: repo})
	reg.Register("ca:verify-delivery-stats", &verifyDeliveryStatsExec{repo: repo})
	reg.Register("ca:freeze-campaign-data", &freezeCampaignDataExec{repo: repo})
	reg.Register("ca:execute-batch-reward", &executeBatchRewardExec{repo: repo, credits: credits})
	reg.Register("ca:deactivate-campaign", &deactivateCampaignExec{repo: repo})
}

type activateCampaignExec struct{ repo *Repository }

func (e *activateCampaignExec) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	rc, err := runCtx(ctx, e.repo)
	if err != nil {
		return executor.ExecutionResult{Error: err.Error()}
	}
	campaign, err := e.repo.GetCampaign(ctx, rc.CampaignID)
	if err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("get campaign: %v", err)}
	}
	if campaign.Status != "draft" && campaign.Status != "active" {
		return executor.ExecutionResult{Error: fmt.Sprintf("campaign %s cannot be activated from status %s", campaign.Name, campaign.Status)}
	}
	if err := e.repo.UpdateCampaignStatus(ctx, rc.CampaignID, "active"); err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("activate: %v", err)}
	}
	runID, _ := runIDFromCtx(ctx)
	_ = e.repo.UpdateCampaignWorkflowRun(ctx, rc.CampaignID, runID)
	return executor.ExecutionResult{Success: true, Output: fmt.Sprintf("activated campaign=%s", campaign.Name)}
}

// buildTargetListExec creates a notification task with mock target count.
type buildTargetListExec struct{ repo *Repository }

func (e *buildTargetListExec) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	rc, err := runCtx(ctx, e.repo)
	if err != nil {
		return executor.ExecutionResult{Error: err.Error()}
	}
	runID, _ := runIDFromCtx(ctx)
	// Mock: create a notification task with 100 simulated targets.
	const mockTargetCount = 100
	task, err := e.repo.CreateNotificationTask(ctx, rc.CampaignID, runID, mockTargetCount)
	if err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("create notification task: %v", err)}
	}
	return executor.ExecutionResult{Success: true, Output: fmt.Sprintf("task_id=%s targets=%d", task.ID, task.TotalTargets)}
}

// processBatchNotifyExec sends batch notifications with resumable offset tracking.
type processBatchNotifyExec struct{ repo *Repository }

func (e *processBatchNotifyExec) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	rc, err := runCtx(ctx, e.repo)
	if err != nil {
		return executor.ExecutionResult{Error: err.Error()}
	}
	runID, _ := runIDFromCtx(ctx)
	task, err := e.repo.GetNotificationTaskByRun(ctx, runID)
	if err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("get notification task: %v", err)}
	}

	const batchSize = 10
	offset := task.ProcessedOffset
	successCount := task.SuccessCount
	failureCount := task.FailureCount

	for offset < task.TotalTargets {
		// Check for cancellation between batches.
		select {
		case <-ctx.Done():
			_ = e.repo.UpdateNotificationOffset(ctx, task.ID, offset, successCount, failureCount)
			return executor.ExecutionResult{
				Error: fmt.Sprintf("interrupted at offset=%d will retry", offset),
			}
		default:
		}

		end := offset + batchSize
		if end > task.TotalTargets {
			end = task.TotalTargets
		}
		// Mock: log notification batch
		log.Printf("ca:notify campaign=%s offset=%d-%d (mock batch)", rc.CampaignID, offset, end)
		successCount += end - offset
		offset = end

		// Persist offset after each batch for crash recovery.
		_ = e.repo.UpdateNotificationOffset(ctx, task.ID, offset, successCount, failureCount)

		// Throttle slightly.
		time.Sleep(50 * time.Millisecond)
	}

	_ = e.repo.CompleteNotificationTask(ctx, task.ID)
	return executor.ExecutionResult{
		Success: true,
		Output:  fmt.Sprintf("sent=%d failed=%d total=%d", successCount, failureCount, task.TotalTargets),
	}
}

type verifyDeliveryStatsExec struct{ repo *Repository }

func (e *verifyDeliveryStatsExec) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	runID, _ := runIDFromCtx(ctx)
	task, err := e.repo.GetNotificationTaskByRun(ctx, runID)
	if err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("get task: %v", err)}
	}
	deliveryRate := float64(task.SuccessCount) / float64(task.TotalTargets) * 100
	log.Printf("ca:delivery-stats task=%s success=%d failure=%d rate=%.1f%%",
		task.ID, task.SuccessCount, task.FailureCount, deliveryRate)
	return executor.ExecutionResult{
		Success: true,
		Output:  fmt.Sprintf("delivery_rate=%.1f%% success=%d", deliveryRate, task.SuccessCount),
	}
}

type freezeCampaignDataExec struct{ repo *Repository }

func (e *freezeCampaignDataExec) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	rc, err := runCtx(ctx, e.repo)
	if err != nil {
		return executor.ExecutionResult{Error: err.Error()}
	}
	if err := e.repo.UpdateCampaignStatus(ctx, rc.CampaignID, "settling"); err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("freeze campaign: %v", err)}
	}
	return executor.ExecutionResult{Success: true, Output: fmt.Sprintf("campaign=%s frozen for settlement", rc.CampaignID)}
}

// executeBatchRewardExec distributes rewards to all participants in batches.
type executeBatchRewardExec struct {
	repo    *Repository
	credits *shared.CreditService
}

func (e *executeBatchRewardExec) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	rc, err := runCtx(ctx, e.repo)
	if err != nil {
		return executor.ExecutionResult{Error: err.Error()}
	}

	const batchSize = 100
	const rewardAmount = 50
	offset := 0
	granted := 0

	for {
		select {
		case <-ctx.Done():
			return executor.ExecutionResult{Error: fmt.Sprintf("batch reward interrupted at offset=%d", offset)}
		default:
		}

		participants, err := e.repo.ListPendingParticipants(ctx, rc.CampaignID, batchSize, offset)
		if err != nil || len(participants) == 0 {
			break
		}
		for _, p := range participants {
			if err := e.credits.Grant(ctx, p.UserID, rewardAmount); err != nil {
				log.Printf("ca:reward failed user=%s err=%v", p.UserID, err)
				continue
			}
			_ = e.repo.MarkParticipantRewarded(ctx, p.ID)
			granted++
		}
		offset += len(participants)
	}
	return executor.ExecutionResult{Success: true, Output: fmt.Sprintf("rewarded=%d", granted)}
}

type deactivateCampaignExec struct{ repo *Repository }

func (e *deactivateCampaignExec) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	rc, err := runCtx(ctx, e.repo)
	if err != nil {
		return executor.ExecutionResult{Error: err.Error()}
	}
	if err := e.repo.UpdateCampaignStatus(ctx, rc.CampaignID, "settled"); err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("deactivate: %v", err)}
	}
	return executor.ExecutionResult{Success: true, Output: fmt.Sprintf("campaign=%s settled", rc.CampaignID)}
}
