package growth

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

// RegisterExecutors registers all growth module executors.
func RegisterExecutors(reg *executor.Registry, repo *Repository, credits *shared.CreditService) {
	reg.Register("gr:validate-referral", &validateReferralExec{repo: repo})
	reg.Register("gr:await-trigger-condition", &awaitTriggerConditionExec{repo: repo})
	reg.Register("gr:validate-trigger-event", &validateTriggerEventExec{repo: repo})
	reg.Register("gr:grant-referee-reward", &grantRefereeRewardExec{repo: repo, credits: credits})
	reg.Register("gr:grant-inviter-reward", &grantInviterRewardExec{repo: repo, credits: credits})
	reg.Register("gr:record-referral-completion", &recordReferralCompletionExec{repo: repo})
	reg.Register("gr:validate-promotion-eligibility", &validatePromotionEligibilityExec{repo: repo})
	reg.Register("gr:record-participation", &recordParticipationExec{repo: repo})
	reg.Register("gr:execute-promotion-benefit", &executePromotionBenefitExec{repo: repo, credits: credits})
	reg.Register("gr:send-join-notify", &sendJoinNotifyExec{repo: repo})
}

// --- Referral reward executors ---

type validateReferralExec struct{ repo *Repository }

func (e *validateReferralExec) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	rc, err := runCtx(ctx, e.repo)
	if err != nil {
		return executor.ExecutionResult{Error: err.Error()}
	}
	// rc.RefID is the referral_record_id
	record, err := e.repo.GetReferralRecord(ctx, rc.RefID)
	if err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("get referral record: %v", err)}
	}
	if record.InviterUserID == record.InviteeUserID {
		return executor.ExecutionResult{Error: "inviter and invitee cannot be the same user"}
	}
	if time.Now().After(record.ExpiresAt) {
		return executor.ExecutionResult{Error: "referral relationship has expired"}
	}
	// Check inviter hasn't exceeded reward limit.
	inviterCode, err := e.repo.GetOrCreateReferralCode(ctx, record.InviterUserID)
	if err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("get inviter code: %v", err)}
	}
	if inviterCode.TotalRewarded >= inviterCode.MaxRewardCount {
		return executor.ExecutionResult{Error: fmt.Sprintf("inviter has reached max reward count %d", inviterCode.MaxRewardCount)}
	}
	return executor.ExecutionResult{Success: true, Output: fmt.Sprintf("inviter=%s invitee=%s", record.InviterUserID, record.InviteeUserID)}
}

type awaitTriggerConditionExec struct{ repo *Repository }

func (e *awaitTriggerConditionExec) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	rc, err := runCtx(ctx, e.repo)
	if err != nil {
		return executor.ExecutionResult{Error: err.Error()}
	}
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return executor.ExecutionResult{Error: "trigger condition timeout: invitee did not complete required action"}
		case <-ticker.C:
			record, err := e.repo.GetReferralRecord(ctx, rc.RefID)
			if err != nil {
				continue
			}
			if record.Status == "triggered" || record.Status == "completed" {
				return executor.ExecutionResult{Success: true, Output: fmt.Sprintf("trigger confirmed record=%s", record.ID)}
			}
			log.Printf("gr:await-trigger run=%s record=%s status=%s", rc.WorkflowRunID, record.ID, record.Status)
		}
	}
}

type validateTriggerEventExec struct{ repo *Repository }

func (e *validateTriggerEventExec) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	rc, err := runCtx(ctx, e.repo)
	if err != nil {
		return executor.ExecutionResult{Error: err.Error()}
	}
	record, err := e.repo.GetReferralRecord(ctx, rc.RefID)
	if err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("get referral record: %v", err)}
	}
	if record.Status != "triggered" && record.Status != "completed" {
		return executor.ExecutionResult{Error: "trigger condition not yet met"}
	}
	return executor.ExecutionResult{Success: true, Output: fmt.Sprintf("validated invitee=%s", record.InviteeUserID)}
}

type grantRefereeRewardExec struct {
	repo    *Repository
	credits *shared.CreditService
}

func (e *grantRefereeRewardExec) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	rc, err := runCtx(ctx, e.repo)
	if err != nil {
		return executor.ExecutionResult{Error: err.Error()}
	}
	record, err := e.repo.GetReferralRecord(ctx, rc.RefID)
	if err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("get referral record: %v", err)}
	}
	const refereeBonus = 50
	if err := e.credits.Grant(ctx, record.InviteeUserID, refereeBonus); err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("grant referee reward: %v", err)}
	}
	log.Printf("gr:referee-reward user=%s +%d credits", record.InviteeUserID, refereeBonus)
	return executor.ExecutionResult{Success: true, Output: fmt.Sprintf("referee_reward=%d user=%s", refereeBonus, record.InviteeUserID)}
}

type grantInviterRewardExec struct {
	repo    *Repository
	credits *shared.CreditService
}

func (e *grantInviterRewardExec) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	rc, err := runCtx(ctx, e.repo)
	if err != nil {
		return executor.ExecutionResult{Error: err.Error()}
	}
	record, err := e.repo.GetReferralRecord(ctx, rc.RefID)
	if err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("get referral record: %v", err)}
	}
	const inviterBonus = 100
	if err := e.credits.Grant(ctx, record.InviterUserID, inviterBonus); err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("grant inviter reward: %v", err)}
	}
	log.Printf("gr:inviter-reward user=%s +%d credits", record.InviterUserID, inviterBonus)
	return executor.ExecutionResult{Success: true, Output: fmt.Sprintf("inviter_reward=%d user=%s", inviterBonus, record.InviterUserID)}
}

type recordReferralCompletionExec struct{ repo *Repository }

func (e *recordReferralCompletionExec) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	rc, err := runCtx(ctx, e.repo)
	if err != nil {
		return executor.ExecutionResult{Error: err.Error()}
	}
	if err := e.repo.UpdateReferralStatus(ctx, rc.RefID, "completed"); err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("update referral status: %v", err)}
	}
	return executor.ExecutionResult{Success: true, Output: fmt.Sprintf("referral completed record=%s", rc.RefID)}
}

// --- Promotion executors ---

type validatePromotionEligibilityExec struct{ repo *Repository }

func (e *validatePromotionEligibilityExec) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	rc, err := runCtx(ctx, e.repo)
	if err != nil {
		return executor.ExecutionResult{Error: err.Error()}
	}
	promo, err := e.repo.GetPromotion(ctx, rc.RefID)
	if err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("get promotion: %v", err)}
	}
	if promo.Status != "active" {
		return executor.ExecutionResult{Error: fmt.Sprintf("promotion %s is not active", promo.Name)}
	}
	now := time.Now()
	if now.Before(promo.StartAt) || now.After(promo.EndAt) {
		return executor.ExecutionResult{Error: "promotion is outside its active time window"}
	}
	return executor.ExecutionResult{Success: true, Output: fmt.Sprintf("eligible for promotion=%s", promo.Name)}
}

type recordParticipationExec struct{ repo *Repository }

func (e *recordParticipationExec) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	rc, err := runCtx(ctx, e.repo)
	if err != nil {
		return executor.ExecutionResult{Error: err.Error()}
	}
	runID, _ := runIDFromCtx(ctx)
	if err := e.repo.CreateParticipation(ctx, rc.RefID, rc.UserID, runID); err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("create participation: %v", err)}
	}
	return executor.ExecutionResult{Success: true, Output: fmt.Sprintf("joined promotion=%s user=%s", rc.RefID, rc.UserID)}
}

type executePromotionBenefitExec struct {
	repo    *Repository
	credits *shared.CreditService
}

func (e *executePromotionBenefitExec) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	rc, err := runCtx(ctx, e.repo)
	if err != nil {
		return executor.ExecutionResult{Error: err.Error()}
	}
	const promotionBonus = 30
	if err := e.credits.Grant(ctx, rc.UserID, promotionBonus); err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("grant promotion benefit: %v", err)}
	}
	log.Printf("gr:promotion-benefit user=%s +%d credits promotion=%s", rc.UserID, promotionBonus, rc.RefID)
	return executor.ExecutionResult{Success: true, Output: fmt.Sprintf("benefit=%d", promotionBonus)}
}

type sendJoinNotifyExec struct{ repo *Repository }

func (e *sendJoinNotifyExec) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	rc, err := runCtx(ctx, e.repo)
	if err != nil {
		return executor.ExecutionResult{Error: err.Error()}
	}
	log.Printf("gr:join-notify [mock] user=%s joined_promotion=%s", rc.UserID, rc.RefID)
	return executor.ExecutionResult{Success: true, Output: fmt.Sprintf("notified user=%s", rc.UserID)}
}
